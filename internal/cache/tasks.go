package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/hackfeed/taskmaster/internal/domain"
)

type TaskList struct {
	client *Client
	ttl    time.Duration
}

func NewTaskList(client *Client, ttl time.Duration) *TaskList {
	return &TaskList{client: client, ttl: ttl}
}

func (c *TaskList) TTL() time.Duration { return c.ttl }

func (c *TaskList) Get(ctx context.Context, f domain.TaskFilter) (*domain.TaskPage, bool) {
	generation, ok := c.generation(ctx, f.TeamID)
	if !ok {
		return nil, false
	}

	raw, err := c.client.get(ctx, c.key(f, generation))
	if err != nil {
		return nil, false
	}

	page, err := decodeTaskPage(raw)
	if err != nil {
		c.client.log.Warn("cached task page is corrupted", "team_id", f.TeamID, "error", err)
		return nil, false
	}
	return page, true
}

func (c *TaskList) Set(ctx context.Context, f domain.TaskFilter, page *domain.TaskPage) {
	generation, ok := c.generation(ctx, f.TeamID)
	if !ok {
		return
	}

	raw, err := encodeTaskPage(page)
	if err != nil {
		c.client.log.Warn("cannot encode task page", "team_id", f.TeamID, "error", err)
		return
	}
	c.client.set(ctx, c.key(f, generation), raw, c.ttl)
}

func (c *TaskList) InvalidateTeam(ctx context.Context, teamID int64) {
	if err := c.client.incr(ctx, generationKey(teamID)); err != nil {
		c.client.log.Warn("cannot invalidate task cache", "team_id", teamID, "error", err)
	}
}

func (c *TaskList) generation(ctx context.Context, teamID int64) (int64, bool) {
	raw, err := c.client.get(ctx, generationKey(teamID))
	switch {
	case err == nil:
		generation, convErr := strconv.ParseInt(string(raw), 10, 64)
		if convErr != nil {
			return 0, true
		}
		return generation, true
	case errors.Is(err, errMiss):
		return 0, true
	default:
		return 0, false
	}
}

func generationKey(teamID int64) string {
	return "tasks:gen:" + strconv.FormatInt(teamID, 10)
}

func (c *TaskList) key(f domain.TaskFilter, generation int64) string {
	status := ""
	if f.Status != nil {
		status = string(*f.Status)
	}
	assignee := ""
	if f.AssigneeID != nil {
		assignee = strconv.FormatInt(*f.AssigneeID, 10)
	}
	cursor := ""
	if f.Cursor != nil {
		cursor = strconv.FormatInt(*f.Cursor, 10)
	}

	sum := sha256.Sum256(fmt.Appendf(nil, "status=%s;assignee=%s;limit=%d;offset=%d;cursor=%s",
		status, assignee, f.Limit, f.Offset, cursor))

	return fmt.Sprintf("tasks:list:%d:g%d:%s", f.TeamID, generation, hex.EncodeToString(sum[:8]))
}
