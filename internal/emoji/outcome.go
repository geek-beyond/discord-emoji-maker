package emoji

import "errors"

// DiscordError describes a registration failure without retaining transport details.
type DiscordError struct {
	Status, Code int
	Uncertain    bool
}

func (*DiscordError) Error() string { return "Discord request failed" }

type Emoji struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Completion is the business decision after an external operation completes.
// RetainImage controls storage; ShowImage controls the Discord preview.
type Completion struct {
	Session     Session
	Response    map[string]any
	RetainImage bool
	ShowImage   bool
}

func Message(content string) map[string]any {
	return map[string]any{"content": content, "components": []any{}, "embeds": []any{}}
}

func RenderCompleted(s Session, failure error) Completion {
	if failure != nil {
		s.State = "failed"
		return Completion{Session: s, Response: Message(failure.Error() + "\n/emoji create で作り直してください。")}
	}
	s.State = "ready"
	return Completion{Session: s, Response: View(s), RetainImage: true, ShowImage: true}
}

func RegistrationMissingImage(s Session) Completion {
	s.State = "failed"
	return Completion{Session: s, Response: Message("画像が見つかりません。/emoji create で作り直してください。")}
}

func RegistrationCompleted(s Session, emoji Emoji, failure error) Completion {
	if failure == nil {
		// A successful registration must never become retryable again.
		s.State = "registered"
		return Completion{Session: s, Response: Message("登録しました：<:" + emoji.Name + ":" + emoji.ID + ">")}
	}
	content, uncertain := registrationError(failure)
	s.State = "unknown"
	result := Completion{Session: s, Response: Message(content), RetainImage: true}
	if !uncertain {
		s.State = "ready"
		result.Session = s
		result.Response = View(s)
		result.Response["content"] = content
		result.ShowImage = true
	}
	return result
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

// CancellationMessage is the final response after cancelling creation.
func CancellationMessage() map[string]any { return Message("キャンセルしました。") }
