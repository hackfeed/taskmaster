package cache

import (
	"sync"
	"time"

	"github.com/failsafe-go/failsafe-go/ratelimiter"
)

type RateLimiter struct {
	limit  uint
	window time.Duration

	mu        sync.Mutex
	limiters  map[string]*keyLimiter
	lastSweep time.Time
}

type keyLimiter struct {
	limiter  ratelimiter.RateLimiter[any]
	lastSeen time.Time
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	if limit < 0 {
		limit = 0
	}
	return &RateLimiter{
		limit:     uint(limit),
		window:    window,
		limiters:  make(map[string]*keyLimiter),
		lastSweep: time.Now(),
	}
}

func (l *RateLimiter) Limit() int            { return int(l.limit) }
func (l *RateLimiter) Window() time.Duration { return l.window }

func (l *RateLimiter) Allow(key string) bool {
	return l.limiterFor(key).TryAcquirePermit()
}

func (l *RateLimiter) limiterFor(key string) ratelimiter.RateLimiter[any] {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	l.sweep(now)

	entry, ok := l.limiters[key]
	if !ok {
		entry = &keyLimiter{limiter: ratelimiter.NewBursty[any](l.limit, l.window)}
		l.limiters[key] = entry
	}
	entry.lastSeen = now
	return entry.limiter
}

func (l *RateLimiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < l.window {
		return
	}
	l.lastSweep = now

	idleFor := 2 * l.window
	for key, entry := range l.limiters {
		if now.Sub(entry.lastSeen) > idleFor {
			delete(l.limiters, key)
		}
	}
}
