package bot

import (
	"context"
	"errors"
	"net/http"

	discordtypes "github.com/disgoorg/disgo/discord"
	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
)

func (h *Handler) handleEmojiList(w http.ResponseWriter, ctx context.Context, i emoji.Interaction, page int) {
	if i.Type == int(discordtypes.InteractionTypeApplicationCommand) {
		respond(w, map[string]any{"type": int(discordtypes.InteractionResponseTypeDeferredCreateMessage), "data": map[string]any{"flags": int(discordtypes.MessageFlagEphemeral)}})
	} else {
		respond(w, map[string]any{"type": int(discordtypes.InteractionResponseTypeDeferredUpdateMessage)})
	}
	h.startBackground(ctx, i, "list", func(ctx context.Context) error {
		guild, err := h.Discord.ListGuildEmojis(ctx, i.GuildID)
		if err == nil {
			err = h.Discord.Edit(ctx, i, emoji.BuildEmojiListView(guild, page, i.Member.User.ID), nil)
			if err == nil {
				return nil
			}
		}
		if i.Type == int(discordtypes.InteractionTypeComponent) {
			return errors.Join(err, h.Discord.SendEphemeralFollowup(ctx, i, "ページを表示できませんでした。もう一度お試しください。"))
		}
		return errors.Join(err, h.Discord.Edit(ctx, i, emoji.BuildListMessage("絵文字一覧を表示できませんでした。/emoji list で開き直してください。"), nil))
	})
}
