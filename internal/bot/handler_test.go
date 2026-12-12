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

	discordtypes "github.com/disgoorg/disgo/discord"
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
	messages := make(chan string, 1)
	var creates, deletes atomic.Int32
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
		case r.Method == "GET" && r.URL.Path == "/api/v10/guilds/guild":
			_, _ = io.WriteString(w, `{"emojis":[{"id":"987654321098765432","name":"roger"}],"roles":[]}`)
		case r.Method == "DELETE" && r.URL.Path == "/api/v10/guilds/guild/emojis/987654321098765432":
			if r.Header.Get("Authorization") != "Bot test-only-token" {
				t.Error("missing Bot authorization")
			}
			if r.Header.Get("Content-Type") != "" || r.ContentLength != 0 {
				t.Error("emoji deletion must send no content type or body")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"code":50109}`)
				return
			}
			deletes.Add(1)
			w.WriteHeader(http.StatusNoContent)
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
				messages <- payload.Content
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
	send := func(kind discordtypes.InteractionType, data map[string]any, owner string, permissions discordtypes.Permissions) (string, discordtypes.InteractionResponseType, error) {
		id := strconv.FormatInt(sequence.Add(1), 10)
		payload := map[string]any{
			"id": id, "application_id": "123456789012345678", "type": kind, "guild_id": "guild", "token": "test-only-interaction", "app_permissions": strconv.FormatUint(uint64(discordtypes.PermissionCreateGuildExpressions|discordtypes.PermissionManageGuildExpressions), 10),
			"member": map[string]any{"user": map[string]string{"id": owner}, "permissions": strconv.FormatUint(uint64(permissions), 10)}, "data": data,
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
		var result struct {
			Type discordtypes.InteractionResponseType
		}
		err = json.NewDecoder(response.Body).Decode(&result)
		return id, result.Type, err
	}
	expect := func(kind discordtypes.InteractionType, data map[string]any, owner string, want discordtypes.InteractionResponseType) string {
		t.Helper()
		id, got, err := send(kind, data, owner, discordtypes.PermissionCreateGuildExpressions)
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
	expect(discordtypes.InteractionTypePing, map[string]any{}, "user", discordtypes.InteractionResponseTypePong)
	response, err := client.Post(endpoint+"/interactions", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != 401 {
		t.Fatalf("unsigned interaction: %d", response.StatusCode)
	}
	if _, kind, err := send(discordtypes.InteractionTypeApplicationCommand, map[string]any{"name": "emoji", "options": []any{map[string]any{"name": "help", "type": discordtypes.ApplicationCommandOptionTypeSubCommand}}}, "user", 0); err != nil || kind != discordtypes.InteractionResponseTypeCreateMessage {
		t.Fatalf("help without create permission: type=%d err=%v", kind, err)
	}
	expect(discordtypes.InteractionTypeApplicationCommand, map[string]any{"name": "emoji", "options": []any{map[string]any{"name": "new", "type": discordtypes.ApplicationCommandOptionTypeSubCommand}}}, "user", discordtypes.InteractionResponseTypeModal)
	sid := expect(discordtypes.InteractionTypeModalSubmit, map[string]any{"custom_id": "create", "components": []any{
		map[string]any{"type": discordtypes.ComponentTypeLabel, "component": map[string]any{"type": discordtypes.ComponentTypeTextInput, "custom_id": "text", "value": "了解"}},
		map[string]any{"type": discordtypes.ComponentTypeLabel, "component": map[string]any{"type": discordtypes.ComponentTypeTextInput, "custom_id": "name", "value": "roger"}},
	}}, "user", discordtypes.InteractionResponseTypeDeferredCreateMessage)
	first := preview()
	expect(discordtypes.InteractionTypeComponent, map[string]any{"custom_id": "register:" + sid + ":0"}, "other", discordtypes.InteractionResponseTypeCreateMessage)
	type outcome struct {
		kind discordtypes.InteractionResponseType
		err  error
	}
	updates := make(chan outcome, 2)
	for range 2 {
		go func() {
			_, kind, err := send(discordtypes.InteractionTypeComponent, map[string]any{"custom_id": "color:" + sid + ":0", "values": []string{"#ef4444"}}, "user", discordtypes.PermissionCreateGuildExpressions)
			updates <- outcome{kind, err}
		}()
	}
	kinds := []discordtypes.InteractionResponseType{}
	for range 2 {
		result := <-updates
		if result.err != nil {
			t.Fatal(result.err)
		}
		kinds = append(kinds, result.kind)
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, []discordtypes.InteractionResponseType{discordtypes.InteractionResponseTypeCreateMessage, discordtypes.InteractionResponseTypeDeferredUpdateMessage}) {
		t.Fatalf("concurrent updates: %v", kinds)
	}
	if bytes.Equal(first, preview()) {
		t.Fatal("color change did not change the image")
	}
	expect(discordtypes.InteractionTypeComponent, map[string]any{"custom_id": "register:" + sid + ":0"}, "user", discordtypes.InteractionResponseTypeCreateMessage)
	expect(discordtypes.InteractionTypeComponent, map[string]any{"custom_id": "register:" + sid + ":1"}, "user", discordtypes.InteractionResponseTypeDeferredUpdateMessage)
	expectMessage := func(fragment string) {
		t.Helper()
		select {
		case message := <-messages:
			if !strings.Contains(message, fragment) {
				t.Fatalf("Discord message = %q, want %q", message, fragment)
			}
		case <-ctx.Done():
			t.Fatalf("no Discord message containing %q", fragment)
		}
	}
	expectMessage("登録しました：<:roger:987654321098765432>")
	expect(discordtypes.InteractionTypeComponent, map[string]any{"custom_id": "register:" + sid + ":1"}, "user", discordtypes.InteractionResponseTypeCreateMessage)
	if creates.Load() != 1 {
		t.Fatalf("emoji registration requests: %d", creates.Load())
	}
	deleteCommand := map[string]any{"name": "emoji", "options": []any{
		map[string]any{"name": "delete", "type": discordtypes.ApplicationCommandOptionTypeSubCommand, "options": []any{
			map[string]any{"name": "target", "type": discordtypes.ApplicationCommandOptionTypeString, "value": "roger"},
		}},
	}}
	expect(discordtypes.InteractionTypeApplicationCommand, deleteCommand, "user", discordtypes.InteractionResponseTypeCreateMessage)
	manage := discordtypes.PermissionManageGuildExpressions
	startDeletion := func() string {
		t.Helper()
		id, kind, err := send(discordtypes.InteractionTypeApplicationCommand, deleteCommand, "user", manage)
		if err != nil || kind != discordtypes.InteractionResponseTypeDeferredCreateMessage {
			t.Fatalf("delete command: type=%d err=%v", kind, err)
		}
		expectMessage("を削除しますか")
		return id
	}
	cancelID := startDeletion()
	expect(discordtypes.InteractionTypeComponent, map[string]any{"custom_id": "delete-cancel:" + cancelID + ":0"}, "user", discordtypes.InteractionResponseTypeDeferredUpdateMessage)
	expectMessage("キャンセルしました")
	confirm := map[string]any{"custom_id": "delete-confirm:" + startDeletion() + ":0"}
	expect(discordtypes.InteractionTypeComponent, confirm, "user", discordtypes.InteractionResponseTypeCreateMessage)
	if _, kind, err := send(discordtypes.InteractionTypeComponent, confirm, "other", manage); err != nil || kind != discordtypes.InteractionResponseTypeCreateMessage {
		t.Fatalf("other user's confirmation: type=%d err=%v", kind, err)
	}
	if deletes.Load() != 0 {
		t.Fatal("deleted before authorized confirmation")
	}
	for range 2 {
		go func() {
			_, kind, err := send(discordtypes.InteractionTypeComponent, confirm, "user", manage)
			updates <- outcome{kind, err}
		}()
	}
	kinds = kinds[:0]
	for range 2 {
		result := <-updates
		if result.err != nil {
			t.Fatal(result.err)
		}
		kinds = append(kinds, result.kind)
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, []discordtypes.InteractionResponseType{discordtypes.InteractionResponseTypeCreateMessage, discordtypes.InteractionResponseTypeDeferredUpdateMessage}) {
		t.Fatalf("concurrent deletion confirmations: %v", kinds)
	}
	expectMessage("を削除しました")
	if deletes.Load() != 1 {
		t.Fatalf("emoji deletion requests: %d", deletes.Load())
	}

	// The session survived multiple separately instantiated Go WASM runtimes.
	// Images and state were read through the real D1 binding throughout the flow.
}
