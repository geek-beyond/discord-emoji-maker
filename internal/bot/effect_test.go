package bot

import (
	"context"
	"encoding/base64"
	"errors"
	"reflect"
	"testing"

	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
)

// Completion decisions are covered by emoji's tests; here we check their delivery.
func completionHandler(t *testing.T, i emoji.Interaction, result emoji.Completion, previous, png string) *Handler {
	t.Helper()
	store := &StoreMock{FinishFunc: func(_ context.Context, got emoji.Session, state, image string) (bool, error) {
		if got != result.Session || state != previous {
			t.Errorf("unexpected finish: session=%+v previous=%q", got, state)
		}
		want := ""
		if result.RetainImage {
			want = png
		}
		if image != want {
			t.Errorf("stored image=%q, want %q", image, want)
		}
		return true, nil
	}}
	discord := &DiscordAPIMock{EditFunc: func(_ context.Context, got emoji.Interaction, response map[string]any, image []byte) error {
		if len(store.FinishCalls()) != 1 || !reflect.DeepEqual(got, i) || !reflect.DeepEqual(response, result.Response) {
			t.Errorf("unexpected edit: interaction=%+v response=%v finishes=%d", got, response, len(store.FinishCalls()))
		}
		want := ""
		if result.ShowImage {
			decoded, err := base64.StdEncoding.DecodeString(png)
			if err != nil {
				t.Fatal(err)
			}
			want = string(decoded)
		}
		if string(image) != want {
			t.Errorf("preview image=%q, want %q", image, want)
		}
		return nil
	}}
	t.Cleanup(func() {
		if finishes, edits := len(store.FinishCalls()), len(discord.EditCalls()); finishes != 1 || edits != 1 {
			t.Errorf("completion calls: finishes=%d edits=%d, want 1 each", finishes, edits)
		}
	})
	return &Handler{Store: store, Discord: discord}
}

func Test_effectRender(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"success", nil},
		{"failure", errors.New("missing glyph")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := emoji.Session{ID: "123", Revision: 2, State: "rendering", Text: "了解"}
			i := emoji.Interaction{ID: "456"}
			h := completionHandler(t, i, emoji.RenderCompleted(s, tc.err), "rendering", "cG5n")
			render := &RendererMock{RenderFunc: func(got emoji.Session) ([]byte, error) {
				if got != s {
					t.Errorf("render session=%+v, want %+v", got, s)
				}
				return []byte("png"), tc.err
			}}
			h.Renderer = render
			if err := h.effect(t.Context(), i, emoji.Result{Action: "render", Session: &s}, "old image"); err != nil {
				t.Fatal(err)
			}
			if renders := len(render.RenderCalls()); renders != 1 {
				t.Fatalf("renders=%d, want 1", renders)
			}
		})
	}
}

func Test_effectRegister(t *testing.T) {
	for _, tc := range []struct {
		name, png string
		err       error
	}{
		{"success", "cG5n", nil},
		{"retryable failure", "cG5n", &emoji.DiscordError{Status: 403}},
		{"uncertain outcome", "cG5n", &emoji.DiscordError{Uncertain: true}},
		{"missing image", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := emoji.Session{ID: "123", Revision: 2, State: "registering", GuildID: "guild", Name: "roger"}
			i := emoji.Interaction{ID: "456"}
			created := emoji.Emoji{ID: "789", Name: "roger"}
			result := emoji.RegistrationCompleted(s, created, tc.err)
			if tc.png == "" {
				result = emoji.RegistrationMissingImage(s)
			}
			h := completionHandler(t, i, result, "registering", tc.png)
			d := h.Discord.(*DiscordAPIMock)
			d.CreateFunc = func(_ context.Context, got emoji.Session, png string) (emoji.Emoji, error) {
				if got != s || png != tc.png {
					t.Errorf("unexpected create: session=%+v png=%q", got, png)
				}
				return created, tc.err
			}
			if err := h.effect(t.Context(), i, emoji.Result{Action: "register", Session: &s}, tc.png); err != nil {
				t.Fatal(err)
			}
			want := 1
			if tc.png == "" {
				want = 0
			}
			if creates := len(d.CreateCalls()); creates != want {
				t.Fatalf("creates=%d, want %d", creates, want)
			}
		})
	}
}

func Test_effectCancel(t *testing.T) {
	i := emoji.Interaction{ID: "123"}
	failure := errors.New("edit failed")
	discord := &DiscordAPIMock{EditFunc: func(_ context.Context, got emoji.Interaction, response map[string]any, image []byte) error {
		if !reflect.DeepEqual(got, i) || !reflect.DeepEqual(response, emoji.Message("キャンセルしました。")) || image != nil {
			t.Errorf("unexpected cancellation: interaction=%+v response=%v image=%v", got, response, image)
		}
		return failure
	}}
	h := Handler{Discord: discord}
	err := h.effect(t.Context(), i, emoji.Result{Action: "cancel", Session: &emoji.Session{}}, "")
	if edits := len(discord.EditCalls()); !errors.Is(err, failure) || edits != 1 {
		t.Fatalf("err=%v edits=%d", err, edits)
	}
}

func Test_completeFailures(t *testing.T) {
	storeFailure := errors.New("write failed")
	editFailure := errors.New("edit failed")
	for _, tc := range []struct {
		name          string
		saved         bool
		storeErr      error
		png           string
		editErr       error
		wantErr       error
		wantEdits     int
		invalidBase64 bool
	}{
		{name: "persistence failure", storeErr: storeFailure, wantErr: storeFailure},
		{name: "stale completion"},
		{name: "invalid image", saved: true, png: "!", invalidBase64: true},
		{name: "preview failure after saving", saved: true, png: "cG5n", editErr: editFailure, wantErr: editFailure, wantEdits: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &StoreMock{FinishFunc: func(context.Context, emoji.Session, string, string) (bool, error) {
				return tc.saved, tc.storeErr
			}}
			discord := &DiscordAPIMock{EditFunc: func(context.Context, emoji.Interaction, map[string]any, []byte) error {
				if len(store.FinishCalls()) != 1 {
					t.Error("edited before saving")
				}
				return tc.editErr
			}}
			h := Handler{Store: store, Discord: discord}
			err := h.complete(t.Context(), emoji.Interaction{}, emoji.Completion{ShowImage: true}, "rendering", tc.png)
			if tc.invalidBase64 {
				if _, ok := errors.AsType[base64.CorruptInputError](err); !ok {
					t.Errorf("expected corrupt image error, got %v", err)
				}
			} else if !errors.Is(err, tc.wantErr) {
				t.Errorf("err=%v, want %v", err, tc.wantErr)
			}
			if finishes, edits := len(store.FinishCalls()), len(discord.EditCalls()); finishes != 1 || edits != tc.wantEdits {
				t.Fatalf("finishes=%d edits=%d, want 1 and %d", finishes, edits, tc.wantEdits)
			}
		})
	}
}
