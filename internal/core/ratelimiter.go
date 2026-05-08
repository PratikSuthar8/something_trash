package core

import (
    "context"
    "net/http"
    "os"
    "sync"
    "time"

    "github.com/go-redis/redis/v8"
    "github.com/jackc/pgx/v5/pgxpool"
)

type RateLimiter struct {
    mu       sync.Mutex
    buckets  map[string]*bucket
    rate     int
    burst    int
    redis    *redis.Client
    useRedis bool
    pool     *pgxpool.Pool
}

type bucket struct {
    tokens int
    last   time.Time
}

func NewRateLimiter(pool *pgxpool.Pool, rate, burst int) *RateLimiter {
    rl := &RateLimiter{
        buckets: make(map[string]*bucket),
        rate:    rate,
        burst:   burst,
        pool:    pool,
    }
    redisURL := os.Getenv("REDIS_URL")
    if redisURL == "" {
        redisURL = "localhost:6379"
    }
    rl.redis = redis.NewClient(&redis.Options{Addr: redisURL})
    if _, err := rl.redis.Ping(context.Background()).Result(); err == nil {
        rl.useRedis = true
    }
    return rl
}

func (rl *RateLimiter) Allow(key string) bool {
    if rl.useRedis {
        ctx := context.Background()
        now := time.Now().Unix()
        windowStart := now - 1
        rl.redis.ZRemRangeByScore(ctx, "rl:"+key, "0", string(rune(windowStart)))
        count, _ := rl.redis.ZCard(ctx, "rl:"+key).Result()
        if count >= int64(rl.burst) {
            return false
        }
        rl.redis.ZAdd(ctx, "rl:"+key, &redis.Z{Score: float64(now), Member: now})
        rl.redis.Expire(ctx, "rl:"+key, 2*time.Second)
        return true
    }

    rl.mu.Lock()
    defer rl.mu.Unlock()
    now := time.Now()
    b, ok := rl.buckets[key]
    if !ok {
        b = &bucket{tokens: rl.burst - 1, last: now}
        rl.buckets[key] = b
        return true
    }
    elapsed := now.Sub(b.last).Seconds()
    b.tokens += int(elapsed * float64(rl.rate))
    if b.tokens > rl.burst {
        b.tokens = rl.burst
    }
    b.last = now
    if b.tokens > 0 {
        b.tokens--
        return true
    }
    return false
}

func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        tenant := r.Header.Get("X-Tenant-ID")
        if tenant == "" {
            tenant = "anonymous"
        }
        if !rl.Allow(tenant) {
            if rl.pool != nil {
                rl.pool.Exec(context.Background(),
                    "INSERT INTO core.rate_limit_log (tenant_id, ip_address, endpoint) VALUES ($1, $2, $3)",
                    r.Context().Value("tenant_id"), r.RemoteAddr, r.URL.Path)
            }
            http.Error(w, `{"error":"rate limit exceeded"}`, http.StatusTooManyRequests)
            return
        }
        next.ServeHTTP(w, r)
    })
}
