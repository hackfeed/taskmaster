package service

import (
	"context"
	"time"

	"github.com/hackfeed/taskmaster/internal/domain"
)

type Task struct {
	tasks TaskRepository
	teams TeamRepository
	tx    TxManager
	cache TaskCache
}

func NewTask(tasks TaskRepository, teams TeamRepository, tx TxManager, cache TaskCache) *Task {
	return &Task{tasks: tasks, teams: teams, tx: tx, cache: cache}
}

type CreateTaskInput struct {
	TeamID      int64
	Title       string
	Description string
	Status      domain.TaskStatus
	AssigneeID  *int64
}

type UpdateTaskInput struct {
	Title       *string
	Description *string
	Status      *domain.TaskStatus
	AssigneeID  *int64
	Version     *int64
}

const UnassignedID int64 = 0

func (s *Task) Create(ctx context.Context, userID int64, in CreateTaskInput) (*domain.Task, error) {
	if _, err := membership(ctx, s.teams, in.TeamID, userID); err != nil {
		return nil, err
	}

	title, err := validateTitle(in.Title)
	if err != nil {
		return nil, err
	}
	description, err := validateDescription(in.Description)
	if err != nil {
		return nil, err
	}

	status := in.Status
	if status == "" {
		status = domain.StatusTodo
	}
	if !status.Valid() {
		return nil, domain.Invalid("status", "must be one of: todo, in_progress, done")
	}
	if err := s.checkAssignee(ctx, in.TeamID, in.AssigneeID); err != nil {
		return nil, err
	}

	task := &domain.Task{
		TeamID:      in.TeamID,
		Title:       title,
		Description: description,
		Status:      status,
		CreatedBy:   userID,
		AssigneeID:  in.AssigneeID,
	}
	if status.Closed() {
		now := time.Now().UTC()
		task.ClosedAt = &now
	}

	err = s.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := s.tasks.Create(ctx, task); err != nil {
			return err
		}
		changes := map[string]domain.FieldChange{
			"title":       {Old: nil, New: task.Title},
			"description": {Old: nil, New: task.Description},
			"status":      {Old: nil, New: task.Status},
			"assignee_id": {Old: nil, New: assigneeValue(task.AssigneeID)},
		}
		return s.tasks.AddHistory(ctx, &domain.TaskHistory{
			TaskID:    task.ID,
			ChangedBy: userID,
			Changes:   changes,
		})
	})
	if err != nil {
		return nil, err
	}

	s.cache.InvalidateTeam(ctx, task.TeamID)
	return task, nil
}

type ListTasksInput struct {
	Filter domain.TaskFilter
	Cursor string
}

func (s *Task) List(ctx context.Context, userID int64, in ListTasksInput) (*domain.TaskPage, error) {
	filter := in.Filter
	if _, err := membership(ctx, s.teams, filter.TeamID, userID); err != nil {
		return nil, err
	}
	if filter.Status != nil && !filter.Status.Valid() {
		return nil, domain.Invalid("status", "must be one of: todo, in_progress, done")
	}
	filter.Limit, filter.Offset = NormalizePagination(filter.Limit, filter.Offset)

	if in.Cursor != "" {
		cursorID, err := DecodeCursor(filter, in.Cursor)
		if err != nil {
			return nil, err
		}
		filter.Cursor = &cursorID
		filter.Offset = 0
	}

	if page, ok := s.cache.Get(ctx, filter); ok {
		return page, nil
	}

	items, total, err := s.tasks.List(ctx, filter)
	if err != nil {
		return nil, err
	}

	page := &domain.TaskPage{Items: items, Total: total, Limit: filter.Limit, Offset: filter.Offset}
	if len(items) == filter.Limit {
		page.NextCursor = EncodeCursor(filter, items[len(items)-1].ID)
	}

	s.cache.Set(ctx, filter, page)
	return page, nil
}

func (s *Task) Get(ctx context.Context, userID, taskID int64) (*domain.Task, error) {
	task, err := s.tasks.GetByID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if _, err := membership(ctx, s.teams, task.TeamID, userID); err != nil {
		return nil, err
	}
	return task, nil
}

func (s *Task) Update(ctx context.Context, userID, taskID int64, in UpdateTaskInput) (*domain.Task, error) {
	var updated *domain.Task

	err := s.tx.WithTx(ctx, func(ctx context.Context) error {
		task, err := s.tasks.GetByIDForUpdate(ctx, taskID)
		if err != nil {
			return err
		}
		member, err := membership(ctx, s.teams, task.TeamID, userID)
		if err != nil {
			return err
		}

		scope := ResolveEditScope(member.Role, task, userID)
		if scope == EditNone {
			return domain.ErrForbidden
		}
		if in.Version != nil && *in.Version != task.Version {
			return domain.ErrVersionConflict
		}

		expectedVersion := task.Version
		changes, err := s.applyChanges(ctx, task, scope, in)
		if err != nil {
			return err
		}
		if len(changes) == 0 {
			updated = task
			return nil
		}

		if err := s.tasks.Update(ctx, task, expectedVersion); err != nil {
			return err
		}
		if err := s.tasks.AddHistory(ctx, &domain.TaskHistory{
			TaskID:    task.ID,
			ChangedBy: userID,
			Changes:   changes,
		}); err != nil {
			return err
		}
		updated = task
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.cache.InvalidateTeam(ctx, updated.TeamID)
	return updated, nil
}

func (s *Task) applyChanges(
	ctx context.Context,
	task *domain.Task,
	scope EditScope,
	in UpdateTaskInput,
) (map[string]domain.FieldChange, error) {
	changes := make(map[string]domain.FieldChange)

	if in.Title != nil {
		title, err := validateTitle(*in.Title)
		if err != nil {
			return nil, err
		}
		if title != task.Title {
			if scope != EditFull {
				return nil, domain.ErrForbidden
			}
			changes["title"] = domain.FieldChange{Old: task.Title, New: title}
			task.Title = title
		}
	}

	if in.Description != nil {
		description, err := validateDescription(*in.Description)
		if err != nil {
			return nil, err
		}
		if description != task.Description {
			if scope != EditFull {
				return nil, domain.ErrForbidden
			}
			changes["description"] = domain.FieldChange{Old: task.Description, New: description}
			task.Description = description
		}
	}

	if in.AssigneeID != nil {
		var assignee *int64
		if *in.AssigneeID != UnassignedID {
			assignee = in.AssigneeID
		}
		if !sameAssignee(task.AssigneeID, assignee) {
			if scope != EditFull {
				return nil, domain.ErrForbidden
			}
			if err := s.checkAssignee(ctx, task.TeamID, assignee); err != nil {
				return nil, err
			}
			changes["assignee_id"] = domain.FieldChange{
				Old: assigneeValue(task.AssigneeID),
				New: assigneeValue(assignee),
			}
			task.AssigneeID = assignee
		}
	}

	if in.Status != nil {
		status := *in.Status
		if !status.Valid() {
			return nil, domain.Invalid("status", "must be one of: todo, in_progress, done")
		}
		if status != task.Status {
			changes["status"] = domain.FieldChange{Old: task.Status, New: status}

			switch {
			case status.Closed() && task.ClosedAt == nil:
				now := time.Now().UTC()
				changes["closed_at"] = domain.FieldChange{Old: nil, New: now}
				task.ClosedAt = &now
			case !status.Closed() && task.ClosedAt != nil:
				changes["closed_at"] = domain.FieldChange{Old: task.ClosedAt, New: nil}
				task.ClosedAt = nil
			}
			task.Status = status
		}
	}

	return changes, nil
}

func (s *Task) checkAssignee(ctx context.Context, teamID int64, assigneeID *int64) error {
	if assigneeID == nil {
		return nil
	}
	ok, err := isTeamMember(ctx, s.teams, teamID, *assigneeID)
	if err != nil {
		return err
	}
	if !ok {
		return domain.Invalid("assignee_id", "user is not a member of this team")
	}
	return nil
}

func assigneeValue(id *int64) any {
	if id == nil {
		return nil
	}
	return *id
}

func sameAssignee(current, next *int64) bool {
	switch {
	case current == nil && next == nil:
		return true
	case current == nil || next == nil:
		return false
	default:
		return *current == *next
	}
}

func (s *Task) History(ctx context.Context, userID, taskID int64, limit, offset int) ([]domain.TaskHistory, error) {
	if _, err := s.Get(ctx, userID, taskID); err != nil {
		return nil, err
	}
	limit, offset = NormalizePagination(limit, offset)
	return s.tasks.ListHistory(ctx, taskID, limit, offset)
}

func (s *Task) AddComment(ctx context.Context, userID, taskID int64, content string) (*domain.TaskComment, error) {
	if _, err := s.Get(ctx, userID, taskID); err != nil {
		return nil, err
	}
	content, err := validateComment(content)
	if err != nil {
		return nil, err
	}

	comment := &domain.TaskComment{TaskID: taskID, UserID: userID, Content: content}
	if err := s.tasks.AddComment(ctx, comment); err != nil {
		return nil, err
	}
	return comment, nil
}

func (s *Task) Comments(ctx context.Context, userID, taskID int64, limit, offset int) ([]domain.TaskComment, error) {
	if _, err := s.Get(ctx, userID, taskID); err != nil {
		return nil, err
	}
	limit, offset = NormalizePagination(limit, offset)
	return s.tasks.ListComments(ctx, taskID, limit, offset)
}
