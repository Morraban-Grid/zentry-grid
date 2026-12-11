// Package limit counts requests in fixed windows kept in Redis, so that every
// gateway instance shares the same limits.
package limit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Limiter allows a number of requests per subject in each window.
type Limiter struct {
	db       *redis.Client
	requests int64
	window   time.Duration
	now      func() time.Time
}

// New returns a limiter of requests per window.
func New(db *redis.Client, requests int, window time.Duration) *Limiter {
	return &Limiter{db: db, requests: int64(requests), window: window, now: time.Now}
}

// Allow counts a request. When it is over the limit, retryAfter is the time
// left until the next window.
func (l *Limiter) Allow(ctx context.Context, subject string) (allowed bool, retryAfter time.Duration, err error) {
	now := l.now()
	start := now.Truncate(l.window)
	key := fmt.Sprintf("rate:%s:%d", subject, start.UnixMilli())

	var count *redis.IntCmd
	_, err = l.db.TxPipelined(ctx, func(p redis.Pipeliner) error {
		count = p.Incr(ctx, key)
		p.Expire(ctx, key, l.window+time.Second)
		return nil
	})
	if err != nil {
		return false, 0, fmt.Errorf("rate limit: %w", err)
	}
	if count.Val() > l.requests {
		return false, start.Add(l.window).Sub(now), nil
	}
	return true, 0, nil
}
