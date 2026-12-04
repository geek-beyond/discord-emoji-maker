package main

import (
	"strings"
	"testing"
)

func TestPreviewRejectsUnsupportedComponent(t *testing.T) {
	if err := validatePreviewComponents([]any{map[string]any{"type": float64(999)}}); err == nil {
		t.Fatal("unsupported component accepted")
	}
}

func TestPreviewFormatting(t *testing.T) {
	got := string(previewMarkdown("**hello** <script>", ""))
	if !strings.Contains(got, "<discord-bold>hello</discord-bold>") || strings.Contains(got, "<script>") {
		t.Fatalf("unsafe or missing formatting: %s", got)
	}
}
