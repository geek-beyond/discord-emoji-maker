package emoji

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	discordtypes "github.com/disgoorg/disgo/discord"
)

type GuildEmojiInventory struct {
	BoostLevel   discordtypes.PremiumTier
	HasMoreEmoji bool
	Emojis       []GuildEmoji
}

type GuildEmoji struct {
	Emoji
	Animated, SeparateSlots bool
}

const listPagePrefix = "emoji-list/"

func ParseListPage(i Interaction) (page int, ok bool) {
	if i.Type == int(discordtypes.InteractionTypeApplicationCommand) && i.Data.Name == "emoji" && len(i.Data.Options) == 1 {
		option := i.Data.Options[0]
		return 0, option.Type == int(discordtypes.ApplicationCommandOptionTypeSubCommand) && option.Name == "list"
	}
	if i.Type == int(discordtypes.InteractionTypeComponent) && i.Member.User.ID != "" {
		raw, found := strings.CutPrefix(i.Data.CustomID, listPagePrefix+i.Member.User.ID+"/")
		if found {
			page, err := strconv.Atoi(raw)
			return page, err == nil && page >= 0
		}
	}
	return 0, false
}

func BuildEmojiListView(guild GuildEmojiInventory, page int, ownerID string) map[string]any {
	items := make([]GuildEmoji, 0, len(guild.Emojis))
	used := 0
	for _, item := range guild.Emojis {
		if item.Animated {
			continue
		}
		items = append(items, item)
		if !item.SeparateSlots {
			used++
		}
	}
	// Discord snowflakes sort by creation time when compared numerically.
	slices.SortFunc(items, func(a, b GuildEmoji) int {
		return cmp.Or(cmp.Compare(len(a.ID), len(b.ID)), strings.Compare(a.ID, b.ID))
	})

	limit := 50
	switch guild.BoostLevel {
	case discordtypes.PremiumTier1:
		limit = 100
	case discordtypes.PremiumTier2:
		limit = 150
	case discordtypes.PremiumTier3:
		limit = 250
	}
	if guild.HasMoreEmoji {
		limit = max(limit, 200)
	}
	header := fmt.Sprintf("**静止画絵文字**\n登録数 %d ／ 通常枠の上限 %d ／ 残り %d", len(items), limit, max(0, limit-used))
	if used != len(items) {
		header += fmt.Sprintf("（通常枠 %d、別枠 %d）", used, len(items)-used)
	}
	pages := splitEmojiListPages(header, items)
	page = min(max(0, page), len(pages)-1)
	message := BuildListMessage(pages[page])
	if len(pages) > 1 {
		buildPageButton := func(label string, target int) map[string]any {
			return map[string]any{
				"type": int(discordtypes.ComponentTypeButton), "style": 2, "label": label,
				"custom_id": fmt.Sprintf("%s%s/%d", listPagePrefix, ownerID, target),
				"disabled":  target < 0 || target >= len(pages),
			}
		}
		message["components"] = append(message["components"].([]map[string]any), map[string]any{
			"type": int(discordtypes.ComponentTypeActionRow), "components": []map[string]any{
				buildPageButton("前へ", page-1),
				{"type": int(discordtypes.ComponentTypeButton), "style": 2, "label": fmt.Sprintf("%d / %d", page+1, len(pages)), "custom_id": "emoji-list-position", "disabled": true},
				buildPageButton("次へ", page+1),
			},
		})
	}
	return message
}

func splitEmojiListPages(header string, items []GuildEmoji) []string {
	const maxTextDisplayLength = 4000
	if len(items) == 0 {
		return []string{header + "\n\n静止画絵文字はまだありません。"}
	}
	prefix := header + "\n\n"
	prefixLength := utf8.RuneCountInString(prefix)
	var pages []string
	var content strings.Builder
	content.WriteString(prefix)
	length := prefixLength
	for _, item := range items {
		markup := "<:" + item.Name + ":" + item.ID + ">"
		if length > prefixLength && length+1+len(markup) > maxTextDisplayLength {
			pages = append(pages, content.String())
			content.Reset()
			content.WriteString(prefix)
			length = prefixLength
		}
		if length > prefixLength {
			content.WriteByte(' ')
			length++
		}
		content.WriteString(markup)
		length += len(markup)
	}
	return append(pages, content.String())
}

func BuildListMessage(text string) map[string]any {
	return map[string]any{
		"flags":      int(discordtypes.MessageFlagIsComponentsV2),
		"components": []map[string]any{{"type": int(discordtypes.ComponentTypeTextDisplay), "content": text}},
	}
}
