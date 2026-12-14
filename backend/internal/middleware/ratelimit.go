package middleware

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"github.com/chargespot/backend/internal/httpx"
)

// RateLimiter is an in-memory per-IP token bucket. Suitable for a single API instance;
// a shared store (e.g. Redis) would be needed behind a load balancer.
type RateLimiter struct {
	mu       sync.Mutex
	visitors map[string]*visitor
	limit    rate.Limit
	burst    int
}

type visitor struct {
	lim  *rate.Limiter
	seen time.Time
}

// NewRateLimiter allows `perMinute` requests per minute per IP with the given burst.
func NewRateLimiter(perMinute, burst int) *RateLimiter {
	rl := &RateLimiter{
		visitors: make(map[string]*visitor),
		limit:    rate.Limit(float64(perMinute) / 60.0),
		burst:    burst,
	}
	go rl.cleanup()
	return rl
}

func (rl *RateLimiter) get(key string) *rate.Limiter {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	v, ok := rl.visitors[key]
	if !ok {
		v = &visitor{lim: rate.NewLimiter(rl.limit, rl.burst)}
		rl.visitors[key] = v
	}
	v.seen = time.Now()
	return v.lim
}

func (rl *RateLimiter) cleanup() {
	for range time.Tick(5 * time.Minute) {
		rl.mu.Lock()
		for k, v := range rl.visitors {
			if time.Since(v.seen) > 15*time.Minute {
				delete(rl.visitors, k)
			}
		}
		rl.mu.Unlock()
	}
}

// Middleware rejects requests over the limit with 429 and a Retry-After header.
func (rl *RateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		lim := rl.get(c.ClientIP() + "|" + c.FullPath())
		if r := lim.Reserve(); !r.OK() || r.Delay() > 0 {
			retry := 1
			if r.OK() {
				retry = int(math.Ceil(r.Delay().Seconds()))
				r.Cancel()
			}
			c.Header("Retry-After", strconv.Itoa(retry))
			httpx.Fail(c, httpx.New(http.StatusTooManyRequests, "rate_limited",
				"Too many attempts. Please wait a moment and try again.").
				WithDetails(map[string]any{"retry_after_seconds": retry}))
			return
		}
		c.Next()
	}
}
