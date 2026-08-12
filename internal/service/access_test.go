package service

import (
	"testing"

	"github.com/hackfeed/taskmaster/internal/domain"
)

func TestResolveEditScope(t *testing.T) {
	const (
		author   = int64(1)
		assignee = int64(2)
		stranger = int64(3)
	)
	task := &domain.Task{ID: 10, TeamID: 1, CreatedBy: author, AssigneeID: ptr(assignee)}

	tests := []struct {
		name string
		role domain.Role
		user int64
		want EditScope
	}{
		{"owner edits any task", domain.RoleOwner, stranger, EditFull},
		{"admin edits any task", domain.RoleAdmin, stranger, EditFull},
		{"author edits own task", domain.RoleMember, author, EditFull},
		{"assignee changes status only", domain.RoleMember, assignee, EditStatusOnly},
		{"unrelated member cannot edit", domain.RoleMember, stranger, EditNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ResolveEditScope(tt.role, task, tt.user); got != tt.want {
				t.Fatalf("ResolveEditScope() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResolveEditScopeUnassignedTask(t *testing.T) {
	task := &domain.Task{ID: 10, TeamID: 1, CreatedBy: 1}

	if got := ResolveEditScope(domain.RoleMember, task, 2); got != EditNone {
		t.Fatalf("member on unassigned foreign task = %q, want %q", got, EditNone)
	}
}

func TestRolePermissions(t *testing.T) {
	tests := []struct {
		role          domain.Role
		manageMembers bool
		changeRoles   bool
		viewStats     bool
	}{
		{domain.RoleOwner, true, true, true},
		{domain.RoleAdmin, true, false, true},
		{domain.RoleMember, false, false, false},
	}
	for _, tt := range tests {
		t.Run(string(tt.role), func(t *testing.T) {
			if got := CanManageMembers(tt.role); got != tt.manageMembers {
				t.Errorf("CanManageMembers(%q) = %v, want %v", tt.role, got, tt.manageMembers)
			}
			if got := CanChangeRoles(tt.role); got != tt.changeRoles {
				t.Errorf("CanChangeRoles(%q) = %v, want %v", tt.role, got, tt.changeRoles)
			}
			if got := CanViewStats(tt.role); got != tt.viewStats {
				t.Errorf("CanViewStats(%q) = %v, want %v", tt.role, got, tt.viewStats)
			}
		})
	}
}

func TestRoleAssignable(t *testing.T) {
	if domain.RoleOwner.Assignable() {
		t.Fatal("owner role must not be assignable")
	}
	if !domain.RoleAdmin.Assignable() || !domain.RoleMember.Assignable() {
		t.Fatal("admin and member roles must be assignable")
	}
}

func ptr[T any](v T) *T { return &v }
