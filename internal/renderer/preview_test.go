package renderer

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
)

//go:embed preview.html
var previewTemplate string

//go:embed assets/discord-components-LICENSE.txt
var componentsLicense string

// This generated avatar avoids the library's default remote avatar.
const previewAvatar = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSI0OCIgaGVpZ2h0PSI0OCI+PHJlY3Qgd2lkdGg9IjQ4IiBoZWlnaHQ9IjQ4IiByeD0iMjQiIGZpbGw9IiM1ODY1ZjIiLz48dGV4dCB4PSIyNCIgeT0iMzIiIGZpbGw9IndoaXRlIiBmb250LXNpemU9IjI4IiB0ZXh0LWFuY2hvcj0ibWlkZGxlIj5FPC90ZXh0Pjwvc3ZnPg=="

type previewPage struct {
	Screens  []previewScreen
	Runtime  template.JS
	Avatar   template.URL
	Licenses string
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

func TestUIPreview(t *testing.T) {
	s := emoji.Session{ID: "123", Name: "ryoukai", Text: "了解\nです", Color: "#111111", Outline: "#ffffff", State: "ready"}
	r, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	var screens []previewScreen
	add := func(name string, payload map[string]any, image bool) {
		t.Helper()
		raw, marshalErr := json.MarshalIndent(payload, "", "  ")
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		var data map[string]any
		if decodeErr := json.Unmarshal(raw, &data); decodeErr != nil {
			t.Fatal(decodeErr)
		}
		if inner, ok := data["data"].(map[string]any); ok {
			data = inner
		}
		if cs, ok := data["components"].([]any); ok {
			if validateErr := validatePreviewComponents(cs); validateErr != nil {
				t.Fatal(validateErr)
			}
		}
		screen := previewScreen{Name: name, Data: data, JSON: string(raw)}
		if image {
			png, renderErr := r.Render(s)
			if renderErr != nil {
				t.Fatal(renderErr)
			}
			imageURL := template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(png)) // #nosec G203 -- locally generated PNG.
			if embeds, ok := data["embeds"].([]any); ok {
				for _, rawEmbed := range embeds {
					embed := rawEmbed.(map[string]any)
					img, ok := embed["image"].(map[string]any)
					if !ok || img["url"] != "attachment://emoji.png" {
						t.Fatal("unsupported preview embed")
					}
					screen.Images = append(screen.Images, imageURL)
				}
			}
			screen.Body = previewMarkdown(data["content"], imageURL)
		}
		if screen.Body == "" {
			screen.Body = previewMarkdown(data["content"], "")
		}
		screens = append(screens, screen)
	}
	var i emoji.Interaction
	i.Type = 2
	i.GuildID = "123"
	i.Member.Permissions = "8"
	i.Data.Name = "emoji"
	i.Data.Options = []emoji.CommandOption{{Name: "create", Type: 1}}
	add("作成フォーム", emoji.Handle(i, nil, 0).Response, false)
	add("編集フォーム", emoji.Modal(s, emoji.ID("edit-submit", s)), false)
	add("プレビュー", emoji.RenderCompleted(s, nil).Response, true)
	s.Color = "#ef4444"
	s.Outline = ""
	add("色変更・縁なし", emoji.RenderCompleted(s, nil).Response, true)
	add("登録完了", emoji.RegistrationCompleted(s, emoji.Emoji{ID: "456", Name: s.Name}, nil).Response, true)
	add("キャンセル", emoji.CancellationMessage(), false)
	i.Data.Options[0].Name = "help"
	add("ヘルプ", emoji.Handle(i, nil, 0).Response, false)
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
		t.Fatal(err)
	}
	page := previewPage{Screens: screens, Avatar: template.URL(previewAvatar), Licenses: componentsLicense}
	if runtimePath := os.Getenv("UI_PREVIEW_RUNTIME"); runtimePath != "" {
		runtime, readErr := os.ReadFile(runtimePath)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if bytes.Contains(bytes.ToLower(runtime), []byte("</script")) {
			t.Fatal("unsafe script terminator in bundle")
		}
		page.Runtime = template.JS(runtime) // #nosec G203 -- locally bundled, pinned library.
	}
	if deps := os.Getenv("UI_PREVIEW_DEPS"); deps != "" {
		err = filepath.WalkDir(deps, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasPrefix(strings.ToLower(d.Name()), "license") {
				return nil
			}
			license, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			relative, relErr := filepath.Rel(deps, path)
			if relErr != nil {
				return relErr
			}
			page.Licenses += "\n\n" + relative + "\n" + string(license)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err = tmpl.Execute(&out, page); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`<discord-modal modal-id="edit-submit:123:0"`,
		`default-value="ryoukai"`,
		`placeholder="🟥 赤"`,
		`placeholder="縁なし"`,
		`<discord-button type="success"`,
		`<discord-embed image="data:image/png;base64,`,
		`<discord-custom-emoji name="ryoukai" url="data:image/png;base64,`,
	} {
		if !strings.Contains(out.String(), expected) {
			t.Fatalf("JSON mapping missing %s", expected)
		}
	}
	if path := os.Getenv("UI_PREVIEW_OUTPUT"); path != "" {
		if page.Runtime == "" {
			t.Fatal("UI_PREVIEW_RUNTIME is required for HTML generation")
		}
		if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, out.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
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

func TestPreviewRejectsUnsupportedComponent(t *testing.T) {
	if err := validatePreviewComponents([]any{map[string]any{"type": float64(999)}}); err == nil {
		t.Fatal("unsupported component accepted")
	}
}

func TestPreviewFormatting(t *testing.T) {
	got := string(previewMarkdown("**hello** <script>", ""))
	if !strings.Contains(got, "<discord-bold>hello</discord-bold>") || strings.Contains(got, "<script>") {
		t.Fatalf("unsafe or missing formatting: %s", got)
	}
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
