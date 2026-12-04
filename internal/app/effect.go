package app

import (
	"context"
	"encoding/base64"

	"github.com/geek-beyond/discord-emoji-maker/internal/bot"
)

func (h *Handler) effect(ctx context.Context, i bot.Interaction, effect bot.Result, png string) error {
	s := *effect.Session
	switch effect.Action {
	case "render":
		image, err := h.Render(s)
		return h.complete(ctx, i, bot.RenderCompleted(s, err), "rendering", base64.StdEncoding.EncodeToString(image))
	case "register":
		if png == "" {
			return h.complete(ctx, i, bot.RegistrationMissingImage(s), "registering", "")
		}
		emoji, err := h.Discord.Create(ctx, s, png)
		return h.complete(ctx, i, bot.RegistrationCompleted(s, emoji, err), "registering", png)
	case "cancel":
		return h.Discord.Edit(ctx, i, bot.Message("キャンセルしました。"), nil)
	}
	return nil
}

func (h *Handler) complete(ctx context.Context, i bot.Interaction, result bot.Completion, previous, png string) error {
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
