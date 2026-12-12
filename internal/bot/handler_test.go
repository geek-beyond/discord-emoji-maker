package bot

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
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
	type listResponse struct {
		Flags      int
		Components []struct {
			Content    string
			Components []struct {
				CustomID string `json:"custom_id"`
				Disabled bool
			}
		}
	}
	lists := make(chan listResponse, 2)
	followups := make(chan struct{}, 1)
	var guildRequests atomic.Int32
	var creates atomic.Int32
	discord := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/v10/guilds/guild":
			if guildRequests.Add(1) == 2 {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			if r.Header.Get("Authorization") != "Bot test-only-token" {
				t.Error("missing Bot authorization")
			}
			items := []map[string]any{
				{"id": "999999999999999994", "name": "animated", "animated": true},
				{"id": "999999999999999996", "name": "premium", "roles": []string{"subscription"}},
				{"id": "999999999999999995", "name": "managed", "managed": true},
			}
			for index := range 100 {
				items = append(items, map[string]any{
					"id":        strconv.FormatInt(100000000000000000+int64(index), 10),
					"name":      strings.Repeat("n", 32),
					"available": false,
				})
			}
			if err := json.NewEncoder(w).Encode(map[string]any{
				"premium_tier": 1, "emojis": items,
				"roles": []any{map[string]any{"id": "subscription", "tags": map[string]string{"subscription_listing_id": "123"}}},
			}); err != nil {
				t.Error(err)
			}
		case r.Method == "POST" && r.URL.Path == "/api/v10/webhooks/123456789012345678/test-list-interaction":
			var payload struct {
				Flags   int
				Content string
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Flags != 64 || payload.Content == "" {
				t.Errorf("invalid ephemeral followup: %+v, err=%v", payload, err)
			}
			followups <- struct{}{}
			_, _ = io.WriteString(w, "{}")
		case r.Method == "PATCH" && r.URL.Path == "/api/v10/webhooks/123456789012345678/test-list-interaction/messages/@original":
			var payload listResponse
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			lists <- payload
			_, _ = io.WriteString(w, "{}")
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
				defer func() { _ = r.MultipartForm.RemoveAll() }()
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
				defer func() { _ = file.Close() }()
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
	defer func() { _ = logFile.Close() }()
	worker := command(ctx, "dev", "--config", config, "--local", "--persist-to", state, "--ip", "127.0.0.1", "--port", strconv.Itoa(port), "--inspector-port", "0", "--show-interactive-dev-session=false")
	worker.Stdout, worker.Stderr = logFile, logFile
	if err := worker.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = worker.Process.Signal(os.Interrupt)
		done := make(chan struct{})
		go func() {
			_ = worker.Wait()
			close(done)
		}()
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
	send := func(kind int, data map[string]any, owner, permissions string) (string, int, error) {
		id := strconv.FormatInt(sequence.Add(1), 10)
		payload := map[string]any{
			"id": id, "application_id": "123456789012345678", "type": kind, "guild_id": "guild", "token": "test-only-interaction", "app_permissions": "8796093022208",
			"member": map[string]any{"user": map[string]string{"id": owner}, "permissions": permissions}, "data": data,
		}
		if owner == "list-user" {
			payload["token"] = "test-list-interaction"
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
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != 200 {
			return id, 0, fmt.Errorf("interaction HTTP %d", response.StatusCode)
		}
		var result struct{ Type int }
		err = json.NewDecoder(response.Body).Decode(&result)
		return id, result.Type, err
	}
	expect := func(kind int, data map[string]any, owner string, want int) string {
		t.Helper()
		id, got, err := send(kind, data, owner, "8796093022208")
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
	if _, kind, err := send(2, map[string]any{"name": "emoji", "options": []any{map[string]any{"name": "help", "type": 1}}}, "user", "0"); err != nil || kind != 4 {
		t.Fatalf("help without create permission: type=%d err=%v", kind, err)
	}
	awaitList := func() listResponse {
		t.Helper()
		select {
		case result := <-lists:
			if result.Flags != 1<<15 || len(result.Components) != 2 || len(result.Components[1].Components) != 3 {
				t.Fatalf("invalid list response: %+v", result)
			}
			return result
		case <-ctx.Done():
			t.Fatal("list did not arrive")
			return listResponse{}
		}
	}
	if _, kind, err := send(2, map[string]any{"name": "emoji", "options": []any{map[string]any{"name": "list", "type": 1}}}, "list-user", "0"); err != nil || kind != 5 {
		t.Fatalf("list without create permission: type=%d err=%v", kind, err)
	}
	firstPage := awaitList()
	if text := firstPage.Components[0].Content; !strings.Contains(text, "登録数 102 ／ 通常枠の上限 100 ／ 残り 0") || strings.Contains(text, ":premium:") {
		t.Fatalf("unexpected first page: %q", text)
	}
	next := firstPage.Components[1].Components[2]
	if next.Disabled {
		t.Fatal("next button is disabled on first page")
	}
	clickNext := func() {
		t.Helper()
		if _, kind, err := send(3, map[string]any{"custom_id": next.CustomID}, "list-user", "0"); err != nil || kind != 6 {
			t.Fatalf("next page without create permission: type=%d err=%v", kind, err)
		}
	}
	clickNext()
	select {
	case <-followups:
	case <-ctx.Done():
		t.Fatal("page failure followup did not arrive")
	}
	select {
	case <-lists:
		t.Fatal("page failure replaced the existing list")
	default:
	}
	clickNext()
	lastPage := awaitList()
	if text := lastPage.Components[0].Content; !strings.Contains(text, ":managed:") || !strings.Contains(text, ":premium:") || strings.Contains(text, ":animated:") {
		t.Fatalf("unexpected last page: %q", text)
	}
	if !lastPage.Components[1].Components[2].Disabled {
		t.Fatal("next button is enabled on last page")
	}

	expect(2, map[string]any{"name": "emoji", "options": []any{map[string]any{"name": "new", "type": 1}}}, "user", 9)
	sid := expect(5, map[string]any{"custom_id": "create", "components": []any{
		map[string]any{"type": 18, "component": map[string]any{"type": 4, "custom_id": "text", "value": "了解"}},
		map[string]any{"type": 18, "component": map[string]any{"type": 4, "custom_id": "name", "value": "roger"}},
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
			_, kind, err := send(3, map[string]any{"custom_id": "color:" + sid + ":0", "values": []string{"#ef4444"}}, "user", "8796093022208")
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
