package bot

//go:generate go tool mimic gen -o mock_test.go -pkg bot . Store DiscordAPI Renderer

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

	discordtypes "github.com/disgoorg/disgo/discord"
	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
)

type Stored struct {
	Session emoji.Session
	PNG     string
}

type Store interface {
	Read(context.Context, string) (*Stored, error)
	Claim(context.Context, emoji.Session, int) (bool, error)
	Finish(context.Context, emoji.Session, string, string) (bool, error)
}

// DiscordAPI supplies the external operations used by the application.
type DiscordAPI interface {
	DeleteGuildEmoji(context.Context, string, string) error
	ListGuildEmojis(context.Context, string) (emoji.GuildEmojiInventory, error)
	SendEphemeralFollowup(context.Context, emoji.Interaction, string) error
	Create(context.Context, emoji.Session, string) (emoji.Emoji, error)
	Edit(context.Context, emoji.Interaction, map[string]any, []byte) error
}

type Renderer interface {
	Render(emoji.Session) ([]byte, error)
}

type Handler struct {
	ApplicationID, PublicKey string
	Store                    Store
	Discord                  DiscordAPI
	Renderer                 Renderer
	Background               func(func())
}

var sessionID = regexp.MustCompile(`^\d{1,32}$`)

func respond(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}

func ephemeral(w http.ResponseWriter, content string) {
	data := emoji.Message(content)
	data["flags"] = int(discordtypes.MessageFlagEphemeral)
	data["allowed_mentions"] = map[string]any{"parse": []string{}}
	respond(w, map[string]any{"type": int(discordtypes.InteractionResponseTypeCreateMessage), "data": data})
}

func interactionFailure(w http.ResponseWriter) {
	log.Print(`{"event":"interaction_failed"}`)
	ephemeral(w, "処理に失敗しました。少し待ってからコマンドを実行し直してください。")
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
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.PublicKey == "" || h.ApplicationID == "" {
		http.Error(w, "Not configured", http.StatusServiceUnavailable)
		return
	}
	i, ok := h.readInteraction(w, r)
	if !ok {
		return
	}
	h.handleInteraction(w, r.Context(), i)
}

func (h *Handler) readInteraction(w http.ResponseWriter, r *http.Request) (emoji.Interaction, bool) {
	body := r.Body
	if body == nil {
		body = http.NoBody
	}
	defer func() { _ = body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(body, 32769))
	if len(raw) > 32768 {
		http.Error(w, "Invalid body", http.StatusRequestEntityTooLarge)
		return emoji.Interaction{}, false
	}
	if err != nil || !utf8.Valid(raw) {
		http.Error(w, "Invalid body", 400)
		return emoji.Interaction{}, false
	}
	if !emoji.Verify(raw, h.PublicKey, r.Header.Get("X-Signature-Ed25519"), r.Header.Get("X-Signature-Timestamp"), time.Now().Unix()) {
		http.Error(w, "Invalid signature", http.StatusUnauthorized)
		return emoji.Interaction{}, false
	}
	i, err := emoji.DecodeInteraction(string(raw))
	if err != nil {
		interactionFailure(w)
		return emoji.Interaction{}, false
	}
	if i.ApplicationID != h.ApplicationID {
		http.Error(w, "Invalid application", http.StatusUnauthorized)
		return emoji.Interaction{}, false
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

func (h *Handler) handleInteraction(w http.ResponseWriter, ctx context.Context, i emoji.Interaction) {
	if page, ok := emoji.ParseListPage(i); ok && i.GuildID != "" {
		h.handleEmojiList(w, ctx, i, page)
		return
	}
	stored, err := h.readSession(ctx, i.Data.CustomID)
	if err != nil {
		interactionFailure(w)
		return
	}
	var session *emoji.Session
	if stored != nil {
		session = &stored.Session
	}
	effect := emoji.Handle(i, session, time.Now().Unix())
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

func (h *Handler) startEffect(ctx context.Context, i emoji.Interaction, effect emoji.Result, png string) {
	h.startBackground(ctx, i, effect.Action, func(ctx context.Context) error {
		return h.effect(ctx, i, effect, png)
	})
}

func (h *Handler) startBackground(ctx context.Context, i emoji.Interaction, action string, run func(context.Context) error) {
	h.Background(func() {
		// Request cancellation must not cancel work attached to waitUntil.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
		defer cancel()
		if err := run(ctx); err != nil {
			// Never log tokens, URLs, input text, or transport error strings.
			data, _ := json.Marshal(map[string]string{"event": "effect_failed", "interactionId": i.ID, "action": action})
			log.Print(string(data))
		}
	})
}
