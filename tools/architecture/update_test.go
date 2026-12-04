package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateDiagram(t *testing.T) {
	diffErr := exec.Command("sh", "-c", "exit 1").Run()
	for _, tt := range []struct {
		name                                              string
		changed, missing, stale, wrongCheckout, pushFails bool
		wantWrites                                        int
		wantDispatch, wantErr                             bool
	}{
		{name: "unchanged"},
		{name: "changed", changed: true, wantWrites: 3, wantDispatch: true},
		{name: "new file", missing: true, wantWrites: 3, wantDispatch: true},
		{name: "stale head", changed: true, stale: true},
		{name: "wrong checkout", changed: true, wrongCheckout: true, wantErr: true},
		{name: "concurrent push", changed: true, pushFails: true, wantWrites: 3, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			eventPath := filepath.Join(t.TempDir(), "event.json")
			if err := os.WriteFile(eventPath, []byte(`{"number":14,"pull_request":{"head":{"sha":"head","ref":"docs/test","repo":{"full_name":"test/repo"}}}}`), 0600); err != nil {
				t.Fatal(err)
			}
			writes := 0
			dispatched := false
			run := func(name string, args ...string) ([]byte, error) {
				joined := strings.Join(args, " ")
				switch {
				case name == "git" && joined == "rev-parse HEAD":
					if tt.wrongCheckout {
						return []byte("other"), nil
					}
					return []byte("head\n"), nil
				case name == "git" && strings.HasPrefix(joined, "rev-parse --verify"):
					if tt.missing {
						return nil, os.ErrNotExist
					}
					return []byte("blob"), nil
				case name == "git" && strings.HasPrefix(joined, "diff "):
					if tt.changed {
						return nil, diffErr
					}
					return nil, nil
				case name == "gh" && args[0] == "api":
					if tt.stale {
						return []byte("other"), nil
					}
					return []byte("head\n"), nil
				case name == "git":
					writes++
					if strings.Contains(joined, " commit ") && !strings.Contains(joined, "--only") {
						t.Fatal("commit must include only generated diagram")
					}
					if strings.Contains(joined, " push ") {
						if strings.Contains(joined, "--force") {
							t.Fatal("push must reject concurrent changes")
						}
						if tt.pushFails {
							return nil, errors.New("non-fast-forward")
						}
					}
					return nil, nil
				case name == "gh" && args[0] == "workflow":
					dispatched = true
					return nil, nil
				default:
					t.Fatalf("unexpected command: %s %v", name, args)
					return nil, nil
				}
			}
			err := updateDiagram("docs/architecture.md", "test/repo", eventPath, run)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v; wantErr = %v", err, tt.wantErr)
			}
			if writes != tt.wantWrites || dispatched != tt.wantDispatch {
				t.Fatalf("writes=%d dispatched=%v; want %d %v", writes, dispatched, tt.wantWrites, tt.wantDispatch)
			}
		})
	}
}
