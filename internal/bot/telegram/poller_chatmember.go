package telegram

import (
	"context"
	"encoding/json"

	"github.com/TONresistor/gocoon-agent/internal/bot"
)

func (p *Poller) dispatchMyChatMember(ctx context.Context, raw json.RawMessage) {
	var u struct {
		Chat struct {
			ID       int64  `json:"id"`
			Type     string `json:"type"`
			Title    string `json:"title"`
			Username string `json:"username"`
		} `json:"chat"`
		NewChatMember struct {
			Status string `json:"status"`
			User   struct {
				ID int64 `json:"id"`
			} `json:"user"`
			CanPostMessages    bool `json:"can_post_messages"`
			CanEditMessages    bool `json:"can_edit_messages"`
			CanDeleteMessages  bool `json:"can_delete_messages"`
			CanRestrictMembers bool `json:"can_restrict_members"`
		} `json:"new_chat_member"`
	}
	if err := json.Unmarshal(raw, &u); err != nil {
		p.logger.Warn("poller: parse my_chat_member failed", "err", err)
		return
	}

	if u.NewChatMember.User.ID != p.botID {
		return
	}
	p.handler.OnMyChatMember(ctx, bot.MyChatMemberEvent{
		ChatID:      u.Chat.ID,
		ChatType:    bot.ChatType(u.Chat.Type),
		Title:       u.Chat.Title,
		Username:    u.Chat.Username,
		Status:      u.NewChatMember.Status,
		CanPost:     u.NewChatMember.CanPostMessages,
		CanEdit:     u.NewChatMember.CanEditMessages,
		CanDelete:   u.NewChatMember.CanDeleteMessages,
		CanRestrict: u.NewChatMember.CanRestrictMembers,
	})
}
