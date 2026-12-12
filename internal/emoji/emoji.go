package emoji

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	discordtypes "github.com/disgoorg/disgo/discord"
)

type Component struct {
	Type       int         `json:"type"`
	CustomID   string      `json:"custom_id"`
	Value      string      `json:"value"`
	Values     []string    `json:"values"`
	Components []Component `json:"components"`
	Component  *Component  `json:"component"`
}
type CommandOption struct {
	Name    string          `json:"name"`
	Type    int             `json:"type"`
	Value   string          `json:"value"`
	Options []CommandOption `json:"options"`
}
type Interaction struct {
	ApplicationID  string `json:"application_id"`
	Token          string `json:"token"`
	ID             string `json:"id"`
	Type           int    `json:"type"`
	GuildID        string `json:"guild_id"`
	AppPermissions string `json:"app_permissions"`
	Member         struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		Permissions string `json:"permissions"`
	} `json:"member"`
	Data struct {
		Name       string          `json:"name"`
		CustomID   string          `json:"custom_id"`
		Values     []string        `json:"values"`
		Components []Component     `json:"components"`
		Options    []CommandOption `json:"options"`
	} `json:"data"`
}
type Session struct {
	DeleteEmojiID string `json:"deleteEmojiId,omitempty"`
	ID            string `json:"id"`
	GuildID       string `json:"guildId"`
	OwnerID       string `json:"ownerId"`
	Revision      int    `json:"revision"`
	State         string `json:"state"`
	Expires       int64  `json:"expires"`
	Text          string `json:"text"`
	Name          string `json:"name"`
	Color         string `json:"color"`
	Outline       string `json:"outline"`
}
type Result struct {
	Response         map[string]any `json:"response"`
	Action           string         `json:"action,omitempty"`
	Session          *Session       `json:"session,omitempty"`
	ExpectedRevision int            `json:"expectedRevision"`
}
type PaletteColor struct{ Name, Hex, Emoji string }

var Palette = []PaletteColor{{"白", "#ffffff", "⬜"}, {"黒", "#111111", "⬛"}, {"赤", "#ef4444", "🟥"}, {"橙", "#f97316", "🟧"}, {"黄", "#facc15", "🟨"}, {"緑", "#22c55e", "🟩"}, {"水色", "#38bdf8", "🩵"}, {"青", "#3b82f6", "🟦"}, {"紫", "#a855f7", "🟪"}, {"桃", "#ec4899", "🩷"}}
var emojiName = regexp.MustCompile(`^[A-Za-z0-9_]{2,32}$`)
var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

const helpText = "`/emoji list` でサーバーの静止画絵文字を一覧表示できます。\n" +
	"`/emoji delete` でメンションまたはIDを指定し、確認画面から静止画絵文字を削除できます。利用者とBotに絵文字の管理権限が必要です。\n\n" +
	"**絵文字の作り方**\n" +
	"1. サーバー内で `/emoji new` を実行します。\n" +
	"2. テキストと絵文字名を入力して送信します。\n" +
	"3. プレビューで文字色・縁色を選び、**サーバーに登録**を押します。縁色は「縁なし」も選べます。\n" +
	"**編集**でテキストと絵文字名を変更でき、**キャンセル**で作成を中止できます。\n\n" +
	"**入力のルール**\n" +
	"テキストは改行を除いて30文字・最大3行、絵文字名は英数字・アンダースコアの2〜32文字です。\n" +
	"2文字ずつ改行すれば、4文字を2行で配置できます。\n```\n了解\nです\n```\n" +
	"プレビューは本人だけに表示され、操作期限は30分です。\n" +
	"登録には利用者とBotの絵文字作成権限が必要です。`/emoji new` が見つからない場合は、権限とサーバー設定の連携サービスを確認してください。"

func Verify(body []byte, publicKey, signature, timestamp string, now int64) bool {
	key, e1 := hex.DecodeString(publicKey)
	sig, e2 := hex.DecodeString(signature)
	t, e3 := strconv.ParseInt(timestamp, 10, 64)
	if e1 != nil || e2 != nil || e3 != nil || len(key) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize || t < now-300 || t > now+300 {
		return false
	}
	message := append([]byte(timestamp), body...)
	return ed25519.Verify(key, message, sig)
}
func CanCreate(permissions string) bool {
	p, err := strconv.ParseUint(permissions, 10, 64)
	return err == nil && p&((1<<3)|(1<<30)|(1<<43)) != 0
}
func Validate(s Session) error {
	if !emojiName.MatchString(s.Name) {
		return errors.New("絵文字名は英数字・アンダースコアの2〜32文字にしてください。")
	}
	if strings.TrimSpace(s.Text) == "" || utf8.RuneCountInString(strings.ReplaceAll(s.Text, "\n", "")) > 30 || len(strings.Split(s.Text, "\n")) > 3 {
		return errors.New("テキストは空欄にせず、合計30文字・最大3行にしてください。")
	}
	for line := range strings.SplitSeq(s.Text, "\n") {
		if strings.TrimSpace(line) == "" {
			return errors.New("空の行は使えません。")
		}
	}
	for _, r := range s.Text {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			return errors.New("制御文字や不可視の書式文字は使えません。")
		}
	}
	if !hexColor.MatchString(s.Color) || (s.Outline != "" && !hexColor.MatchString(s.Outline)) {
		return errors.New("色は #RRGGBB で指定してください。縁色の空欄は縁なしになります。")
	}
	return nil
}
func reply(message string) Result {
	return Result{Response: map[string]any{"type": int(discordtypes.InteractionResponseTypeCreateMessage), "data": map[string]any{"content": message, "flags": int(discordtypes.MessageFlagEphemeral), "allowed_mentions": map[string]any{"parse": []string{}}}}}
}
func inputs(components []Component) map[string]string {
	values := map[string]string{}
	var walk func([]Component)
	walk = func(cs []Component) {
		for _, c := range cs {
			if c.CustomID != "" {
				values[c.CustomID] = c.Value
			}
			walk(c.Components)
			if c.Component != nil {
				walk([]Component{*c.Component})
			}
		}
	}
	walk(components)
	return values
}
func label(title, id, value string, style, max int, required bool) map[string]any {
	return map[string]any{"type": int(discordtypes.ComponentTypeLabel), "label": title, "component": map[string]any{"type": int(discordtypes.ComponentTypeTextInput), "custom_id": id, "style": style, "value": value, "required": required, "max_length": max}}
}
func Modal(s Session, id string) map[string]any {
	fields := []map[string]any{
		label("テキスト（30文字・最大3行）", "text", s.Text, 2, 32, true),
		label("絵文字名（英数字・アンダースコア）", "name", s.Name, 1, 32, true),
	}
	return map[string]any{"type": int(discordtypes.InteractionResponseTypeModal), "data": map[string]any{"title": "絵文字を編集", "custom_id": id, "components": fields}}
}

func applyInputs(s *Session, components []Component) {
	v := inputs(components)
	s.Text = strings.ReplaceAll(v["text"], "\r\n", "\n")
	s.Name = v["name"]
}

func ID(action string, s Session) string { return fmt.Sprintf("%s:%s:%d", action, s.ID, s.Revision) }
func ParseID(id string) (string, string, int, error) {
	parts := strings.Split(id, ":")
	if len(parts) != 3 {
		return "", "", 0, errors.New("invalid custom id")
	}
	version, err := strconv.Atoi(parts[2])
	if err != nil || version < 0 || len(parts[1]) > 32 {
		return "", "", 0, errors.New("invalid revision")
	}
	return parts[0], parts[1], version, nil
}
func View(s Session) map[string]any {
	buttons := []map[string]any{}
	for _, b := range []struct {
		action, title string
		style         int
	}{{"edit", "編集", 2}, {"register", "サーバーに登録", 3}, {"cancel", "キャンセル", 4}} {
		buttons = append(buttons, map[string]any{"type": int(discordtypes.ComponentTypeButton), "style": b.style, "label": b.title, "custom_id": ID(b.action, s)})
	}
	rows := []map[string]any{}
	for _, kind := range []string{"color", "outline"} {
		current := s.Color
		title := "文字色"
		if kind == "outline" {
			current = s.Outline
			title = "縁色"
		}
		options := []map[string]any{}
		if kind == "outline" {
			options = append(options, map[string]any{"label": "縁なし", "value": "none", "default": current == ""})
		}
		for _, p := range Palette {
			options = append(options, map[string]any{"label": p.Name, "value": p.Hex, "emoji": map[string]string{"name": p.Emoji}, "default": current == p.Hex})
		}
		rows = append(rows, map[string]any{"type": int(discordtypes.ComponentTypeActionRow), "components": []map[string]any{{"type": int(discordtypes.ComponentTypeStringSelectMenu), "custom_id": ID(kind, s), "placeholder": title + "を選択", "min_values": 1, "max_values": 1, "options": options}}})
	}
	rows = append(rows, map[string]any{"type": int(discordtypes.ComponentTypeActionRow), "components": buttons})
	outline := s.Outline
	if outline == "" {
		outline = "なし"
	}
	return map[string]any{"content": fmt.Sprintf("`:%s:`　文字色 %s ／ 縁色 %s\n30分以内に登録してください。", s.Name, s.Color, outline), "embeds": []map[string]any{{"image": map[string]string{"url": "attachment://emoji.png"}}}, "components": rows, "allowed_mentions": map[string]any{"parse": []string{}}}
}
func Handle(i Interaction, current *Session, now int64) Result {
	if i.Type == int(discordtypes.InteractionTypePing) {
		return Result{Response: map[string]any{"type": int(discordtypes.InteractionResponseTypePong)}}
	}
	if result, ok := handleDelete(i, current, now); ok {
		return result
	}
	if i.GuildID == "" {
		return reply("サーバー内で /emoji new を使ってください。")
	}
	if i.Type == int(discordtypes.InteractionTypeApplicationCommand) {
		if i.Data.Name != "emoji" || len(i.Data.Options) != 1 || i.Data.Options[0].Type != int(discordtypes.ApplicationCommandOptionTypeSubCommand) || (i.Data.Options[0].Name != "new" && i.Data.Options[0].Name != "help") {
			return reply("/emoji new で絵文字を作成し、/emoji help で使い方を確認できます。")
		}
		if i.Data.Options[0].Name == "help" {
			return reply(helpText)
		}
	}
	if !CanCreate(i.Member.Permissions) {
		return reply("絵文字の作成・管理権限が必要です。")
	}
	if i.Type == int(discordtypes.InteractionTypeApplicationCommand) {
		return Result{Response: Modal(Session{}, "create")}
	}
	if i.Type == int(discordtypes.InteractionTypeModalSubmit) && i.Data.CustomID == "create" {
		s := Session{ID: i.ID, GuildID: i.GuildID, OwnerID: i.Member.User.ID, State: "rendering", Expires: now + 1800, Color: "#111111", Outline: "#ffffff"}
		applyInputs(&s, i.Data.Components)
		if err := Validate(s); err != nil {
			return reply(err.Error())
		}
		return Result{Response: map[string]any{"type": int(discordtypes.InteractionResponseTypeDeferredCreateMessage), "data": map[string]any{"flags": int(discordtypes.MessageFlagEphemeral)}}, Action: "render", Session: &s, ExpectedRevision: -1}
	}
	action, id, revision, err := ParseID(i.Data.CustomID)
	if err != nil || current == nil || current.ID != id || current.DeleteEmojiID != "" {
		return reply("作成画面が見つかりません。/emoji new で開き直してください。")
	}
	s := *current
	if s.GuildID != i.GuildID || s.OwnerID != i.Member.User.ID {
		return reply("この作成画面は操作できません。")
	}
	if now >= s.Expires {
		return reply("作成画面の有効期限が切れました。/emoji new で開き直してください。")
	}
	if s.Revision != revision || s.State != "ready" {
		return reply("古い操作、または処理中の操作です。最新のプレビューを確認してください。")
	}
	if i.Type == int(discordtypes.InteractionTypeComponent) && action == "edit" {
		return Result{Response: Modal(s, ID("edit-submit", s))}
	}
	switch {
	case i.Type == int(discordtypes.InteractionTypeComponent) && action == "cancel":
		s.State = "cancelled"
	case i.Type == int(discordtypes.InteractionTypeComponent) && action == "register":
		if !CanCreate(i.AppPermissions) {
			return reply("Botに絵文字の作成権限がありません。")
		}
		s.State = "registering"
	case i.Type == int(discordtypes.InteractionTypeComponent) && (action == "color" || action == "outline"):
		if len(i.Data.Values) != 1 {
			return reply("色を1つ選んでください。")
		}
		value := i.Data.Values[0]
		valid := action == "outline" && value == "none"
		for _, p := range Palette {
			valid = valid || value == p.Hex
		}
		if !valid {
			return reply("無効なパレットの値です。")
		}
		if action == "color" {
			s.Color = value
		} else {
			s.Outline = value
			if value == "none" {
				s.Outline = ""
			}
		}
		s.State = "rendering"
	case i.Type == int(discordtypes.InteractionTypeModalSubmit) && action == "edit-submit":
		applyInputs(&s, i.Data.Components)
		s.State = "rendering"
	default:
		return reply("対応していない操作です。")
	}
	if err := Validate(s); err != nil {
		return reply(err.Error())
	}
	s.Revision++
	effect := map[string]string{"rendering": "render", "registering": "register", "cancelled": "cancel"}[s.State]
	return Result{Response: map[string]any{"type": int(discordtypes.InteractionResponseTypeDeferredUpdateMessage)}, Action: effect, Session: &s, ExpectedRevision: revision}
}
func DecodeInteraction(data string) (Interaction, error) {
	var i Interaction
	err := json.Unmarshal([]byte(data), &i)
	return i, err
}
