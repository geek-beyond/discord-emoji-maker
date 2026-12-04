package app

import (
	"context"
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

// DiscordAPI supplies the external operations used by the application.
type DiscordAPI interface {
	Create(context.Context, bot.Session, string) (bot.Emoji, error)
	Edit(context.Context, bot.Interaction, map[string]any, []byte) error
}

type Handler struct {
	ApplicationID, PublicKey string
	Store                    Store
	Discord                  DiscordAPI
	Render                   func(bot.Session) ([]byte, error)
	Background               func(func())
}

var sessionID = regexp.MustCompile(`^\d{1,32}$`)

func respond(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}

func ephemeral(w http.ResponseWriter, content string) {
	data := bot.Message(content)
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
	i, ok := h.readInteraction(w, r)
	if !ok {
		return
	}
	h.handleInteraction(w, r.Context(), i)
}

func (h *Handler) readInteraction(w http.ResponseWriter, r *http.Request) (bot.Interaction, bool) {
	body := r.Body
	if body == nil {
		body = http.NoBody
	}
	defer body.Close()
	raw, err := io.ReadAll(io.LimitReader(body, 32769))
	if len(raw) > 32768 {
		http.Error(w, "Invalid body", 413)
		return bot.Interaction{}, false
	}
	if err != nil || !utf8.Valid(raw) {
		http.Error(w, "Invalid body", 400)
		return bot.Interaction{}, false
	}
	if !bot.Verify(raw, h.PublicKey, r.Header.Get("X-Signature-Ed25519"), r.Header.Get("X-Signature-Timestamp"), time.Now().Unix()) {
		http.Error(w, "Invalid signature", 401)
		return bot.Interaction{}, false
	}
	i, err := bot.DecodeInteraction(string(raw))
	if err != nil {
		interactionFailure(w)
		return bot.Interaction{}, false
	}
	if i.ApplicationID != h.ApplicationID {
		http.Error(w, "Invalid application", 401)
		return bot.Interaction{}, false
	}
	return i, true
}

func (h *Handler) readSession(ctx context.Context, customID string) (*Stored, error) {
	parts := strings.Split(customID, ":")
	if len(parts) <= 1 || !sessionID.MatchString(parts[1]) {
		return nil, nil
	}
	return h.Store.Read(ctx, parts[1])
}

func (h *Handler) handleInteraction(w http.ResponseWriter, ctx context.Context, i bot.Interaction) {
	stored, err := h.readSession(ctx, i.Data.CustomID)
	if err != nil {
		interactionFailure(w)
		return
	}
	var session *bot.Session
	if stored != nil {
		session = &stored.Session
	}
	effect := bot.Handle(i, session, time.Now().Unix())
	if effect.Action != "" && effect.Session != nil {
		claimed, err := h.Store.Claim(ctx, *effect.Session, effect.ExpectedRevision)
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
		h.startEffect(ctx, i, effect, png)
	}
	respond(w, effect.Response)
}

func (h *Handler) startEffect(ctx context.Context, i bot.Interaction, effect bot.Result, png string) {
	h.Background(func() {
		// Request cancellation must not cancel work attached to waitUntil.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
		defer cancel()
		if err := h.effect(ctx, i, effect, png); err != nil {
			// Never log tokens, URLs, input text, or transport error strings.
			data, _ := json.Marshal(map[string]string{"event": "effect_failed", "interactionId": i.ID, "action": effect.Action})
			log.Print(string(data))
		}
	})
}
