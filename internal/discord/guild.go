package discord

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"

	discordtypes "github.com/disgoorg/disgo/discord"
	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
)

type guildEmojiResponse struct {
	BoostLevel *discordtypes.PremiumTier `json:"premium_tier"`
	Features   []string
	Emojis     []struct {
		emoji.Emoji
		Animated bool
		Managed  bool
		Roles    []string
	}
	Roles []struct {
		ID   string
		Tags struct {
			SubscriptionListingID string `json:"subscription_listing_id"`
		}
	}
}

func (d Client) ListGuildEmojis(ctx context.Context, guildID string) (emoji.GuildEmojiInventory, error) {
	data, err := d.callAPI(ctx, http.MethodGet, "/guilds/"+url.PathEscape(guildID), "application/json", "Bot "+d.BotToken, nil)
	if err != nil {
		return emoji.GuildEmojiInventory{}, err
	}
	guild := guildEmojiResponse{}
	if json.Unmarshal(data, &guild) != nil || guild.BoostLevel == nil || guild.Emojis == nil || guild.Roles == nil {
		return emoji.GuildEmojiInventory{}, &emoji.DiscordError{Uncertain: true}
	}
	subscriptionRoles := make(map[string]bool)
	for _, role := range guild.Roles {
		if role.Tags.SubscriptionListingID != "" {
			subscriptionRoles[role.ID] = true
		}
	}
	result := emoji.GuildEmojiInventory{BoostLevel: *guild.BoostLevel, HasMoreEmoji: slices.Contains(guild.Features, "MORE_EMOJI")}
	for _, item := range guild.Emojis {
		if item.ID == "" || item.Name == "" {
			return emoji.GuildEmojiInventory{}, &emoji.DiscordError{Uncertain: true}
		}
		separate := item.Managed || slices.ContainsFunc(item.Roles, func(role string) bool { return subscriptionRoles[role] })
		result.Emojis = append(result.Emojis, emoji.GuildEmoji{Emoji: item.Emoji, Animated: item.Animated, SeparateSlots: separate})
	}
	return result, nil
}
