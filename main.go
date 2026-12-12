//go:build js && wasm

package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"syscall/js"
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
	"github.com/syumai/workers-go/cloudflare/queues"
)

// lazyRenderer parses the font on the first render request.
type lazyRenderer struct {
	engine *renderer.Renderer
}

func (r *lazyRenderer) Render(s emoji.Session) ([]byte, error) {
	if r.engine == nil {
		engine, err := renderer.Default()
		if err != nil {
			return nil, err
		}
		r.engine = engine
	}
	return r.engine.Render(s)
}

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
	apiURL := cloudflare.Getenv("DISCORD_API_BASE_URL")
	if apiURL == "" {
		apiURL = "https://discord.com/api/v10"
	}
	discordClient := discord.Client{Client: client, BaseURL: apiURL, BotToken: cloudflare.Getenv("DISCORD_BOT_TOKEN")}
	queues.ConsumeNonBlock(func(batch *queues.MessageBatch) error {
		for _, message := range batch.Messages {
			body := js.Global().Get("JSON").Call("stringify", message.Body).String()
			if err := discordClient.SyncBuildEvent(context.Background(), []byte(body), cloudflare.Getenv("DISCORD_APPLICATION_ID")); err != nil {
				log.Print("command synchronization failed; retrying queue message")
				message.Retry(queues.WithRetryDelay(time.Minute))
			} else {
				message.Ack()
			}
		}
		return nil
	})
	cron.ScheduleTaskNonBlock(store.Purge)
	workers.ServeNonBlock(&bot.Handler{
		ApplicationID: cloudflare.Getenv("DISCORD_APPLICATION_ID"),
		PublicKey:     cloudflare.Getenv("DISCORD_PUBLIC_KEY"),
		Store:         store,
		Discord:       discordClient,
		Renderer:      &lazyRenderer{},
		Background:    cloudflare.WaitUntil,
	})
	workers.Ready()
	// Keep Go alive after the HTTP body closes so waitUntil tasks can finish.
	select {}
}
