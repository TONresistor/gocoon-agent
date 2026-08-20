package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/TONresistor/gocoon-agent/internal/bot"
	"github.com/TONresistor/gocoon-agent/internal/inference"
	"github.com/TONresistor/gocoon-agent/internal/memory"
	"github.com/TONresistor/gocoon-agent/internal/toolcontext"
	"github.com/TONresistor/gocoon-agent/internal/tools"
	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
	"github.com/TONresistor/gocoon-agent/pkg/wallet"
)

type senderForwarder struct{ inner bot.MessageSender }

func (s *senderForwarder) Send(ctx context.Context, chatID int64, text string, replyToMessageID int) error {
	return s.inner.Send(ctx, chatID, text, replyToMessageID)
}
func (s *senderForwarder) Typing(ctx context.Context, chatID int64) error {
	return s.inner.Typing(ctx, chatID)
}
func (s *senderForwarder) AnswerGuestQuery(ctx context.Context, queryID, text string) error {
	return s.inner.AnswerGuestQuery(ctx, queryID, text)
}
func (s *senderForwarder) AnswerGuestQueryWithKeyboard(ctx context.Context, queryID, text string, keyboard [][]bot.Button) (string, error) {
	return s.inner.AnswerGuestQueryWithKeyboard(ctx, queryID, text, keyboard)
}
func (s *senderForwarder) SendBusiness(ctx context.Context, businessConnectionID string, chatID int64, text string, replyToMessageID int) error {
	return s.inner.SendBusiness(ctx, businessConnectionID, chatID, text, replyToMessageID)
}
func (s *senderForwarder) SendWithKeyboard(ctx context.Context, chatID int64, text string, keyboard [][]bot.Button, replyToMessageID int) (int, error) {
	return s.inner.SendWithKeyboard(ctx, chatID, text, keyboard, replyToMessageID)
}
func (s *senderForwarder) AnswerCallbackQuery(ctx context.Context, callbackQueryID, text string) error {
	return s.inner.AnswerCallbackQuery(ctx, callbackQueryID, text)
}
func (s *senderForwarder) EditMessageText(ctx context.Context, chatID int64, messageID int, text string) error {
	return s.inner.EditMessageText(ctx, chatID, messageID, text)
}
func (s *senderForwarder) EditInlineMessageText(ctx context.Context, inlineMessageID, text string) error {
	return s.inner.EditInlineMessageText(ctx, inlineMessageID, text)
}

func (s *senderForwarder) SendRichThinkingDraft(ctx context.Context, chatID int64, draftID int, statusText string) error {
	r, ok := s.inner.(interface {
		SendRichThinkingDraft(context.Context, int64, int, string) error
	})
	if !ok {
		return errors.New("rich thinking draft unavailable")
	}
	return r.SendRichThinkingDraft(ctx, chatID, draftID, statusText)
}
func (s *senderForwarder) SendRichMessage(ctx context.Context, chatID int64, text string) error {
	r, ok := s.inner.(interface {
		SendRichMessage(context.Context, int64, string) error
	})
	if !ok {
		return errors.New("rich message unavailable")
	}
	return r.SendRichMessage(ctx, chatID, text)
}

var _ interface {
	SendRichThinkingDraft(context.Context, int64, int, string) error
	SendRichMessage(context.Context, int64, string) error
} = (*senderForwarder)(nil)

func (s *senderForwarder) CallBusiness(ctx context.Context, method string, params map[string]any) ([]byte, error) {
	caller, ok := s.inner.(interface {
		CallBusiness(context.Context, string, map[string]any) ([]byte, error)
	})
	if !ok {
		return nil, errors.New("telegram business API unavailable")
	}
	return caller.CallBusiness(ctx, method, params)
}

func (s *senderForwarder) CallAPI(ctx context.Context, method string, params map[string]any) ([]byte, error) {
	caller, ok := s.inner.(interface {
		CallAPI(context.Context, string, map[string]any) ([]byte, error)
	})
	if !ok {
		return nil, errors.New("telegram API unavailable")
	}
	return caller.CallAPI(ctx, method, params)
}

func (s *senderForwarder) DownloadFile(ctx context.Context, fileID string) ([]byte, error) {
	dl, ok := s.inner.(interface {
		DownloadFile(context.Context, string) ([]byte, error)
	})
	if !ok {
		return nil, errors.New("telegram file download unavailable")
	}
	return dl.DownloadFile(ctx, fileID)
}

func (s *senderForwarder) SendPhotoBytes(ctx context.Context, chatID int64, data []byte, filename, caption string) error {
	uploader, ok := s.inner.(interface {
		SendPhotoBytes(context.Context, int64, []byte, string, string) error
	})
	if !ok {
		return errors.New("telegram photo upload unavailable")
	}
	return uploader.SendPhotoBytes(ctx, chatID, data, filename, caption)
}

func (s *senderForwarder) BeginGuestImage(ctx context.Context, guestQueryID string) (string, error) {
	sender, ok := s.inner.(interface {
		BeginGuestImage(context.Context, string) (string, error)
	})
	if !ok {
		return "", errors.New("telegram guest image delivery unavailable")
	}
	return sender.BeginGuestImage(ctx, guestQueryID)
}

func (s *senderForwarder) CompleteGuestImage(ctx context.Context, inlineMessageID string, cacheChatID int64, data []byte, filename, caption string) error {
	sender, ok := s.inner.(interface {
		CompleteGuestImage(context.Context, string, int64, []byte, string, string) error
	})
	if !ok {
		return errors.New("telegram guest image delivery unavailable")
	}
	return sender.CompleteGuestImage(ctx, inlineMessageID, cacheChatID, data, filename, caption)
}

func (s *senderForwarder) FailGuestImage(ctx context.Context, inlineMessageID, text string) error {
	sender, ok := s.inner.(interface {
		FailGuestImage(context.Context, string, string) error
	})
	if !ok {
		return errors.New("telegram guest image delivery unavailable")
	}
	return sender.FailGuestImage(ctx, inlineMessageID, text)
}

func (s *senderForwarder) SendVoiceBytes(ctx context.Context, chatID int64, data []byte, filename string, replyTo int) error {
	uploader, ok := s.inner.(interface {
		SendVoiceBytes(context.Context, int64, []byte, string, int) error
	})
	if !ok {
		return errors.New("telegram voice upload unavailable")
	}
	return uploader.SendVoiceBytes(ctx, chatID, data, filename, replyTo)
}

type memoryAdapter struct{ s *memory.Store }

func (a memoryAdapter) Append(ctx context.Context, sessionKey string, role bot.Role, content string) error {
	return a.s.Append(ctx, sessionKey, memory.Role(role), content)
}
func (a memoryAdapter) Recent(ctx context.Context, sessionKey string, n int) ([]bot.Message, error) {
	rows, err := a.s.Recent(ctx, sessionKey, n)
	if err != nil {
		return nil, err
	}
	out := make([]bot.Message, len(rows))
	for i, m := range rows {
		out[i] = bot.Message{Role: bot.Role(m.Role), Content: m.Content}
	}
	return out, nil
}
func (a memoryAdapter) Clear(ctx context.Context, sessionKey string) (int64, error) {
	return a.s.Clear(ctx, sessionKey)
}
func (a memoryAdapter) GetAdminChatID(ctx context.Context) (int64, bool, error) {
	return a.s.GetAdminChatID(ctx)
}
func (a memoryAdapter) SetBusinessConnection(ctx context.Context, id string, userID, userChatID int64, isEnabled bool) error {
	return a.s.SetBusinessConnection(ctx, id, userID, userChatID, isEnabled)
}
func (a memoryAdapter) GetBusinessConnectionID(ctx context.Context) (string, bool, error) {
	return a.s.GetBusinessConnectionID(ctx)
}
func (a memoryAdapter) DeleteBusinessConnection(ctx context.Context) (bool, error) {
	return a.s.DeleteBusinessConnection(ctx)
}
func (a memoryAdapter) GetThinking(ctx context.Context, userID int64) (bool, error) {
	return a.s.GetThinking(ctx, userID)
}
func (a memoryAdapter) SetThinking(ctx context.Context, userID int64, on bool) error {
	return a.s.SetThinking(ctx, userID, on)
}
func (a memoryAdapter) SetPendingAction(ctx context.Context, chatID, messageID int64, buttonData, toolName string, toolArgs json.RawMessage) error {
	return a.s.SetPendingAction(ctx, chatID, messageID, buttonData, toolName, toolArgs)
}
func (a memoryAdapter) GetPendingAction(ctx context.Context, chatID, messageID int64, buttonData string) (bot.PendingAction, bool, error) {
	pa, ok, err := a.s.GetPendingAction(ctx, chatID, messageID, buttonData)
	if err != nil || !ok {
		return bot.PendingAction{}, ok, err
	}
	return bot.PendingAction{ToolName: pa.ToolName, ToolArgs: pa.ToolArgs}, true, nil
}
func (a memoryAdapter) DeletePendingActionsByMessage(ctx context.Context, chatID, messageID int64) (int64, error) {
	return a.s.DeletePendingActionsByMessage(ctx, chatID, messageID)
}
func (a memoryAdapter) SetPendingInlineAction(ctx context.Context, inlineMessageID, buttonData, toolName string, toolArgs json.RawMessage) error {
	return a.s.SetPendingInlineAction(ctx, inlineMessageID, buttonData, toolName, toolArgs)
}
func (a memoryAdapter) GetPendingInlineAction(ctx context.Context, inlineMessageID, buttonData string) (bot.PendingAction, bool, error) {
	pa, ok, err := a.s.GetPendingInlineAction(ctx, inlineMessageID, buttonData)
	if err != nil || !ok {
		return bot.PendingAction{}, ok, err
	}
	return bot.PendingAction{ToolName: pa.ToolName, ToolArgs: pa.ToolArgs}, true, nil
}
func (a memoryAdapter) DeletePendingInlineActions(ctx context.Context, inlineMessageID string) (int64, error) {
	return a.s.DeletePendingInlineActions(ctx, inlineMessageID)
}

type walletAdapter struct{ cli *wallet.Client }

func (a walletAdapter) View(ctx context.Context) (bot.WalletInfo, error) {
	bal, err := a.cli.GetBalance(ctx)
	if err != nil {
		return bot.WalletInfo{}, err
	}
	return bot.WalletInfo{
		Address:        a.cli.AddressString(),
		ReceiveAddress: a.cli.AddressStringNonBounceable(),
		BalanceTON:     formatTONNano(bal),
	}, nil
}

type registryLister struct{ r *tools.Registry }

func (l registryLister) ListTools() []bot.ToolInfo {
	infos := l.r.Infos()
	out := make([]bot.ToolInfo, len(infos))
	for i, info := range infos {
		out[i] = bot.ToolInfo{Name: info.Name, Description: info.Description}
	}
	return out
}

type authorizedToolExecutor struct {
	tools       *tools.Registry
	permissions *permissions.Registry
}

func (e authorizedToolExecutor) ExecuteAuthorized(ctx context.Context, perm permissions.Context, name string, args json.RawMessage) (string, error) {
	if e.tools == nil || e.permissions == nil || !e.permissions.Allows(name, perm) {
		return "", fmt.Errorf("tool %q not allowed in this context", name)
	}
	ctx = toolcontext.WithPermission(ctx, perm)
	return e.tools.Execute(ctx, name, args)
}

type agentAdapter struct{ a *inference.Agent }

func (a agentAdapter) Chat(ctx context.Context, perm permissions.Context, system string, history []bot.Message) (string, error) {
	in := make([]inference.Message, len(history))
	for i, m := range history {
		in[i] = inference.Message{Role: inference.Role(m.Role), Content: m.Content}
	}
	return a.a.Run(ctx, perm, system, in)
}
