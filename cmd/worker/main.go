//go:build js && wasm

package main

import (
	"encoding/json"
	"syscall/js"

	"github.com/geek-beyond/discord-emoji-maker/internal/bot"
	"github.com/geek-beyond/discord-emoji-maker/internal/renderer"
)

var engine *renderer.Renderer
var callbacks []js.Func

func encode(value any) string { data, _ := json.Marshal(value); return string(data) }
func main() {
	functions := map[string]func(js.Value, []js.Value) any{
		"emojiVerify": func(_ js.Value, a []js.Value) any {
			return bot.Verify([]byte(a[0].String()), a[1].String(), a[2].String(), a[3].String(), int64(a[4].Float()))
		},
		"emojiHandle": func(_ js.Value, a []js.Value) any {
			interaction, err := bot.DecodeInteraction(a[0].String())
			if err != nil {
				return encode(map[string]any{"error": "invalid interaction"})
			}
			var session *bot.Session
			if a[1].String() != "" {
				session = &bot.Session{}
				if err := json.Unmarshal([]byte(a[1].String()), session); err != nil {
					return encode(map[string]any{"error": "invalid session"})
				}
			}
			return encode(bot.Handle(interaction, session, int64(a[2].Float())))
		},
		"emojiView": func(_ js.Value, a []js.Value) any {
			var session bot.Session
			if err := json.Unmarshal([]byte(a[0].String()), &session); err != nil {
				return "{}"
			}
			return encode(bot.View(session))
		},
		"emojiRender": func(_ js.Value, a []js.Value) any {
			var session bot.Session
			if err := json.Unmarshal([]byte(a[0].String()), &session); err != nil {
				return "入力を読み込めません。"
			}
			if engine == nil {
				data := make([]byte, a[1].Length())
				js.CopyBytesToGo(data, a[1])
				var err error
				engine, err = renderer.New(data)
				if err != nil {
					return "フォントを読み込めません。"
				}
			}
			png, err := engine.Render(session)
			if err != nil {
				return err.Error()
			}
			out := js.Global().Get("Uint8Array").New(len(png))
			js.CopyBytesToJS(out, png)
			return out
		},
	}
	for name, fn := range functions {
		cb := js.FuncOf(fn)
		callbacks = append(callbacks, cb)
		js.Global().Set(name, cb)
	}
	select {}
}
