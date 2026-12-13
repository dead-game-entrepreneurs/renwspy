package storage

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const newsColumns = `id, gameid, published, locale, body, created, updated_at, COALESCE(updated_by, '')`

func newsScan(row pgx.Row) (NewsMessage, error) {
	var m NewsMessage
	err := row.Scan(&m.ID, &m.GameID, &m.Published, &m.Locale, &m.Body, &m.Created, &m.UpdatedAt, &m.UpdatedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return NewsMessage{}, ErrNotFound
	}
	m.Published, m.Created, m.UpdatedAt = m.Published.UTC(), m.Created.UTC(), m.UpdatedAt.UTC()
	return m, err
}

// NewsMessages lists a game's messages, newest first.
func (p *Postgres) NewsMessages(ctx context.Context, gameID int) ([]NewsMessage, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+newsColumns+` FROM news WHERE gameid = $1
		ORDER BY published DESC, id DESC`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NewsMessage
	for rows.Next() {
		m, err := newsScan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// NewsMessage returns one of a game's messages.
func (p *Postgres) NewsMessage(ctx context.Context, gameID int, id int64) (NewsMessage, error) {
	return newsScan(p.pool.QueryRow(ctx, `SELECT `+newsColumns+` FROM news WHERE gameid = $1 AND id = $2`, gameID, id))
}

// AddNews stores a message.
func (p *Postgres) AddNews(ctx context.Context, m NewsMessage) (NewsMessage, error) {
	m, err := newsValidate(m)
	if err != nil {
		return NewsMessage{}, err
	}
	return newsScan(p.pool.QueryRow(ctx, `INSERT INTO news (gameid, published, locale, body, updated_by)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')) RETURNING `+newsColumns, m.GameID, m.Published, m.Locale, m.Body, m.UpdatedBy))
}

// UpdateNews replaces a message's content.
func (p *Postgres) UpdateNews(ctx context.Context, m NewsMessage) (NewsMessage, error) {
	m, err := newsValidate(m)
	if err != nil {
		return NewsMessage{}, err
	}
	var readAt *time.Time
	if !m.UpdatedAt.IsZero() {
		readAt = &m.UpdatedAt
	}
	got, err := newsScan(p.pool.QueryRow(ctx, `UPDATE news SET published = $3, locale = $4, body = $5,
		updated_by = NULLIF($6, ''), updated_at = now()
		WHERE gameid = $1 AND id = $2 AND ($7::timestamptz IS NULL OR updated_at = $7)
		RETURNING `+newsColumns, m.GameID, m.ID, m.Published, m.Locale, m.Body, m.UpdatedBy, readAt))
	if errors.Is(err, ErrNotFound) && readAt != nil {
		if _, err := p.NewsMessage(ctx, m.GameID, m.ID); err == nil {
			return NewsMessage{}, ErrStale
		}
	}
	return got, err
}

// DeleteNews removes one of a game's messages.
func (p *Postgres) DeleteNews(ctx context.Context, gameID int, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM news WHERE gameid = $1 AND id = $2`, gameID, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
