package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
	"github.com/geek-beyond/discord-emoji-maker/internal/renderer"
)

//go:embed preview.html
var previewTemplate string

// This generated avatar avoids the library's default remote avatar.
const previewAvatar = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSI0OCIgaGVpZ2h0PSI0OCI+PHJlY3Qgd2lkdGg9IjQ4IiBoZWlnaHQ9IjQ4IiByeD0iMjQiIGZpbGw9IiM1ODY1ZjIiLz48dGV4dCB4PSIyNCIgeT0iMzIiIGZpbGw9IndoaXRlIiBmb250LXNpemU9IjI4IiB0ZXh0LWFuY2hvcj0ibWlkZGxlIj5FPC90ZXh0Pjwvc3ZnPg=="

type previewPage struct {
	Screens []previewScreen
	Runtime template.JS
	Avatar  template.URL
}

type previewScreen struct {
	Name   string
	Data   map[string]any
	JSON   string
	Images []template.URL
	Body   template.HTML
}

func validatePreviewComponents(cs []any) error {
	for _, raw := range cs {
		c := raw.(map[string]any)
		switch c["type"] {
		case float64(1), float64(18):
		case float64(2), float64(3), float64(4):
		default:
			return fmt.Errorf("unsupported component: %v", c["type"])
		}
		if children, ok := c["components"].([]any); ok {
			if err := validatePreviewComponents(children); err != nil {
				return err
			}
		}
		if child, ok := c["component"]; ok {
			if err := validatePreviewComponents([]any{child}); err != nil {
				return err
			}
		}
	}
	return nil
}

func main() {
	runtimePath := flag.String("runtime", "", "bundled Discord Components JavaScript")
	outputPath := flag.String("output", "", "output HTML file")
	flag.Parse()
	if err := generate(*runtimePath, *outputPath); err != nil {
		log.Fatal(err)
	}
}

func makePreviewScreen(name string, payload map[string]any, png []byte) (previewScreen, error) {
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return previewScreen{}, err
	}
	var data map[string]any
	if err = json.Unmarshal(raw, &data); err != nil {
		return previewScreen{}, err
	}
	if inner, ok := data["data"].(map[string]any); ok {
		data = inner
	}
	if cs, ok := data["components"].([]any); ok {
		if err = validatePreviewComponents(cs); err != nil {
			return previewScreen{}, err
		}
	}
	screen := previewScreen{Name: name, Data: data, JSON: string(raw)}
	var imageURL template.URL
	if len(png) != 0 {
		imageURL = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(png)) // #nosec G203 -- locally generated PNG.
	}
	if embeds, ok := data["embeds"].([]any); ok {
		for _, rawEmbed := range embeds {
			embed := rawEmbed.(map[string]any)
			img, ok := embed["image"].(map[string]any)
			if !ok || img["url"] != "attachment://emoji.png" || imageURL == "" {
				return previewScreen{}, errors.New("unsupported preview embed")
			}
			screen.Images = append(screen.Images, imageURL)
		}
	}
	screen.Body = previewMarkdown(data["content"], imageURL)
	return screen, nil
}

func previewScreens() ([]previewScreen, error) {
	s := emoji.Session{ID: "123", Name: "ryoukai", Text: "了解\nです", Color: "#111111", Outline: "#ffffff", State: "ready"}
	r, err := renderer.Default()
	if err != nil {
		return nil, err
	}
	png, err := r.Render(s)
	if err != nil {
		return nil, err
	}
	changed := s
	changed.Color = "#ef4444"
	changed.Outline = ""
	changedPNG, err := r.Render(changed)
	if err != nil {
		return nil, err
	}

	var i emoji.Interaction
	i.Type = 2
	i.GuildID = "123"
	i.Member.Permissions = "8"
	i.Data.Name = "emoji"
	i.Data.Options = []emoji.CommandOption{{Name: "create", Type: 1}}
	create := emoji.Handle(i, nil, 0).Response
	i.Data.Options[0].Name = "help"
	help := emoji.Handle(i, nil, 0).Response
	var screens []previewScreen
	for _, scene := range []struct {
		name    string
		payload map[string]any
		png     []byte
	}{
		{"作成フォーム", create, nil},
		{"編集フォーム", emoji.Modal(s, emoji.ID("edit-submit", s)), nil},
		{"プレビュー", emoji.RenderCompleted(s, nil).Response, png},
		{"色変更・縁なし", emoji.RenderCompleted(changed, nil).Response, changedPNG},
		{"登録完了", emoji.RegistrationCompleted(changed, emoji.Emoji{ID: "456", Name: changed.Name}, nil).Response, changedPNG},
		{"キャンセル", emoji.CancellationMessage(), nil},
		{"ヘルプ", help, nil},
	} {
		screen, screenErr := makePreviewScreen(scene.name, scene.payload, scene.png)
		if screenErr != nil {
			return nil, fmt.Errorf("%s: %w", scene.name, screenErr)
		}
		screens = append(screens, screen)
	}
	return screens, nil
}

func generate(runtimePath, outputPath string) error {
	if runtimePath == "" || outputPath == "" {
		return errors.New("-runtime and -output are required")
	}
	runtime, err := os.ReadFile(runtimePath)
	if err != nil {
		return err
	}
	if bytes.Contains(bytes.ToLower(runtime), []byte("</script")) {
		return errors.New("unsafe script terminator in bundle")
	}
	screens, err := previewScreens()
	if err != nil {
		return err
	}
	tmpl, err := template.New("preview").Funcs(template.FuncMap{
		"field": func(label map[string]any) map[string]any {
			child := label["component"].(map[string]any)
			result := make(map[string]any, len(child)+1)
			for key, value := range child {
				result[key] = value
			}
			result["label"] = label["label"]
			return result
		},
		"buttonStyle": previewButtonStyle,
		"selected":    previewSelectedOption,
	}).Parse(previewTemplate)
	if err != nil {
		return err
	}
	page := previewPage{Screens: screens, Avatar: template.URL(previewAvatar), Runtime: template.JS(runtime)} // #nosec G203 -- locally bundled, pinned library.
	var out bytes.Buffer
	if err = tmpl.Execute(&out, page); err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		return err
	}
	return os.WriteFile(outputPath, out.Bytes(), 0600)
}

// previewMarkdown supports the formatting currently emitted by the bot.
func previewMarkdown(value any, imageURL template.URL) template.HTML {
	text, _ := value.(string)
	escaped := template.HTMLEscapeString(text)
	for _, rule := range []struct{ pattern, replacement string }{
		{"(?s)```\\n(.*?)\\n```", "<discord-pre>$1</discord-pre>"},
		{"\\*\\*(.*?)\\*\\*", "<discord-bold>$1</discord-bold>"},
		{"`([^`]+)`", "<discord-code>$1</discord-code>"},
	} {
		escaped = regexp.MustCompile(rule.pattern).ReplaceAllString(escaped, rule.replacement)
	}
	if imageURL != "" {
		escaped = regexp.MustCompile(`&lt;:([A-Za-z0-9_]+):[0-9]+&gt;`).ReplaceAllString(escaped, `<discord-custom-emoji name="$1" url="`+template.HTMLEscapeString(string(imageURL))+`"></discord-custom-emoji>`)
	}
	escaped = strings.ReplaceAll(escaped, "\n", "<br>")
	return template.HTML(escaped) // #nosec G203 -- text is escaped before adding fixed markup.
}

func previewButtonStyle(style any) (string, error) {
	switch style {
	case float64(1):
		return "primary", nil
	case float64(2):
		return "secondary", nil
	case float64(3):
		return "success", nil
	case float64(4):
		return "destructive", nil
	default:
		return "", fmt.Errorf("unsupported button style: %v", style)
	}
}

func previewSelectedOption(c map[string]any) string {
	options, _ := c["options"].([]any)
	for _, raw := range options {
		option := raw.(map[string]any)
		if option["default"] == true {
			label, _ := option["label"].(string)
			if icon, ok := option["emoji"].(map[string]any); ok {
				label = fmt.Sprint(icon["name"]) + " " + label
			}
			return label
		}
	}
	placeholder, _ := c["placeholder"].(string)
	return placeholder
}
