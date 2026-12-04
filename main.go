//go:build js && wasm

package main

import (
	"database/sql"
	"log"
	"net/http"
	"time"

	"github.com/geek-beyond/discord-emoji-maker/internal/bot"
	"github.com/geek-beyond/discord-emoji-maker/internal/discord"
	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
	"github.com/geek-beyond/discord-emoji-maker/internal/renderer"
	"github.com/geek-beyond/discord-emoji-maker/internal/session"
	"github.com/syumai/workers-go"
	"github.com/syumai/workers-go/cloudflare"
	"github.com/syumai/workers-go/cloudflare/cron"
	"github.com/syumai/workers-go/cloudflare/d1"
	"github.com/syumai/workers-go/cloudflare/fetch"
)

func main() {
	log.SetFlags(0)
	connector, err := d1.OpenConnector("DB")
	if err != nil {
		log.Fatal("D1 binding unavailable")
	}
	store := session.Store{DB: sql.OpenDB(connector)}
	client := fetch.NewClient().HTTPClient(fetch.RedirectModeManual)
	client.Timeout = 12 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	// Parse the font only for requests that actually render an image.
	var engine *renderer.Renderer
	render := func(s emoji.Session) ([]byte, error) {
		if engine == nil {
			engine, err = renderer.Default()
			if err != nil {
				return nil, err
			}
		}
		return engine.Render(s)
	}
	apiURL := cloudflare.Getenv("DISCORD_API_BASE_URL")
	if apiURL == "" {
		apiURL = "https://discord.com/api/v10"
	}
	cron.ScheduleTaskNonBlock(store.Purge)
	workers.ServeNonBlock(&bot.Handler{
		ApplicationID: cloudflare.Getenv("DISCORD_APPLICATION_ID"),
		PublicKey:     cloudflare.Getenv("DISCORD_PUBLIC_KEY"),
		Store:         store,
		Discord:       discord.Client{Client: client, BaseURL: apiURL, BotToken: cloudflare.Getenv("DISCORD_BOT_TOKEN")},
		Render:        render, Background: cloudflare.WaitUntil,
	})
	workers.Ready()
	// Keep Go alive after the HTTP body closes so waitUntil tasks can finish.
	select {}
}
