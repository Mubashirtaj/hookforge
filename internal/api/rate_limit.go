package midddleware

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type rateLimitBucket struct {
	tokens float64
	last   time.Time
}

type ProjectRateLimiter struct {
	mu              sync.Mutex
	buckets         map[string]rateLimitBucket
	tokensPerSecond float64
	burst           float64
}

func NewProjectRateLimiter(requests int, interval time.Duration, burst int) *ProjectRateLimiter {
	if requests <= 0 {
		requests = 60
	}
	if interval <= 0 {
		interval = time.Minute
	}
	if burst <= 0 {
		burst = requests
	}
	return &ProjectRateLimiter{
		buckets:         make(map[string]rateLimitBucket),
		tokensPerSecond: float64(requests) / interval.Seconds(),
		burst:           float64(burst),
	}
}

func (l *ProjectRateLimiter) Allow(projectID string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	bucket, ok := l.buckets[projectID]
	if !ok {
		bucket = rateLimitBucket{tokens: l.burst, last: now}
	}
	if now.After(bucket.last) {
		bucket.tokens = math.Min(l.burst, bucket.tokens+now.Sub(bucket.last).Seconds()*l.tokensPerSecond)
		bucket.last = now
	}
	if bucket.tokens >= 1 {
		bucket.tokens--
		l.buckets[projectID] = bucket
		return true, 0
	}
	wait := time.Duration(math.Ceil((1 - bucket.tokens) / l.tokensPerSecond * float64(time.Second)))
	l.buckets[projectID] = bucket
	return false, wait
}

func ProjectRateLimitMiddleware(limiter *ProjectRateLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		projectID := ProjectIDFromContext(r.Context())
		if projectID == "" {
			writeAPIError(w, http.StatusUnauthorized, "project authentication required")
			return
		}
		allowed, retryAfter := limiter.Allow(projectID, time.Now())
		if !allowed {
			seconds := int(math.Ceil(retryAfter.Seconds()))
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			writeAPIError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		next.ServeHTTP(w, r)
	})
}
