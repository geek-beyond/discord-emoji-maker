package sessionstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/geek-beyond/discord-emoji-maker/internal/bot"
	"github.com/geek-beyond/discord-emoji-maker/internal/emoji"
)

type Store struct{ DB *sql.DB }

func (s Store) Read(ctx context.Context, id string) (*bot.Stored, error) {
	var payload string
	var png sql.NullString
	err := s.DB.QueryRowContext(ctx, "SELECT payload, png FROM sessions WHERE id = ?", id).Scan(&payload, &png)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	stored := &bot.Stored{PNG: png.String}
	if err := json.Unmarshal([]byte(payload), &stored.Session); err != nil {
		return nil, err
	}
	return stored, nil
}

func changed(result sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (s Store) Claim(ctx context.Context, session emoji.Session, expected int) (bool, error) {
	payload, err := json.Marshal(session)
	if err != nil {
		return false, err
	}
	if expected < 0 {
		return changed(s.DB.ExecContext(ctx, "INSERT OR IGNORE INTO sessions (id, revision, state, expires, payload) VALUES (?, ?, ?, ?, ?)", session.ID, session.Revision, session.State, session.Expires, string(payload)))
	}
	return changed(s.DB.ExecContext(ctx, "UPDATE sessions SET revision = ?, state = ?, payload = ? WHERE id = ? AND revision = ? AND state = 'ready' AND expires > ?", session.Revision, session.State, string(payload), session.ID, expected, time.Now().Unix()))
}

func (s Store) Finish(ctx context.Context, session emoji.Session, previous, png string) (bool, error) {
	payload, err := json.Marshal(session)
	if err != nil {
		return false, err
	}
	var image any
	if png != "" {
		image = png
	}
	return changed(s.DB.ExecContext(ctx, "UPDATE sessions SET state = ?, payload = ?, png = ? WHERE id = ? AND revision = ? AND state = ?", session.State, string(payload), image, session.ID, session.Revision, previous))
}

func (s Store) Purge(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, "DELETE FROM sessions WHERE expires <= ?", time.Now().Unix())
	return err
}
