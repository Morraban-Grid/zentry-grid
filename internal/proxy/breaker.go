package proxy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/sony/gobreaker/v2"
)

// ErrCircuitOpen is returned while an upstream is considered down.
var ErrCircuitOpen = errors.New("circuit open")

var errUnavailable = errors.New("upstream answered with a gateway error")

type breaker struct {
	next    http.RoundTripper
	circuit *gobreaker.TwoStepCircuitBreaker[any]
}

// NewBreaker wraps the transport of one upstream. After the given number of
// consecutive failures it rejects requests for the cooldown, then lets one
// trial request through.
func NewBreaker(next http.RoundTripper, failures uint32, cooldown time.Duration) http.RoundTripper {
	return &breaker{next: next, circuit: gobreaker.NewTwoStepCircuitBreaker[any](gobreaker.Settings{
		Timeout:     cooldown,
		MaxRequests: 1,
		ReadyToTrip: func(c gobreaker.Counts) bool { return c.ConsecutiveFailures >= failures },
		// A client that gives up says nothing about the upstream.
		IsExcluded: func(err error) bool { return errors.Is(err, context.Canceled) },
	})}
}

func (b *breaker) RoundTrip(r *http.Request) (*http.Response, error) {
	done, err := b.circuit.Allow()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCircuitOpen, err)
	}
	res, err := b.next.RoundTrip(r)
	switch {
	case err != nil:
		done(err)
	case res.StatusCode >= http.StatusBadGateway && res.StatusCode <= http.StatusGatewayTimeout:
		done(errUnavailable)
	default:
		done(nil)
	}
	return res, err
}
