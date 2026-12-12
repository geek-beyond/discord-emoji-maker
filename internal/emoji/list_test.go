package emoji

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestEmojiListPageLimit(t *testing.T) {
	item := GuildEmoji{Emoji: Emoji{Name: "test", ID: "12345"}}
	items := []GuildEmoji{item, item}
	const markup = "<:test:12345>"
	for _, tc := range []struct {
		name      string
		over      int
		wantPages int
	}{
		{name: "at limit", wantPages: 1},
		{name: "over limit", over: 1, wantPages: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			header := strings.Repeat("絵", 4000-2-2*len(markup)-1+tc.over)
			pages := splitEmojiListPages(header, items)
			if len(pages) != tc.wantPages {
				t.Fatalf("got %d pages, want %d", len(pages), tc.wantPages)
			}
			for _, page := range pages {
				if utf8.RuneCountInString(page) > 4000 {
					t.Fatal("page exceeds 4000 characters")
				}
			}
			if strings.Count(strings.Join(pages, "\n"), markup) != len(items) {
				t.Fatal("emoji markup was lost or split")
			}
		})
	}
}

func TestBuildEmojiListViewWithMoreEmoji(t *testing.T) {
	for _, tc := range []struct {
		name  string
		boost int
		want  string
	}{
		{name: "base with more emoji", want: "通常枠の上限 200 ／ 残り 200"},
		{name: "tier three with more emoji", boost: 3, want: "通常枠の上限 250 ／ 残り 250"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			message := BuildEmojiListView(GuildEmojiInventory{BoostLevel: tc.boost, HasMoreEmoji: true}, 0, "")
			text := message["components"].([]map[string]any)[0]["content"].(string)
			if !strings.Contains(text, tc.want) {
				t.Fatalf("got %q, want %q", text, tc.want)
			}
		})
	}
}
