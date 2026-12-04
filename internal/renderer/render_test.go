package renderer

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
)

func newTestRenderer(t *testing.T) *Renderer {
	t.Helper()
	r, err := New(fontData)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRender(t *testing.T) {
	r := newTestRenderer(t)
	out, err := r.Render(emoji.Session{Text: "了解\nOK", Name: "test", Color: "#ff0000", Outline: "#ffffff"})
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
	if img.Bounds() != image.Rect(0, 0, 128, 128) {
		t.Fatal(img.Bounds())
	}
}

func TestRenderRejectsInvalidInput(t *testing.T) {
	r := newTestRenderer(t)
	for _, tc := range []struct{ name, text string }{
		{"empty text", ""},
		{"unsupported glyph", "\U0010ffff"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := r.Render(emoji.Session{Text: tc.text, Name: "test", Color: "#111111"}); err == nil {
				t.Fatal("invalid input accepted")
			}
		})
	}
}

func Test_validateGlyphs(t *testing.T) {
	r := newTestRenderer(t)
	for _, tc := range []struct {
		name, text string
		wantError  bool
	}{
		{"Japanese", "了解", false},
		{"ASCII", "Hello123", false},
		{"newlines and accents", "が\nÉ", false},
		{"unsupported glyph", "\U0010ffff", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := r.validateGlyphs(tc.text); (err != nil) != tc.wantError {
				t.Fatalf("validateGlyphs() = %v, want error=%v", err, tc.wantError)
			}
		})
	}
}

func Test_drawTextMask(t *testing.T) {
	r := newTestRenderer(t)
	for _, tc := range []struct{ name, text string }{
		{"Japanese", "了解"},
		{"ASCII", "Hello123"},
		{"maximum three lines", "あいうえおかきくけこ\nさしすせそたちつてと\nなにぬねのはひふへほ"},
		{"accented glyphs", "が\nÉ"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, err := r.fitText(tc.text)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = a.face.Close() }()
			if !a.fits {
				t.Fatal("text does not fit")
			}
			mask := drawTextMask(a)
			if mask.Bounds() != image.Rect(0, 0, 128, 128) {
				t.Fatal(mask.Bounds())
			}
			seenText := false
			for y := range 128 {
				for x := range 128 {
					alpha := mask.AlphaAt(x, y).A
					if alpha != 0 && (x < 5 || x > 122 || y < 5 || y > 122) {
						t.Fatalf("clipped padding at %d,%d", x, y)
					}
					seenText = seenText || alpha != 0
				}
			}
			if !seenText {
				t.Fatal("text mask is empty")
			}
		})
	}
}

func Test_colorizeMask(t *testing.T) {
	mask := image.NewAlpha(image.Rect(0, 0, 128, 128))
	mask.SetAlpha(64, 64, color.Alpha{A: 255})
	for _, tc := range []struct {
		name, outline string
		wantOutline   color.NRGBA
	}{
		{"white outline", "#ffffff", color.NRGBA{R: 255, G: 255, B: 255, A: 255}},
		{"no outline", "", color.NRGBA{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := colorizeMask(mask, "#ff0000", tc.outline)
			for _, pixel := range []struct {
				name string
				x, y int
				want color.NRGBA
			}{
				{"foreground", 64, 64, color.NRGBA{R: 255, A: 255}},
				{"outline", 66, 64, tc.wantOutline},
				{"background", 0, 0, color.NRGBA{}},
			} {
				if got := img.NRGBAAt(pixel.x, pixel.y); got != pixel.want {
					t.Errorf("%s = %v, want %v", pixel.name, got, pixel.want)
				}
			}
		})
	}
}

func Test_drawOutlineMask(t *testing.T) {
	mask := image.NewAlpha(image.Rect(0, 0, 128, 128))
	mask.SetAlpha(0, 0, color.Alpha{A: 128})
	outline := drawOutlineMask(mask)
	for _, tc := range []struct {
		name string
		x, y int
		want uint8
	}{
		{"center at image edge", 0, 0, 128},
		{"radius", 2, 0, 128},
		{"diagonal inside radius", 1, 1, 128},
		{"diagonal outside radius", 2, 2, 0},
		{"outside radius", 3, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := outline.AlphaAt(tc.x, tc.y).A; got != tc.want {
				t.Fatalf("alpha = %d, want %d", got, tc.want)
			}
		})
	}
}
