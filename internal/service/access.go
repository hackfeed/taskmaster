package service

import (
	"context"
	"errors"

	"github.com/hackfeed/taskmaster/internal/domain"
)

type EditScope string

const (
	EditNone       EditScope = "none"
	EditStatusOnly EditScope = "status_only"
	EditFull       EditScope = "full"
)

func CanManageMembers(role domain.Role) bool {
	return role == domain.RoleOwner || role == domain.RoleAdmin
}

func CanChangeRoles(role domain.Role) bool { return role == domain.RoleOwner }

func CanViewStats(role domain.Role) bool {
	return role == domain.RoleOwner || role == domain.RoleAdmin
}

func ResolveEditScope(role domain.Role, task *domain.Task, userID int64) EditScope {
	if role == domain.RoleOwner || role == domain.RoleAdmin {
		return EditFull
	}
	if task.CreatedBy == userID {
		return EditFull
	}
	if task.AssigneeID != nil && *task.AssigneeID == userID {
		return EditStatusOnly
	}
	return EditNone
}

func membership(ctx context.Context, teams TeamRepository, teamID, userID int64) (*domain.TeamMember, error) {
	member, err := teams.GetMembership(ctx, teamID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return member, nil
}

func isTeamMember(ctx context.Context, teams TeamRepository, teamID, userID int64) (bool, error) {
	_, err := teams.GetMembership(ctx, teamID, userID)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, domain.ErrNotFound):
		return false, nil
	default:
		return false, err
	}
}
