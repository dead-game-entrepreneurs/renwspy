package storage

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	clubColumns   = `gameid, id, name, tag, motto, url, created, info_updated`
	memberColumns = `gameid, profileid, clubid, status, sponsor, joined`
)

func clubScan(row pgx.Row) (Club, error) {
	var c Club
	err := row.Scan(&c.GameID, &c.ID, &c.Name, &c.Tag, &c.Motto, &c.URL, &c.Created, &c.InfoUpdated)
	if errors.Is(err, pgx.ErrNoRows) {
		return Club{}, ErrNotFound
	}
	c.Created, c.InfoUpdated = c.Created.UTC(), c.InfoUpdated.UTC()
	return c, err
}

func memberScan(row pgx.Row) (ClubMember, error) {
	var m ClubMember
	err := row.Scan(&m.GameID, &m.ProfileID, &m.ClubID, &m.Status, &m.Sponsor, &m.Joined)
	if errors.Is(err, pgx.ErrNoRows) {
		return ClubMember{}, ErrNotFound
	}
	m.Joined = m.Joined.UTC()
	return m, err
}

// clubConflict maps unique and foreign key violations.
func clubConflict(err error) error {
	if _, ok := uniqueViolation(err); ok {
		return ErrConflict
	}
	if acctForeignKey(err) {
		return ErrNotFound
	}
	return err
}

// Club returns a game's club.
func (p *Postgres) Club(ctx context.Context, gameID int, id int64) (Club, error) {
	return clubScan(p.pool.QueryRow(ctx, `SELECT `+clubColumns+` FROM clubs WHERE gameid = $1 AND id = $2`, gameID, id))
}

// ClubMember returns the profile's membership.
func (p *Postgres) ClubMember(ctx context.Context, gameID int, profileID int64) (ClubMember, error) {
	return memberScan(p.pool.QueryRow(ctx, `SELECT `+memberColumns+` FROM club_members
		WHERE gameid = $1 AND profileid = $2`, gameID, profileID))
}

// ClubMembers lists a club's members.
func (p *Postgres) ClubMembers(ctx context.Context, gameID int, clubID int64) ([]ClubMember, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+memberColumns+` FROM club_members WHERE gameid = $1 AND clubid = $2
		ORDER BY status DESC, joined, profileid`, gameID, clubID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ClubMember
	for rows.Next() {
		m, err := memberScan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// CreateClub stores a club and its owner.
func (p *Postgres) CreateClub(ctx context.Context, c Club, ownerStatus int) (Club, error) {
	c, err := clubValidate(c)
	if err != nil {
		return Club{}, err
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Club{}, err
	}
	defer tx.Rollback(ctx)
	out, err := clubScan(tx.QueryRow(ctx, `INSERT INTO clubs (gameid, id, name, tag, motto, url)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+clubColumns, c.GameID, c.ID, c.Name, c.Tag, c.Motto, c.URL))
	if err != nil {
		return Club{}, clubConflict(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO club_members (gameid, profileid, clubid, status, sponsor)
		VALUES ($1, $2, $2, $3, $2)`, c.GameID, c.ID, ownerStatus); err != nil {
		if errors.Is(clubConflict(err), ErrNotFound) {
			return Club{}, ErrInvalid // no such profile
		}
		return Club{}, clubConflict(err)
	}
	return out, tx.Commit(ctx)
}

// SetClubInfo replaces a club's motto and URL.
func (p *Postgres) SetClubInfo(ctx context.Context, gameID int, id int64, motto, url string, at time.Time) error {
	motto, okMotto := clubText(motto, clubTextMax)
	url, okURL := clubText(url, clubTextMax)
	if !okMotto || !okURL {
		return ErrInvalid
	}
	tag, err := p.pool.Exec(ctx, `UPDATE clubs SET motto = $3, url = $4, info_updated = $5
		WHERE gameid = $1 AND id = $2`, gameID, id, motto, url, at)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// DeleteClub removes a club; its members go with it.
func (p *Postgres) DeleteClub(ctx context.Context, gameID int, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM clubs WHERE gameid = $1 AND id = $2`, gameID, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// AddClubMember stores a membership.
func (p *Postgres) AddClubMember(ctx context.Context, m ClubMember) (ClubMember, error) {
	out, err := memberScan(p.pool.QueryRow(ctx, `INSERT INTO club_members (gameid, profileid, clubid, status, sponsor)
		VALUES ($1, $2, $3, $4, $5) RETURNING `+memberColumns, m.GameID, m.ProfileID, m.ClubID, m.Status, m.Sponsor))
	if err != nil {
		return ClubMember{}, clubConflict(err)
	}
	return out, nil
}

// SetClubMemberStatus changes a member's status.
func (p *Postgres) SetClubMemberStatus(ctx context.Context, gameID int, profileID int64, status int) error {
	tag, err := p.pool.Exec(ctx, `UPDATE club_members SET status = $3 WHERE gameid = $1 AND profileid = $2`,
		gameID, profileID, status)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// RemoveClubMember removes a membership.
func (p *Postgres) RemoveClubMember(ctx context.Context, gameID int, profileID int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM club_members WHERE gameid = $1 AND profileid = $2`, gameID, profileID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ClubTask returns the last handled request.
func (p *Postgres) ClubTask(ctx context.Context, gameID int, profileID int64) (ClubTask, error) {
	t := ClubTask{GameID: gameID, ProfileID: profileID}
	err := p.pool.QueryRow(ctx, `SELECT modified, request, result FROM club_tasks
		WHERE gameid = $1 AND profileid = $2`, gameID, profileID).Scan(&t.Modified, &t.Request, &t.Result)
	if errors.Is(err, pgx.ErrNoRows) {
		return ClubTask{}, ErrNotFound
	}
	t.Modified = t.Modified.UTC()
	return t, err
}

// SetClubTask records the last handled request.
func (p *Postgres) SetClubTask(ctx context.Context, t ClubTask) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO club_tasks (gameid, profileid, modified, request, result)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (gameid, profileid) DO UPDATE
		SET modified = EXCLUDED.modified, request = EXCLUDED.request, result = EXCLUDED.result`,
		t.GameID, t.ProfileID, t.Modified, t.Request, t.Result)
	return err
}
