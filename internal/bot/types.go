package bot

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/TONresistor/gocoon-agent/internal/access"
	"github.com/TONresistor/gocoon-agent/internal/moderation"
	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

type Message struct {
	Role    Role
	Content string
}

type ChatType string

const (
	ChatTypePrivate    ChatType = "private"
	ChatTypeGroup      ChatType = "group"
	ChatTypeSupergroup ChatType = "supergroup"
	ChatTypeChannel    ChatType = "channel"
)

type Incoming struct {
	ChatID   int64
	UserID   int64
	ChatType ChatType

	MessageID int

	Text string

	BotMentioned bool

	RepliedToBotMsg bool

	IsGuest bool

	GuestQueryID string

	MediaFileID string

	VoiceFileID string

	VoiceDurationSec int

	RawText string

	IsForward bool

	Media string

	URLs []string

	MentionCount int

	SenderChatID int64
}

type BusinessConnectionUpdate struct {
	ID         string
	UserID     int64
	UserChatID int64
	IsEnabled  bool
}

type Button struct {
	Text string
	Data string
}

type CallbackQuery struct {
	ID string

	UserID int64

	ChatID    int64
	ChatType  ChatType
	MessageID int

	InlineMessageID string

	Data string

	Text string
}

type PendingAction struct {
	ToolName string
	ToolArgs json.RawMessage
}

type Store interface {
	Append(ctx context.Context, sessionKey string, role Role, content string) error
	Recent(ctx context.Context, sessionKey string, n int) ([]Message, error)
	Clear(ctx context.Context, sessionKey string) (int64, error)
	GetThinking(ctx context.Context, userID int64) (bool, error)
	SetThinking(ctx context.Context, userID int64, on bool) error

	GetAdminChatID(ctx context.Context) (int64, bool, error)
	SetBusinessConnection(ctx context.Context, id string, userID, userChatID int64, isEnabled bool) error
	GetBusinessConnectionID(ctx context.Context) (string, bool, error)
	DeleteBusinessConnection(ctx context.Context) (bool, error)

	SetPendingAction(ctx context.Context, chatID, messageID int64, buttonData, toolName string, toolArgs json.RawMessage) error
	GetPendingAction(ctx context.Context, chatID, messageID int64, buttonData string) (PendingAction, bool, error)
	DeletePendingActionsByMessage(ctx context.Context, chatID, messageID int64) (int64, error)
	SetPendingInlineAction(ctx context.Context, inlineMessageID, buttonData, toolName string, toolArgs json.RawMessage) error
	GetPendingInlineAction(ctx context.Context, inlineMessageID, buttonData string) (PendingAction, bool, error)
	DeletePendingInlineActions(ctx context.Context, inlineMessageID string) (int64, error)
}

type Reasoner interface {
	Chat(ctx context.Context, perm permissions.Context, system string, history []Message) (string, error)
}

type ToolInfo struct {
	Name        string
	Description string
}

type ToolLister interface {
	ListTools() []ToolInfo
}

type ToolExecutor interface {
	ExecuteAuthorized(ctx context.Context, perm permissions.Context, name string, args json.RawMessage) (string, error)
}

type WalletInfo struct {
	Address        string
	ReceiveAddress string
	BalanceTON     string
}

type WalletViewer interface {
	View(ctx context.Context) (WalletInfo, error)
}

type MessageSender interface {
	Send(ctx context.Context, chatID int64, text string, replyToMessageID int) error
	Typing(ctx context.Context, chatID int64) error

	AnswerGuestQuery(ctx context.Context, queryID, text string) error

	SendBusiness(ctx context.Context, businessConnectionID string, chatID int64, text string, replyToMessageID int) error

	SendWithKeyboard(ctx context.Context, chatID int64, text string, keyboard [][]Button, replyToMessageID int) (messageID int, err error)

	AnswerGuestQueryWithKeyboard(ctx context.Context, queryID, text string, keyboard [][]Button) (inlineMessageID string, err error)

	AnswerCallbackQuery(ctx context.Context, callbackQueryID, text string) error

	EditMessageText(ctx context.Context, chatID int64, messageID int, text string) error
	EditInlineMessageText(ctx context.Context, inlineMessageID, text string) error
}

type Allowlist interface {
	Contains(userID int64) bool
}

type VoiceSettings struct {
	TranscribeIncoming bool
	ReplyMode          string
	MaxReplyChars      int
	Voice              string
}

type Transcriber interface {
	Transcribe(ctx context.Context, fileID string) (string, error)
}

type VoiceReplier interface {
	SendVoiceReply(ctx context.Context, chatID int64, text, voice string, replyTo int) error
}

type MyChatMemberEvent struct {
	ChatID      int64
	ChatType    ChatType
	Title       string
	Username    string
	Status      string
	CanPost     bool
	CanEdit     bool
	CanDelete   bool
	CanRestrict bool
}

type MembershipReporter interface {
	ReportMembership(ctx context.Context, ev MyChatMemberEvent) error
}

type SecretaryReporter interface {
	ReportSecretary(ctx context.Context, connected bool, userChatID int64) error
}

type Config struct {
	SystemPrompt       string
	HistoryMaxMessages int
	Store              Store
	Reasoner           Reasoner

	BusinessReasoner Reasoner

	GuestReasoner Reasoner
	Sender        MessageSender
	Logger        *slog.Logger

	ToolLister ToolLister

	WalletViewer WalletViewer

	ToolExecutor ToolExecutor

	Allowlist Allowlist

	Transcriber   Transcriber
	VoiceReplier  VoiceReplier
	VoiceSettings func() VoiceSettings

	Access *access.Engine

	Moderation *moderation.Engine

	APICaller APICaller

	MembershipReporter MembershipReporter

	SecretaryReporter SecretaryReporter

	IsSecretaryEnabled func() bool

	SecretaryInstructions func() string

	ModActionReporter func(ctx context.Context, rep ModActionReport)
}

type ModActionReport struct {
	ChatID      int64
	UserID      int64
	MessageID   int
	RuleID      string
	Action      string
	TextExcerpt string
}
