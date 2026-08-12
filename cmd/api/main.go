package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/hackfeed/taskmaster/internal/auth"
	"github.com/hackfeed/taskmaster/internal/cache"
	"github.com/hackfeed/taskmaster/internal/config"
	"github.com/hackfeed/taskmaster/internal/httpapi"
	"github.com/hackfeed/taskmaster/internal/service"
	"github.com/hackfeed/taskmaster/internal/storage/mysql"
)

//	@title			Taskmaster API
//	@version		1.0
//	@description	REST API for managing tasks inside teams: role based access control, task history, cached listings and a single-query analytics report.
//	@description
//	@description	All endpoints except `/api/v1/register`, `/api/v1/login`, `/health` and this page require a bearer JWT obtained from `/api/v1/login`.
//	@description
//	@description	**Roles.** `owner` — everything inside the team: invite members, change roles, edit any task, read analytics. `admin` — invite members, edit any task, read analytics, but cannot touch the owner's role. `member` — read the team, its tasks, history and comments, create tasks, and edit only the tasks they created (fully) or are assigned to (status only).
//	@description
//	@description	**Errors.** Every error uses the same envelope: `{"error": {"code": "forbidden", "message": "...", "field": "assignee_id"}}`. Resources of other teams answer `404 not_found` instead of `403`, so their existence cannot be probed.

//	@contact.name	Taskmaster
//	@license.name	GNU General Public License v3.0

//	@host		localhost:8080
//	@BasePath	/
//	@schemes	http https

//	@securityDefinitions.apikey	BearerAuth
//	@in							header
//	@name						Authorization
//	@description				JWT from /api/v1/login, in the form `Bearer <token>`.

func main() {
	if err := run(); err != nil {
		slog.Error("service stopped with an error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	log := newLogger(cfg.LogLevel)
	slog.SetDefault(log)
	gin.SetMode(cfg.GinMode)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := mysql.Open(ctx, cfg.MySQL)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	if err := db.WaitReady(ctx, 30*time.Second); err != nil {
		return err
	}

	schemaVersion, err := db.SchemaVersion(ctx)
	if err != nil {
		return err
	}
	log.Info("database schema is ready", "schema_version", schemaVersion)

	valkey, err := cache.New(cfg.Valkey, log)
	if err != nil {
		return err
	}
	defer valkey.Close()
	if err := valkey.Ping(ctx); err != nil {
		log.Warn("valkey is not reachable at startup, continuing without cache", "error", err)
	}

	var (
		users     = mysql.NewUserRepository(db)
		teams     = mysql.NewTeamRepository(db)
		tasks     = mysql.NewTaskRepository(db)
		statsRepo = mysql.NewStatsRepository(db)
		taskCache = cache.NewTaskList(valkey, cfg.Cache.TasksTTL)
		tokens    = auth.NewTokenManager(cfg.JWT.Secret, cfg.JWT.TTL)
		deps      = httpapi.Deps{
			Auth:   service.NewAuth(users, tokens),
			Teams:  service.NewTeam(teams, users, db),
			Tasks:  service.NewTask(tasks, teams, db, taskCache),
			Stats:  service.NewStats(statsRepo, teams),
			Tokens: tokens,
			Logger: log,
			Ready: func(ctx context.Context) error {
				return errors.Join(db.Pool().PingContext(ctx), valkey.Ping(ctx))
			},
		}
	)
	if cfg.RateLimit.Enabled {
		deps.Limiter = cache.NewRateLimiter(cfg.RateLimit.Requests, cfg.RateLimit.Window)
	}

	server := &http.Server{
		Addr:         cfg.HTTP.Addr,
		Handler:      httpapi.NewRouter(deps),
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("http server started", "addr", cfg.HTTP.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	log.Info("service stopped")
	return nil
}

func newLogger(level string) *slog.Logger {
	var parsed slog.Level
	if err := parsed.UnmarshalText([]byte(level)); err != nil {
		parsed = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parsed}))
}
