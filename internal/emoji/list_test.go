package emoji

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	discordtypes "github.com/disgoorg/disgo/discord"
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
		boost discordtypes.PremiumTier
		want  string
	}{
		{name: "base with more emoji", want: "通常枠の上限 200 ／ 残り 200"},
		{name: "tier three with more emoji", boost: discordtypes.PremiumTier3, want: "通常枠の上限 250 ／ 残り 250"},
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

func TestBuildEmojiListView(t *testing.T) {
	items := []GuildEmoji{
		{Emoji: Emoji{ID: "999999999999999996", Name: "premium"}, SeparateSlots: true},
		{Emoji: Emoji{ID: "999999999999999997", Name: "animated"}, Animated: true},
	}
	for index := range 100 {
		name := strings.Repeat("n", 32)
		if index == 0 {
			name = "regular"
		}
		items = append(items, GuildEmoji{Emoji: Emoji{
			ID: strconv.FormatInt(100000000000000000+int64(index), 10), Name: name,
		}})
	}
	guild := GuildEmojiInventory{Emojis: items}

	for _, tc := range []struct {
		name    string
		page    int
		want    string
		missing string
	}{
		{name: "first page", page: 0, want: "<:regular:100000000000000000>", missing: "<:premium:"},
		{name: "last page", page: 1, want: "<:premium:999999999999999996>", missing: "<:animated:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			message := BuildEmojiListView(guild, tc.page, "owner")
			components := message["components"].([]map[string]any)
			text := components[0]["content"].(string)
			if !strings.Contains(text, "登録数 101 ／ 通常枠の上限 50 ／ 残り 0") ||
				!strings.Contains(text, tc.want) || strings.Contains(text, tc.missing) {
				t.Errorf("unexpected page %d: %s", tc.page, text)
			}
			buttons := components[1]["components"].([]map[string]any)
			if buttons[2]["disabled"] != (tc.page == 1) {
				t.Errorf("unexpected next button on page %d", tc.page)
			}
		})
	}
}
