package bot

import (
	"context"
	"errors"
	"net/http"

	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
)

func (h *Handler) handleEmojiList(w http.ResponseWriter, ctx context.Context, i emoji.Interaction, page int) {
	if i.Type == 2 {
		respond(w, map[string]any{"type": 5, "data": map[string]any{"flags": 64}})
	} else {
		respond(w, map[string]any{"type": 6})
	}
	h.startBackground(ctx, i, "list", func(ctx context.Context) error {
		guild, err := h.Discord.FetchGuildEmojiInventory(ctx, i.GuildID)
		if err != nil {
			if i.Type == 3 {
				return errors.Join(err, h.Discord.SendEphemeralFollowup(ctx, i, "ページを取得できませんでした。もう一度お試しください。"))
			}
			return errors.Join(err, h.Discord.Edit(ctx, i, emoji.BuildListMessage("絵文字一覧を取得できませんでした。/emoji list で開き直してください。"), nil))
		}
		return h.Discord.Edit(ctx, i, emoji.BuildEmojiListView(guild, page, i.Member.User.ID), nil)
	})
}
