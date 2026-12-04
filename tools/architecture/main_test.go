package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizeJSONC(t *testing.T) {
	for _, tt := range []struct {
		name, input, want string
		wantErr           bool
	}{
		{name: "comments and trailing commas", input: "{/* block */\"items\": [1, // line\n2,],}", want: `{"items":[1,2]}`},
		{name: "comment markers inside strings", input: `{"url":"https://example.com/*path*/", "quote":"a\"//b", "text":",]",}`, want: `{"url":"https://example.com/*path*/","quote":"a\"//b","text":",]"}`},
		{name: "unterminated comment", input: `{"name": /*`, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeJSONC([]byte(tt.input))
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var value any
			if err := json.Unmarshal(got, &value); err != nil {
				t.Fatal(err)
			}
			normalized, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			var want any
			if err := json.Unmarshal([]byte(tt.want), &want); err != nil {
				t.Fatal(err)
			}
			expected, err := json.Marshal(want)
			if err != nil {
				t.Fatal(err)
			}
			if string(normalized) != string(expected) {
				t.Fatalf("got %s; want %s", normalized, expected)
			}
		})
	}
}

func TestDiagram(t *testing.T) {
	src := []byte(`{
 "name":"test-worker", "workers_dev":true,
 "d1_databases":[{"binding":"DB","database_name":"sessions"}],
 "queues":{"consumers":[{"queue":"builds"}],"producers":[{"binding":"OUT","queue":"outbound"}]},
 "triggers":{"crons":["0 * * * *"]},
 "observability":{"enabled":true,"logs":{"enabled":true},"traces":{"enabled":true}},
 "secrets":{"required":["TOKEN"]},
 }`)
	got, err := diagram(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Workers: test-worker", "workers.dev", "worker -->|DB|", "D1: sessions", "Queues: builds", "-->|consume| worker", "worker -->|OUT|", "Cron: 0 * * * * UTC", "Workers Logs", "Workers Traces", "Workers Secrets: TOKEN"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %q", want)
		}
	}
	again, err := diagram(src)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(got) {
		t.Fatal("generation is not deterministic")
	}
}

func TestDiagramMinimalAndInvalid(t *testing.T) {
	for _, tt := range []struct {
		name, input string
		wantErr     bool
	}{
		{"minimal", `{"name":"worker"}`, false},
		{"disabled telemetry", `{"name":"worker","observability":{"enabled":true,"logs":{"enabled":false},"traces":{"enabled":false}}}`, false},
		{"missing name", `{}`, true},
		{"invalid JSON", `{"name":}`, true},
		{"invalid field", `{"name":"worker","workers_dev":"yes"}`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := diagram([]byte(tt.input))
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v; wantErr = %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				for _, absent := range []string{"Workers Logs", "Workers Traces", "Workers Secrets:", "workers.dev\"]", "D1:", "Queues:", "Cron:"} {
					if strings.Contains(string(got), absent) {
						t.Errorf("unexpected resource %q", absent)
					}
				}
			}
		})
	}
}

func TestLabel(t *testing.T) {
	got := label("a\"] --> injected[\"<script>&#`\n")
	for _, unsafe := range []string{"\"", "[", "]", "<", ">", "&", "`", "\n"} {
		if strings.Contains(got, unsafe) {
			t.Errorf("unescaped %q in %q", unsafe, got)
		}
	}
}
