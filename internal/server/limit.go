package server

import (
	"math"
	"net"
	"net/http"
	"strconv"
)

// limitByIP limits the public endpoints. The address is the one of the
// connection, because forwarding headers can be forged.
func (h handlers) limitByIP(next http.Handler) http.Handler {
	return h.limit(next, func(r *http.Request) string {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		return "ip:" + host
	})
}

// limitByUser must run after authenticate.
func (h handlers) limitByUser(next http.Handler) http.Handler {
	return h.limit(next, func(r *http.Request) string { return "user:" + claimsFrom(r.Context()).Subject })
}

func (h handlers) limit(next http.Handler, subject func(*http.Request) string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		allowed, retryAfter, err := h.limiter.Allow(r.Context(), subject(r))
		if err != nil {
			h.log.Error().Err(err).Msg("rate limiter unavailable")
			writeError(w, http.StatusServiceUnavailable, "service unavailable")
			return
		}
		if !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retryAfter.Seconds()))))
			writeError(w, http.StatusTooManyRequests, "too many requests")
			return
		}
		next.ServeHTTP(w, r)
	})
}
