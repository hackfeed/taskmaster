package integration

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"github.com/hackfeed/taskmaster/internal/domain"
	"github.com/hackfeed/taskmaster/internal/service"
	"github.com/hackfeed/taskmaster/internal/storage/mysql"
)

const (
	teamAName = "Platform"
	teamBName = "Marketing"
)

type fixture struct {
	db    *mysql.DB
	stats *service.Stats

	owner, admin, dev, ops, outsider int64
	teamA, teamB                     int64
	firstTask, closedTask            int64
}

func setup(t *testing.T) *fixture {
	t.Helper()

	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not set, skipping the integration test (see task test:integration)")
	}

	ctx := context.Background()
	pool, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })

	if err := pool.PingContext(ctx); err != nil {
		t.Fatalf("test database is not reachable: %v", err)
	}
	requireSchema(t, pool)
	truncateAll(t, pool)

	db := mysql.Wrap(pool)

	f := &fixture{
		db:    db,
		stats: service.NewStats(mysql.NewStatsRepository(db), mysql.NewTeamRepository(db)),
	}
	f.seed(t, pool)
	return f
}

func (f *fixture) seed(t *testing.T, pool *sql.DB) {
	t.Helper()
	now := time.Now().UTC()

	f.owner = insertUser(t, pool, "owner@example.com", "Olivia Owner")
	f.admin = insertUser(t, pool, "admin@example.com", "Adam Admin")
	f.dev = insertUser(t, pool, "dev@example.com", "Dana Dev")
	f.ops = insertUser(t, pool, "ops@example.com", "Omar Ops")
	f.outsider = insertUser(t, pool, "outsider@example.com", "Oscar Outsider")

	f.teamA = insertTeam(t, pool, teamAName, f.owner)
	insertMember(t, pool, f.teamA, f.owner, domain.RoleOwner)
	insertMember(t, pool, f.teamA, f.admin, domain.RoleAdmin)
	insertMember(t, pool, f.teamA, f.dev, domain.RoleMember)
	insertMember(t, pool, f.teamA, f.ops, domain.RoleMember)

	f.teamB = insertTeam(t, pool, teamBName, f.outsider)
	insertMember(t, pool, f.teamB, f.outsider, domain.RoleOwner)

	f.firstTask = insertTask(t, pool, taskSeed{
		teamID: f.teamA, title: "Write the migration", status: domain.StatusTodo,
		createdBy: f.owner, assignee: &f.dev, createdAt: now.Add(-72 * time.Hour),
	})
	insertTask(t, pool, taskSeed{
		teamID: f.teamA, title: "Backlog item", status: domain.StatusTodo,
		createdBy: f.dev, createdAt: now.Add(-48 * time.Hour),
	})
	insertTask(t, pool, taskSeed{
		teamID: f.teamA, title: "Refactor the cache", status: domain.StatusInProgress,
		createdBy: f.owner, assignee: &f.ops, createdAt: now.Add(-24 * time.Hour),
	})

	f.closedTask = insertTask(t, pool, taskSeed{
		teamID: f.teamA, title: "Ship the report", status: domain.StatusDone,
		createdBy: f.owner, assignee: &f.dev,
		createdAt: now.Add(-10 * 24 * time.Hour), closedAt: ptr(now.Add(-8 * 24 * time.Hour)),
	})
	insertTask(t, pool, taskSeed{
		teamID: f.teamA, title: "Fix the flaky test", status: domain.StatusDone,
		createdBy: f.dev, assignee: &f.dev,
		createdAt: now.Add(-5 * 24 * time.Hour), closedAt: ptr(now.Add(-4 * 24 * time.Hour)),
	})
	insertTask(t, pool, taskSeed{
		teamID: f.teamA, title: "Update the docs", status: domain.StatusDone,
		createdBy: f.owner, assignee: &f.ops,
		createdAt: now.Add(-3 * 24 * time.Hour), closedAt: ptr(now.Add(-2 * 24 * time.Hour)),
	})
	insertTask(t, pool, taskSeed{
		teamID: f.teamA, title: "Ancient chore", status: domain.StatusDone,
		createdBy: f.owner, assignee: &f.admin,
		createdAt: now.Add(-41 * 24 * time.Hour), closedAt: ptr(now.Add(-40 * 24 * time.Hour)),
	})

	insertComment(t, pool, f.firstTask, f.dev, "on it")
	insertComment(t, pool, f.firstTask, f.owner, "thanks")
	insertComment(t, pool, f.closedTask, f.owner, "merged")

	otherTask := insertTask(t, pool, taskSeed{
		teamID: f.teamB, title: "Landing page", status: domain.StatusDone,
		createdBy: f.outsider, assignee: &f.outsider,
		createdAt: now.Add(-2 * 24 * time.Hour), closedAt: ptr(now.Add(-1 * 24 * time.Hour)),
	})
	insertComment(t, pool, otherTask, f.outsider, "draft")
	insertComment(t, pool, otherTask, f.outsider, "review")
	insertComment(t, pool, otherTask, f.outsider, "done")
}

func TestTeamStatsReport(t *testing.T) {
	f := setup(t)
	ctx := context.Background()

	stats, err := f.stats.Team(ctx, f.owner, f.teamA)
	if err != nil {
		t.Fatalf("owner requesting the report: %v", err)
	}

	if stats.TeamID != f.teamA {
		t.Errorf("team_id = %d, want %d", stats.TeamID, f.teamA)
	}
	if stats.TasksTotal != 7 {
		t.Errorf("tasks_total = %d, want 7", stats.TasksTotal)
	}

	wantByStatus := map[domain.TaskStatus]int64{
		domain.StatusTodo:       2,
		domain.StatusInProgress: 1,
		domain.StatusDone:       4,
	}
	gotByStatus := map[domain.TaskStatus]int64{}
	for _, row := range stats.TasksByStatus {
		gotByStatus[row.Status] = row.Count
	}
	for status, want := range wantByStatus {
		if gotByStatus[status] != want {
			t.Errorf("tasks_by_status[%s] = %d, want %d", status, gotByStatus[status], want)
		}
	}

	if len(stats.TopAssigneesLast30d) != 2 {
		t.Fatalf("top_assignees_last_30d = %+v, want 2 entries", stats.TopAssigneesLast30d)
	}
	if top := stats.TopAssigneesLast30d[0]; top.UserID != f.dev || top.ClosedTasks != 2 {
		t.Errorf("top assignee = %+v, want user %d with 2 closed tasks", top, f.dev)
	}
	if second := stats.TopAssigneesLast30d[1]; second.UserID != f.ops || second.ClosedTasks != 1 {
		t.Errorf("second assignee = %+v, want user %d with 1 closed task", second, f.ops)
	}
	for _, row := range stats.TopAssigneesLast30d {
		if row.UserID == f.admin {
			t.Error("a task closed 40 days ago leaked into the 30 day leaderboard")
		}
	}

	if stats.ClosedTasksTotal != 4 {
		t.Errorf("closed_tasks_total = %d, want 4", stats.ClosedTasksTotal)
	}
	const wantAvgSeconds = 30 * 3600
	if stats.AvgCloseSeconds == nil {
		t.Fatal("avg_close_seconds is nil, want the average of four closed tasks")
	}
	if diff := *stats.AvgCloseSeconds - wantAvgSeconds; diff > 60 || diff < -60 {
		t.Errorf("avg_close_seconds = %.0f, want ~%d", *stats.AvgCloseSeconds, wantAvgSeconds)
	}
	if stats.AvgCloseHours == nil || *stats.AvgCloseHours < 29.9 || *stats.AvgCloseHours > 30.1 {
		t.Errorf("avg_close_hours = %v, want ~30", stats.AvgCloseHours)
	}

	if stats.CommentsTotal != 3 {
		t.Errorf("comments_total = %d, want 3 (team B comments must not be counted)", stats.CommentsTotal)
	}
	if len(stats.CommentsByTask) != 2 {
		t.Fatalf("comments_by_task = %+v, want 2 entries", stats.CommentsByTask)
	}
	if first := stats.CommentsByTask[0]; first.TaskID != f.firstTask || first.Comments != 2 {
		t.Errorf("most commented task = %+v, want task %d with 2 comments", first, f.firstTask)
	}
	if second := stats.CommentsByTask[1]; second.TaskID != f.closedTask || second.Comments != 1 {
		t.Errorf("second most commented task = %+v, want task %d with 1 comment", second, f.closedTask)
	}
}

func TestTeamStatsAccess(t *testing.T) {
	f := setup(t)
	ctx := context.Background()

	if _, err := f.stats.Team(ctx, f.admin, f.teamA); err != nil {
		t.Errorf("admin requesting the report: %v", err)
	}
	if _, err := f.stats.Team(ctx, f.dev, f.teamA); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("member requesting the report = %v, want %v", err, domain.ErrForbidden)
	}
	if _, err := f.stats.Team(ctx, f.outsider, f.teamA); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("outsider requesting the report = %v, want %v", err, domain.ErrNotFound)
	}
	if _, err := f.stats.Team(ctx, f.owner, f.teamB); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("owner of team A requesting team B = %v, want %v", err, domain.ErrNotFound)
	}
}

func TestTeamStatsIsScopedToOneTeam(t *testing.T) {
	f := setup(t)

	stats, err := f.stats.Team(context.Background(), f.outsider, f.teamB)
	if err != nil {
		t.Fatalf("owner of team B requesting the report: %v", err)
	}
	if stats.TasksTotal != 1 {
		t.Errorf("tasks_total = %d, want 1", stats.TasksTotal)
	}
	if stats.CommentsTotal != 3 {
		t.Errorf("comments_total = %d, want 3", stats.CommentsTotal)
	}
	if len(stats.TopAssigneesLast30d) != 1 || stats.TopAssigneesLast30d[0].UserID != f.outsider {
		t.Errorf("top_assignees_last_30d = %+v, want only user %d", stats.TopAssigneesLast30d, f.outsider)
	}
}

func TestTeamStatsEmptyTeam(t *testing.T) {
	f := setup(t)
	ctx := context.Background()

	teams := mysql.NewTeamRepository(f.db)
	users := mysql.NewUserRepository(f.db)
	teamSvc := service.NewTeam(teams, users, f.db)

	empty, err := teamSvc.Create(ctx, f.owner, "Fresh team")
	if err != nil {
		t.Fatalf("create an empty team: %v", err)
	}

	stats, err := f.stats.Team(ctx, f.owner, empty.ID)
	if err != nil {
		t.Fatalf("report for an empty team: %v", err)
	}
	if stats.TasksTotal != 0 || stats.ClosedTasksTotal != 0 || stats.CommentsTotal != 0 {
		t.Errorf("empty team report = %+v, want zeroes", stats)
	}
	if len(stats.TasksByStatus) != 0 || len(stats.TopAssigneesLast30d) != 0 || len(stats.CommentsByTask) != 0 {
		t.Errorf("empty team lists = %+v, want empty slices", stats)
	}
	if stats.AvgCloseSeconds != nil {
		t.Errorf("avg_close_seconds = %v, want nil", *stats.AvgCloseSeconds)
	}
}
