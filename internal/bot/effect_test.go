package bot

import (
	"context"
	"encoding/base64"
	"errors"
	"reflect"
	"testing"

	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
)

type effectStore struct {
	Store
	finish func(context.Context, emoji.Session, string, string) (bool, error)
}

func (s effectStore) Finish(ctx context.Context, session emoji.Session, previous, png string) (bool, error) {
	return s.finish(ctx, session, previous, png)
}

type effectDiscord struct {
	DiscordAPI
	create func(context.Context, emoji.Session, string) (emoji.Emoji, error)
	edit   func(context.Context, emoji.Interaction, map[string]any, []byte) error
}

func (d effectDiscord) Create(ctx context.Context, session emoji.Session, png string) (emoji.Emoji, error) {
	return d.create(ctx, session, png)
}

func (d effectDiscord) Edit(ctx context.Context, i emoji.Interaction, response map[string]any, image []byte) error {
	return d.edit(ctx, i, response, image)
}

// Completion decisions are covered by emoji's tests; here we check their delivery.
func completionHandler(t *testing.T, i emoji.Interaction, result emoji.Completion, previous, png string) *Handler {
	t.Helper()
	saved, edited := false, false
	t.Cleanup(func() {
		if !saved || !edited {
			t.Errorf("completion not delivered: saved=%v edited=%v", saved, edited)
		}
	})
	return &Handler{
		Store: effectStore{finish: func(_ context.Context, got emoji.Session, state, image string) (bool, error) {
			if saved || got != result.Session || state != previous {
				t.Errorf("unexpected finish: session=%+v previous=%q duplicate=%v", got, state, saved)
			}
			want := ""
			if result.RetainImage {
				want = png
			}
			if image != want {
				t.Errorf("stored image=%q, want %q", image, want)
			}
			saved = true
			return true, nil
		}},
		Discord: effectDiscord{edit: func(_ context.Context, got emoji.Interaction, response map[string]any, image []byte) error {
			if !saved || edited || !reflect.DeepEqual(got, i) || !reflect.DeepEqual(response, result.Response) {
				t.Errorf("unexpected edit: interaction=%+v response=%v saved=%v duplicate=%v", got, response, saved, edited)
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
			edited = true
			return nil
		}},
	}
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
			renders := 0
			h.Render = func(got emoji.Session) ([]byte, error) {
				renders++
				if got != s {
					t.Errorf("render session=%+v, want %+v", got, s)
				}
				return []byte("png"), tc.err
			}
			if err := h.effect(t.Context(), i, emoji.Result{Action: "render", Session: &s}, "old image"); err != nil {
				t.Fatal(err)
			}
			if renders != 1 {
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
			creates := 0
			d := h.Discord.(effectDiscord)
			d.create = func(_ context.Context, got emoji.Session, png string) (emoji.Emoji, error) {
				creates++
				if got != s || png != tc.png {
					t.Errorf("unexpected create: session=%+v png=%q", got, png)
				}
				return created, tc.err
			}
			h.Discord = d
			if err := h.effect(t.Context(), i, emoji.Result{Action: "register", Session: &s}, tc.png); err != nil {
				t.Fatal(err)
			}
			want := 1
			if tc.png == "" {
				want = 0
			}
			if creates != want {
				t.Fatalf("creates=%d, want %d", creates, want)
			}
		})
	}
}

func Test_effectCancel(t *testing.T) {
	i := emoji.Interaction{ID: "123"}
	failure := errors.New("edit failed")
	edits := 0
	h := Handler{Discord: effectDiscord{edit: func(_ context.Context, got emoji.Interaction, response map[string]any, image []byte) error {
		edits++
		if !reflect.DeepEqual(got, i) || !reflect.DeepEqual(response, emoji.Message("キャンセルしました。")) || image != nil {
			t.Errorf("unexpected cancellation: interaction=%+v response=%v image=%v", got, response, image)
		}
		return failure
	}}}
	if err := h.effect(t.Context(), i, emoji.Result{Action: "cancel", Session: &emoji.Session{}}, ""); !errors.Is(err, failure) || edits != 1 {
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
			finishes, edits := 0, 0
			h := Handler{
				Store: effectStore{finish: func(context.Context, emoji.Session, string, string) (bool, error) {
					finishes++
					return tc.saved, tc.storeErr
				}},
				Discord: effectDiscord{edit: func(context.Context, emoji.Interaction, map[string]any, []byte) error {
					if finishes != 1 {
						t.Error("edited before saving")
					}
					edits++
					return tc.editErr
				}},
			}
			err := h.complete(t.Context(), emoji.Interaction{}, emoji.Completion{ShowImage: true}, "rendering", tc.png)
			if tc.invalidBase64 {
				if _, ok := errors.AsType[base64.CorruptInputError](err); !ok {
					t.Errorf("expected corrupt image error, got %v", err)
				}
			} else if !errors.Is(err, tc.wantErr) {
				t.Errorf("err=%v, want %v", err, tc.wantErr)
			}
			if finishes != 1 || edits != tc.wantEdits {
				t.Fatalf("finishes=%d edits=%d, want 1 and %d", finishes, edits, tc.wantEdits)
			}
		})
	}
}
