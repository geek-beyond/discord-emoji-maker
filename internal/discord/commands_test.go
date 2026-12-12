package discord

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestSyncCommands(t *testing.T) {
	for _, tc := range []struct {
		name, current string
		writes        int
	}{
		{"missing", `[]`, 1},
		{"old command", `[{"type":1,"name":"emoji","description":"old"}]`, 1},
		{"unrelated", `[{"type":1,"name":"other"}]`, 1},
		{"current", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			current := tc.current
			if current == "" {
				data, _ := json.Marshal([]Command{EmojiCommand()})
				current = string(data)
			}
			writes := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/applications/app/commands" || r.Header.Get("Authorization") != "Bot token" {
					t.Errorf("unexpected request")
				}
				if r.Method == "GET" {
					_, _ = w.Write([]byte(current))
					return
				}
				if r.Method != "POST" {
					t.Errorf("unexpected method %s", r.Method)
				}
				var command Command
				if json.NewDecoder(r.Body).Decode(&command) != nil || command.Name != "emoji" || !slices.Equal(commandOptionNames(command), []string{"new", "list", "delete", "help"}) || command.Permissions != nil {
					t.Error("invalid command")
				}
				writes++
				data, _ := json.Marshal([]Command{command})
				current = string(data)
				_, _ = w.Write([]byte(`{}`))
			}))
			defer server.Close()
			client := Client{Client: server.Client(), BaseURL: server.URL, BotToken: "token"}
			for range 2 {
				if err := client.SyncCommands(t.Context(), "app"); err != nil {
					t.Fatal(err)
				}
			}
			if writes != tc.writes {
				t.Fatalf("writes=%d", writes)
			}
		})
	}
}

func TestSyncBuildEvent(t *testing.T) {
	for _, tc := range []struct {
		name, field, value string
		wantCalls          int
	}{
		{"production", "", "", 1}, {"preview", "branch", "feature", 0}, {"other worker", "workerName", "other", 0}, {"failed", "type", "cf.workersBuilds.worker.build.failed", 0}, {"stopped successful build", "status", "stopped", 1}, {"missing repository metadata", "repoName", "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
			}))
			defer server.Close()
			values := map[string]string{"type": "cf.workersBuilds.worker.build.succeeded", "branch": "main", "workerName": "discord-emoji-maker", "status": "success", "repoName": "discord-emoji-maker"}
			if tc.field != "" {
				values[tc.field] = tc.value
			}
			event := map[string]any{"type": values["type"], "source": map[string]string{"type": "workersBuilds.worker", "workerName": values["workerName"]}, "payload": map[string]any{"status": values["status"], "buildOutcome": "success", "buildTriggerMetadata": map[string]string{"branch": values["branch"], "repoName": values["repoName"], "providerAccountName": "geek-beyond"}}}
			body, _ := json.Marshal(event)
			err := (Client{Client: server.Client(), BaseURL: server.URL, BotToken: "token"}).SyncBuildEvent(t.Context(), body, "app")
			if calls != tc.wantCalls || (err != nil) != (tc.wantCalls == 1) {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestSuccessfulBuildUpdatesChangedCommand(t *testing.T) {
	current := `[{"type":1,"name":"emoji","description":"old","options":[{"type":1,"name":"create","description":"old"}]}]`
	writes := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(current))
			return
		}
		var command Command
		if err := json.NewDecoder(r.Body).Decode(&command); err != nil {
			t.Error(err)
		}
		if !slices.Equal(commandOptionNames(command), []string{"new", "list", "delete", "help"}) {
			t.Errorf("unexpected options: %+v", command.Options)
		}
		writes++
		data, _ := json.Marshal([]Command{command})
		current = string(data)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	client := Client{Client: server.Client(), BaseURL: server.URL, BotToken: "token"}
	event := []byte(`{"type":"cf.workersBuilds.worker.build.succeeded","source":{"type":"workersBuilds.worker","workerName":"discord-emoji-maker"},"payload":{"status":"stopped","buildTriggerMetadata":{"branch":"main"}}}`)
	for range 2 {
		if err := client.SyncBuildEvent(t.Context(), event, "app"); err != nil {
			t.Fatal(err)
		}
	}
	if writes != 1 {
		t.Fatalf("writes=%d, want 1", writes)
	}
}

func commandOptionNames(command Command) []string {
	names := make([]string, 0, len(command.Options))
	for _, option := range command.Options {
		names = append(names, option.Name)
	}
	return names
}
