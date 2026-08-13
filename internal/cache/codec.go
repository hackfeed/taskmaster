package cache

import (
	"fmt"
	"time"

	"github.com/fxamacker/cbor/v2"

	"github.com/hackfeed/taskmaster/internal/domain"
)

type cachedTaskPage struct {
	Items      []cachedTask `cbor:"1,keyasint"`
	Total      int64        `cbor:"2,keyasint"`
	Limit      int          `cbor:"3,keyasint"`
	Offset     int          `cbor:"4,keyasint"`
	NextCursor string       `cbor:"5,keyasint,omitempty"`
}

type cachedTask struct {
	ID          int64      `cbor:"1,keyasint"`
	TeamID      int64      `cbor:"2,keyasint"`
	Title       string     `cbor:"3,keyasint"`
	Description string     `cbor:"4,keyasint"`
	Status      string     `cbor:"5,keyasint"`
	CreatedBy   int64      `cbor:"6,keyasint"`
	AssigneeID  *int64     `cbor:"7,keyasint,omitempty"`
	CreatedAt   time.Time  `cbor:"8,keyasint"`
	UpdatedAt   time.Time  `cbor:"9,keyasint"`
	ClosedAt    *time.Time `cbor:"10,keyasint,omitempty"`
	Version     int64      `cbor:"11,keyasint"`
}

var (
	encMode = mustEncMode(cbor.EncOptions{Time: cbor.TimeUnixMicro})
	decMode = mustDecMode(cbor.DecOptions{})
)

func mustEncMode(opts cbor.EncOptions) cbor.EncMode {
	mode, err := opts.EncMode()
	if err != nil {
		panic(fmt.Sprintf("build cbor encoder: %v", err))
	}
	return mode
}

func mustDecMode(opts cbor.DecOptions) cbor.DecMode {
	mode, err := opts.DecMode()
	if err != nil {
		panic(fmt.Sprintf("build cbor decoder: %v", err))
	}
	return mode
}

func encodeTaskPage(page *domain.TaskPage) ([]byte, error) {
	stored := cachedTaskPage{
		Items:      make([]cachedTask, 0, len(page.Items)),
		Total:      page.Total,
		Limit:      page.Limit,
		Offset:     page.Offset,
		NextCursor: page.NextCursor,
	}
	for i := range page.Items {
		task := &page.Items[i]
		stored.Items = append(stored.Items, cachedTask{
			ID:          task.ID,
			TeamID:      task.TeamID,
			Title:       task.Title,
			Description: task.Description,
			Status:      string(task.Status),
			CreatedBy:   task.CreatedBy,
			AssigneeID:  task.AssigneeID,
			CreatedAt:   task.CreatedAt,
			UpdatedAt:   task.UpdatedAt,
			ClosedAt:    task.ClosedAt,
			Version:     task.Version,
		})
	}

	encoded, err := encMode.Marshal(stored)
	if err != nil {
		return nil, fmt.Errorf("encode task page: %w", err)
	}
	return encoded, nil
}

func decodeTaskPage(raw []byte) (*domain.TaskPage, error) {
	var stored cachedTaskPage
	if err := decMode.Unmarshal(raw, &stored); err != nil {
		return nil, fmt.Errorf("decode task page: %w", err)
	}

	page := &domain.TaskPage{
		Items:      make([]domain.Task, 0, len(stored.Items)),
		Total:      stored.Total,
		Limit:      stored.Limit,
		Offset:     stored.Offset,
		NextCursor: stored.NextCursor,
	}
	for i := range stored.Items {
		task := &stored.Items[i]
		page.Items = append(page.Items, domain.Task{
			ID:          task.ID,
			TeamID:      task.TeamID,
			Title:       task.Title,
			Description: task.Description,
			Status:      domain.TaskStatus(task.Status),
			CreatedBy:   task.CreatedBy,
			AssigneeID:  task.AssigneeID,
			CreatedAt:   task.CreatedAt.UTC(),
			UpdatedAt:   task.UpdatedAt.UTC(),
			ClosedAt:    utcPtr(task.ClosedAt),
			Version:     task.Version,
		})
	}
	return page, nil
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	utc := t.UTC()
	return &utc
}
