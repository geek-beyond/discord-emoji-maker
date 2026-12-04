package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/geek-beyond/discord-emoji-maker/internal/bot"
)

func TestRegistrationFailures(t *testing.T) {
	for _, tc := range []struct {
		name          string
		status        int
		body, content string
		uncertain     bool
	}{
		{"permissions", 403, `{}`, "権限", false},
		{"full", 400, `{"code":30008}`, "いっぱい", false},
		{"rate limit", 429, `{}`, "制限", false},
		{"authentication", 401, `{}`, "認証", false},
		{"other client error", 400, `{}`, "入力", false},
		{"server error", 503, `{}`, "確認できません", true},
		{"malformed success", 200, `{}`, "確認できません", true},
		{"invalid JSON", 200, `invalid`, "確認できません", true},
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
			d := Discord{Client: server.Client(), BaseURL: server.URL, BotToken: "test-token"}
			_, err := d.Create(context.Background(), bot.Session{GuildID: "guild", Name: "test"}, "image")
			if err == nil {
				t.Fatal("expected failure")
			}
			result := bot.RegistrationCompleted(bot.Session{}, bot.Emoji{}, err)
			content := result.Response["content"].(string)
			uncertain := result.Session.State == "unknown"
			if uncertain != tc.uncertain || !strings.Contains(content, tc.content) {
				t.Fatalf("%q uncertain=%v", content, uncertain)
			}
		})
	}
}
func TestNetworkFailureIsUncertain(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := Discord{Client: http.DefaultClient, BaseURL: "https://discord.invalid"}
	_, err := d.Create(ctx, bot.Session{}, "png")
	var failure *bot.DiscordError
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
		defer file.Close()
		data, _ := io.ReadAll(file)
		if string(data) != "png" || header.Header.Get("Content-Type") != "image/png" {
			t.Error("incorrect attachment")
		}
		w.WriteHeader(200)
	}))
	defer server.Close()
	d := Discord{Client: server.Client(), BaseURL: server.URL}
	if err := d.Edit(context.Background(), bot.Interaction{ApplicationID: "app", Token: "token"}, bot.Message("preview"), []byte("png")); err != nil {
		t.Fatal(err)
	}
}
