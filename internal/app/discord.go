package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"

	"github.com/geek-beyond/discord-emoji-maker/internal/bot"
)

type Discord struct {
	Client            *http.Client
	BaseURL, BotToken string
}

type DiscordError struct {
	Status, Code int
	Uncertain    bool
}

func (*DiscordError) Error() string { return "Discord request failed" }

func (d Discord) request(ctx context.Context, method, path, contentType, auth string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, d.BaseURL+path, body)
	if err != nil {
		return nil, &DiscordError{Uncertain: true}
	}
	req.Header.Set("Content-Type", contentType)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	response, err := d.Client.Do(req)
	if err != nil {
		return nil, &DiscordError{Uncertain: true}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, &DiscordError{Uncertain: true}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var value struct {
			Code int `json:"code"`
		}
		_ = json.Unmarshal(data, &value)
		return nil, &DiscordError{Status: response.StatusCode, Code: value.Code, Uncertain: response.StatusCode >= 500}
	}
	return data, nil
}

func registrationError(err error) (string, bool) {
	var failure *DiscordError
	if !errors.As(err, &failure) || failure.Uncertain {
		return "登録結果を確認できませんでした。サーバーの絵文字一覧を確認してください。重複を避けるため、この画面から再登録はできません。", true
	}
	switch {
	case failure.Status == 403:
		return "Botの絵文字作成権限を確認してください。", false
	case failure.Code == 30008:
		return "サーバーの絵文字登録枠がいっぱいです。", false
	case failure.Status == 429:
		return "Discordの登録制限に達しました。しばらく待ってから再試行してください。", false
	case failure.Status == 401:
		return "Botの認証設定を確認してください。", false
	default:
		return "登録できませんでした。入力とサーバーの設定を確認してから再試行してください。", false
	}
}

type Emoji struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (d Discord) Create(ctx context.Context, session bot.Session, png string) (Emoji, error) {
	body, _ := json.Marshal(map[string]string{"name": session.Name, "image": "data:image/png;base64," + png})
	data, err := d.request(ctx, "POST", "/guilds/"+url.PathEscape(session.GuildID)+"/emojis", "application/json", "Bot "+d.BotToken, bytes.NewReader(body))
	if err != nil {
		return Emoji{}, err
	}
	var emoji Emoji
	if json.Unmarshal(data, &emoji) != nil || emoji.ID == "" || emoji.Name == "" {
		return Emoji{}, &DiscordError{Uncertain: true}
	}
	return emoji, nil
}

func (d Discord) Edit(ctx context.Context, i bot.Interaction, data map[string]any, png []byte) error {
	data["allowed_mentions"] = map[string]any{"parse": []string{}}
	data["attachments"] = []any{}
	body, contentType, err := encodeMessage(data, png)
	if err != nil {
		return err
	}
	_, err = d.request(ctx, "PATCH", "/webhooks/"+url.PathEscape(i.ApplicationID)+"/"+url.PathEscape(i.Token)+"/messages/@original", contentType, "", body)
	return err
}

func encodeMessage(data map[string]any, png []byte) (*bytes.Buffer, string, error) {
	var body bytes.Buffer
	contentType := "application/json"
	if len(png) > 0 {
		data["attachments"] = []any{map[string]any{"id": 0, "filename": "emoji.png"}}
		contentType, err := writeImageMessage(&body, data, png)
		return &body, contentType, err
	} else if err := json.NewEncoder(&body).Encode(data); err != nil {
		return nil, "", err
	}
	return &body, contentType, nil
}

func writeImageMessage(body io.Writer, data map[string]any, png []byte) (string, error) {
	writer := multipart.NewWriter(body)
	payload, err := writer.CreateFormField("payload_json")
	if err != nil {
		return "", err
	}
	if err := json.NewEncoder(payload).Encode(data); err != nil {
		return "", err
	}
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", `form-data; name="files[0]"; filename="emoji.png"`)
	header.Set("Content-Type", "image/png")
	header.Set("Content-Length", strconv.Itoa(len(png)))
	part, err := writer.CreatePart(header)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(png); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	return writer.FormDataContentType(), nil
}
