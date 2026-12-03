package app

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/geek-beyond/discord-emoji-maker/internal/bot"
)

func TestHTTPGuards(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	h := Handler{ApplicationID: "app", PublicKey: hex.EncodeToString(public)}
	for _, tc := range []struct {
		name, method, path, body string
		signed                   bool
		status                   int
	}{
		{"health", "GET", "/health", "", false, 200},
		{"not found", "POST", "/missing", "", false, 404},
		{"method", "GET", "/interactions", "", false, 405},
		{"unsigned", "POST", "/interactions", "{}", false, 401},
		{"empty body", "POST", "/interactions", "", false, 401},
		{"oversized", "POST", "/interactions", strings.Repeat("x", 32769), false, 413},
		{"invalid UTF8", "POST", "/interactions", string([]byte{255}), false, 400},
		{"wrong app", "POST", "/interactions", `{"type":1,"application_id":"other"}`, true, 401},
		{"ping", "POST", "/interactions", `{"type":1,"application_id":"app"}`, true, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.signed {
				stamp := strconv.FormatInt(time.Now().Unix(), 10)
				req.Header.Set("X-Signature-Timestamp", stamp)
				req.Header.Set("X-Signature-Ed25519", hex.EncodeToString(ed25519.Sign(private, []byte(stamp+tc.body))))
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatalf("status %d: %s", w.Code, w.Body)
			}
			if tc.name == "ping" && strings.TrimSpace(w.Body.String()) != `{"type":1}` {
				t.Fatal(w.Body)
			}
		})
	}
}

type effectStore struct {
	session  bot.Session
	finishes int
	fail     bool
}

func (*effectStore) Read(context.Context, string) (*Stored, error)         { return nil, nil }
func (*effectStore) Claim(context.Context, bot.Session, int) (bool, error) { return true, nil }
func (s *effectStore) Finish(_ context.Context, v bot.Session, _, _ string) (bool, error) {
	s.finishes++
	if s.fail {
		return false, errors.New("write failed")
	}
	s.session = v
	return true, nil
}
func TestRegistrationState(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		status                 int
		body, state            string
		failStore, failPreview bool
	}{
		{"success", 200, `{"id":"emoji","name":"test"}`, "registered", false, false},
		{"permission retry", 403, `{}`, "ready", false, false},
		{"uncertain outcome", 503, `{}`, "unknown", false, false},
		{"invalid success", 200, `{}`, "unknown", false, false},
		{"preview failure after success", 200, `{"id":"emoji","name":"test"}`, "registered", false, true},
		{"persistence failure after success", 200, `{"id":"emoji","name":"test"}`, "registering", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			creates := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "POST" {
					creates++
					w.WriteHeader(tc.status)
					_, _ = io.WriteString(w, tc.body)
					return
				}
				if tc.failPreview {
					w.WriteHeader(500)
					return
				}
				w.WriteHeader(200)
			}))
			defer server.Close()
			session := bot.Session{State: "registering"}
			store := &effectStore{session: session, fail: tc.failStore}
			h := Handler{Store: store, Discord: Discord{Client: server.Client(), BaseURL: server.URL}}
			err := h.effect(context.Background(), bot.Interaction{}, bot.Result{Action: "register", Session: &session}, "cG5n")
			if store.session.State != tc.state || store.finishes != 1 || creates != 1 {
				t.Fatalf("state=%s writes=%d creates=%d", store.session.State, store.finishes, creates)
			}
			if (tc.failStore || tc.failPreview) && err == nil {
				t.Fatal("failure not propagated")
			}
		})
	}
}
func TestRenderFailureStopsSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data map[string]any
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			t.Error(err)
		}
		if !strings.Contains(data["content"].(string), "/emoji") {
			t.Error("missing restart guidance")
		}
	}))
	defer server.Close()
	store := &effectStore{}
	h := Handler{Store: store, Discord: Discord{Client: server.Client(), BaseURL: server.URL}, Render: func(bot.Session) ([]byte, error) { return nil, errors.New("missing glyph") }}
	err := h.effect(context.Background(), bot.Interaction{}, bot.Result{Action: "render", Session: &bot.Session{}}, "")
	if err != nil || store.session.State != "failed" {
		t.Fatalf("state=%s err=%v", store.session.State, err)
	}
}
