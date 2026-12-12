package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"

	discordtypes "github.com/disgoorg/disgo/discord"
	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
)

type Client struct {
	Client            *http.Client
	BaseURL, BotToken string
}

func (d Client) callAPI(ctx context.Context, method, path, contentType, auth string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, d.BaseURL+path, body)
	if err != nil {
		return nil, &emoji.DiscordError{Uncertain: true}
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	response, err := d.Client.Do(req)
	if err != nil {
		return nil, &emoji.DiscordError{Uncertain: true}
	}
	defer func() { _ = response.Body.Close() }()
	// Fetch exposes a null body for 204 responses, so there is no stream to read.
	if response.StatusCode == http.StatusNoContent {
		return nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, &emoji.DiscordError{Uncertain: true}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var value struct {
			Code int `json:"code"`
		}
		_ = json.Unmarshal(data, &value)
		return nil, &emoji.DiscordError{Status: response.StatusCode, Code: value.Code, Uncertain: response.StatusCode >= 500}
	}
	return data, nil
}

func (d Client) Create(ctx context.Context, session emoji.Session, png string) (emoji.Emoji, error) {
	body, _ := json.Marshal(map[string]string{"name": session.Name, "image": "data:image/png;base64," + png})
	data, err := d.callAPI(ctx, "POST", "/guilds/"+url.PathEscape(session.GuildID)+"/emojis", "application/json", "Bot "+d.BotToken, bytes.NewReader(body))
	if err != nil {
		return emoji.Emoji{}, err
	}
	var created emoji.Emoji
	if json.Unmarshal(data, &created) != nil || created.ID == "" || created.Name == "" {
		return emoji.Emoji{}, &emoji.DiscordError{Uncertain: true}
	}
	return created, nil
}

func (d Client) Edit(ctx context.Context, i emoji.Interaction, data map[string]any, png []byte) error {
	data["allowed_mentions"] = map[string]any{"parse": []string{}}
	data["attachments"] = []any{}
	body, contentType, err := encodeMessage(data, png)
	if err != nil {
		return err
	}
	_, err = d.callAPI(ctx, "PATCH", "/webhooks/"+url.PathEscape(i.ApplicationID)+"/"+url.PathEscape(i.Token)+"/messages/@original", contentType, "", body)
	return err
}

func (d Client) SendEphemeralFollowup(ctx context.Context, i emoji.Interaction, content string) error {
	data := map[string]any{
		"content":          content,
		"flags":            int(discordtypes.MessageFlagEphemeral),
		"allowed_mentions": map[string]any{"parse": []string{}},
	}
	body, contentType, err := encodeMessage(data, nil)
	if err != nil {
		return err
	}
	_, err = d.callAPI(ctx, http.MethodPost, "/webhooks/"+url.PathEscape(i.ApplicationID)+"/"+url.PathEscape(i.Token), contentType, "", body)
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
