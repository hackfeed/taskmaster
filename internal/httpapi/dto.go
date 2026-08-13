package httpapi

import (
	"time"

	"github.com/hackfeed/taskmaster/internal/domain"
)

type RegisterRequest struct {
	Email    string `json:"email" binding:"required" example:"owner@example.com"`
	Name     string `json:"name" binding:"required" example:"Olivia Owner"`
	Password string `json:"password" binding:"required" example:"super-secret"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required" example:"owner@example.com"`
	Password string `json:"password" binding:"required" example:"super-secret"`
}

type LoginResponse struct {
	Token     string       `json:"token"`
	TokenType string       `json:"token_type" example:"Bearer"`
	ExpiresAt time.Time    `json:"expires_at"`
	User      *domain.User `json:"user"`
}

type CreateTeamRequest struct {
	Name string `json:"name" binding:"required" example:"Platform"`
}

type InviteRequest struct {
	UserID int64       `json:"user_id" example:"5"`
	Email  string      `json:"email" example:"dev@example.com"`
	Role   domain.Role `json:"role" enums:"admin,member" example:"member"`
}

type ChangeRoleRequest struct {
	Role domain.Role `json:"role" binding:"required" enums:"admin,member" example:"admin"`
}

type CreateTaskRequest struct {
	TeamID      int64             `json:"team_id" binding:"required" example:"1"`
	Title       string            `json:"title" binding:"required" example:"Ship the report"`
	Description string            `json:"description" example:"SQL analytics endpoint"`
	Status      domain.TaskStatus `json:"status" enums:"todo,in_progress,done" example:"todo"`
	AssigneeID  *int64            `json:"assignee_id" example:"5"`
}

type UpdateTaskRequest struct {
	Title       *string            `json:"title" example:"Ship the SQL report"`
	Description *string            `json:"description" example:"SQL analytics endpoint"`
	Status      *domain.TaskStatus `json:"status" enums:"todo,in_progress,done" example:"done"`
	// AssigneeID is the new assignee; 0 removes the current one.
	AssigneeID *int64 `json:"assignee_id" example:"5"`
	// Version the client last read. When it no longer matches, the request is
	// rejected with 409 instead of overwriting a concurrent change.
	Version *int64 `json:"version" example:"1"`
}

type CommentRequest struct {
	Content string `json:"content" binding:"required" example:"Deployed to staging"`
}

type ListTasksQuery struct {
	TeamID     int64   `form:"team_id" binding:"required"`
	Status     *string `form:"status"`
	AssigneeID *int64  `form:"assignee_id"`
	Limit      *int    `form:"limit"`
	Offset     *int    `form:"offset"`
	Cursor     *string `form:"cursor"`
}

type PaginationQuery struct {
	Limit  *int `form:"limit"`
	Offset *int `form:"offset"`
}

type TeamsResponse struct {
	Items []domain.Team `json:"items"`
}

type MembersResponse struct {
	Items []domain.TeamMember `json:"items"`
}

type HistoryResponse struct {
	Items []domain.TaskHistory `json:"items"`
}

type CommentsResponse struct {
	Items []domain.TaskComment `json:"items"`
}

type HealthResponse struct {
	Status string `json:"status" example:"ok"`
	Error  string `json:"error,omitempty"`
}
