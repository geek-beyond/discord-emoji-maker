package renderer

import _ "embed"

//go:embed assets/NotoSansJP-Bold.otf
var fontData []byte

// Default loads the bundled Noto Sans JP font.
func Default() (*Renderer, error) { return New(fontData) }
