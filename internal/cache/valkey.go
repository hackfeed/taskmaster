package cache

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"time"

	"github.com/failsafe-go/failsafe-go"
	"github.com/failsafe-go/failsafe-go/circuitbreaker"
	"github.com/valkey-io/valkey-go"

	"github.com/hackfeed/taskmaster/internal/config"
)

var errMiss = errors.New("cache miss")

const (
	breakerFailureThreshold = 5
	breakerSuccessThreshold = 1
	breakerOpenDelay        = 15 * time.Second
)

type Client struct {
	valkey  valkey.Client
	log     *slog.Logger
	breaker circuitbreaker.CircuitBreaker[any]
}

func New(cfg config.Valkey, log *slog.Logger) (*Client, error) {
	client, err := valkey.NewClient(valkey.ClientOption{
		InitAddress:      []string{cfg.Addr()},
		Username:         cfg.Username,
		Password:         cfg.Password,
		SelectDB:         cfg.DB,
		Dialer:           net.Dialer{Timeout: 2 * time.Second},
		ConnWriteTimeout: 3 * time.Second,
		DisableCache:     true,
	})
	if err != nil {
		return nil, fmt.Errorf("connect to valkey: %w", err)
	}

	breaker := circuitbreaker.NewBuilder[any]().
		HandleIf(func(_ any, err error) bool {
			return err != nil && !errors.Is(err, errMiss)
		}).
		WithFailureThreshold(breakerFailureThreshold).
		WithSuccessThreshold(breakerSuccessThreshold).
		WithDelay(breakerOpenDelay).
		OnStateChanged(func(e circuitbreaker.StateChangedEvent) {
			log.Warn("valkey circuit breaker changed state",
				"from", e.OldState.String(), "to", e.NewState.String())
		}).
		Build()

	return &Client{valkey: client, log: log, breaker: breaker}, nil
}

func (c *Client) Ping(ctx context.Context) error {
	if err := c.valkey.Do(ctx, c.valkey.B().Ping().Build()).Error(); err != nil {
		return fmt.Errorf("ping valkey: %w", err)
	}
	return nil
}

func (c *Client) Close() { c.valkey.Close() }

func (c *Client) get(ctx context.Context, key string) ([]byte, error) {
	value, err := failsafe.WithAny[[]byte](c.breaker).WithContext(ctx).Get(func() ([]byte, error) {
		value, err := c.valkey.Do(ctx, c.valkey.B().Get().Key(key).Build()).AsBytes()
		if valkey.IsValkeyNil(err) {
			return nil, errMiss
		}
		return value, err
	})
	if err != nil {
		return nil, c.classify("get", key, err)
	}
	return value, nil
}

func (c *Client) set(ctx context.Context, key string, value []byte, ttl time.Duration) {
	err := failsafe.WithAny[any](c.breaker).WithContext(ctx).Run(func() error {
		cmd := c.valkey.B().Set().Key(key).Value(valkey.BinaryString(value)).Ex(ttl).Build()
		return c.valkey.Do(ctx, cmd).Error()
	})
	if err != nil {
		_ = c.classify("set", key, err)
	}
}

func (c *Client) incr(ctx context.Context, key string) error {
	err := failsafe.WithAny[any](c.breaker).WithContext(ctx).Run(func() error {
		return c.valkey.Do(ctx, c.valkey.B().Incr().Key(key).Build()).Error()
	})
	if err != nil {
		return c.classify("incr", key, err)
	}
	return nil
}

func (c *Client) classify(op, key string, err error) error {
	switch {
	case errors.Is(err, errMiss):
		return errMiss
	case errors.Is(err, circuitbreaker.ErrOpen):
		c.log.Debug("valkey circuit is open, skipping cache", "operation", op, "key", key)
	default:
		c.log.Warn("valkey command failed", "operation", op, "key", key, "error", err)
	}
	return err
}
