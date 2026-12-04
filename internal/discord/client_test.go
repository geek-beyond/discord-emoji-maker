package discord

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
)

func TestRegistrationFailures(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		body      string
		code      int
		uncertain bool
	}{
		{"permissions", 403, `{}`, 0, false},
		{"full", 400, `{"code":30008}`, 30008, false},
		{"rate limit", 429, `{}`, 0, false},
		{"authentication", 401, `{}`, 0, false},
		{"other client error", 400, `{}`, 0, false},
		{"server error", 503, `{}`, 0, true},
		{"malformed success", 200, `{}`, 0, true},
		{"invalid JSON", 200, `invalid`, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bot test-token" {
					t.Error("missing authorization")
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()
			d := Client{Client: server.Client(), BaseURL: server.URL, BotToken: "test-token"}
			_, err := d.Create(context.Background(), emoji.Session{GuildID: "guild", Name: "test"}, "image")
			if err == nil {
				t.Fatal("expected failure")
			}
			var failure *emoji.DiscordError
			if !errors.As(err, &failure) || failure.Uncertain != tc.uncertain || failure.Code != tc.code {
				t.Fatalf("unexpected failure: %+v", err)
			}
			if tc.status >= 400 && failure.Status != tc.status {
				t.Fatalf("status=%d, want %d", failure.Status, tc.status)
			}
		})
	}
}
func TestNetworkFailureIsUncertain(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := Client{Client: http.DefaultClient, BaseURL: "https://discord.invalid"}
	_, err := d.Create(ctx, emoji.Session{}, "png")
	var failure *emoji.DiscordError
	if !errors.As(err, &failure) || !failure.Uncertain {
		t.Fatal("transport error must prohibit retry")
	}
}
func TestEditMultipart(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PATCH" || r.URL.Path != "/webhooks/app/token/messages/@original" {
			t.Errorf("unexpected route %s %s", r.Method, r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(r.FormValue("payload_json"), `"attachments":[{"filename":"emoji.png","id":0}]`) {
			t.Error("missing attachment metadata")
		}
		file, header, err := r.FormFile("files[0]")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = file.Close() }()
		data, _ := io.ReadAll(file)
		if string(data) != "png" || header.Header.Get("Content-Type") != "image/png" {
			t.Error("incorrect attachment")
		}
		w.WriteHeader(200)
	}))
	defer server.Close()
	d := Client{Client: server.Client(), BaseURL: server.URL}
	if err := d.Edit(context.Background(), emoji.Interaction{ApplicationID: "app", Token: "token"}, emoji.Message("preview"), []byte("png")); err != nil {
		t.Fatal(err)
	}
}
