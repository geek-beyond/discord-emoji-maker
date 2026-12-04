// Command architecture generates a Mermaid diagram from Wrangler JSONC.
//go:generate go run . -config ../../wrangler.jsonc -output ../../docs/architecture.md

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

type config struct {
	Name       string `json:"name"`
	WorkersDev bool   `json:"workers_dev"`
	D1         []struct {
		Binding string `json:"binding"`
		Name    string `json:"database_name"`
	} `json:"d1_databases"`
	Queues struct {
		Consumers []struct {
			Queue string `json:"queue"`
		} `json:"consumers"`
		Producers []struct {
			Binding string `json:"binding"`
			Queue   string `json:"queue"`
		} `json:"producers"`
	} `json:"queues"`
	Triggers struct {
		Crons []string `json:"crons"`
	} `json:"triggers"`
	Observability struct {
		Enabled bool `json:"enabled"`
		Logs    *struct {
			Enabled bool `json:"enabled"`
		} `json:"logs"`
		Traces *struct {
			Enabled bool `json:"enabled"`
		} `json:"traces"`
	} `json:"observability"`
	Secrets struct {
		Required []string `json:"required"`
	} `json:"secrets"`
}

// normalizeJSONC preserves strings while removing comments and trailing commas.
func normalizeJSONC(src []byte) ([]byte, error) {
	out := bytes.Clone(src)
	if err := removeComments(out); err != nil {
		return nil, err
	}
	removeTrailingCommas(out)
	return out, nil
}

func removeComments(out []byte) error {
	inString := false
	for i := 0; i < len(out); i++ {
		if inString {
			switch out[i] {
			case '\\':
				i++
			case '"':
				inString = false
			}
			continue
		}
		if out[i] == '"' {
			inString = true
			continue
		}
		if out[i] != '/' || i+1 == len(out) {
			continue
		}
		switch out[i+1] {
		case '/':
			for i < len(out) && out[i] != '\n' {
				out[i] = ' '
				i++
			}
		case '*':
			out[i], out[i+1] = ' ', ' '
			i += 2
			for i+1 < len(out) && (out[i] != '*' || out[i+1] != '/') {
				out[i] = ' '
				i++
			}
			if i+1 >= len(out) {
				return errors.New("unterminated JSONC comment")
			}
			out[i], out[i+1] = ' ', ' '
			i++
		}
	}
	return nil
}

func removeTrailingCommas(out []byte) {
	inString := false
	for i := 0; i < len(out); i++ {
		if inString {
			switch out[i] {
			case '\\':
				i++
			case '"':
				inString = false
			}
			continue
		}
		if out[i] == '"' {
			inString = true
			continue
		}
		if out[i] == ',' {
			j := i + 1
			for j < len(out) && strings.ContainsRune(" \t\r\n", rune(out[j])) {
				j++
			}
			if j < len(out) && (out[j] == '}' || out[j] == ']') {
				out[i] = ' '
			}
		}
	}
}

// Mermaid entity codes keep config values inside a quoted node label.
func label(value string) string {
	var b strings.Builder
	for _, r := range value {
		if strings.ContainsRune("\"&<>#`[]{}|\\\r\n", r) {
			fmt.Fprintf(&b, "#%d;", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func diagram(src []byte) ([]byte, error) {
	c, err := parseConfig(src)
	if err != nil {
		return nil, err
	}
	return renderDiagram(c), nil
}

func parseConfig(src []byte) (config, error) {
	clean, err := normalizeJSONC(src)
	if err != nil {
		return config{}, err
	}
	var c config
	if err := json.Unmarshal(clean, &c); err != nil {
		return config{}, err
	}
	if c.Name == "" {
		return config{}, errors.New("worker name is required")
	}
	return c, nil
}

func renderDiagram(c config) []byte {
	var b strings.Builder
	b.WriteString("<!-- Generated from wrangler.jsonc by the architecture task. Do not edit. -->\n\n# Cloudflare構成図\n\n[wrangler.jsonc](../wrangler.jsonc)から生成しています。更新方法と設定外の接続は[開発ガイド](../CONTRIBUTING.md#構成図)を参照してください。\n\n```mermaid\nflowchart LR\n  subgraph cloudflare[\"Cloudflare\"]\n")
	fmt.Fprintf(&b, "    worker[\"Workers: %s\"]\n", label(c.Name))
	if c.WorkersDev {
		b.WriteString("    endpoint[\"workers.dev\"] --> worker\n")
	}
	for i, db := range c.D1 {
		fmt.Fprintf(&b, "    worker -->|%s| d1_%d[\"D1: %s\"]\n", label(db.Binding), i, label(db.Name))
	}
	for i, q := range c.Queues.Consumers {
		fmt.Fprintf(&b, "    consumer_%d[\"Queues: %s\"] -->|consume| worker\n", i, label(q.Queue))
	}
	for i, q := range c.Queues.Producers {
		fmt.Fprintf(&b, "    worker -->|%s| producer_%d[\"Queues: %s\"]\n", label(q.Binding), i, label(q.Queue))
	}
	for i, cron := range c.Triggers.Crons {
		fmt.Fprintf(&b, "    cron_%d[\"Cron: %s UTC\"] --> worker\n", i, label(cron))
	}
	if c.Observability.Enabled {
		if c.Observability.Logs == nil || c.Observability.Logs.Enabled {
			b.WriteString("    worker -.-> logs[\"Workers Logs\"]\n")
		}
		if c.Observability.Traces != nil && c.Observability.Traces.Enabled {
			b.WriteString("    worker -.-> traces[\"Workers Traces\"]\n")
		}
	}
	if len(c.Secrets.Required) > 0 {
		fmt.Fprintf(&b, "    secrets[\"Workers Secrets: %s\"] -.-> worker\n", label(strings.Join(c.Secrets.Required, ", ")))
	}
	b.WriteString("  end\n```\n\n図はトップレベルのWorker名、workers.dev、D1、Queuesのproducerとconsumer、Cron、Observability、必須Secrets名を対象にしています。設定された接続を示しており、実行時の呼び出し順や保存内容は表していません。環境別設定、Discord APIへの通信、Workers BuildsとEvent Subscriptionsは図の対象外です。\n")
	return []byte(b.String())
}

func run() error {
	input := flag.String("config", "wrangler.jsonc", "Wrangler JSONC input")
	output := flag.String("output", "docs/architecture.md", "Markdown output")
	update := flag.Bool("update", false, "commit changed diagram to the current pull request")
	flag.Parse()
	if err := generateDiagram(*input, *output); err != nil {
		return err
	}
	if *update {
		return updateDiagram(*output, os.Getenv("GITHUB_REPOSITORY"), os.Getenv("GITHUB_EVENT_PATH"), command)
	}
	return nil
}

func generateDiagram(input, output string) error {
	src, err := os.ReadFile(input)
	if err != nil {
		return err
	}
	result, err := diagram(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return err
	}
	return os.WriteFile(output, result, 0644)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
