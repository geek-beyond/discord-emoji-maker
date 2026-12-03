package bot

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func valid() Session {
	return Session{ID: "123", GuildID: "guild", OwnerID: "user", State: "ready", Expires: 2000, Text: "了解", Name: "roger", Color: "#111111", Outline: "#ffffff"}
}
func interaction(kind int, id string) Interaction {
	i := Interaction{ID: "456", Type: kind, GuildID: "guild", AppPermissions: "8796093022208"}
	i.Member.User.ID = "user"
	i.Member.Permissions = "8796093022208"
	i.Data.CustomID = id
	return i
}
func TestVerify(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	body := []byte(`{"type":1}`)
	stamp := "1000"
	sig := ed25519.Sign(key, append([]byte(stamp), body...))
	if !Verify(body, hex.EncodeToString(pub), hex.EncodeToString(sig), stamp, 1001) {
		t.Fatal("valid signature rejected")
	}
	cases := []struct {
		name  string
		body  []byte
		stamp string
		now   int64
	}{
		{"tampered body", []byte(`{"type":2}`), stamp, 1001},
		{"expired timestamp", body, stamp, 1400},
		{"future timestamp", body, "1401", 1000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if Verify(tc.body, hex.EncodeToString(pub), hex.EncodeToString(sig), tc.stamp, tc.now) {
				t.Fatal("bad signature or replay accepted")
			}
		})
	}

	if Verify(body, "bad", "bad", stamp, 1000) {
		t.Fatal("malformed key accepted")
	}
}
func TestPermissions(t *testing.T) {
	cases := []struct {
		name, permissions string
		want              bool
	}{
		{"administrator", "8", true},
		{"manage expressions", "1073741824", true},
		{"create expressions", "8796093022208", true},
		{"no permissions", "0", false},
		{"unrelated permissions", "32", false},
		{"malformed permissions", "bad", false},
		{"negative permissions", "-1", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanCreate(tc.permissions); got != tc.want {
				t.Fatalf("CanCreate(%q) = %v, want %v", tc.permissions, got, tc.want)
			}
		})
	}
}
func TestValidation(t *testing.T) {
	cases := []struct {
		name, field, value string
		wantError          bool
	}{
		{"valid text", "text", "了解", false},
		{"thirty characters across three lines", "text", "あいうえおかきくけこ\nさしすせそたちつてと\nなにぬねのはひふへほ", false},
		{"empty text", "text", "", true},
		{"too many characters", "text", strings.Repeat("あ", 31), true},
		{"too many lines", "text", "a\nb\nc\nd", true},
		{"empty line", "text", "a\n\nb", true},
		{"control character", "text", "a\t", true},
		{"invisible formatting", "text", "a\u200d", true},
		{"minimum name", "name", "ab", false},
		{"maximum name", "name", strings.Repeat("a", 32), false},
		{"short name", "name", "a", true},
		{"long name", "name", strings.Repeat("a", 33), true},
		{"non ASCII name", "name", "日本語", true},
		{"space in name", "name", "has space", true},
		{"uppercase HEX", "color", "#FF0000", false},
		{"color name", "color", "red", true},
		{"short HEX", "color", "#fff", true},
		{"invalid HEX", "color", "#gggggg", true},
		{"no outline", "outline", "", false},
		{"invalid outline", "outline", "white", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := valid()
			switch tc.field {
			case "text":
				s.Text = tc.value
			case "name":
				s.Name = tc.value
			case "color":
				s.Color = tc.value
			case "outline":
				s.Outline = tc.value
			}
			if err := Validate(s); (err != nil) != tc.wantError {
				t.Fatalf("Validate() error = %v, wantError %v", err, tc.wantError)
			}
		})
	}
}
func TestOpenAndCreate(t *testing.T) {
	i := interaction(2, "")
	i.Data.Name = "emoji"
	r := Handle(i, nil, 1000)
	if r.Response["type"] != 9 {
		t.Fatal(r)
	}
	i = interaction(5, "create")
	i.Data.Components = []Component{{Type: 18, Component: &Component{CustomID: "text", Value: "了解"}}, {Type: 18, Component: &Component{CustomID: "name", Value: "roger"}}}
	r = Handle(i, nil, 1000)
	if r.Action != "render" || r.Session.OwnerID != "user" || r.ExpectedRevision != -1 || r.Response["type"] != 5 {
		t.Fatal(r)
	}
}
func TestOwnershipExpiryRevision(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Session)
	}{
		{"different owner", func(s *Session) { s.OwnerID = "other" }},
		{"different guild", func(s *Session) { s.GuildID = "other" }},
		{"expired", func(s *Session) { s.Expires = 999 }},
		{"stale revision", func(s *Session) { s.Revision = 1 }},
		{"registration in progress", func(s *Session) { s.State = "registering" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := valid()
			tc.mutate(&s)
			r := Handle(interaction(3, "register:123:0"), &s, 1000)
			if r.Action != "" || r.Response["type"] != 4 {
				t.Fatal(r)
			}
		})
	}

	s := valid()
	i := interaction(3, "register:123:0")
	i.Member.Permissions = "0"
	if Handle(i, &s, 1000).Action != "" {
		t.Fatal("permission bypass")
	}
	i = interaction(3, "register:123:0")
	i.AppPermissions = "0"
	if Handle(i, &s, 1000).Action != "" {
		t.Fatal("bot permission bypass")
	}
}
func TestTransitions(t *testing.T) {
	s := valid()
	i := interaction(3, "register:123:0")
	r := Handle(i, &s, 1000)
	if r.Action != "register" || r.Session.State != "registering" || r.Session.Revision != 1 {
		t.Fatal(r)
	}
	i = interaction(3, "outline:123:0")
	i.Data.Values = []string{"none"}
	r = Handle(i, &s, 1000)
	if r.Action != "render" || r.Session.Outline != "" {
		t.Fatal(r)
	}
	i.Data.Values = []string{"#123456"}
	if Handle(i, &s, 1000).Action != "" {
		t.Fatal("forged palette value")
	}
	i = interaction(5, "hex-submit:123:0")
	i.Data.Components = []Component{{CustomID: "color", Value: "#FF0011"}, {CustomID: "outline", Value: ""}}
	r = Handle(i, &s, 1000)
	if r.Session == nil || r.Session.Color != "#ff0011" || r.Session.Outline != "" {
		t.Fatal(r)
	}
	i = interaction(3, "cancel:123:0")
	r = Handle(i, &s, 1000)
	if r.Action != "cancel" || r.Session.State != "cancelled" {
		t.Fatal(r)
	}
}
func TestPreviewControls(t *testing.T) {
	s := valid()
	data, _ := json.Marshal(View(s))
	for _, value := range []string{"attachment://emoji.png", "register:123:0", "color:123:0", "outline:123:0", "hex:123:0"} {
		if !strings.Contains(string(data), value) {
			t.Fatal(value)
		}
	}
}
