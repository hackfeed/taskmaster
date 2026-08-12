package mysql

import (
	"context"

	"github.com/hackfeed/taskmaster/internal/domain"
)

type TeamRepository struct {
	db *DB
}

func NewTeamRepository(db *DB) *TeamRepository { return &TeamRepository{db: db} }

func (r *TeamRepository) Create(ctx context.Context, t *domain.Team) error {
	res, err := r.db.Conn(ctx).ExecContext(ctx,
		`INSERT INTO teams (name, created_by) VALUES (?, ?)`, t.Name, t.CreatedBy,
	)
	if err != nil {
		return mapError(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	t.ID = id
	return r.db.Conn(ctx).QueryRowContext(ctx,
		`SELECT created_at FROM teams WHERE id = ?`, id,
	).Scan(&t.CreatedAt)
}

func (r *TeamRepository) GetByID(ctx context.Context, id int64) (*domain.Team, error) {
	var t domain.Team
	err := r.db.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, name, created_by, created_at FROM teams WHERE id = ?`, id,
	).Scan(&t.ID, &t.Name, &t.CreatedBy, &t.CreatedAt)
	if err != nil {
		return nil, mapError(err)
	}
	return &t, nil
}

func (r *TeamRepository) ListForUser(ctx context.Context, userID int64) ([]domain.Team, error) {
	rows, err := r.db.Conn(ctx).QueryContext(ctx, `
		SELECT t.id, t.name, t.created_by, t.created_at, tm.role
		FROM teams t
		JOIN team_members tm ON tm.team_id = t.id
		WHERE tm.user_id = ?
		ORDER BY t.id`, userID)
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = rows.Close() }()

	teams := make([]domain.Team, 0)
	for rows.Next() {
		var t domain.Team
		if err := rows.Scan(&t.ID, &t.Name, &t.CreatedBy, &t.CreatedAt, &t.Role); err != nil {
			return nil, err
		}
		teams = append(teams, t)
	}
	return teams, rows.Err()
}

func (r *TeamRepository) AddMember(ctx context.Context, m *domain.TeamMember) error {
	_, err := r.db.Conn(ctx).ExecContext(ctx,
		`INSERT INTO team_members (team_id, user_id, role) VALUES (?, ?, ?)`,
		m.TeamID, m.UserID, m.Role,
	)
	if err != nil {
		return mapError(err)
	}
	return r.db.Conn(ctx).QueryRowContext(ctx,
		`SELECT created_at FROM team_members WHERE team_id = ? AND user_id = ?`, m.TeamID, m.UserID,
	).Scan(&m.CreatedAt)
}

func (r *TeamRepository) UpdateMemberRole(ctx context.Context, teamID, userID int64, role domain.Role) error {
	res, err := r.db.Conn(ctx).ExecContext(ctx,
		`UPDATE team_members SET role = ? WHERE team_id = ? AND user_id = ?`, role, teamID, userID,
	)
	if err != nil {
		return mapError(err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		if _, err := r.GetMembership(ctx, teamID, userID); err != nil {
			return err
		}
	}
	return nil
}

func (r *TeamRepository) GetMembership(ctx context.Context, teamID, userID int64) (*domain.TeamMember, error) {
	var m domain.TeamMember
	err := r.db.Conn(ctx).QueryRowContext(ctx,
		`SELECT team_id, user_id, role, created_at FROM team_members WHERE team_id = ? AND user_id = ?`,
		teamID, userID,
	).Scan(&m.TeamID, &m.UserID, &m.Role, &m.CreatedAt)
	if err != nil {
		return nil, mapError(err)
	}
	return &m, nil
}

func (r *TeamRepository) ListMembers(ctx context.Context, teamID int64) ([]domain.TeamMember, error) {
	rows, err := r.db.Conn(ctx).QueryContext(ctx,
		`SELECT team_id, user_id, role, created_at FROM team_members WHERE team_id = ? ORDER BY user_id`, teamID)
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = rows.Close() }()

	members := make([]domain.TeamMember, 0)
	for rows.Next() {
		var m domain.TeamMember
		if err := rows.Scan(&m.TeamID, &m.UserID, &m.Role, &m.CreatedAt); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, rows.Err()
}
