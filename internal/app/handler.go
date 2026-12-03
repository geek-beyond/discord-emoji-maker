package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/geek-beyond/discord-emoji-maker/internal/bot"
)

type Handler struct {
	ApplicationID, PublicKey string
	Store                    Store
	Discord                  Discord
	Render                   func(bot.Session) ([]byte, error)
	Background               func(func())
}

var sessionID = regexp.MustCompile(`^\d{1,32}$`)

func message(content string) map[string]any {
	return map[string]any{"content": content, "components": []any{}, "embeds": []any{}}
}
func respond(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}
func ephemeral(w http.ResponseWriter, content string) {
	data := message(content)
	data["flags"] = 64
	data["allowed_mentions"] = map[string]any{"parse": []string{}}
	respond(w, map[string]any{"type": 4, "data": data})
}
func interactionFailure(w http.ResponseWriter) {
	log.Print(`{"event":"interaction_failed"}`)
	ephemeral(w, "処理に失敗しました。少し待ってから /emoji でやり直してください。")
}
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/health" && r.Method == "GET" {
		respond(w, map[string]string{"status": "ok"})
		return
	}
	if r.URL.Path != "/interactions" {
		http.NotFound(w, r)
		return
	}
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		http.Error(w, "Method not allowed", 405)
		return
	}
	if h.PublicKey == "" || h.ApplicationID == "" {
		http.Error(w, "Not configured", 503)
		return
	}
	body := r.Body
	if body == nil {
		body = http.NoBody
	}
	defer body.Close()
	raw, err := io.ReadAll(io.LimitReader(body, 32769))
	if len(raw) > 32768 {
		http.Error(w, "Invalid body", 413)
		return
	}
	if err != nil || !utf8.Valid(raw) {
		http.Error(w, "Invalid body", 400)
		return
	}
	if !bot.Verify(raw, h.PublicKey, r.Header.Get("X-Signature-Ed25519"), r.Header.Get("X-Signature-Timestamp"), time.Now().Unix()) {
		http.Error(w, "Invalid signature", 401)
		return
	}
	i, err := bot.DecodeInteraction(string(raw))
	if err != nil {
		interactionFailure(w)
		return
	}
	if i.ApplicationID != h.ApplicationID {
		http.Error(w, "Invalid application", 401)
		return
	}
	var stored *Stored
	parts := strings.Split(i.Data.CustomID, ":")
	if len(parts) > 1 && sessionID.MatchString(parts[1]) {
		stored, err = h.Store.Read(r.Context(), parts[1])
		if err != nil {
			interactionFailure(w)
			return
		}
	}
	var session *bot.Session
	if stored != nil {
		session = &stored.Session
	}
	effect := bot.Handle(i, session, time.Now().Unix())
	if effect.Action != "" && effect.Session != nil {
		claimed, err := h.Store.Claim(r.Context(), *effect.Session, effect.ExpectedRevision)
		if err != nil {
			interactionFailure(w)
			return
		}
		if !claimed {
			ephemeral(w, "処理済み、または古い操作です。最新の画面を確認してください。")
			return
		}
		png := ""
		if stored != nil {
			png = stored.PNG
		}
		h.Background(func() {
			// Request cancellation must not cancel work attached to waitUntil.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 25*time.Second)
			defer cancel()
			if err := h.effect(ctx, i, effect, png); err != nil {
				// Never log tokens, URLs, input text, or transport error strings.
				data, _ := json.Marshal(map[string]string{"event": "effect_failed", "interactionId": i.ID, "action": effect.Action})
				log.Print(string(data))
			}
		})
	}
	respond(w, effect.Response)
}
func (h *Handler) effect(ctx context.Context, i bot.Interaction, effect bot.Result, png string) error {
	s := *effect.Session
	switch effect.Action {
	case "render":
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
	case "register":
		if png == "" {
			s.State = "failed"
			if _, err := h.Store.Finish(ctx, s, "registering", ""); err != nil {
				return err
			}
			return h.Discord.Edit(ctx, i, message("画像が見つかりません。/emoji で作り直してください。"), nil)
		}
		emoji, err := h.Discord.Create(ctx, s, png)
		if err != nil {
			content, uncertain := registrationError(err)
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
		// Never restore retryability after Discord reports success.
		s.State = "registered"
		saved, err := h.Store.Finish(ctx, s, "registering", "")
		if err != nil || !saved {
			return err
		}
		return h.Discord.Edit(ctx, i, message("登録しました：<:"+emoji.Name+":"+emoji.ID+">"), nil)
	case "cancel":
		return h.Discord.Edit(ctx, i, message("キャンセルしました。"), nil)
	}
	return nil
}
