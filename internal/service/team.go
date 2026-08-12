package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/hackfeed/taskmaster/internal/domain"
)

type Team struct {
	teams TeamRepository
	users UserRepository
	tx    TxManager
}

func NewTeam(teams TeamRepository, users UserRepository, tx TxManager) *Team {
	return &Team{teams: teams, users: users, tx: tx}
}

const maxTeamNameLen = 255

func (s *Team) Create(ctx context.Context, userID int64, name string) (*domain.Team, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, domain.Invalid("name", "is required")
	}
	if utf8.RuneCountInString(name) > maxTeamNameLen {
		return nil, domain.Invalid("name", "is too long")
	}

	team := &domain.Team{Name: name, CreatedBy: userID}
	err := s.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := s.teams.Create(ctx, team); err != nil {
			return err
		}
		return s.teams.AddMember(ctx, &domain.TeamMember{
			TeamID: team.ID,
			UserID: userID,
			Role:   domain.RoleOwner,
		})
	})
	if err != nil {
		return nil, err
	}

	team.Role = domain.RoleOwner
	return team, nil
}

func (s *Team) List(ctx context.Context, userID int64) ([]domain.Team, error) {
	return s.teams.ListForUser(ctx, userID)
}

func (s *Team) Get(ctx context.Context, userID, teamID int64) (*domain.Team, error) {
	member, err := membership(ctx, s.teams, teamID, userID)
	if err != nil {
		return nil, err
	}
	team, err := s.teams.GetByID(ctx, teamID)
	if err != nil {
		return nil, err
	}
	team.Role = member.Role
	return team, nil
}

func (s *Team) Members(ctx context.Context, userID, teamID int64) ([]domain.TeamMember, error) {
	if _, err := membership(ctx, s.teams, teamID, userID); err != nil {
		return nil, err
	}
	return s.teams.ListMembers(ctx, teamID)
}

type InviteInput struct {
	UserID int64
	Email  string
	Role   domain.Role
}

func (s *Team) Invite(ctx context.Context, actorID, teamID int64, in InviteInput) (*domain.TeamMember, error) {
	actor, err := membership(ctx, s.teams, teamID, actorID)
	if err != nil {
		return nil, err
	}
	if !CanManageMembers(actor.Role) {
		return nil, domain.ErrForbidden
	}

	role := in.Role
	if role == "" {
		role = domain.RoleMember
	}
	if !role.Assignable() {
		return nil, domain.Invalid("role", "must be one of: admin, member")
	}

	invitee, err := s.resolveUser(ctx, in)
	if err != nil {
		return nil, err
	}

	member := &domain.TeamMember{TeamID: teamID, UserID: invitee.ID, Role: role}
	if err := s.teams.AddMember(ctx, member); err != nil {
		return nil, err
	}
	return member, nil
}

func (s *Team) resolveUser(ctx context.Context, in InviteInput) (*domain.User, error) {
	switch {
	case in.UserID > 0:
		user, err := s.users.GetByID(ctx, in.UserID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return nil, domain.Invalid("user_id", "user does not exist")
			}
			return nil, err
		}
		return user, nil
	case in.Email != "":
		email, err := validateEmail(in.Email)
		if err != nil {
			return nil, err
		}
		user, err := s.users.GetByEmail(ctx, email)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return nil, domain.Invalid("email", "user does not exist")
			}
			return nil, err
		}
		return user, nil
	default:
		return nil, domain.Invalid("user_id", "either user_id or email is required")
	}
}

func (s *Team) ChangeRole(ctx context.Context, actorID, teamID, targetID int64, role domain.Role) (*domain.TeamMember, error) {
	actor, err := membership(ctx, s.teams, teamID, actorID)
	if err != nil {
		return nil, err
	}
	if !CanChangeRoles(actor.Role) {
		return nil, domain.ErrForbidden
	}
	if !role.Assignable() {
		return nil, domain.Invalid("role", "must be one of: admin, member")
	}

	target, err := membership(ctx, s.teams, teamID, targetID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.Invalid("user_id", "user is not a member of this team")
		}
		return nil, err
	}
	if target.Role == domain.RoleOwner {
		return nil, domain.ErrForbidden
	}

	if err := s.teams.UpdateMemberRole(ctx, teamID, targetID, role); err != nil {
		return nil, err
	}
	target.Role = role
	return target, nil
}
