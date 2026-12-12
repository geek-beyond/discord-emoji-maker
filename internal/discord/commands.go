package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"reflect"

	discordtypes "github.com/disgoorg/disgo/discord"
)

// Command includes only fields owned by this application's command definition.
type Command struct {
	Type             int             `json:"type"`
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	Options          []CommandOption `json:"options"`
	Permissions      *string         `json:"default_member_permissions"`
	IntegrationTypes []int           `json:"integration_types"`
	Contexts         []int           `json:"contexts"`
	NSFW             bool            `json:"nsfw"`
}

type CommandOption struct {
	Type        int             `json:"type"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Options     []CommandOption `json:"options,omitempty"`
	Required    bool            `json:"required,omitempty"`
}

func EmojiCommand() Command {
	return Command{Type: int(discordtypes.ApplicationCommandTypeSlash), Name: "emoji", Description: "サーバー絵文字を作成・閲覧・削除します", IntegrationTypes: []int{int(discordtypes.ApplicationIntegrationTypeGuildInstall)}, Contexts: []int{int(discordtypes.InteractionContextTypeGuild)}, Options: []CommandOption{
		{Type: int(discordtypes.ApplicationCommandOptionTypeSubCommand), Name: "new", Description: "テキストからサーバー絵文字を作成します"},
		{Type: int(discordtypes.ApplicationCommandOptionTypeSubCommand), Name: "list", Description: "サーバーの静止画絵文字を一覧表示します"},
		{Type: int(discordtypes.ApplicationCommandOptionTypeSubCommand), Name: "delete", Description: "サーバーの静止画絵文字を削除します", Options: []CommandOption{
			{Type: int(discordtypes.ApplicationCommandOptionTypeString), Name: "target", Description: "削除する絵文字名（例：test または :test:）", Required: true},
		}},
		{Type: int(discordtypes.ApplicationCommandOptionTypeSubCommand), Name: "help", Description: "絵文字Botの使い方を表示します"},
	}}
}

// SyncCommands upserts only /emoji; unrelated application commands are preserved.
func (d Client) SyncCommands(ctx context.Context, applicationID string) error {
	if applicationID == "" || d.BotToken == "" {
		return errors.New("command sync credentials unavailable")
	}
	path := "/applications/" + url.PathEscape(applicationID) + "/commands"
	data, err := d.callAPI(ctx, "GET", path, "application/json", "Bot "+d.BotToken, nil)
	if err != nil {
		return err
	}
	var commands []Command
	if err := json.Unmarshal(data, &commands); err != nil {
		return errors.New("invalid command list")
	}
	desired := EmojiCommand()
	for _, command := range commands {
		for i := range command.Options {
			if len(command.Options[i].Options) == 0 {
				command.Options[i].Options = nil
			}
		}
		if command.Name == desired.Name && command.Type == desired.Type && reflect.DeepEqual(command, desired) {
			log.Print("command synchronization completed: definition unchanged")
			return nil
		}
	}
	body, err := json.Marshal(desired)
	if err != nil {
		return err
	}
	_, err = d.callAPI(ctx, "POST", path, "application/json", "Bot "+d.BotToken, bytes.NewReader(body))
	if err == nil {
		log.Print("command synchronization completed: definition updated")
	}
	return err
}
