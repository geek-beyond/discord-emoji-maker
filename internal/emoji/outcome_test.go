package emoji

import (
	"errors"
	"strings"
	"testing"
)

func TestRegistrationCompleted(t *testing.T) {
	for _, tc := range []struct {
		name, state, content string
		failure              error
		retain, preview      bool
	}{
		{"success", "registered", "<:roger:456>", nil, false, false},
		{"permissions", "ready", "権限", &DiscordError{Status: 403}, true, true},
		{"full", "ready", "いっぱい", &DiscordError{Status: 400, Code: 30008}, true, true},
		{"rate limit", "ready", "制限", &DiscordError{Status: 429}, true, true},
		{"authentication", "ready", "認証", &DiscordError{Status: 401}, true, true},
		{"client failure", "ready", "入力", &DiscordError{Status: 400}, true, true},
		{"uncertain", "unknown", "再登録はできません", &DiscordError{Uncertain: true}, true, false},
		{"unclassified", "unknown", "再登録はできません", errors.New("transport failed"), true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := valid()
			s.State = "registering"
			result := RegistrationCompleted(s, Emoji{ID: "456", Name: "roger"}, tc.failure)
			if result.Session.State != tc.state || result.RetainImage != tc.retain || result.ShowImage != tc.preview {
				t.Fatalf("unexpected completion: %+v", result)
			}
			if !strings.Contains(result.Response["content"].(string), tc.content) {
				t.Fatalf("unexpected response: %v", result.Response)
			}
			if result.Session.ID != s.ID || result.Session.Revision != s.Revision {
				t.Fatal("completion changed session identity or revision")
			}
			if tc.state != "ready" {
				if next := Handle(interaction(3, ID("register", result.Session)), &result.Session, 1000); next.Action != "" {
					t.Fatal("completed or uncertain registration must prohibit retry")
				}
			}
		})
	}
}

func TestRenderCompleted(t *testing.T) {
	for _, tc := range []struct {
		name, state string
		failure     error
		preview     bool
	}{
		{"success", "ready", nil, true},
		{"failure", "failed", errors.New("missing glyph"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := RenderCompleted(valid(), tc.failure)
			if result.Session.State != tc.state || result.RetainImage != tc.preview || result.ShowImage != tc.preview {
				t.Fatalf("unexpected completion: %+v", result)
			}
		})
	}
}

func TestRegistrationMissingImage(t *testing.T) {
	result := RegistrationMissingImage(valid())
	if result.Session.State != "failed" || result.RetainImage || result.ShowImage {
		t.Fatalf("unexpected completion: %+v", result)
	}
}
