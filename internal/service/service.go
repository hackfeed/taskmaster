package service

import (
	"context"

	"github.com/hackfeed/taskmaster/internal/domain"
)

type UserRepository interface {
	Create(ctx context.Context, user *domain.User) error
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	GetByID(ctx context.Context, id int64) (*domain.User, error)
}

type TeamRepository interface {
	Create(ctx context.Context, team *domain.Team) error
	GetByID(ctx context.Context, id int64) (*domain.Team, error)
	ListForUser(ctx context.Context, userID int64) ([]domain.Team, error)
	AddMember(ctx context.Context, member *domain.TeamMember) error
	UpdateMemberRole(ctx context.Context, teamID, userID int64, role domain.Role) error
	GetMembership(ctx context.Context, teamID, userID int64) (*domain.TeamMember, error)
	ListMembers(ctx context.Context, teamID int64) ([]domain.TeamMember, error)
}

type TaskRepository interface {
	Create(ctx context.Context, task *domain.Task) error
	GetByID(ctx context.Context, id int64) (*domain.Task, error)
	GetByIDForUpdate(ctx context.Context, id int64) (*domain.Task, error)
	Update(ctx context.Context, task *domain.Task, expectedVersion int64) error
	List(ctx context.Context, filter domain.TaskFilter) ([]domain.Task, int64, error)
	AddHistory(ctx context.Context, history *domain.TaskHistory) error
	ListHistory(ctx context.Context, taskID int64, limit, offset int) ([]domain.TaskHistory, error)
	AddComment(ctx context.Context, comment *domain.TaskComment) error
	ListComments(ctx context.Context, taskID int64, limit, offset int) ([]domain.TaskComment, error)
}

type StatsRepository interface {
	TeamStats(ctx context.Context, teamID int64) (*domain.TeamStats, error)
}

type TxManager interface {
	WithTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type TaskCache interface {
	Get(ctx context.Context, filter domain.TaskFilter) (*domain.TaskPage, bool)
	Set(ctx context.Context, filter domain.TaskFilter, page *domain.TaskPage)
	InvalidateTeam(ctx context.Context, teamID int64)
}
