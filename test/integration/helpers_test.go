package integration

import (
	"database/sql"
	"testing"
	"time"

	"github.com/hackfeed/taskmaster/internal/domain"
)

func truncateAll(t *testing.T, pool *sql.DB) {
	t.Helper()

	tables := []string{"task_comments", "task_history", "tasks", "team_members", "teams", "users"}
	if _, err := pool.ExecContext(t.Context(), `SET FOREIGN_KEY_CHECKS = 0`); err != nil {
		t.Fatalf("disable foreign key checks: %v", err)
	}
	for _, table := range tables {
		if _, err := pool.ExecContext(t.Context(), `TRUNCATE TABLE `+table); err != nil {
			t.Fatalf("truncate %s: %v", table, err)
		}
	}
	if _, err := pool.ExecContext(t.Context(), `SET FOREIGN_KEY_CHECKS = 1`); err != nil {
		t.Fatalf("enable foreign key checks: %v", err)
	}
}

func insertUser(t *testing.T, pool *sql.DB, email, name string) int64 {
	t.Helper()
	res, err := pool.ExecContext(t.Context(),
		`INSERT INTO users (email, password_hash, name) VALUES (?, 'x', ?)`, email, name)
	if err != nil {
		t.Fatalf("insert user %s: %v", email, err)
	}
	return lastID(t, res)
}

func insertTeam(t *testing.T, pool *sql.DB, name string, createdBy int64) int64 {
	t.Helper()
	res, err := pool.ExecContext(t.Context(), `INSERT INTO teams (name, created_by) VALUES (?, ?)`, name, createdBy)
	if err != nil {
		t.Fatalf("insert team %s: %v", name, err)
	}
	return lastID(t, res)
}

func insertMember(t *testing.T, pool *sql.DB, teamID, userID int64, role domain.Role) {
	t.Helper()
	if _, err := pool.ExecContext(t.Context(),
		`INSERT INTO team_members (team_id, user_id, role) VALUES (?, ?, ?)`,
		teamID, userID, role,
	); err != nil {
		t.Fatalf("insert member %d into team %d: %v", userID, teamID, err)
	}
}

type taskSeed struct {
	teamID    int64
	title     string
	status    domain.TaskStatus
	createdBy int64
	assignee  *int64
	createdAt time.Time
	closedAt  *time.Time
}

func insertTask(t *testing.T, pool *sql.DB, seed taskSeed) int64 {
	t.Helper()

	updatedAt := seed.createdAt
	if seed.closedAt != nil {
		updatedAt = *seed.closedAt
	}
	res, err := pool.ExecContext(t.Context(), `
		INSERT INTO tasks (team_id, title, description, status, created_by, assignee_id,
		                   created_at, updated_at, closed_at)
		VALUES (?, ?, '', ?, ?, ?, ?, ?, ?)`,
		seed.teamID, seed.title, seed.status, seed.createdBy, seed.assignee,
		seed.createdAt, updatedAt, seed.closedAt,
	)
	if err != nil {
		t.Fatalf("insert task %q: %v", seed.title, err)
	}
	return lastID(t, res)
}

func insertComment(t *testing.T, pool *sql.DB, taskID, userID int64, content string) int64 {
	t.Helper()
	res, err := pool.ExecContext(t.Context(),
		`INSERT INTO task_comments (task_id, user_id, content) VALUES (?, ?, ?)`,
		taskID, userID, content)
	if err != nil {
		t.Fatalf("insert comment on task %d: %v", taskID, err)
	}
	return lastID(t, res)
}

func lastID(t *testing.T, res sql.Result) int64 {
	t.Helper()
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("read last insert id: %v", err)
	}
	return id
}

func ptr[T any](v T) *T { return &v }

func requireSchema(t *testing.T, pool *sql.DB) {
	t.Helper()

	var version uint64
	err := pool.QueryRowContext(t.Context(), `SELECT version FROM schema_migrations LIMIT 1`).Scan(&version)
	if err != nil {
		t.Fatalf("test database is not migrated, run `task test:integration`: %v", err)
	}
}
