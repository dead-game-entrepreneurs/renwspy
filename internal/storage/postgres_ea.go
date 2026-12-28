package storage

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

func (p *Postgres) EAUser(ctx context.Context, accountID int64) (EAUser, error) {
	u := EAUser{AccountID: accountID}
	err := p.pool.QueryRow(ctx, `SELECT userid, profileid, created FROM ea_users WHERE account_id = $1`, accountID).
		Scan(&u.UserID, &u.ProfileID, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return EAUser{}, ErrNotFound
	}
	u.CreatedAt = u.CreatedAt.UTC()
	return u, err
}

func (p *Postgres) CreateEAUser(ctx context.Context, u EAUser) (EAUser, error) {
	err := p.pool.QueryRow(ctx, `INSERT INTO ea_users (account_id, userid, profileid) VALUES ($1, $2, $3)
		RETURNING created`, u.AccountID, u.UserID, u.ProfileID).Scan(&u.CreatedAt)
	if err != nil {
		return EAUser{}, linkConflict(err)
	}
	u.CreatedAt = u.CreatedAt.UTC()
	return u, nil
}

func (p *Postgres) EAPersona(ctx context.Context, personaID int64) (EAPersona, error) {
	return p.eaPersona(ctx, `persona_id = $1`, personaID)
}

func (p *Postgres) EAPersonaByProfile(ctx context.Context, profileID int64) (EAPersona, error) {
	return p.eaPersona(ctx, `profileid = $1`, profileID)
}

func (p *Postgres) eaPersona(ctx context.Context, where string, id int64) (EAPersona, error) {
	var e EAPersona
	err := p.pool.QueryRow(ctx, `SELECT persona_id, account_id, profileid, created FROM ea_personas WHERE `+where, id).
		Scan(&e.PersonaID, &e.AccountID, &e.ProfileID, &e.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return EAPersona{}, ErrNotFound
	}
	e.CreatedAt = e.CreatedAt.UTC()
	return e, err
}

func (p *Postgres) CreateEAPersona(ctx context.Context, e EAPersona) (EAPersona, error) {
	err := p.pool.QueryRow(ctx, `INSERT INTO ea_personas (persona_id, account_id, profileid) VALUES ($1, $2, $3)
		RETURNING created`, e.PersonaID, e.AccountID, e.ProfileID).Scan(&e.CreatedAt)
	if err != nil {
		return EAPersona{}, linkConflict(err)
	}
	e.CreatedAt = e.CreatedAt.UTC()
	return e, nil
}

func (p *Postgres) RelinkEAPersona(ctx context.Context, profileID, personaID int64) error {
	tag, err := p.pool.Exec(ctx, `UPDATE ea_personas SET persona_id = $2 WHERE profileid = $1`, profileID, personaID)
	if err != nil {
		return linkConflict(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
