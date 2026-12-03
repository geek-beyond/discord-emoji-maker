package renderer

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strconv"
	"strings"

	"github.com/geek-beyond/discord-emoji-maker/internal/bot"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

type Renderer struct{ font *opentype.Font }

func New(data []byte) (*Renderer, error) {
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}
	return &Renderer{font: f}, nil
}
func rgba(hex string) color.NRGBA {
	n, _ := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	return color.NRGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}
}

type line struct {
	text     string
	bounds   fixed.Rectangle26_6
	baseline fixed.Int26_6
}
type arrangement struct {
	face       font.Face
	lines      []line
	minY, maxY fixed.Int26_6
	fits       bool
}

func (r *Renderer) arrange(text string, size int) (arrangement, error) {
	face, err := opentype.NewFace(r.font, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return arrangement{}, err
	}
	a := arrangement{face: face, fits: true}
	first := true
	for i, text := range strings.Split(text, "\n") {
		bounds, _ := font.BoundString(face, text)
		baseline := fixed.I(i * size)
		if bounds.Max.X-bounds.Min.X > fixed.I(116) {
			a.fits = false
		}
		if first || bounds.Min.Y+baseline < a.minY {
			a.minY = bounds.Min.Y + baseline
		}
		if first || bounds.Max.Y+baseline > a.maxY {
			a.maxY = bounds.Max.Y + baseline
		}
		first = false
		a.lines = append(a.lines, line{text, bounds, baseline})
	}
	if a.maxY-a.minY > fixed.I(116) {
		a.fits = false
	}
	return a, nil
}
func (r *Renderer) Render(s bot.Session) ([]byte, error) {
	if err := bot.Validate(s); err != nil {
		return nil, err
	}
	var buffer sfnt.Buffer
	for _, c := range s.Text {
		if c == '\n' {
			continue
		}
		index, err := r.font.GlyphIndex(&buffer, c)
		if err != nil || index == 0 {
			return nil, fmt.Errorf("文字 %q はこのフォントに対応していません。", c)
		}
	}
	low, high := 1, 160
	for low < high {
		mid := (low + high + 1) / 2
		a, err := r.arrange(s.Text, mid)
		if err != nil {
			return nil, err
		}
		fits := a.fits
		a.face.Close()
		if fits {
			low = mid
		} else {
			high = mid - 1
		}
	}
	a, err := r.arrange(s.Text, low)
	if err != nil {
		return nil, err
	}
	defer a.face.Close()
	mask := image.NewAlpha(image.Rect(0, 0, 128, 128))
	d := font.Drawer{Dst: mask, Src: image.White, Face: a.face}
	offsetY := (fixed.I(128)-(a.maxY-a.minY))/2 - a.minY
	for _, l := range a.lines {
		d.Dot = fixed.Point26_6{X: (fixed.I(128)-(l.bounds.Max.X-l.bounds.Min.X))/2 - l.bounds.Min.X, Y: offsetY + l.baseline}
		d.DrawString(l.text)
	}
	dst := image.NewNRGBA(mask.Bounds())
	if s.Outline != "" {
		outline := image.NewAlpha(mask.Bounds())
		for y := 0; y < 128; y++ {
			for x := 0; x < 128; x++ {
				var alpha uint8
				for dy := -2; dy <= 2; dy++ {
					for dx := -2; dx <= 2; dx++ {
						if dx*dx+dy*dy > 4 {
							continue
						}
						value := mask.AlphaAt(x+dx, y+dy).A
						if value > alpha {
							alpha = value
						}
					}
				}
				outline.SetAlpha(x, y, color.Alpha{A: alpha})
			}
		}
		draw.DrawMask(dst, dst.Bounds(), image.NewUniform(rgba(s.Outline)), image.Point{}, outline, image.Point{}, draw.Over)
	}
	draw.DrawMask(dst, dst.Bounds(), image.NewUniform(rgba(s.Color)), image.Point{}, mask, image.Point{}, draw.Over)
	var out bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&out, dst); err != nil {
		return nil, err
	}
	if out.Len() > 256*1024 {
		return nil, errors.New("画像が256KiBを超えています。")
	}
	return out.Bytes(), nil
}
