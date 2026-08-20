package telegram

import (
	"testing"

	"github.com/go-telegram/bot/models"
	"github.com/stretchr/testify/require"
)

func TestGuestIncomingUsesPhotoCaptionAndMedia(t *testing.T) {
	gm := guestMessage{
		Message: models.Message{
			ID:      13522,
			From:    &models.User{ID: 7560285780},
			Chat:    models.Chat{ID: -1003525458001, Type: models.ChatTypeSupergroup},
			Caption: "@gocoonagentbot create this image with Colors",
			CaptionEntities: []models.MessageEntity{{
				Type:   models.MessageEntityTypeMention,
				Offset: 0,
				Length: 15,
			}},
			Photo: []models.PhotoSize{
				{FileID: "small-photo"},
				{FileID: "largest-photo"},
			},
		},
		GuestQueryID: "guest-query-1",
	}

	in := guestIncoming(&gm, 123, "gocoonagentbot")
	require.True(t, in.IsGuest)
	require.True(t, in.BotMentioned)
	require.Equal(t, "create this image with Colors", in.Text)
	require.Equal(t, "largest-photo", in.MediaFileID)
	require.Equal(t, gm.GuestQueryID, in.GuestQueryID)
}
