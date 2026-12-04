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
		return h.render(ctx, i, s)
	case "register":
		return h.register(ctx, i, s, png)
	case "cancel":
		return h.Discord.Edit(ctx, i, message("キャンセルしました。"), nil)
	}
	return nil
}

func (h *Handler) render(ctx context.Context, i bot.Interaction, s bot.Session) error {
	image, err := h.Render(s)
	if err != nil {
		s.State = "failed"
		if _, e := h.Store.Finish(ctx, s, "rendering", ""); e != nil {
			return e
		}
		return h.Discord.Edit(ctx, i, message(err.Error()+"\n/emoji で作り直してください。"), nil)
	}
	s.State = "ready"
	saved, err := h.Store.Finish(ctx, s, "rendering", base64.StdEncoding.EncodeToString(image))
	if err != nil || !saved {
		return err
	}
	return h.Discord.Edit(ctx, i, bot.View(s), image)
}

func (h *Handler) register(ctx context.Context, i bot.Interaction, s bot.Session, png string) error {
	if png == "" {
		s.State = "failed"
		if _, err := h.Store.Finish(ctx, s, "registering", ""); err != nil {
			return err
		}
		return h.Discord.Edit(ctx, i, message("画像が見つかりません。/emoji で作り直してください。"), nil)
	}
	emoji, err := h.Discord.Create(ctx, s, png)
	if err != nil {
		return h.registrationFailed(ctx, i, s, png, err)
	}
	// Never restore retryability after Discord reports success.
	s.State = "registered"
	saved, err := h.Store.Finish(ctx, s, "registering", "")
	if err != nil || !saved {
		return err
	}
	return h.Discord.Edit(ctx, i, message("登録しました：<:"+emoji.Name+":"+emoji.ID+">"), nil)
}

func (h *Handler) registrationFailed(ctx context.Context, i bot.Interaction, s bot.Session, png string, failure error) error {
	content, uncertain := registrationError(failure)
	s.State = "ready"
	if uncertain {
		s.State = "unknown"
	}
	saved, err := h.Store.Finish(ctx, s, "registering", png)
	if err != nil || !saved {
		return err
	}
	data := message(content)
	var image []byte
	if !uncertain {
		data = bot.View(s)
		data["content"] = content
		image, err = base64.StdEncoding.DecodeString(png)
		if err != nil {
			return err
		}
	}
	return h.Discord.Edit(ctx, i, data, image)
}
