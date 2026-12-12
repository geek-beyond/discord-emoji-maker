package discord

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
)

func (d Client) GuildEmojis(ctx context.Context, guildID string) (emoji.GuildEmojis, error) {
	data, err := d.request(ctx, http.MethodGet, "/guilds/"+url.PathEscape(guildID), "application/json", "Bot "+d.BotToken, nil)
	if err != nil {
		return emoji.GuildEmojis{}, err
	}
	var guild struct {
		BoostLevel *int `json:"premium_tier"`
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
	if json.Unmarshal(data, &guild) != nil || guild.BoostLevel == nil || guild.Emojis == nil || guild.Roles == nil {
		return emoji.GuildEmojis{}, &emoji.DiscordError{Uncertain: true}
	}
	subscriptionRoles := make(map[string]bool)
	for _, role := range guild.Roles {
		if role.Tags.SubscriptionListingID != "" {
			subscriptionRoles[role.ID] = true
		}
	}
	result := emoji.GuildEmojis{BoostLevel: *guild.BoostLevel}
	for _, item := range guild.Emojis {
		if item.ID == "" || item.Name == "" {
			return emoji.GuildEmojis{}, &emoji.DiscordError{Uncertain: true}
		}
		separate := item.Managed || slicesContainRole(item.Roles, subscriptionRoles)
		result.Emojis = append(result.Emojis, emoji.GuildEmoji{Emoji: item.Emoji, Animated: item.Animated, SeparateSlots: separate})
	}
	return result, nil
}

func slicesContainRole(roles []string, subscriptionRoles map[string]bool) bool {
	for _, role := range roles {
		if subscriptionRoles[role] {
			return true
		}
	}
	return false
}
