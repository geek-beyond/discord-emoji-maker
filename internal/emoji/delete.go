package emoji

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	discordtypes "github.com/disgoorg/disgo/discord"
)

var deleteTarget = regexp.MustCompile(`^(?:([1-9][0-9]{0,19})|<:[A-Za-z0-9_]{2,32}:([1-9][0-9]{0,19})>)$`)

func canManage(permissions string) bool {
	p, err := strconv.ParseUint(permissions, 10, 64)
	return err == nil && p&uint64(discordtypes.PermissionAdministrator|discordtypes.PermissionManageGuildExpressions) != 0
}

func handleDelete(i Interaction, current *Session, now int64) (Result, bool) {
	if i.Type == int(discordtypes.InteractionTypeApplicationCommand) && i.Data.Name == "emoji" &&
		len(i.Data.Options) == 1 && i.Data.Options[0].Name == "delete" &&
		i.Data.Options[0].Type == int(discordtypes.ApplicationCommandOptionTypeSubCommand) {
		if failure := deletePermissionFailure(i); failure != "" {
			return reply(failure), true
		}
		options := i.Data.Options[0].Options
		if len(options) != 1 || options[0].Name != "target" || options[0].Type != int(discordtypes.ApplicationCommandOptionTypeString) {
			return reply("削除する絵文字のメンションまたはIDを指定してください。"), true
		}
		match := deleteTarget.FindStringSubmatch(strings.TrimSpace(options[0].Value))
		if match == nil {
			return reply("静止画のカスタム絵文字のメンションまたはIDを指定してください。"), true
		}
		id := match[1] + match[2]
		if _, err := strconv.ParseUint(id, 10, 64); err != nil {
			return reply("有効な絵文字IDを指定してください。"), true
		}
		s := Session{ID: i.ID, GuildID: i.GuildID, OwnerID: i.Member.User.ID, DeleteEmojiID: id, State: "finding", Expires: now + 300}
		return Result{
			Response: map[string]any{"type": int(discordtypes.InteractionResponseTypeDeferredCreateMessage), "data": map[string]any{"flags": int(discordtypes.MessageFlagEphemeral)}},
			Action:   "find-delete-target", Session: &s, ExpectedRevision: -1,
		}, true
	}
	action, id, revision, err := ParseID(i.Data.CustomID)
	if i.Type != int(discordtypes.InteractionTypeComponent) || err != nil || (action != "delete-confirm" && action != "delete-cancel") {
		return Result{}, false
	}
	if current == nil || current.ID != id || current.DeleteEmojiID == "" {
		return reply("削除画面が見つかりません。/emoji delete で開き直してください。"), true
	}
	s := *current
	if s.GuildID != i.GuildID || s.OwnerID != i.Member.User.ID {
		return reply("この削除画面は操作できません。"), true
	}
	if now >= s.Expires || s.Revision != revision || s.State != "ready" {
		return reply("期限切れ、または処理済みの操作です。最新の画面を確認してください。"), true
	}
	s.State = "cancelled"
	if action == "delete-confirm" {
		if failure := deletePermissionFailure(i); failure != "" {
			return reply(failure), true
		}
		s.State = "deleting"
	}
	s.Revision++
	return Result{
		Response: map[string]any{"type": int(discordtypes.InteractionResponseTypeDeferredUpdateMessage)},
		Action:   action, Session: &s, ExpectedRevision: revision,
	}, true
}

func deletePermissionFailure(i Interaction) string {
	switch {
	case i.GuildID == "" || i.Member.User.ID == "":
		return "サーバー内で /emoji delete を使ってください。"
	case !canManage(i.Member.Permissions):
		return "絵文字の管理権限が必要です。"
	case !canManage(i.AppPermissions):
		return "Botに絵文字の管理権限がありません。"
	}
	return ""
}

func DeleteTargetFound(s Session, inventory GuildEmojiInventory, failure error) Completion {
	s.State = "failed"
	if failure != nil {
		return Completion{Session: s, Response: Message("削除対象を確認できませんでした。時間をおいて /emoji delete を実行してください。")}
	}
	for _, item := range inventory.Emojis {
		if item.ID != s.DeleteEmojiID {
			continue
		}
		if item.Animated || item.SeparateSlots {
			return Completion{Session: s, Response: Message("削除できるのは通常枠の静止画絵文字です。")}
		}
		s.State = "ready"
		s.Name = item.Name
		message := Message(fmt.Sprintf("<:%s:%s> （`:%s:`）を削除しますか？ 削除は取り消せません。5分以内に確認してください。", s.Name, item.ID, s.Name))
		message["components"] = []map[string]any{{
			"type": int(discordtypes.ComponentTypeActionRow), "components": []map[string]any{
				{"type": int(discordtypes.ComponentTypeButton), "style": int(discordtypes.ButtonStyleDanger), "label": "削除する", "custom_id": ID("delete-confirm", s)},
				{"type": int(discordtypes.ComponentTypeButton), "style": int(discordtypes.ButtonStyleSecondary), "label": "キャンセル", "custom_id": ID("delete-cancel", s)},
			},
		}}
		return Completion{Session: s, Response: message}
	}
	return Completion{Session: s, Response: Message("このサーバーに指定の絵文字が見つかりませんでした。")}
}

func DeletionCompleted(s Session, failure error) Completion {
	s.State = "deleted"
	if failure == nil {
		return Completion{Session: s, Response: Message(fmt.Sprintf("`:%s:` を削除しました。", s.Name))}
	}
	s.State = "failed"
	content := "削除できませんでした。サーバーの設定を確認してください。"
	var apiError *DiscordError
	switch {
	case !errors.As(failure, &apiError) || apiError.Uncertain:
		s.State = "unknown"
		content = "削除結果を確認できませんでした。/emoji list で現在の一覧を確認してください。"
	case apiError.Status == http.StatusNotFound && apiError.Code == 10014:
		content = "指定の絵文字はすでに存在しません。"
	case apiError.Status == http.StatusForbidden:
		content = "Botの絵文字管理権限を確認してください。"
	case apiError.Status == http.StatusTooManyRequests:
		content = "Discordの削除制限に達しました。しばらく待ってから /emoji delete を実行してください。"
	}
	return Completion{Session: s, Response: Message(content)}
}
