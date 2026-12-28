package storage

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

func (p *Postgres) NASUser(ctx context.Context, id int64) (NASUser, error) {
	u := NASUser{ID: id}
	err := p.pool.QueryRow(ctx, `SELECT userid, password_hash, created FROM nas_users WHERE id = $1`, id).
		Scan(&u.UserID, &u.PasswordHash, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return NASUser{}, ErrNotFound
	}
	u.CreatedAt = u.CreatedAt.UTC()
	return u, err
}

func (p *Postgres) CreateNASUser(ctx context.Context, u NASUser) (NASUser, error) {
	err := p.pool.QueryRow(ctx, `INSERT INTO nas_users (id, userid, password_hash) VALUES ($1, $2, $3)
		RETURNING created`, u.ID, u.UserID, u.PasswordHash).Scan(&u.CreatedAt)
	if err != nil {
		return NASUser{}, linkConflict(err)
	}
	u.CreatedAt = u.CreatedAt.UTC()
	return u, nil
}

func (p *Postgres) NASProfile(ctx context.Context, id int64, gsbrcd string) (NASProfile, error) {
	n := NASProfile{NASUserID: id, GSBrCD: gsbrcd}
	err := p.pool.QueryRow(ctx, `SELECT profileid, created FROM nas_profiles WHERE nas_userid = $1 AND gsbrcd = $2`,
		id, gsbrcd).Scan(&n.ProfileID, &n.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return NASProfile{}, ErrNotFound
	}
	n.CreatedAt = n.CreatedAt.UTC()
	return n, err
}

func (p *Postgres) CreateNASProfile(ctx context.Context, n NASProfile) (NASProfile, error) {
	err := p.pool.QueryRow(ctx, `INSERT INTO nas_profiles (nas_userid, gsbrcd, profileid) VALUES ($1, $2, $3)
		RETURNING created`, n.NASUserID, n.GSBrCD, n.ProfileID).Scan(&n.CreatedAt)
	if err != nil {
		return NASProfile{}, linkConflict(err)
	}
	n.CreatedAt = n.CreatedAt.UTC()
	return n, nil
}

// linkConflict maps unique and foreign key violations of the nas and ea links.
func linkConflict(err error) error {
	if _, ok := uniqueViolation(err); ok {
		return ErrConflict
	}
	if acctForeignKey(err) {
		return ErrNotFound
	}
	return err
}
