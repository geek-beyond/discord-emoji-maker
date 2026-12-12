package bot

import (
	"context"
	"encoding/base64"

	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
)

func (h *Handler) effect(ctx context.Context, i emoji.Interaction, effect emoji.Result, png string) error {
	s := *effect.Session
	switch effect.Action {
	case "render":
		image, err := h.Renderer.Render(s)
		return h.complete(ctx, i, emoji.RenderCompleted(s, err), "rendering", base64.StdEncoding.EncodeToString(image))
	case "register":
		if png == "" {
			return h.complete(ctx, i, emoji.RegistrationMissingImage(s), "registering", "")
		}
		created, err := h.Discord.Create(ctx, s, png)
		return h.complete(ctx, i, emoji.RegistrationCompleted(s, created, err), "registering", png)
	case "find-delete-target":
		inventory, err := h.Discord.ListGuildEmojis(ctx, s.GuildID)
		return h.complete(ctx, i, emoji.DeleteTargetFound(s, inventory, err), "finding", "")
	case "delete-confirm":
		err := h.Discord.DeleteGuildEmoji(ctx, s.GuildID, s.DeleteEmojiID)
		return h.complete(ctx, i, emoji.DeletionCompleted(s, err), "deleting", "")
	case "cancel", "delete-cancel":
		return h.Discord.Edit(ctx, i, emoji.CancellationMessage(), nil)
	}
	return nil
}

func (h *Handler) complete(ctx context.Context, i emoji.Interaction, result emoji.Completion, previous, png string) error {
	storedImage := ""
	if result.RetainImage {
		storedImage = png
	}
	saved, err := h.Store.Finish(ctx, result.Session, previous, storedImage)
	if err != nil || !saved {
		return err
	}
	var image []byte
	if result.ShowImage {
		image, err = base64.StdEncoding.DecodeString(png)
		if err != nil {
			return err
		}
	}
	return h.Discord.Edit(ctx, i, result.Response, image)
}
