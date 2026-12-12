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
