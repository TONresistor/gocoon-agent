package telegram

import (
	"testing"

	"github.com/go-telegram/bot/models"
	"github.com/stretchr/testify/require"
)

const (
	testBotID       int64 = 8611320141
	testBotUsername       = "GocoonAgentBot"
)

func msg(text string, entities []models.MessageEntity, replyFromID int64) *models.Message {
	m := &models.Message{
		Text:     text,
		Entities: entities,
	}
	if replyFromID != 0 {
		m.ReplyToMessage = &models.Message{
			From: &models.User{ID: replyFromID},
		}
	}
	return m
}

func TestNoMentionNoReply(t *testing.T) {
	tr := extractTrigger(msg("hello world", nil, 0), testBotID, testBotUsername)
	require.False(t, tr.mentioned)
	require.False(t, tr.repliedToBotMsg)
	require.Equal(t, "hello world", tr.cleanedText)
}

func TestExplicitMention(t *testing.T) {
	text := "@GocoonAgentBot what's the weather?"
	ent := []models.MessageEntity{{Type: "mention", Offset: 0, Length: 15}}
	tr := extractTrigger(msg(text, ent, 0), testBotID, testBotUsername)
	require.True(t, tr.mentioned)
	require.Equal(t, "what's the weather?", tr.cleanedText)
}

func TestMentionCaseInsensitive(t *testing.T) {
	text := "@gocoonagentbot hi"
	ent := []models.MessageEntity{{Type: "mention", Offset: 0, Length: 15}}
	tr := extractTrigger(msg(text, ent, 0), testBotID, testBotUsername)
	require.True(t, tr.mentioned)
	require.Equal(t, "hi", tr.cleanedText)
}

func TestMentionOfDifferentBotIgnored(t *testing.T) {
	text := "@SomeOtherBot hi"
	ent := []models.MessageEntity{{Type: "mention", Offset: 0, Length: 13}}
	tr := extractTrigger(msg(text, ent, 0), testBotID, testBotUsername)
	require.False(t, tr.mentioned)
	require.Equal(t, "@SomeOtherBot hi", tr.cleanedText, "non-matching mention left intact")
}

func TestBotCommandWithSuffix(t *testing.T) {
	text := "/think@GocoonAgentBot no"
	ent := []models.MessageEntity{{Type: "bot_command", Offset: 0, Length: 21}}
	tr := extractTrigger(msg(text, ent, 0), testBotID, testBotUsername)
	require.True(t, tr.mentioned)
	require.Equal(t, "/think no", tr.cleanedText, "@bot suffix stripped, command preserved")
}

func TestBotCommandWithoutSuffix(t *testing.T) {
	text := "/think no"
	ent := []models.MessageEntity{{Type: "bot_command", Offset: 0, Length: 6}}
	tr := extractTrigger(msg(text, ent, 0), testBotID, testBotUsername)
	require.False(t, tr.mentioned, "bare /think without @bot doesn't trigger in groups")
	require.Equal(t, "/think no", tr.cleanedText)
}

func TestBotCommandWithSuffixForOtherBot(t *testing.T) {
	text := "/start@OtherBot"
	ent := []models.MessageEntity{{Type: "bot_command", Offset: 0, Length: 15}}
	tr := extractTrigger(msg(text, ent, 0), testBotID, testBotUsername)
	require.False(t, tr.mentioned)
	require.Equal(t, "/start@OtherBot", tr.cleanedText)
}

func TestReplyToBotMessage(t *testing.T) {
	tr := extractTrigger(msg("ok then", nil, testBotID), testBotID, testBotUsername)
	require.True(t, tr.repliedToBotMsg)
	require.False(t, tr.mentioned)
	require.Equal(t, "ok then", tr.cleanedText)
}

func TestReplyToOtherUser(t *testing.T) {
	tr := extractTrigger(msg("ok then", nil, 99999), testBotID, testBotUsername)
	require.False(t, tr.repliedToBotMsg)
}

func TestMentionWithEmoji(t *testing.T) {

	text := "🚀 @GocoonAgentBot hi"
	ent := []models.MessageEntity{{Type: "mention", Offset: 3, Length: 15}}
	tr := extractTrigger(msg(text, ent, 0), testBotID, testBotUsername)
	require.True(t, tr.mentioned)
	require.Equal(t, "🚀 hi", tr.cleanedText)
}

func TestMentionInMiddle(t *testing.T) {
	text := "hey @GocoonAgentBot what time"
	ent := []models.MessageEntity{{Type: "mention", Offset: 4, Length: 15}}
	tr := extractTrigger(msg(text, ent, 0), testBotID, testBotUsername)
	require.True(t, tr.mentioned)
	require.Equal(t, "hey what time", tr.cleanedText)
}
