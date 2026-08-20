package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/TONresistor/gocoon-agent/internal/bot"
)

type Poller struct {
	token       string
	handler     *bot.Handler
	logger      logger
	botID       int64
	botUsername string

	httpClient *http.Client

	offset int64

	offsets OffsetStore

	seenMessages map[messageDedupKey]messageSeen

	seenContent map[messageContentDedupKey]messageSeen

	lastDedupeSweep time.Time

	dispatchQueues []chan func(context.Context)
}

type messageDedupKey struct {
	ChatID    int64
	MessageID int
}

type messageContentDedupKey struct {
	ChatID int64
	UserID int64
	Text   string
}

type messageSeen struct {
	At         time.Time
	UpdateType string
}

const messageDedupeTTL = 5 * time.Minute
const messageContentDedupeTTL = 15 * time.Second

const dedupeSweepInterval = 1 * time.Minute

const (
	dispatchShards     = 8
	dispatchQueueDepth = 32
)

type logger interface {
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Debug(msg string, args ...any)
	Error(msg string, args ...any)
}

type OffsetStore interface {
	GetPollerOffset(ctx context.Context) (int64, error)
	SetPollerOffset(ctx context.Context, offset int64) error
}

func NewPoller(token string, handler *bot.Handler, botID int64, botUsername string, offsets OffsetStore, log logger) *Poller {
	return &Poller{
		token:        token,
		handler:      handler,
		logger:       log,
		botID:        botID,
		botUsername:  botUsername,
		offsets:      offsets,
		httpClient:   &http.Client{Timeout: 35 * time.Second},
		seenMessages: make(map[messageDedupKey]messageSeen),
		seenContent:  make(map[messageContentDedupKey]messageSeen),
	}
}

func (p *Poller) Run(ctx context.Context) error {
	p.logger.Info("poller: started",
		"bot_username", p.botUsername,
		"allowed_updates", "[message edited_message guest_message business_connection business_message edited_business_message deleted_business_messages callback_query my_chat_member pre_checkout_query]")

	if p.offsets != nil {
		lctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		if off, err := p.offsets.GetPollerOffset(lctx); err != nil {
			p.logger.Warn("poller: load offset failed; starting fresh", "err", err)
		} else if off > p.offset {
			p.offset = off
			p.logger.Info("poller: resumed offset", "offset", off)
		}
		cancel()
	}

	p.startDispatchWorkers(ctx)

	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		updates, err := p.fetch(ctx, 25)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}
			p.logger.Warn("poller: getUpdates failed", "err", err)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(2 * time.Second):
			}
			continue
		}
		for _, u := range updates {

			if u.UpdateID >= p.offset {
				p.offset = u.UpdateID + 1
				p.persistOffset()
			}
			p.safeDispatch(ctx, u)
		}
	}
}

func (p *Poller) persistOffset() {
	if p.offsets == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := p.offsets.SetPollerOffset(ctx, p.offset); err != nil {
		p.logger.Warn("poller: persist offset failed", "err", err, "offset", p.offset)
	}
}

func (p *Poller) fetch(ctx context.Context, timeoutSeconds int) ([]extendedUpdate, error) {
	q := url.Values{}
	q.Set("offset", strconv.FormatInt(p.offset, 10))
	q.Set("timeout", strconv.Itoa(timeoutSeconds))

	q.Set("allowed_updates", `["message","edited_message","guest_message","business_connection","business_message","edited_business_message","deleted_business_messages","callback_query","my_chat_member","pre_checkout_query"]`)
	endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/getUpdates?%s",
		url.PathEscape(p.token), q.Encode())

	reqCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSeconds+5)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.httpClient.Do(req)
	if err != nil {

		return nil, sanitizeTransportErr("getUpdates", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("getUpdates http %d: %s", resp.StatusCode, string(body))
	}
	var env struct {
		OK     bool             `json:"ok"`
		Desc   string           `json:"description"`
		Result []extendedUpdate `json:"result"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("getUpdates decode: %w", err)
	}
	if !env.OK {
		return nil, fmt.Errorf("getUpdates: %s", env.Desc)
	}
	return env.Result, nil
}

func sanitizeTransportErr(operation string, err error) error {
	for {
		var urlErr *url.Error
		if !errors.As(err, &urlErr) || urlErr.Err == nil || urlErr.Err == err {
			break
		}
		err = urlErr.Err
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func (p *Poller) safeDispatch(ctx context.Context, u extendedUpdate) {
	defer func() {
		if r := recover(); r != nil {
			p.logger.Error("poller: recovered from dispatch panic",
				"update_id", u.UpdateID,
				"panic", fmt.Sprintf("%v", r),
				"stack", string(debug.Stack()))
		}
	}()
	p.dispatch(ctx, u)
}

func (p *Poller) startDispatchWorkers(ctx context.Context) {
	p.dispatchQueues = make([]chan func(context.Context), dispatchShards)
	for i := range p.dispatchQueues {
		q := make(chan func(context.Context), dispatchQueueDepth)
		p.dispatchQueues[i] = q
		go func(q chan func(context.Context)) {
			for {
				select {
				case <-ctx.Done():
					return
				case fn := <-q:
					p.runDispatchJob(ctx, fn)
				}
			}
		}(q)
	}
}

func (p *Poller) runDispatchJob(ctx context.Context, fn func(context.Context)) {
	defer func() {
		if r := recover(); r != nil {
			p.logger.Error("poller: recovered from async dispatch panic",
				"panic", fmt.Sprintf("%v", r), "stack", string(debug.Stack()))
		}
	}()
	fn(ctx)
}

func (p *Poller) enqueueConversation(ctx context.Context, chatID int64, fn func(context.Context)) {
	if len(p.dispatchQueues) == 0 {
		fn(ctx)
		return
	}
	shard := chatID % int64(len(p.dispatchQueues))
	if shard < 0 {
		shard += int64(len(p.dispatchQueues))
	}
	select {
	case p.dispatchQueues[shard] <- fn:
	case <-ctx.Done():
	}
}

func chatIDOf(raw json.RawMessage) int64 {
	info, _ := parseMessageDedupInfo(raw)
	return info.ChatID
}

func (p *Poller) dispatch(ctx context.Context, u extendedUpdate) {
	p.logger.Debug("poller: update received",
		"update_id", u.UpdateID,
		"message", len(u.Message) > 0,
		"edited_message", len(u.EditedMessage) > 0,
		"guest_message", len(u.GuestMessage) > 0,
		"business_connection", len(u.BusinessConnection) > 0,
		"business_message", len(u.BusinessMessage) > 0,
		"edited_business_message", len(u.EditedBusinessMessage) > 0,
		"deleted_business_messages", len(u.DeletedBusinessMessages) > 0,
		"callback_query", len(u.CallbackQuery) > 0,
		"pre_checkout_query", len(u.PreCheckoutQuery) > 0)

	if len(u.PreCheckoutQuery) > 0 {
		p.dispatchPreCheckoutQuery(ctx, u.PreCheckoutQuery)
		return
	}
	if len(u.CallbackQuery) > 0 {
		p.dispatchCallback(ctx, u.CallbackQuery)
		return
	}
	if len(u.BusinessConnection) > 0 {
		p.dispatchBusinessConnection(ctx, u.BusinessConnection)
		return
	}
	if len(u.BusinessMessage) > 0 {
		p.dispatchBusinessMessage(ctx, u.BusinessMessage, false)
		return
	}
	if len(u.EditedBusinessMessage) > 0 {
		p.dispatchBusinessMessage(ctx, u.EditedBusinessMessage, true)
		return
	}
	if len(u.DeletedBusinessMessages) > 0 {
		p.dispatchDeletedBusinessMessages(ctx, u.DeletedBusinessMessages)
		return
	}
	if len(u.Message) > 0 {

		if info, ok := parseSuccessfulPayment(u.Message); ok {
			p.handleSuccessfulPayment(ctx, info)
			return
		}
		if !p.claimMessage(u.Message, "message") {
			return
		}
		raw := u.Message
		p.enqueueConversation(ctx, chatIDOf(raw), func(ctx context.Context) { p.dispatchMessage(ctx, raw) })
		return
	}
	if len(u.EditedMessage) > 0 {

		p.dispatchEditedMessage(ctx, u.EditedMessage)
		return
	}
	if len(u.GuestMessage) > 0 {
		if !p.claimMessage(u.GuestMessage, "guest_message") {
			return
		}
		raw := u.GuestMessage
		p.enqueueConversation(ctx, chatIDOf(raw), func(ctx context.Context) { p.dispatchGuest(ctx, raw) })
		return
	}
	if len(u.MyChatMember) > 0 {
		p.dispatchMyChatMember(ctx, u.MyChatMember)
	}
}

func (p *Poller) claimMessage(raw json.RawMessage, updateType string) bool {
	msg, ok := parseMessageDedupInfo(raw)
	if !ok {
		return true
	}
	now := time.Now()

	if now.Sub(p.lastDedupeSweep) > dedupeSweepInterval {
		p.sweepDedupe(now)
		p.lastDedupeSweep = now
	}
	key := messageDedupKey{ChatID: msg.ChatID, MessageID: msg.MessageID}
	if seenAt, exists := p.seenMessages[key]; exists {
		if now.Sub(seenAt.At) > messageDedupeTTL {
			delete(p.seenMessages, key)
		} else {
			p.logger.Info("poller: duplicate message update ignored",
				"update_type", updateType,
				"chat", key.ChatID,
				"message_id", key.MessageID,
				"seen_as", seenAt.UpdateType,
				"seen_ms_ago", now.Sub(seenAt.At).Milliseconds())
			return false
		}
	}
	contentKey := messageContentDedupKey{
		ChatID: msg.ChatID,
		UserID: msg.UserID,
		Text:   strings.TrimSpace(msg.Text),
	}
	if contentKey.Text != "" {
		if seenAt, exists := p.seenContent[contentKey]; exists && now.Sub(seenAt.At) > messageContentDedupeTTL {
			delete(p.seenContent, contentKey)
		} else if seenAt, exists := p.seenContent[contentKey]; exists && seenAt.UpdateType != updateType {
			p.logger.Info("poller: duplicate message content update ignored",
				"update_type", updateType,
				"chat", msg.ChatID,
				"user", msg.UserID,
				"message_id", msg.MessageID,
				"seen_as", seenAt.UpdateType,
				"seen_ms_ago", now.Sub(seenAt.At).Milliseconds())
			return false
		}
		p.seenContent[contentKey] = messageSeen{At: now, UpdateType: updateType}
	}
	p.seenMessages[key] = messageSeen{At: now, UpdateType: updateType}
	return true
}

func (p *Poller) sweepDedupe(now time.Time) {
	for k, seen := range p.seenMessages {
		if now.Sub(seen.At) > messageDedupeTTL {
			delete(p.seenMessages, k)
		}
	}
	for k, seen := range p.seenContent {
		if now.Sub(seen.At) > messageContentDedupeTTL {
			delete(p.seenContent, k)
		}
	}
}

type rawMessageDedupInfo struct {
	ChatID    int64
	UserID    int64
	MessageID int
	Text      string
}

func parseMessageDedupInfo(raw json.RawMessage) (rawMessageDedupInfo, bool) {
	var m struct {
		MessageID int `json:"message_id"`
		Chat      struct {
			ID int64 `json:"id"`
		} `json:"chat"`
		From *struct {
			ID int64 `json:"id"`
		} `json:"from"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return rawMessageDedupInfo{}, false
	}
	if m.Chat.ID == 0 || m.MessageID == 0 {
		return rawMessageDedupInfo{}, false
	}
	var userID int64
	if m.From != nil {
		userID = m.From.ID
	}
	return rawMessageDedupInfo{
		ChatID:    m.Chat.ID,
		UserID:    userID,
		MessageID: m.MessageID,
		Text:      m.Text,
	}, true
}
