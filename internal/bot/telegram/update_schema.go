package telegram

import (
	"encoding/json"

	"github.com/go-telegram/bot/models"
)

type extendedUpdate struct {
	UpdateID                int64           `json:"update_id"`
	Message                 json.RawMessage `json:"message,omitempty"`
	EditedMessage           json.RawMessage `json:"edited_message,omitempty"`
	GuestMessage            json.RawMessage `json:"guest_message,omitempty"`
	BusinessConnection      json.RawMessage `json:"business_connection,omitempty"`
	BusinessMessage         json.RawMessage `json:"business_message,omitempty"`
	EditedBusinessMessage   json.RawMessage `json:"edited_business_message,omitempty"`
	DeletedBusinessMessages json.RawMessage `json:"deleted_business_messages,omitempty"`
	CallbackQuery           json.RawMessage `json:"callback_query,omitempty"`
	MyChatMember            json.RawMessage `json:"my_chat_member,omitempty"`
	PreCheckoutQuery        json.RawMessage `json:"pre_checkout_query,omitempty"`
}

type guestMessage struct {
	models.Message
	GuestQueryID string `json:"guest_query_id"`
}
