package renderer

import (
	"bytes"
	"image/png"
	"os"
	"testing"

	"github.com/geek-beyond/discord-emoji-maker/internal/bot"
)

func TestRender(t *testing.T) {
	data, err := os.ReadFile("../../assets/NotoSansJP-Bold.otf")
	if err != nil {
		t.Fatal(err)
	}
	r, err := New(data)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, text string }{
		{"Japanese", "了解"},
		{"ASCII", "Hello123"},
		{"maximum three lines", "あいうえおかきくけこ\nさしすせそたちつてと\nなにぬねのはひふへほ"},
		{"accented glyphs", "が\nÉ"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text := tc.text
			for _, style := range []struct{ name, color string }{{"white outline", "#ffffff"}, {"no outline", ""}} {
				t.Run(style.name, func(t *testing.T) {
					outline := style.color
					s := bot.Session{Text: text, Name: "test", Color: "#ff0000", Outline: outline}
					out, err := r.Render(s)
					if err != nil {
						t.Fatal(err)
					}
					if len(out) > 256*1024 {
						t.Fatal("oversized")
					}
					img, err := png.Decode(bytes.NewReader(out))
					if err != nil {
						t.Fatal(err)
					}
					if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
						t.Fatal(img.Bounds())
					}
					seenRed := false
					for y := 0; y < 128; y++ {
						for x := 0; x < 128; x++ {
							red, green, blue, alpha := img.At(x, y).RGBA()
							if alpha != 0 && (x < 3 || x > 124 || y < 3 || y > 124) {
								t.Fatalf("clipped padding %q at %d,%d", text, x, y)
							}
							seenRed = seenRed || (red == 65535 && green == 0 && blue == 0 && alpha == 65535)
						}
					}
					if !seenRed {
						t.Fatalf("foreground color missing: %q", text)
					}
				})
			}
		})
	}
	if _, err := r.Render(bot.Session{Text: "\U0010ffff", Name: "test", Color: "#111111"}); err == nil {
		t.Fatal("missing glyph accepted")
	}
}
