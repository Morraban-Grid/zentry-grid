package limit

import (
	"context"
	"crypto/rand"
	"testing"
	"time"

	"github.com/leanovate/gopter"
	"github.com/leanovate/gopter/gen"
	"github.com/leanovate/gopter/prop"

	"github.com/Morraban-Grid/zentry-grid/internal/testenv"
)

func TestLimitProperties(t *testing.T) {
	db := testenv.Redis(t)
	ctx := context.Background()
	// A fixed clock keeps every request of a case in the same window.
	now := time.Now()
	limiter := func(requests int, at time.Time) *Limiter {
		l := New(db, requests, time.Minute)
		l.now = func() time.Time { return at }
		return l
	}
	properties := gopter.NewProperties(nil)

	properties.Property("instances together allow min(sent, limit)", prop.ForAll(
		func(limit, sent int) bool {
			subject := rand.Text()
			instances := []*Limiter{limiter(limit, now), limiter(limit, now)}
			allowed := 0
			for i := range sent {
				ok, retry, err := instances[i%2].Allow(ctx, subject)
				if err != nil || (!ok && (retry <= 0 || retry > time.Minute)) {
					return false
				}
				if ok {
					allowed++
				}
			}
			return allowed == min(sent, limit)
		}, gen.IntRange(1, 20), gen.IntRange(0, 40)))

	properties.Property("subjects and windows are independent", prop.ForAll(
		func(limit int) bool {
			first, second := rand.Text(), rand.Text()
			l := limiter(limit, now)
			for range limit + 1 {
				if _, _, err := l.Allow(ctx, first); err != nil {
					return false
				}
			}
			other, _, err1 := l.Allow(ctx, second)
			later, _, err2 := limiter(limit, now.Add(time.Minute)).Allow(ctx, first)
			return err1 == nil && err2 == nil && other && later
		}, gen.IntRange(1, 10)))

	properties.TestingRun(t)
}
