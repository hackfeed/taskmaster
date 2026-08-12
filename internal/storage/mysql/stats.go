package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/hackfeed/taskmaster/internal/domain"
)

type StatsRepository struct {
	db *DB
}

func NewStatsRepository(db *DB) *StatsRepository { return &StatsRepository{db: db} }

const (
	topAssigneesLimit = 3
	commentRowsLimit  = 100
	closedWindowDays  = 30
)

var teamStatsQuery = `
WITH team_tasks AS (
    SELECT t.id, t.title, t.status, t.assignee_id, t.created_at, t.closed_at
    FROM tasks t
    WHERE t.team_id = ?
),
totals AS (
    SELECT COUNT(*) AS tasks_total FROM team_tasks
),
status_counts AS (
    SELECT COALESCE(
               JSON_ARRAYAGG(JSON_OBJECT('status', s.status, 'count', s.cnt)),
               JSON_ARRAY()
           ) AS payload
    FROM (
        SELECT status, COUNT(*) AS cnt
        FROM team_tasks
        GROUP BY status
    ) s
),
top_assignees AS (
    SELECT COALESCE(
               JSON_ARRAYAGG(JSON_OBJECT(
                   'user_id', a.assignee_id,
                   'name', u.name,
                   'email', u.email,
                   'closed_tasks', a.cnt
               )),
               JSON_ARRAY()
           ) AS payload
    FROM (
        SELECT assignee_id, COUNT(*) AS cnt
        FROM team_tasks
        WHERE assignee_id IS NOT NULL
          AND closed_at IS NOT NULL
          AND closed_at >= (NOW(3) - INTERVAL ` + strconv.Itoa(closedWindowDays) + ` DAY)
        GROUP BY assignee_id
        ORDER BY cnt DESC, assignee_id ASC
        LIMIT ` + strconv.Itoa(topAssigneesLimit) + `
    ) a
    JOIN users u ON u.id = a.assignee_id
),
closing AS (
    SELECT COUNT(*) AS closed_total,
           AVG(TIMESTAMPDIFF(SECOND, created_at, closed_at)) AS avg_seconds
    FROM team_tasks
    WHERE closed_at IS NOT NULL
),
comment_counts AS (
    SELECT COALESCE(
               JSON_ARRAYAGG(JSON_OBJECT('task_id', c.id, 'title', c.title, 'comments', c.cnt)),
               JSON_ARRAY()
           ) AS payload
    FROM (
        SELECT tt.id, tt.title, COUNT(tc.id) AS cnt
        FROM team_tasks tt
        JOIN task_comments tc ON tc.task_id = tt.id
        GROUP BY tt.id, tt.title
        ORDER BY cnt DESC, tt.id ASC
        LIMIT ` + strconv.Itoa(commentRowsLimit) + `
    ) c
),
comment_totals AS (
    SELECT COUNT(tc.id) AS comments_total
    FROM task_comments tc
    JOIN team_tasks tt ON tt.id = tc.task_id
)
SELECT t.tasks_total,
       sc.payload,
       ta.payload,
       cl.closed_total,
       cl.avg_seconds,
       cc.payload,
       ct.comments_total
FROM totals t
CROSS JOIN status_counts sc
CROSS JOIN top_assignees ta
CROSS JOIN closing cl
CROSS JOIN comment_counts cc
CROSS JOIN comment_totals ct`

func (r *StatsRepository) TeamStats(ctx context.Context, teamID int64) (*domain.TeamStats, error) {
	var (
		statusPayload   []byte
		assigneePayload []byte
		commentPayload  []byte
		avgSeconds      sql.NullFloat64
		stats           = domain.TeamStats{TeamID: teamID, GeneratedAt: time.Now().UTC()}
	)

	err := r.db.Conn(ctx).QueryRowContext(ctx, teamStatsQuery, teamID).Scan(
		&stats.TasksTotal,
		&statusPayload,
		&assigneePayload,
		&stats.ClosedTasksTotal,
		&avgSeconds,
		&commentPayload,
		&stats.CommentsTotal,
	)
	if err != nil {
		return nil, mapError(err)
	}

	if err := json.Unmarshal(statusPayload, &stats.TasksByStatus); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(assigneePayload, &stats.TopAssigneesLast30d); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(commentPayload, &stats.CommentsByTask); err != nil {
		return nil, err
	}

	sort.Slice(stats.TasksByStatus, func(i, j int) bool {
		return stats.TasksByStatus[i].Status < stats.TasksByStatus[j].Status
	})
	sort.Slice(stats.TopAssigneesLast30d, func(i, j int) bool {
		a, b := stats.TopAssigneesLast30d[i], stats.TopAssigneesLast30d[j]
		if a.ClosedTasks != b.ClosedTasks {
			return a.ClosedTasks > b.ClosedTasks
		}
		return a.UserID < b.UserID
	})
	sort.Slice(stats.CommentsByTask, func(i, j int) bool {
		a, b := stats.CommentsByTask[i], stats.CommentsByTask[j]
		if a.Comments != b.Comments {
			return a.Comments > b.Comments
		}
		return a.TaskID < b.TaskID
	})

	if avgSeconds.Valid {
		seconds := avgSeconds.Float64
		hours := math.Round(seconds/3600*100) / 100
		stats.AvgCloseSeconds = &seconds
		stats.AvgCloseHours = &hours
	}
	return &stats, nil
}
