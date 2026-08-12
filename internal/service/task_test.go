package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/hackfeed/taskmaster/internal/domain"
)

type fakeTeams struct {
	members map[string]domain.TeamMember
}

func newFakeTeams(members ...domain.TeamMember) *fakeTeams {
	f := &fakeTeams{members: map[string]domain.TeamMember{}}
	for _, m := range members {
		f.members[memberKey(m.TeamID, m.UserID)] = m
	}
	return f
}

func memberKey(teamID, userID int64) string { return fmt.Sprintf("%d:%d", teamID, userID) }

func (f *fakeTeams) GetMembership(_ context.Context, teamID, userID int64) (*domain.TeamMember, error) {
	m, ok := f.members[memberKey(teamID, userID)]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &m, nil
}

func (f *fakeTeams) Create(context.Context, *domain.Team) error { panic("unused") }
func (f *fakeTeams) GetByID(context.Context, int64) (*domain.Team, error) {
	panic("unused")
}
func (f *fakeTeams) ListForUser(context.Context, int64) ([]domain.Team, error) { panic("unused") }
func (f *fakeTeams) AddMember(context.Context, *domain.TeamMember) error       { panic("unused") }
func (f *fakeTeams) UpdateMemberRole(context.Context, int64, int64, domain.Role) error {
	panic("unused")
}
func (f *fakeTeams) ListMembers(context.Context, int64) ([]domain.TeamMember, error) {
	panic("unused")
}

type fakeTasks struct {
	task    *domain.Task
	history []domain.TaskHistory
	onLock  func(stored *domain.Task)
}

func (f *fakeTasks) GetByID(_ context.Context, id int64) (*domain.Task, error) {
	if f.task == nil || f.task.ID != id {
		return nil, domain.ErrNotFound
	}
	copied := *f.task
	return &copied, nil
}

func (f *fakeTasks) GetByIDForUpdate(ctx context.Context, id int64) (*domain.Task, error) {
	read, err := f.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if f.onLock != nil {
		f.onLock(f.task)
	}
	return read, nil
}

func (f *fakeTasks) Update(_ context.Context, task *domain.Task, expectedVersion int64) error {
	if f.task.Version != expectedVersion {
		return domain.ErrVersionConflict
	}
	stored := *task
	stored.Version = expectedVersion + 1
	f.task = &stored
	*task = stored
	return nil
}

func (f *fakeTasks) AddHistory(_ context.Context, h *domain.TaskHistory) error {
	h.ID = int64(len(f.history) + 1)
	f.history = append(f.history, *h)
	return nil
}

func (f *fakeTasks) Create(context.Context, *domain.Task) error { panic("unused") }
func (f *fakeTasks) List(context.Context, domain.TaskFilter) ([]domain.Task, int64, error) {
	panic("unused")
}
func (f *fakeTasks) ListHistory(context.Context, int64, int, int) ([]domain.TaskHistory, error) {
	panic("unused")
}
func (f *fakeTasks) AddComment(context.Context, *domain.TaskComment) error { panic("unused") }
func (f *fakeTasks) ListComments(context.Context, int64, int, int) ([]domain.TaskComment, error) {
	panic("unused")
}

type fakeTx struct{}

func (fakeTx) WithTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type fakeCache struct{ invalidated []int64 }

func (c *fakeCache) Get(context.Context, domain.TaskFilter) (*domain.TaskPage, bool) {
	return nil, false
}
func (c *fakeCache) Set(context.Context, domain.TaskFilter, *domain.TaskPage) {}
func (c *fakeCache) InvalidateTeam(_ context.Context, teamID int64) {
	c.invalidated = append(c.invalidated, teamID)
}

const (
	teamID    = int64(1)
	ownerID   = int64(10)
	authorID  = int64(11)
	assignID  = int64(12)
	otherID   = int64(13)
	outsideID = int64(99)
)

func newTaskFixture() (*Task, *fakeTasks, *fakeCache) {
	teams := newFakeTeams(
		domain.TeamMember{TeamID: teamID, UserID: ownerID, Role: domain.RoleOwner},
		domain.TeamMember{TeamID: teamID, UserID: authorID, Role: domain.RoleMember},
		domain.TeamMember{TeamID: teamID, UserID: assignID, Role: domain.RoleMember},
		domain.TeamMember{TeamID: teamID, UserID: otherID, Role: domain.RoleMember},
	)
	tasks := &fakeTasks{task: &domain.Task{
		ID:          100,
		TeamID:      teamID,
		Title:       "Ship the report",
		Description: "SQL report endpoint",
		Status:      domain.StatusTodo,
		CreatedBy:   authorID,
		AssigneeID:  ptr(assignID),
		Version:     1,
	}}
	cache := &fakeCache{}
	return NewTask(tasks, teams, fakeTx{}, cache), tasks, cache
}

func TestUpdateAssigneeCanOnlyChangeStatus(t *testing.T) {
	svc, tasks, _ := newTaskFixture()

	updated, err := svc.Update(context.Background(), assignID, 100, UpdateTaskInput{
		Status: ptr(domain.StatusInProgress),
	})
	if err != nil {
		t.Fatalf("assignee changing status: %v", err)
	}
	if updated.Status != domain.StatusInProgress {
		t.Fatalf("status = %q, want %q", updated.Status, domain.StatusInProgress)
	}
	if len(tasks.history) != 1 {
		t.Fatalf("history entries = %d, want 1", len(tasks.history))
	}

	_, err = svc.Update(context.Background(), assignID, 100, UpdateTaskInput{
		Title: ptr("Renamed by the assignee"),
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("assignee renaming a task = %v, want %v", err, domain.ErrForbidden)
	}
}

func TestUpdateAssigneeCannotReassign(t *testing.T) {
	svc, _, _ := newTaskFixture()

	_, err := svc.Update(context.Background(), assignID, 100, UpdateTaskInput{
		AssigneeID: ptr(otherID),
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("assignee reassigning a task = %v, want %v", err, domain.ErrForbidden)
	}
}

func TestUpdateUnrelatedMemberIsForbidden(t *testing.T) {
	svc, _, _ := newTaskFixture()

	_, err := svc.Update(context.Background(), otherID, 100, UpdateTaskInput{
		Status: ptr(domain.StatusDone),
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("unrelated member editing = %v, want %v", err, domain.ErrForbidden)
	}
}

func TestUpdateFromAnotherTeamIsNotFound(t *testing.T) {
	svc, _, _ := newTaskFixture()

	_, err := svc.Update(context.Background(), outsideID, 100, UpdateTaskInput{
		Status: ptr(domain.StatusDone),
	})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("outsider editing = %v, want %v (existence must not leak)", err, domain.ErrNotFound)
	}
}

func TestUpdateOwnerEditsAnyTaskAndRecordsHistory(t *testing.T) {
	svc, tasks, cache := newTaskFixture()

	updated, err := svc.Update(context.Background(), ownerID, 100, UpdateTaskInput{
		Title:      ptr("Owner rewrote it"),
		AssigneeID: ptr(otherID),
	})
	if err != nil {
		t.Fatalf("owner updating a task: %v", err)
	}
	if updated.Version != 2 {
		t.Fatalf("version = %d, want 2", updated.Version)
	}

	changes := tasks.history[0].Changes
	if changes["title"].Old != "Ship the report" || changes["title"].New != "Owner rewrote it" {
		t.Fatalf("title change recorded as %+v", changes["title"])
	}
	if _, ok := changes["assignee_id"]; !ok {
		t.Fatal("assignee change is missing from the history")
	}
	if len(cache.invalidated) != 1 || cache.invalidated[0] != teamID {
		t.Fatalf("cache invalidations = %v, want [%d]", cache.invalidated, teamID)
	}
}

func TestUpdateClosingSetsClosedAt(t *testing.T) {
	svc, tasks, _ := newTaskFixture()

	closed, err := svc.Update(context.Background(), authorID, 100, UpdateTaskInput{
		Status: ptr(domain.StatusDone),
	})
	if err != nil {
		t.Fatalf("closing the task: %v", err)
	}
	if closed.ClosedAt == nil {
		t.Fatal("closed_at must be set when a task moves to done")
	}
	if _, ok := tasks.history[0].Changes["closed_at"]; !ok {
		t.Fatal("closed_at change is missing from the history")
	}

	reopened, err := svc.Update(context.Background(), authorID, 100, UpdateTaskInput{
		Status: ptr(domain.StatusTodo),
	})
	if err != nil {
		t.Fatalf("reopening the task: %v", err)
	}
	if reopened.ClosedAt != nil {
		t.Fatal("closed_at must be cleared when a task leaves done")
	}
}

func TestUpdateStaleVersionIsRejected(t *testing.T) {
	svc, _, _ := newTaskFixture()

	staleVersion := int64(1)
	_, err := svc.Update(context.Background(), authorID, 100, UpdateTaskInput{
		Status:  ptr(domain.StatusDone),
		Version: &staleVersion,
	})
	if err != nil {
		t.Fatalf("first update: %v", err)
	}

	_, err = svc.Update(context.Background(), authorID, 100, UpdateTaskInput{
		Title:   ptr("Based on stale data"),
		Version: &staleVersion,
	})
	if !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("stale version update = %v, want %v", err, domain.ErrVersionConflict)
	}
}

func TestUpdateConcurrentWriterLosesRace(t *testing.T) {
	svc, tasks, _ := newTaskFixture()

	tasks.onLock = func(stored *domain.Task) {
		tasks.onLock = nil
		stored.Version++
		stored.Title = "Written by the other transaction"
	}

	_, err := svc.Update(context.Background(), authorID, 100, UpdateTaskInput{
		Title: ptr("Written by this transaction"),
	})
	if !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("racing update = %v, want %v", err, domain.ErrVersionConflict)
	}
	if tasks.task.Title != "Written by the other transaction" {
		t.Fatalf("the concurrent change was lost: title = %q", tasks.task.Title)
	}
}

func TestUpdateNoChangesKeepsVersionAndHistory(t *testing.T) {
	svc, tasks, cache := newTaskFixture()

	updated, err := svc.Update(context.Background(), authorID, 100, UpdateTaskInput{
		Title:  ptr("Ship the report"),
		Status: ptr(domain.StatusTodo),
	})
	if err != nil {
		t.Fatalf("no-op update: %v", err)
	}
	if updated.Version != 1 {
		t.Fatalf("version = %d, want 1 (nothing changed)", updated.Version)
	}
	if len(tasks.history) != 0 {
		t.Fatalf("history entries = %d, want 0", len(tasks.history))
	}
	if len(cache.invalidated) != 1 {
		t.Logf("cache invalidations = %v", cache.invalidated)
	}
}

func TestUpdateAssigneeMustBeTeamMember(t *testing.T) {
	svc, _, _ := newTaskFixture()

	_, err := svc.Update(context.Background(), ownerID, 100, UpdateTaskInput{
		AssigneeID: ptr(outsideID),
	})
	var validation *domain.ValidationError
	if !errors.As(err, &validation) || validation.Field != "assignee_id" {
		t.Fatalf("assigning an outsider = %v, want a validation error on assignee_id", err)
	}
}

func TestUpdateUnassign(t *testing.T) {
	svc, tasks, _ := newTaskFixture()

	updated, err := svc.Update(context.Background(), ownerID, 100, UpdateTaskInput{
		AssigneeID: ptr(UnassignedID),
	})
	if err != nil {
		t.Fatalf("unassigning a task: %v", err)
	}
	if updated.AssigneeID != nil {
		t.Fatalf("assignee_id = %d, want nil", *updated.AssigneeID)
	}

	change, ok := tasks.history[0].Changes["assignee_id"]
	if !ok {
		t.Fatal("unassignment is missing from the history")
	}
	if change.New != nil {
		t.Fatalf("history recorded the new assignee as %v, want nil", change.New)
	}
}

func TestUpdateOmittedFieldsAreUntouched(t *testing.T) {
	svc, tasks, _ := newTaskFixture()

	updated, err := svc.Update(context.Background(), ownerID, 100, UpdateTaskInput{})
	if err != nil {
		t.Fatalf("empty update: %v", err)
	}
	if updated.Title != "Ship the report" || updated.AssigneeID == nil || *updated.AssigneeID != assignID {
		t.Fatalf("empty update changed the task: %+v", updated)
	}
	if updated.Version != 1 {
		t.Fatalf("version = %d, want 1", updated.Version)
	}
	if len(tasks.history) != 0 {
		t.Fatalf("history entries = %d, want 0", len(tasks.history))
	}
}
