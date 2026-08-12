package domain

import "time"

type StatusCount struct {
	Status TaskStatus `json:"status"`
	Count  int64      `json:"count"`
}

type AssigneeStat struct {
	UserID      int64  `json:"user_id"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	ClosedTasks int64  `json:"closed_tasks"`
}

type TaskCommentCount struct {
	TaskID   int64  `json:"task_id"`
	Title    string `json:"title"`
	Comments int64  `json:"comments"`
}

type TeamStats struct {
	TeamID              int64              `json:"team_id"`
	GeneratedAt         time.Time          `json:"generated_at"`
	TasksTotal          int64              `json:"tasks_total"`
	TasksByStatus       []StatusCount      `json:"tasks_by_status"`
	TopAssigneesLast30d []AssigneeStat     `json:"top_assignees_last_30d"`
	ClosedTasksTotal    int64              `json:"closed_tasks_total"`
	AvgCloseSeconds     *float64           `json:"avg_close_seconds"`
	AvgCloseHours       *float64           `json:"avg_close_hours"`
	CommentsTotal       int64              `json:"comments_total"`
	CommentsByTask      []TaskCommentCount `json:"comments_by_task"`
}
