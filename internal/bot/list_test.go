package bot

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	discordtypes "github.com/disgoorg/disgo/discord"
	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
)

func TestListWithoutCreatePermission(t *testing.T) {
	api := &DiscordAPIMock{
		ListGuildEmojisFunc: func(_ context.Context, guildID string) (emoji.GuildEmojiInventory, error) {
			if guildID != "guild" {
				t.Errorf("guild ID = %q", guildID)
			}
			return emoji.GuildEmojiInventory{}, nil
		},
		EditFunc: func(context.Context, emoji.Interaction, map[string]any, []byte) error { return nil },
	}
	h := Handler{Discord: api, Background: func(run func()) { run() }}
	i := emoji.Interaction{Type: int(discordtypes.InteractionTypeApplicationCommand), GuildID: "guild"}
	i.Data.Name = "emoji"
	i.Data.Options = []emoji.CommandOption{{Name: "list", Type: int(discordtypes.ApplicationCommandOptionTypeSubCommand)}}
	w := httptest.NewRecorder()
	h.handleInteraction(w, t.Context(), i)
	if strings.TrimSpace(w.Body.String()) != `{"data":{"flags":64},"type":5}` || len(api.EditCalls()) != 1 {
		t.Fatalf("initial response = %s, edits = %d", w.Body, len(api.EditCalls()))
	}
}

func TestPageFailureKeepsList(t *testing.T) {
	api := &DiscordAPIMock{
		ListGuildEmojisFunc: func(context.Context, string) (emoji.GuildEmojiInventory, error) {
			return emoji.GuildEmojiInventory{}, &emoji.DiscordError{Status: 429}
		},
		SendEphemeralFollowupFunc: func(context.Context, emoji.Interaction, string) error { return nil },
	}
	h := Handler{Discord: api, Background: func(run func()) { run() }}
	i := emoji.Interaction{Type: int(discordtypes.InteractionTypeComponent), GuildID: "guild"}
	i.Member.User.ID = "owner"
	i.Data.CustomID = "emoji-list/owner/1"
	w := httptest.NewRecorder()
	h.handleInteraction(w, t.Context(), i)
	if strings.TrimSpace(w.Body.String()) != `{"type":6}` || len(api.SendEphemeralFollowupCalls()) != 1 {
		t.Fatalf("page response = %s, followups = %d", w.Body, len(api.SendEphemeralFollowupCalls()))
	}
}

func TestListEditFailure(t *testing.T) {
	for _, tc := range []struct {
		name         string
		kind         discordtypes.InteractionType
		wantEdits    int
		wantFollowup int
	}{
		{name: "slash command replaces loading response", kind: discordtypes.InteractionTypeApplicationCommand, wantEdits: 2},
		{name: "pagination leaves current page in place", kind: discordtypes.InteractionTypeComponent, wantEdits: 1, wantFollowup: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := &DiscordAPIMock{
				ListGuildEmojisFunc: func(context.Context, string) (emoji.GuildEmojiInventory, error) {
					return emoji.GuildEmojiInventory{}, nil
				},
				SendEphemeralFollowupFunc: func(context.Context, emoji.Interaction, string) error { return nil },
			}
			api.EditFunc = func(_ context.Context, _ emoji.Interaction, data map[string]any, _ []byte) error {
				if len(api.EditCalls()) == 1 {
					return &emoji.DiscordError{Status: 400}
				}
				text := data["components"].([]map[string]any)[0]["content"].(string)
				if !strings.Contains(text, "表示できませんでした") {
					t.Errorf("fallback message = %q", text)
				}
				return nil
			}
			h := Handler{Discord: api, Background: func(run func()) { run() }}
			h.handleEmojiList(httptest.NewRecorder(), t.Context(), emoji.Interaction{Type: int(tc.kind)}, 0)
			if edits, followups := len(api.EditCalls()), len(api.SendEphemeralFollowupCalls()); edits != tc.wantEdits || followups != tc.wantFollowup {
				t.Fatalf("edits = %d, followups = %d", edits, followups)
			}
		})
	}
}
