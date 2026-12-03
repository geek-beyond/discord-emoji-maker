//go:build !js

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"time"
)

var snowflake = regexp.MustCompile(`^\d{16,22}$`)

func commandPath(app, guild string, global bool) (string, error) {
	if !snowflake.MatchString(app) || ((guild != "") == global) || (guild != "" && !snowflake.MatchString(guild)) {
		return "", errors.New("set DISCORD_APPLICATION_ID and specify exactly one of --guild=SERVER_ID or --global")
	}
	if guild != "" {
		return fmt.Sprintf("applications/%s/guilds/%s/commands", app, guild), nil
	}
	return fmt.Sprintf("applications/%s/commands", app), nil
}

func run() error {
	guild := flag.String("guild", "", "Register in this server")
	global := flag.Bool("global", false, "Register for all installed servers")
	flag.Parse()
	path, err := commandPath(os.Getenv("DISCORD_APPLICATION_ID"), *guild, *global)
	if err != nil {
		return err
	}
	token := os.Getenv("DISCORD_BOT_TOKEN")
	if token == "" {
		return errors.New("set DISCORD_BOT_TOKEN in the environment or temporary .dev.vars")
	}
	command := map[string]any{"name": "emoji", "description": "テキストからサーバー絵文字を作成します", "type": 1, "default_member_permissions": "8796093022208"}
	if *global {
		command["contexts"] = []int{0}
		command["integration_types"] = []int{0}
	}
	body, err := json.Marshal(command)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://discord.com/api/v10/"+path, bytes.NewReader(body))
	if err != nil {
		return errors.New("could not prepare registration request")
	}
	request.Header.Set("Authorization", "Bot "+token)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return errors.New("Discord command registration request failed")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("Discord command registration failed (HTTP %d)", response.StatusCode)
	}
	fmt.Println("/emoji registered.")
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
