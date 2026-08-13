package service

import (
	"errors"
	"testing"

	"github.com/hackfeed/taskmaster/internal/domain"
)

func TestCursorRoundTrip(t *testing.T) {
	filter := domain.TaskFilter{TeamID: 1, Status: ptr(domain.StatusTodo), AssigneeID: ptr(int64(7))}

	id, err := DecodeCursor(filter, EncodeCursor(filter, 42))
	if err != nil {
		t.Fatalf("decode own cursor: %v", err)
	}
	if id != 42 {
		t.Fatalf("cursor id = %d, want 42", id)
	}
}

func TestCursorIsBoundToItsFilter(t *testing.T) {
	issued := domain.TaskFilter{TeamID: 1, Status: ptr(domain.StatusTodo)}
	cursor := EncodeCursor(issued, 42)

	tests := []struct {
		name  string
		reuse domain.TaskFilter
	}{
		{"another team", domain.TaskFilter{TeamID: 2, Status: ptr(domain.StatusTodo)}},
		{"another status", domain.TaskFilter{TeamID: 1, Status: ptr(domain.StatusDone)}},
		{"no status", domain.TaskFilter{TeamID: 1}},
		{"extra assignee filter", domain.TaskFilter{TeamID: 1, Status: ptr(domain.StatusTodo), AssigneeID: ptr(int64(7))}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := DecodeCursor(tt.reuse, cursor)

			var validation *domain.ValidationError
			if !errors.As(err, &validation) || validation.Field != "cursor" {
				t.Fatalf("reusing a cursor with %s = %v, want a validation error on cursor", tt.name, err)
			}
		})
	}
}

func TestCursorRejectsGarbage(t *testing.T) {
	filter := domain.TaskFilter{TeamID: 1}

	for _, cursor := range []string{"not-base64!!", "", "MTIz", EncodeCursor(filter, 0)} {
		_, err := DecodeCursor(filter, cursor)

		var validation *domain.ValidationError
		if !errors.As(err, &validation) {
			t.Errorf("DecodeCursor(%q) = %v, want a validation error", cursor, err)
		}
	}
}

func TestCursorLimitDoesNotInvalidateIt(t *testing.T) {
	issued := domain.TaskFilter{TeamID: 1, Limit: 20, Offset: 40}
	resumed := domain.TaskFilter{TeamID: 1, Limit: 5}

	if _, err := DecodeCursor(resumed, EncodeCursor(issued, 42)); err != nil {
		t.Fatalf("changing the page size must not invalidate a cursor: %v", err)
	}
}
