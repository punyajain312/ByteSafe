package httpapi

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Limit describes a token bucket: Burst requests may happen at once, and the
// bucket refills one token every Every. Burst 5 / Every 12s means "5 quick
// tries, then 5 per minute".
type Limit struct {
	Burst int
	Every time.Duration
}

// Limits are the rate limits applied to the API.
type Limits struct {
	// API covers every request, per client IP.
	API Limit
	// Auth covers signup, login and password change, per client IP. These
	// are the routes someone guessing passwords would hammer.
	Auth Limit
	// Session covers refresh and logout, per client IP. Every page load
	// refreshes once, so this is looser; a refresh token cannot be guessed,
	// so the limit only needs to stop floods.
	Session Limit
	// Login is per account (email), whatever IP the attempts come from. It
	// slows down password guessing against one account from many addresses.
	Login Limit
}

func DefaultLimits() Limits {
	return Limits{
		API:     Limit{Burst: 120, Every: 500 * time.Millisecond}, // 120 at once, then 2 per second
		Auth:    Limit{Burst: 10, Every: 6 * time.Second},         // 10 at once, then 10 per minute
		Session: Limit{Burst: 60, Every: time.Second},             // 60 at once, then 1 per second
		Login:   Limit{Burst: 8, Every: 30 * time.Second},         // 8 tries, then 2 per minute
	}
}

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// rateLimiter keeps one token bucket per key (an IP address or an email) in
// memory. That is correct for a single server process. With several servers
// behind a load balancer each would count separately, and the buckets would
// have to move to a shared store such as Redis.
type rateLimiter struct {
	limit    Limit
	mu       sync.Mutex
	visitors map[string]*visitor
	// backstop is a looser limit keyed on the address that cannot be forged.
	// See API.addresses.
	backstop *rateLimiter
}

// backstopFactor is how much more a single connecting address may do than a
// single client. It must be generous: every visitor who comes through the
// frontend shares a handful of connecting addresses (the frontend host's).
const backstopFactor = 20

func newRateLimiter(ctx context.Context, limit Limit) *rateLimiter {
	rl := &rateLimiter{limit: limit, visitors: make(map[string]*visitor)}
	rl.backstop = &rateLimiter{
		limit:    Limit{Burst: limit.Burst * backstopFactor, Every: limit.Every / backstopFactor},
		visitors: make(map[string]*visitor),
	}
	go rl.cleanupLoop(ctx)
	go rl.backstop.cleanupLoop(ctx)
	return rl
}

// allow reports whether key may make a request now. If not, retryAfter says
// how long until the next token is available.
func (rl *rateLimiter) allow(key string) (ok bool, retryAfter time.Duration) {
	rl.mu.Lock()
	v, found := rl.visitors[key]
	if !found {
		v = &visitor{limiter: rate.NewLimiter(rate.Every(rl.limit.Every), rl.limit.Burst)}
		rl.visitors[key] = v
	}
	v.lastSeen = time.Now()
	rl.mu.Unlock()

	res := v.limiter.Reserve()
	if delay := res.Delay(); delay > 0 {
		res.Cancel() // give the token back: a rejected request must not use one
		return false, delay
	}
	return true, 0
}

// cleanupLoop forgets keys that have been quiet long enough for their bucket
// to be full again, so the map cannot grow without bound.
func (rl *rateLimiter) cleanupLoop(ctx context.Context) {
	idle := time.Duration(rl.limit.Burst)*rl.limit.Every + time.Minute
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			rl.mu.Lock()
			for key, v := range rl.visitors {
				if time.Since(v.lastSeen) > idle {
					delete(rl.visitors, key)
				}
			}
			rl.mu.Unlock()
		}
	}
}

func writeRateLimited(w http.ResponseWriter, retryAfter time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retryAfter.Seconds()))))
	writeErrorBody(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Please wait a moment and try again.")
}

// limitByIP is middleware that applies rl per client, and its looser
// backstop per connecting address.
func (a *API) limitByIP(rl *rateLimiter) middleware {
	return func(next http.Handler) http.Handler {
		if rl == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			client, peer := a.addresses(r)
			if peer != client {
				if ok, retryAfter := rl.backstop.allow(peer); !ok {
					writeRateLimited(w, retryAfter)
					return
				}
			}
			if ok, retryAfter := rl.allow(client); !ok {
				writeRateLimited(w, retryAfter)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
