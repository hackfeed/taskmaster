package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/hackfeed/taskmaster/internal/domain"
)

type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code    string `json:"code" enums:"invalid_request,unauthorized,forbidden,not_found,already_exists,version_conflict,rate_limited,internal_error" example:"invalid_request"`
	Message string `json:"message" example:"is required"`
	Field   string `json:"field,omitempty" example:"title"`
}

func abortWithError(c *gin.Context, err error) {
	status, detail := describeError(err)
	if status >= http.StatusInternalServerError {
		loggerFrom(c).Error("request failed", "error", err)
	}
	c.AbortWithStatusJSON(status, ErrorBody{Error: detail})
}

func describeError(err error) (int, ErrorDetail) {
	var validation *domain.ValidationError
	if errors.As(err, &validation) {
		return http.StatusBadRequest, ErrorDetail{
			Code:    "invalid_request",
			Message: validation.Message,
			Field:   validation.Field,
		}
	}

	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		return http.StatusUnauthorized, ErrorDetail{
			Code:    "unauthorized",
			Message: "authentication required or credentials are invalid",
		}
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden, ErrorDetail{
			Code:    "forbidden",
			Message: "you do not have permission to perform this action",
		}
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, ErrorDetail{
			Code:    "not_found",
			Message: "resource does not exist or is not available to you",
		}
	case errors.Is(err, domain.ErrAlreadyExists):
		return http.StatusConflict, ErrorDetail{
			Code:    "already_exists",
			Message: "resource already exists",
		}
	case errors.Is(err, domain.ErrVersionConflict):
		return http.StatusConflict, ErrorDetail{
			Code:    "version_conflict",
			Message: "task was modified by someone else, reload it and retry",
		}
	case errors.Is(err, domain.ErrRateLimited):
		return http.StatusTooManyRequests, ErrorDetail{
			Code:    "rate_limited",
			Message: "too many requests, slow down",
		}
	default:
		return http.StatusInternalServerError, ErrorDetail{
			Code:    "internal_error",
			Message: "internal server error",
		}
	}
}

func bindJSON(c *gin.Context, dst any) error {
	if err := c.ShouldBindJSON(dst); err != nil {
		return domain.Invalid("", "request body is invalid: "+err.Error())
	}
	return nil
}

func bindQuery(c *gin.Context, dst any) error {
	if err := c.ShouldBindQuery(dst); err != nil {
		return domain.Invalid("", "query parameters are invalid: "+err.Error())
	}
	return nil
}
