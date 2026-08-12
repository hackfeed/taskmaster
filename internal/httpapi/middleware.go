package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/hackfeed/taskmaster/internal/domain"
)

const (
	ctxKeyUserID    = "user_id"
	ctxKeyRequestID = "request_id"
	ctxKeyLogger    = "logger"
)

func userID(c *gin.Context) (int64, error) {
	id, ok := c.Value(ctxKeyUserID).(int64)
	if !ok || id == 0 {
		return 0, domain.ErrUnauthorized
	}
	return id, nil
}

func loggerFrom(c *gin.Context) *slog.Logger {
	if l, ok := c.Value(ctxKeyLogger).(*slog.Logger); ok {
		return l
	}
	return slog.Default()
}

func requestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-Id")
		if id == "" {
			id = newRequestID()
		}
		c.Set(ctxKeyRequestID, id)
		c.Header("X-Request-Id", id)
		c.Next()
	}
}

func newRequestID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(buf)
}

func loggingMiddleware(base *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetString(ctxKeyRequestID)
		reqLogger := base.With(
			"request_id", requestID,
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
		)
		c.Set(ctxKeyLogger, reqLogger)

		started := time.Now()
		c.Next()

		reqLogger.Info("request handled",
			"status", c.Writer.Status(),
			"bytes", c.Writer.Size(),
			"duration_ms", time.Since(started).Milliseconds(),
			"remote_ip", c.ClientIP(),
		)
	}
}

func recoveryMiddleware() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		loggerFrom(c).Error("panic in handler", "panic", recovered)
		c.AbortWithStatusJSON(http.StatusInternalServerError, ErrorBody{Error: ErrorDetail{
			Code:    "internal_error",
			Message: "internal server error",
		}})
	})
}

type tokenParser interface {
	Parse(token string) (int64, error)
}

func authMiddleware(tokens tokenParser) gin.HandlerFunc {
	return func(c *gin.Context) {
		scheme, token, found := strings.Cut(c.GetHeader("Authorization"), " ")
		if !found || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
			abortWithError(c, domain.ErrUnauthorized)
			return
		}

		id, err := tokens.Parse(strings.TrimSpace(token))
		if err != nil {
			abortWithError(c, domain.ErrUnauthorized)
			return
		}

		c.Set(ctxKeyUserID, id)
		c.Set(ctxKeyLogger, loggerFrom(c).With("user_id", id))
		c.Next()
	}
}

type limiter interface {
	Allow(key string) bool
	Limit() int
}

func rateLimitMiddleware(l limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := "ip:" + c.ClientIP()
		if id, ok := c.Value(ctxKeyUserID).(int64); ok && id != 0 {
			key = "user:" + strconv.FormatInt(id, 10)
		}

		c.Header("X-RateLimit-Limit", strconv.Itoa(l.Limit()))
		if !l.Allow(key) {
			abortWithError(c, domain.ErrRateLimited)
			return
		}
		c.Next()
	}
}

func pathID(c *gin.Context, name string) (int64, error) {
	value, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || value <= 0 {
		return 0, domain.Invalid(name, "must be a positive integer")
	}
	return value, nil
}

func userAndPathID(c *gin.Context, name string) (callerID, pathValue int64, err error) {
	callerID, err = userID(c)
	if err != nil {
		return 0, 0, err
	}
	pathValue, err = pathID(c, name)
	if err != nil {
		return 0, 0, err
	}
	return callerID, pathValue, nil
}
