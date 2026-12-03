package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"syscall/js"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var parsed *opentype.Font
var fontBytes []byte
var callbacks []js.Func
var sink any

func loadFont(data js.Value) error {
	if parsed != nil {
		return nil
	}
	fontBytes = make([]byte, data.Length())
	js.CopyBytesToGo(fontBytes, data)
	var err error
	parsed, err = opentype.Parse(fontBytes)
	return err
}
func layout(text string) (font.Face, []string, float64, error) {
	lines := strings.Split(text, "\n")
	size := 112 / float64(len(lines))
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: 1, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, nil, 0, err
	}
	for _, line := range lines {
		w := float64(font.MeasureString(face, line)) / 64
		if w > 0 && 112/w < size {
			size = 112 / w
		}
	}
	face.Close()
	face, err = opentype.NewFace(parsed, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	return face, lines, size, err
}
func glyphs(face font.Face, lines []string, size float64) *image.Alpha {
	mask := image.NewAlpha(image.Rect(0, 0, 128, 128))
	d := font.Drawer{Dst: mask, Src: image.White, Face: face}
	for i, line := range lines {
		w := float64(font.MeasureString(face, line)) / 64
		d.Dot = fixed.Point26_6{X: fixed.Int26_6((128 - w) / 2 * 64), Y: fixed.Int26_6(((128-float64(len(lines))*size)/2 + float64(i)*size + size*.88) * 64)}
		d.DrawString(line)
	}
	return mask
}
func border(mask *image.Alpha) *image.Alpha {
	outline := image.NewAlpha(mask.Bounds())
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			var a uint8
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					if dx*dx+dy*dy > 4 {
						continue
					}
					v := mask.AlphaAt(x+dx, y+dy).A
					if v > a {
						a = v
					}
				}
			}
			outline.SetAlpha(x, y, color.Alpha{A: a})
		}
	}
	return outline
}
func composite(mask, outline *image.Alpha) *image.NRGBA {
	dst := image.NewNRGBA(mask.Bounds())
	draw.DrawMask(dst, dst.Bounds(), image.White, image.Point{}, outline, image.Point{}, draw.Over)
	draw.DrawMask(dst, dst.Bounds(), image.NewUniform(color.NRGBA{R: 17, G: 17, B: 17, A: 255}), image.Point{}, mask, image.Point{}, draw.Over)
	return dst
}
func encode(dst *image.NRGBA) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	err := enc.Encode(&buf, dst)
	return buf.Bytes(), err
}
func transfer(data []byte) js.Value {
	result := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(result, data)
	return result
}
func render(_ js.Value, args []js.Value) any {
	if err := loadFont(args[1]); err != nil {
		return err.Error()
	}
	face, lines, size, err := layout(args[0].String())
	if err != nil {
		return err.Error()
	}
	defer face.Close()
	mask := glyphs(face, lines, size)
	data, err := encode(composite(mask, border(mask)))
	if err != nil {
		return err.Error()
	}
	return transfer(data)
}

// The prerequisites run once; only the selected stage is repeated. Repeats=0
// is the matched baseline. The invocation CPU difference estimates stage cost.
func bench(_ js.Value, args []js.Value) any {
	text, stage, n := args[0].String(), args[2].String(), args[3].Int()
	if stage == "noop" {
		for i := 0; i < n; i++ {
			sink = i
		}
		return 0
	}
	if stage == "copy" {
		for i := 0; i < n; i++ {
			data := make([]byte, args[1].Length())
			js.CopyBytesToGo(data, args[1])
			sink = data
		}
		return 0
	}
	if err := loadFont(args[1]); err != nil {
		return err.Error()
	}
	if stage == "parse" {
		for i := 0; i < n; i++ {
			f, err := opentype.Parse(fontBytes)
			if err != nil {
				return err.Error()
			}
			sink = f
		}
		return 0
	}
	if stage == "layout" {
		for i := 0; i < n; i++ {
			face, lines, size, err := layout(text)
			if err != nil {
				return err.Error()
			}
			sink = lines
			sink = size
			face.Close()
		}
		return 0
	}
	face, lines, size, err := layout(text)
	if err != nil {
		return err.Error()
	}
	defer face.Close()
	if stage == "draw" {
		for i := 0; i < n; i++ {
			sink = glyphs(face, lines, size)
		}
		return 0
	}
	mask := glyphs(face, lines, size)
	if stage == "outline" {
		for i := 0; i < n; i++ {
			sink = border(mask)
		}
		return 0
	}
	outline := border(mask)
	if stage == "composite" {
		for i := 0; i < n; i++ {
			sink = composite(mask, outline)
		}
		return 0
	}
	dst := composite(mask, outline)
	if stage == "png" {
		for i := 0; i < n; i++ {
			data, err := encode(dst)
			if err != nil {
				return err.Error()
			}
			sink = data
		}
		return 0
	}
	data, err := encode(dst)
	if err != nil {
		return err.Error()
	}
	if stage == "transfer" {
		for i := 0; i < n; i++ {
			sink = transfer(data)
		}
		return 0
	}
	return "Invalid stage"
}
func main() {
	for name, fn := range map[string]func(js.Value, []js.Value) any{"goRenderEmoji": render, "goBenchEmoji": bench} {
		cb := js.FuncOf(fn)
		callbacks = append(callbacks, cb)
		js.Global().Set(name, cb)
	}
	select {}
}
