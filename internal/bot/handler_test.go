package bot

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/geek-beyond/discord-emoji-maker/internal/discord"
	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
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
	session  emoji.Session
	finishes int
	fail     bool
}

func (*effectStore) Read(context.Context, string) (*Stored, error)           { return nil, nil }
func (*effectStore) Claim(context.Context, emoji.Session, int) (bool, error) { return true, nil }
func (s *effectStore) Finish(_ context.Context, v emoji.Session, _, _ string) (bool, error) {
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
			session := emoji.Session{State: "registering"}
			store := &effectStore{session: session, fail: tc.failStore}
			h := Handler{Store: store, Discord: discord.Client{Client: server.Client(), BaseURL: server.URL}}
			err := h.effect(context.Background(), emoji.Interaction{}, emoji.Result{Action: "register", Session: &session}, "cG5n")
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
	h := Handler{Store: store, Discord: discord.Client{Client: server.Client(), BaseURL: server.URL}, Render: func(emoji.Session) ([]byte, error) { return nil, errors.New("missing glyph") }}
	err := h.effect(context.Background(), emoji.Interaction{}, emoji.Result{Action: "render", Session: &emoji.Session{}}, "")
	if err != nil || store.session.State != "failed" {
		t.Fatalf("state=%s err=%v", store.session.State, err)
	}
}

// This test launches the real WASM Worker with an isolated local D1 database.
// Discord alone is replaced with an HTTP server; no Cloudflare account is used.
func TestWorker(t *testing.T) {
	if testing.Short() {
		t.Skip("Worker integration test is skipped in short mode")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	previews := make(chan []byte, 4)
	registered := make(chan struct{}, 1)
	var creates atomic.Int32
	discord := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/v10/guilds/guild/emojis":
			creates.Add(1)
			if r.Header.Get("Authorization") != "Bot test-only-token" {
				t.Error("missing Bot authorization")
			}
			var body struct{ Name, Image string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			if body.Name != "roger" || !strings.HasPrefix(body.Image, "data:image/png;base64,") {
				t.Error("invalid emoji payload")
			}
			_, _ = io.WriteString(w, `{"id":"987654321098765432","name":"roger"}`)
		case r.Method == "PATCH" && r.URL.Path == "/api/v10/webhooks/123456789012345678/test-only-interaction/messages/@original":
			if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
				if err := r.ParseMultipartForm(1 << 20); err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				defer r.MultipartForm.RemoveAll()
				var payload struct {
					Attachments     []struct{ Filename string }
					AllowedMentions struct{ Parse []string } `json:"allowed_mentions"`
				}
				if err := json.Unmarshal([]byte(r.FormValue("payload_json")), &payload); err != nil {
					t.Error(err)
				}
				if len(payload.Attachments) != 1 || payload.Attachments[0].Filename != "emoji.png" || len(payload.AllowedMentions.Parse) != 0 {
					t.Error("invalid preview metadata")
				}
				file, header, err := r.FormFile("files[0]")
				if err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				defer file.Close()
				if header.Header.Get("Content-Type") != "image/png" {
					t.Error("invalid image content type")
				}
				data, err := io.ReadAll(file)
				if err != nil {
					t.Error(err)
					return
				}
				previews <- data
			} else {
				var payload struct{ Content string }
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Error(err)
				}
				if !strings.Contains(payload.Content, "987654321098765432") {
					t.Errorf("unexpected registration message: %s", payload.Content)
				}
				registered <- struct{}{}
			}
			_, _ = io.WriteString(w, `{"id":"preview"}`)
		default:
			t.Errorf("unexpected Discord route: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer discord.Close()

	directory := t.TempDir()
	config := filepath.Join(directory, "wrangler.json")
	state := filepath.Join(directory, "state")
	data, err := json.Marshal(map[string]any{
		"name":               "emoji-integration",
		"main":               filepath.Join(root, "build", "worker.mjs"),
		"compatibility_date": "2026-11-25",
		"d1_databases":       []any{map[string]string{"binding": "DB", "database_name": "emoji-integration", "database_id": "00000000-0000-0000-0000-000000000001"}},
		"vars": map[string]string{
			"DISCORD_APPLICATION_ID": "123456789012345678",
			"DISCORD_PUBLIC_KEY":     hex.EncodeToString(public),
			"DISCORD_BOT_TOKEN":      "test-only-token",
			"DISCORD_API_BASE_URL":   discord.URL + "/api/v10",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, data, 0600); err != nil {
		t.Fatal(err)
	}
	wrangler, err := exec.LookPath("wrangler")
	if err != nil {
		t.Fatal("Wrangler is required; run mise install")
	}
	command := func(ctx context.Context, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, wrangler, args...)
		cmd.Dir = directory
		// Local tests must never inherit the application's real credentials.
		for _, entry := range os.Environ() {
			key, _, _ := strings.Cut(entry, "=")
			if !strings.HasPrefix(key, "DISCORD_") {
				cmd.Env = append(cmd.Env, entry)
			}
		}
		cmd.Env = append(cmd.Env, "CI=true", "WRANGLER_SEND_METRICS=false", "BROWSER=none")
		return cmd
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	migration := command(ctx, "d1", "execute", "DB", "--config", config, "--local", "--persist-to", state, "--file", filepath.Join(root, "migrations", "0001_sessions.sql"))
	if output, err := migration.CombinedOutput(); err != nil {
		t.Fatalf("local migration: %v\n%s", err, output)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	endpoint := "http://127.0.0.1:" + strconv.Itoa(port)
	logFile, err := os.Create(filepath.Join(directory, "worker.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	worker := command(ctx, "dev", "--config", config, "--local", "--persist-to", state, "--ip", "127.0.0.1", "--port", strconv.Itoa(port), "--inspector-port", "0", "--show-interactive-dev-session=false")
	worker.Stdout, worker.Stderr = logFile, logFile
	if err := worker.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = worker.Process.Signal(os.Interrupt)
		done := make(chan error, 1)
		go func() { done <- worker.Wait() }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = worker.Process.Kill()
			<-done
		}
		if t.Failed() {
			output, _ := os.ReadFile(logFile.Name())
			t.Logf("Worker output:\n%s", output)
		}
	}()
	client := &http.Client{Timeout: 5 * time.Second}
	deadline := time.Now().Add(20 * time.Second)
	for {
		response, err := client.Get(endpoint + "/health")
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == 200 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("local Worker did not start")
		}
		time.Sleep(25 * time.Millisecond)
	}
	var sequence atomic.Int64
	sequence.Store(100000000000000000)
	send := func(kind int, data map[string]any, owner string) (string, int, error) {
		id := strconv.FormatInt(sequence.Add(1), 10)
		payload := map[string]any{
			"id": id, "application_id": "123456789012345678", "type": kind, "guild_id": "guild", "token": "test-only-interaction", "app_permissions": "8796093022208",
			"member": map[string]any{"user": map[string]string{"id": owner}, "permissions": "8796093022208"}, "data": data,
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return id, 0, err
		}
		stamp := strconv.FormatInt(time.Now().Unix(), 10)
		req, err := http.NewRequestWithContext(ctx, "POST", endpoint+"/interactions", bytes.NewReader(raw))
		if err != nil {
			return id, 0, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Signature-Timestamp", stamp)
		req.Header.Set("X-Signature-Ed25519", hex.EncodeToString(ed25519.Sign(private, append([]byte(stamp), raw...))))
		response, err := client.Do(req)
		if err != nil {
			return id, 0, err
		}
		defer response.Body.Close()
		if response.StatusCode != 200 {
			return id, 0, fmt.Errorf("interaction HTTP %d", response.StatusCode)
		}
		var result struct{ Type int }
		err = json.NewDecoder(response.Body).Decode(&result)
		return id, result.Type, err
	}
	expect := func(kind int, data map[string]any, owner string, want int) string {
		t.Helper()
		id, got, err := send(kind, data, owner)
		if err != nil || got != want {
			t.Fatalf("interaction type=%d: got %d want %d, err=%v", kind, got, want, err)
		}
		return id
	}
	preview := func() []byte {
		t.Helper()
		select {
		case data := <-previews:
			image, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if image.Bounds().Dx() != 128 || image.Bounds().Dy() != 128 {
				t.Fatal(image.Bounds())
			}
			return data
		case <-ctx.Done():
			t.Fatal("preview did not arrive")
			return nil
		}
	}
	expect(1, map[string]any{}, "user", 1)
	response, err := client.Post(endpoint+"/interactions", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != 401 {
		t.Fatalf("unsigned interaction: %d", response.StatusCode)
	}
	expect(2, map[string]any{"name": "emoji"}, "user", 9)
	sid := expect(5, map[string]any{"custom_id": "create", "components": []any{
		map[string]any{"type": 18, "component": map[string]any{"type": 4, "custom_id": "text", "value": "了解"}},
		map[string]any{"type": 18, "component": map[string]any{"type": 4, "custom_id": "name", "value": "roger"}},
		map[string]any{"type": 18, "component": map[string]any{"type": 4, "custom_id": "color", "value": "#111111"}},
		map[string]any{"type": 18, "component": map[string]any{"type": 4, "custom_id": "outline", "value": "#ffffff"}},
	}}, "user", 5)
	first := preview()
	expect(3, map[string]any{"custom_id": "register:" + sid + ":0"}, "other", 4)
	type outcome struct {
		kind int
		err  error
	}
	updates := make(chan outcome, 2)
	for range 2 {
		go func() {
			_, kind, err := send(3, map[string]any{"custom_id": "color:" + sid + ":0", "values": []string{"#ef4444"}}, "user")
			updates <- outcome{kind, err}
		}()
	}
	kinds := []int{}
	for range 2 {
		result := <-updates
		if result.err != nil {
			t.Fatal(result.err)
		}
		kinds = append(kinds, result.kind)
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, []int{4, 6}) {
		t.Fatalf("concurrent updates: %v", kinds)
	}
	if bytes.Equal(first, preview()) {
		t.Fatal("color change did not change the image")
	}
	expect(3, map[string]any{"custom_id": "register:" + sid + ":0"}, "user", 4)
	expect(3, map[string]any{"custom_id": "register:" + sid + ":1"}, "user", 6)
	select {
	case <-registered:
	case <-ctx.Done():
		t.Fatal("registration did not finish")
	}
	expect(3, map[string]any{"custom_id": "register:" + sid + ":1"}, "user", 4)
	if creates.Load() != 1 {
		t.Fatalf("emoji registration requests: %d", creates.Load())
	}
	// The session survived multiple separately instantiated Go WASM runtimes.
	// Images and state were read through the real D1 binding throughout the flow.
}
