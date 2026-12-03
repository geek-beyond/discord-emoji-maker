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
	for _, x := range []struct {
		body  []byte
		stamp string
		now   int64
	}{{[]byte(`{"type":2}`), stamp, 1001}, {body, stamp, 1400}, {body, "1401", 1000}} {
		if Verify(x.body, hex.EncodeToString(pub), hex.EncodeToString(sig), x.stamp, x.now) {
			t.Fatal("bad signature or replay accepted")
		}
	}
	if Verify(body, "bad", "bad", stamp, 1000) {
		t.Fatal("malformed key accepted")
	}
}
func TestPermissions(t *testing.T) {
	for _, p := range []string{"8", "1073741824", "8796093022208"} {
		if !CanCreate(p) {
			t.Fatal(p)
		}
	}
	for _, p := range []string{"0", "32", "bad", "-1"} {
		if CanCreate(p) {
			t.Fatal(p)
		}
	}
}
func TestValidation(t *testing.T) {
	s := valid()
	s.Text = "あいうえおかきくけこ\nさしすせそたちつてと\nなにぬねのはひふへほ"
	if err := Validate(s); err != nil {
		t.Fatal(err)
	}
	cases := []Session{}
	for _, text := range []string{"", strings.Repeat("あ", 31), "a\nb\nc\nd", "a\n\nb", "a\t", "a\u200d"} {
		s := valid()
		s.Text = text
		cases = append(cases, s)
	}
	for _, name := range []string{"a", "日本語", "has space", strings.Repeat("a", 33)} {
		s := valid()
		s.Name = name
		cases = append(cases, s)
	}
	for _, color := range []string{"red", "#fff", "#gggggg"} {
		s := valid()
		s.Color = color
		cases = append(cases, s)
	}
	for _, s := range cases {
		if Validate(s) == nil {
			t.Fatalf("accepted invalid input: %+v", s)
		}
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
	for _, mutate := range []func(*Session){func(s *Session) { s.OwnerID = "other" }, func(s *Session) { s.GuildID = "other" }, func(s *Session) { s.Expires = 999 }, func(s *Session) { s.Revision = 1 }, func(s *Session) { s.State = "registering" }} {
		s := valid()
		mutate(&s)
		r := Handle(interaction(3, "register:123:0"), &s, 1000)
		if r.Action != "" || r.Response["type"] != 4 {
			t.Fatal(r)
		}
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
