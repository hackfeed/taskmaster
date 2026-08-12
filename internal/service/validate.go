package service

import (
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/hackfeed/taskmaster/internal/domain"
)

const (
	maxNameLen        = 255
	maxEmailLen       = 255
	minPasswordLen    = 8
	maxPasswordLen    = 72
	maxTitleLen       = 255
	maxDescriptionLen = 10000
	maxCommentLen     = 10000

	DefaultLimit = 20
	MaxLimit     = 100
)

func validateEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return "", domain.Invalid("email", "is required")
	}
	if utf8.RuneCountInString(email) > maxEmailLen {
		return "", domain.Invalid("email", "is too long")
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return "", domain.Invalid("email", "is not a valid email address")
	}
	return email, nil
}

func validatePassword(password string) error {
	if len(password) < minPasswordLen {
		return domain.Invalid("password", "must be at least 8 characters long")
	}
	if len(password) > maxPasswordLen {
		return domain.Invalid("password", "must be at most 72 characters long")
	}
	return nil
}

func validateName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", domain.Invalid("name", "is required")
	}
	if utf8.RuneCountInString(name) > maxNameLen {
		return "", domain.Invalid("name", "is too long")
	}
	return name, nil
}

func validateTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", domain.Invalid("title", "is required")
	}
	if utf8.RuneCountInString(title) > maxTitleLen {
		return "", domain.Invalid("title", "is too long")
	}
	return title, nil
}

func validateDescription(description string) (string, error) {
	if utf8.RuneCountInString(description) > maxDescriptionLen {
		return "", domain.Invalid("description", "is too long")
	}
	return description, nil
}

func validateComment(content string) (string, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return "", domain.Invalid("content", "is required")
	}
	if utf8.RuneCountInString(content) > maxCommentLen {
		return "", domain.Invalid("content", "is too long")
	}
	return content, nil
}

func NormalizePagination(limit, offset int) (normalizedLimit, normalizedOffset int) {
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
