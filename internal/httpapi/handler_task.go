package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/hackfeed/taskmaster/internal/domain"
	"github.com/hackfeed/taskmaster/internal/service"
)

// createTask godoc
//
//	@Summary		Create a task
//	@Description	Any member of the team may create a task in it. The task and its first history entry are written in one transaction.
//	@Tags			tasks
//	@Accept			json
//	@Produce		json
//	@Param			request	body		CreateTaskRequest	true	"Task"
//	@Success		201		{object}	domain.Task
//	@Failure		400		{object}	ErrorBody	"Invalid payload, or an assignee from another team"
//	@Failure		401		{object}	ErrorBody
//	@Failure		404		{object}	ErrorBody	"Unknown team, or the caller is not a member"
//	@Security		BearerAuth
//	@Router			/api/v1/tasks [post]
func (h *handlers) createTask(c *gin.Context) {
	id, err := userID(c)
	if err != nil {
		abortWithError(c, err)
		return
	}
	var req CreateTaskRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}

	task, err := h.tasks.Create(c.Request.Context(), id, service.CreateTaskInput{
		TeamID:      req.TeamID,
		Title:       req.Title,
		Description: req.Description,
		Status:      req.Status,
		AssigneeID:  req.AssigneeID,
	})
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusCreated, task)
}

// listTasks godoc
//
//	@Summary		List team tasks
//	@Description	Requires `team_id` and membership in that team. Responses are cached in Valkey for 5 minutes per team and filter combination, and invalidated on any task change in the team.
//	@Description
//	@Description	Two paging modes. `offset` is the simple one. `cursor` is the stable one: pass back the `next_cursor` of the previous response and the next page starts right after the last row you saw, so concurrent inserts cannot shift or duplicate rows, and deep pages cost the same as the first one. A cursor is bound to the filter it was issued for; `offset` is ignored while it is set.
//	@Tags			tasks
//	@Produce		json
//	@Param			team_id		query		int		true	"Team id"
//	@Param			status		query		string	false	"Filter by status"	Enums(todo, in_progress, done)
//	@Param			assignee_id	query		int		false	"Filter by assignee"
//	@Param			limit		query		int		false	"Page size, 20 by default, 100 at most"
//	@Param			offset		query		int		false	"Rows to skip, ignored when cursor is set"
//	@Param			cursor		query		string	false	"next_cursor of the previous page"
//	@Success		200			{object}	domain.TaskPage
//	@Failure		400			{object}	ErrorBody
//	@Failure		401			{object}	ErrorBody
//	@Failure		404			{object}	ErrorBody	"Unknown team, or the caller is not a member"
//	@Security		BearerAuth
//	@Router			/api/v1/tasks [get]
func (h *handlers) listTasks(c *gin.Context) {
	id, err := userID(c)
	if err != nil {
		abortWithError(c, err)
		return
	}
	var query ListTasksQuery
	if err := bindQuery(c, &query); err != nil {
		abortWithError(c, err)
		return
	}

	filter := domain.TaskFilter{TeamID: query.TeamID, AssigneeID: query.AssigneeID}
	if query.Status != nil {
		status := domain.TaskStatus(*query.Status)
		filter.Status = &status
	}
	filter.Limit, filter.Offset = paginationOf(query.Limit, query.Offset)

	cursor := ""
	if query.Cursor != nil {
		cursor = *query.Cursor
	}

	page, err := h.tasks.List(c.Request.Context(), id, service.ListTasksInput{
		Filter: filter,
		Cursor: cursor,
	})
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}

// getTask godoc
//
//	@Summary	Get a task
//	@Tags		tasks
//	@Produce	json
//	@Param		id	path		int	true	"Task id"
//	@Success	200	{object}	domain.Task
//	@Failure	401	{object}	ErrorBody
//	@Failure	404	{object}	ErrorBody	"Unknown task, or it belongs to another team"
//	@Security	BearerAuth
//	@Router		/api/v1/tasks/{id} [get]
func (h *handlers) getTask(c *gin.Context) {
	id, taskID, err := userAndPathID(c, "id")
	if err != nil {
		abortWithError(c, err)
		return
	}

	task, err := h.tasks.Get(c.Request.Context(), id, taskID)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, task)
}

// updateTask godoc
//
//	@Summary		Update a task
//	@Description	Only the fields present in the payload are touched; `assignee_id: 0` removes the current assignee.
//	@Description	Rights: owner, admin and the task author may change everything; the assignee may only change the status.
//	@Description	Concurrency: pass the `version` you last read. If the task changed in the meantime the request fails with 409 instead of overwriting the other change. The applied diff is written to the task history in the same transaction.
//	@Tags			tasks
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int					true	"Task id"
//	@Param			request	body		UpdateTaskRequest	true	"Fields to change"
//	@Success		200		{object}	domain.Task
//	@Failure		400		{object}	ErrorBody
//	@Failure		401		{object}	ErrorBody
//	@Failure		403		{object}	ErrorBody	"The caller may not change these fields"
//	@Failure		404		{object}	ErrorBody
//	@Failure		409		{object}	ErrorBody	"Concurrent modification, reload and retry"
//	@Security		BearerAuth
//	@Router			/api/v1/tasks/{id} [put]
func (h *handlers) updateTask(c *gin.Context) {
	id, taskID, err := userAndPathID(c, "id")
	if err != nil {
		abortWithError(c, err)
		return
	}
	var req UpdateTaskRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}

	task, err := h.tasks.Update(c.Request.Context(), id, taskID, service.UpdateTaskInput{
		Title:       req.Title,
		Description: req.Description,
		Status:      req.Status,
		AssigneeID:  req.AssigneeID,
		Version:     req.Version,
	})
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, task)
}

// taskHistory godoc
//
//	@Summary		Task change history
//	@Description	Every change records the old and the new value, its author and its time. Available to the members of the task's team.
//	@Tags			tasks
//	@Produce		json
//	@Param			id		path		int	true	"Task id"
//	@Param			limit	query		int	false	"Page size, 20 by default, 100 at most"
//	@Param			offset	query		int	false	"Rows to skip"
//	@Success		200		{object}	HistoryResponse
//	@Failure		401		{object}	ErrorBody
//	@Failure		404		{object}	ErrorBody
//	@Security		BearerAuth
//	@Router			/api/v1/tasks/{id}/history [get]
func (h *handlers) taskHistory(c *gin.Context) {
	id, taskID, err := userAndPathID(c, "id")
	if err != nil {
		abortWithError(c, err)
		return
	}
	limit, offset, err := paginationQuery(c)
	if err != nil {
		abortWithError(c, err)
		return
	}

	history, err := h.tasks.History(c.Request.Context(), id, taskID, limit, offset)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, HistoryResponse{Items: history})
}

// addComment godoc
//
//	@Summary	Comment on a task
//	@Tags		tasks
//	@Accept		json
//	@Produce	json
//	@Param		id		path		int				true	"Task id"
//	@Param		request	body		CommentRequest	true	"Comment"
//	@Success	201		{object}	domain.TaskComment
//	@Failure	400		{object}	ErrorBody
//	@Failure	401		{object}	ErrorBody
//	@Failure	404		{object}	ErrorBody
//	@Security	BearerAuth
//	@Router		/api/v1/tasks/{id}/comments [post]
func (h *handlers) addComment(c *gin.Context) {
	id, taskID, err := userAndPathID(c, "id")
	if err != nil {
		abortWithError(c, err)
		return
	}
	var req CommentRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}

	comment, err := h.tasks.AddComment(c.Request.Context(), id, taskID, req.Content)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusCreated, comment)
}

// listComments godoc
//
//	@Summary	List task comments
//	@Tags		tasks
//	@Produce	json
//	@Param		id		path		int	true	"Task id"
//	@Param		limit	query		int	false	"Page size, 20 by default, 100 at most"
//	@Param		offset	query		int	false	"Rows to skip"
//	@Success	200		{object}	CommentsResponse
//	@Failure	401		{object}	ErrorBody
//	@Failure	404		{object}	ErrorBody
//	@Security	BearerAuth
//	@Router		/api/v1/tasks/{id}/comments [get]
func (h *handlers) listComments(c *gin.Context) {
	id, taskID, err := userAndPathID(c, "id")
	if err != nil {
		abortWithError(c, err)
		return
	}
	limit, offset, err := paginationQuery(c)
	if err != nil {
		abortWithError(c, err)
		return
	}

	comments, err := h.tasks.Comments(c.Request.Context(), id, taskID, limit, offset)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, CommentsResponse{Items: comments})
}

func paginationQuery(c *gin.Context) (limit, offset int, err error) {
	var query PaginationQuery
	if err := bindQuery(c, &query); err != nil {
		return 0, 0, err
	}
	limit, offset = paginationOf(query.Limit, query.Offset)
	return limit, offset, nil
}

func paginationOf(limit, offset *int) (normalizedLimit, normalizedOffset int) {
	values := [2]int{service.DefaultLimit, 0}
	if limit != nil {
		values[0] = *limit
	}
	if offset != nil {
		values[1] = *offset
	}
	return service.NormalizePagination(values[0], values[1])
}
