package mysql

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/hackfeed/taskmaster/internal/domain"
)

type TaskRepository struct {
	db *DB
}

func NewTaskRepository(db *DB) *TaskRepository { return &TaskRepository{db: db} }

const taskColumns = `id, team_id, title, description, status, created_by, assignee_id,
	created_at, updated_at, closed_at, version`

func (r *TaskRepository) Create(ctx context.Context, t *domain.Task) error {
	res, err := r.db.Conn(ctx).ExecContext(ctx, `
		INSERT INTO tasks (team_id, title, description, status, created_by, assignee_id, closed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.TeamID, t.Title, t.Description, t.Status, t.CreatedBy, t.AssigneeID, t.ClosedAt,
	)
	if err != nil {
		return mapError(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	created, err := r.GetByID(ctx, id)
	if err != nil {
		return err
	}
	*t = *created
	return nil
}

func (r *TaskRepository) GetByID(ctx context.Context, id int64) (*domain.Task, error) {
	return r.scanTask(r.db.Conn(ctx).QueryRowContext(ctx,
		`SELECT `+taskColumns+` FROM tasks WHERE id = ?`, id))
}

func (r *TaskRepository) GetByIDForUpdate(ctx context.Context, id int64) (*domain.Task, error) {
	return r.scanTask(r.db.Conn(ctx).QueryRowContext(ctx,
		`SELECT `+taskColumns+` FROM tasks WHERE id = ? FOR UPDATE`, id))
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (r *TaskRepository) scanTask(row rowScanner) (*domain.Task, error) {
	var t domain.Task
	err := row.Scan(&t.ID, &t.TeamID, &t.Title, &t.Description, &t.Status, &t.CreatedBy,
		&t.AssigneeID, &t.CreatedAt, &t.UpdatedAt, &t.ClosedAt, &t.Version)
	if err != nil {
		return nil, mapError(err)
	}
	return &t, nil
}

func (r *TaskRepository) Update(ctx context.Context, t *domain.Task, expectedVersion int64) error {
	res, err := r.db.Conn(ctx).ExecContext(ctx, `
		UPDATE tasks
		SET title = ?, description = ?, status = ?, assignee_id = ?, closed_at = ?, version = version + 1
		WHERE id = ? AND version = ?`,
		t.Title, t.Description, t.Status, t.AssigneeID, t.ClosedAt, t.ID, expectedVersion,
	)
	if err != nil {
		return mapError(err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return domain.ErrVersionConflict
	}

	updated, err := r.GetByID(ctx, t.ID)
	if err != nil {
		return err
	}
	*t = *updated
	return nil
}

func (r *TaskRepository) List(ctx context.Context, f domain.TaskFilter) ([]domain.Task, int64, error) {
	where := []string{"team_id = ?"}
	args := []any{f.TeamID}
	if f.Status != nil {
		where = append(where, "status = ?")
		args = append(args, *f.Status)
	}
	if f.AssigneeID != nil {
		where = append(where, "assignee_id = ?")
		args = append(args, *f.AssigneeID)
	}
	clause := " WHERE " + strings.Join(where, " AND ")

	var total int64
	if err := r.db.Conn(ctx).QueryRowContext(ctx,
		`SELECT COUNT(*) FROM tasks`+clause, args...).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}

	pageClause := clause
	pageArgs := args
	position := ` OFFSET ` + strconv.Itoa(f.Offset)
	if f.Cursor != nil {
		pageClause += " AND id < ?"
		pageArgs = append(append([]any{}, args...), *f.Cursor)
		position = ""
	}

	query := `SELECT ` + taskColumns + ` FROM tasks` + pageClause +
		` ORDER BY id DESC LIMIT ` + strconv.Itoa(f.Limit) + position
	rows, err := r.db.Conn(ctx).QueryContext(ctx, query, pageArgs...)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer func() { _ = rows.Close() }()

	tasks := make([]domain.Task, 0, f.Limit)
	for rows.Next() {
		t, err := r.scanTask(rows)
		if err != nil {
			return nil, 0, err
		}
		tasks = append(tasks, *t)
	}
	return tasks, total, rows.Err()
}

func (r *TaskRepository) AddHistory(ctx context.Context, h *domain.TaskHistory) error {
	payload, err := json.Marshal(h.Changes)
	if err != nil {
		return err
	}
	res, err := r.db.Conn(ctx).ExecContext(ctx,
		`INSERT INTO task_history (task_id, changed_by, changes) VALUES (?, ?, ?)`,
		h.TaskID, h.ChangedBy, string(payload),
	)
	if err != nil {
		return mapError(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	h.ID = id
	return r.db.Conn(ctx).QueryRowContext(ctx,
		`SELECT created_at FROM task_history WHERE id = ?`, id,
	).Scan(&h.CreatedAt)
}

func (r *TaskRepository) ListHistory(ctx context.Context, taskID int64, limit, offset int) ([]domain.TaskHistory, error) {
	rows, err := r.db.Conn(ctx).QueryContext(ctx, `
		SELECT id, task_id, changed_by, changes, created_at
		FROM task_history
		WHERE task_id = ?
		ORDER BY id DESC
		LIMIT `+strconv.Itoa(limit)+` OFFSET `+strconv.Itoa(offset), taskID)
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = rows.Close() }()

	history := make([]domain.TaskHistory, 0, limit)
	for rows.Next() {
		var (
			h   domain.TaskHistory
			raw []byte
		)
		if err := rows.Scan(&h.ID, &h.TaskID, &h.ChangedBy, &raw, &h.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &h.Changes); err != nil {
			return nil, err
		}
		history = append(history, h)
	}
	return history, rows.Err()
}

func (r *TaskRepository) AddComment(ctx context.Context, c *domain.TaskComment) error {
	res, err := r.db.Conn(ctx).ExecContext(ctx,
		`INSERT INTO task_comments (task_id, user_id, content) VALUES (?, ?, ?)`,
		c.TaskID, c.UserID, c.Content,
	)
	if err != nil {
		return mapError(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	c.ID = id
	return r.db.Conn(ctx).QueryRowContext(ctx,
		`SELECT created_at FROM task_comments WHERE id = ?`, id,
	).Scan(&c.CreatedAt)
}

func (r *TaskRepository) ListComments(ctx context.Context, taskID int64, limit, offset int) ([]domain.TaskComment, error) {
	rows, err := r.db.Conn(ctx).QueryContext(ctx, `
		SELECT id, task_id, user_id, content, created_at
		FROM task_comments
		WHERE task_id = ?
		ORDER BY id DESC
		LIMIT `+strconv.Itoa(limit)+` OFFSET `+strconv.Itoa(offset), taskID)
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = rows.Close() }()

	comments := make([]domain.TaskComment, 0, limit)
	for rows.Next() {
		var c domain.TaskComment
		if err := rows.Scan(&c.ID, &c.TaskID, &c.UserID, &c.Content, &c.CreatedAt); err != nil {
			return nil, err
		}
		comments = append(comments, c)
	}
	return comments, rows.Err()
}
