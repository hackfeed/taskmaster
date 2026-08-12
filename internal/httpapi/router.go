package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	"github.com/hackfeed/taskmaster/docs"
	"github.com/hackfeed/taskmaster/internal/service"
)

type Deps struct {
	Auth    *service.Auth
	Teams   *service.Team
	Tasks   *service.Task
	Stats   *service.Stats
	Tokens  tokenParser
	Limiter limiter
	Logger  *slog.Logger
	Ready   func(ctx context.Context) error
}

type handlers struct {
	auth  *service.Auth
	teams *service.Team
	tasks *service.Task
	stats *service.Stats
	ready func(ctx context.Context) error
}

func NewRouter(d Deps) *gin.Engine {
	h := &handlers{auth: d.Auth, teams: d.Teams, tasks: d.Tasks, stats: d.Stats, ready: d.Ready}

	binding.EnableDecoderDisallowUnknownFields = true
	docs.SwaggerInfo.BasePath = "/"

	engine := gin.New()
	engine.Use(requestIDMiddleware(), loggingMiddleware(d.Logger), recoveryMiddleware())
	engine.HandleMethodNotAllowed = true
	engine.NoRoute(notFound)
	engine.NoMethod(methodNotAllowed)

	engine.GET("/health", h.health)
	engine.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	engine.GET("/docs", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/swagger/index.html")
	})

	throttle := []gin.HandlerFunc{}
	if d.Limiter != nil {
		throttle = append(throttle, rateLimitMiddleware(d.Limiter))
	}

	v1 := engine.Group("/api/v1")

	public := v1.Group("", throttle...)
	public.POST("/register", h.register)
	public.POST("/login", h.login)

	private := v1.Group("", append([]gin.HandlerFunc{authMiddleware(d.Tokens)}, throttle...)...)
	private.GET("/me", h.currentUser)

	private.POST("/teams", h.createTeam)
	private.GET("/teams", h.listTeams)
	private.GET("/teams/:id", h.getTeam)
	private.GET("/teams/:id/members", h.listTeamMembers)
	private.POST("/teams/:id/invite", h.inviteMember)
	private.PUT("/teams/:id/members/:user_id", h.changeMemberRole)
	private.GET("/teams/:id/stats", h.teamStats)

	private.POST("/tasks", h.createTask)
	private.GET("/tasks", h.listTasks)
	private.GET("/tasks/:id", h.getTask)
	private.PUT("/tasks/:id", h.updateTask)
	private.GET("/tasks/:id/history", h.taskHistory)
	private.POST("/tasks/:id/comments", h.addComment)
	private.GET("/tasks/:id/comments", h.listComments)

	return engine
}

// health godoc
//
//	@Summary		Liveness and dependency check
//	@Description	Reports whether MySQL and Valkey are reachable.
//	@Tags			system
//	@Produce		json
//	@Success		200	{object}	HealthResponse
//	@Failure		503	{object}	HealthResponse	"A dependency is unavailable"
//	@Router			/health [get]
func (h *handlers) health(c *gin.Context) {
	if h.ready != nil {
		if err := h.ready(c.Request.Context()); err != nil {
			loggerFrom(c).Warn("health check failed", "error", err)
			c.JSON(http.StatusServiceUnavailable, HealthResponse{Status: "degraded", Error: err.Error()})
			return
		}
	}
	c.JSON(http.StatusOK, HealthResponse{Status: "ok"})
}

func notFound(c *gin.Context) {
	c.JSON(http.StatusNotFound, ErrorBody{Error: ErrorDetail{
		Code:    "not_found",
		Message: "unknown endpoint",
	}})
}

func methodNotAllowed(c *gin.Context) {
	c.JSON(http.StatusMethodNotAllowed, ErrorBody{Error: ErrorDetail{
		Code:    "invalid_request",
		Message: "method is not allowed for this endpoint",
	}})
}
