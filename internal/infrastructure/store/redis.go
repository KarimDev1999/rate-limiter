package store

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"sync"
	"time"

	"rate-limiter/internal/domain"

	redis "github.com/redis/go-redis/v9"
)

//go:embed scripts/token_bucket.lua
var tokenBucketScript string

//go:embed scripts/fixed_window.lua
var fixedWindowScript string

//go:embed scripts/sliding_window.lua
var slidingWindowScript string

type RedisStore struct {
	client           *redis.Client
	mu               sync.RWMutex
	tokenBucketSHA   string
	fixedWindowSHA   string
	slidingWindowSHA string
}

func NewRedisStore(addr string, password string, db int) *RedisStore {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})
	return &RedisStore{client: client}
}

func (r *RedisStore) LoadScripts(ctx context.Context) error {
	tb := r.client.ScriptLoad(ctx, tokenBucketScript)
	if err := tb.Err(); err != nil {
		return fmt.Errorf("load token_bucket script: %w", err)
	}
	fw := r.client.ScriptLoad(ctx, fixedWindowScript)
	if err := fw.Err(); err != nil {
		return fmt.Errorf("load fixed_window script: %w", err)
	}
	sw := r.client.ScriptLoad(ctx, slidingWindowScript)
	if err := sw.Err(); err != nil {
		return fmt.Errorf("load sliding_window script: %w", err)
	}

	r.mu.Lock()
	r.tokenBucketSHA = tb.Val()
	r.fixedWindowSHA = fw.Val()
	r.slidingWindowSHA = sw.Val()
	r.mu.Unlock()
	return nil
}

func (r *RedisStore) Check(ctx context.Context, key string, rule domain.Rule, now time.Time, cost int64) (domain.CheckResponse, error) {
	nowMs := now.UnixMilli()
	windowMs := rule.Window.Milliseconds()

	switch rule.Algorithm {
	case domain.TokenBucket:
		return r.checkTokenBucket(ctx, key, rule, nowMs, cost)
	case domain.FixedWindow:
		return r.checkFixedWindow(ctx, key, rule, nowMs, windowMs, cost)
	case domain.SlidingWindow:
		return r.checkSlidingWindow(ctx, key, rule, nowMs, windowMs, cost)
	default:
		return r.checkFixedWindow(ctx, key, rule, nowMs, windowMs, cost)
	}
}

func (r *RedisStore) checkTokenBucket(ctx context.Context, key string, rule domain.Rule, nowMs int64, cost int64) (domain.CheckResponse, error) {
	refillIntervalSec := rule.Window.Seconds()
	if refillIntervalSec == 0 {
		refillIntervalSec = 1
	}

	r.mu.RLock()
	sha := r.tokenBucketSHA
	r.mu.RUnlock()

	res, err := r.client.EvalSha(ctx, sha, []string{key},
		rule.Limit, refillIntervalSec, nowMs, cost,
	).Result()
	if err != nil {
		if !isNoscript(err) {
			return domain.CheckResponse{}, err
		}
		newSHA := r.client.ScriptLoad(ctx, tokenBucketScript).Val()
		r.mu.Lock()
		r.tokenBucketSHA = newSHA
		r.mu.Unlock()
		res, err = r.client.Eval(ctx, tokenBucketScript, []string{key},
			rule.Limit, refillIntervalSec, nowMs, cost,
		).Result()
		if err != nil {
			return domain.CheckResponse{}, err
		}
	}

	return parseResult(res, rule.Limit)
}

func (r *RedisStore) checkFixedWindow(ctx context.Context, key string, rule domain.Rule, nowMs int64, windowMs int64, cost int64) (domain.CheckResponse, error) {
	r.mu.RLock()
	sha := r.fixedWindowSHA
	r.mu.RUnlock()

	res, err := r.client.EvalSha(ctx, sha, []string{key},
		rule.Limit, windowMs, nowMs, cost,
	).Result()
	if err != nil {
		if !isNoscript(err) {
			return domain.CheckResponse{}, err
		}
		newSHA := r.client.ScriptLoad(ctx, fixedWindowScript).Val()
		r.mu.Lock()
		r.fixedWindowSHA = newSHA
		r.mu.Unlock()
		res, err = r.client.Eval(ctx, fixedWindowScript, []string{key},
			rule.Limit, windowMs, nowMs, cost,
		).Result()
		if err != nil {
			return domain.CheckResponse{}, err
		}
	}

	return parseResult(res, rule.Limit)
}

func (r *RedisStore) checkSlidingWindow(ctx context.Context, key string, rule domain.Rule, nowMs int64, windowMs int64, cost int64) (domain.CheckResponse, error) {
	r.mu.RLock()
	sha := r.slidingWindowSHA
	r.mu.RUnlock()

	res, err := r.client.EvalSha(ctx, sha, []string{key},
		rule.Limit, windowMs, nowMs, cost,
	).Result()
	if err != nil {
		if !isNoscript(err) {
			return domain.CheckResponse{}, err
		}
		newSHA := r.client.ScriptLoad(ctx, slidingWindowScript).Val()
		r.mu.Lock()
		r.slidingWindowSHA = newSHA
		r.mu.Unlock()
		res, err = r.client.Eval(ctx, slidingWindowScript, []string{key},
			rule.Limit, windowMs, nowMs, cost,
		).Result()
		if err != nil {
			return domain.CheckResponse{}, err
		}
	}

	return parseResult(res, rule.Limit)
}

func (r *RedisStore) Close() error {
	return r.client.Close()
}

func (r *RedisStore) CheckNoCtx(key string, rule domain.Rule, now time.Time, cost int64) domain.CheckResponse {
	resp, err := r.Check(context.Background(), key, rule, now, cost)
	if err != nil {
		log.Printf("rate-limiter: redis error for key=%q rule=%q: %v; denying request", key, rule.Name, err)
		return domain.CheckResponse{
			Allowed:      false,
			Remaining:    0,
			RetryAfterMs: 1000,
			Limit:        rule.Limit,
		}
	}
	return resp
}

func isNoscript(err error) bool {
	return err != nil && err.Error() == "NOSCRIPT No matching script. Please use EVAL."
}

func parseResult(res interface{}, limit int64) (domain.CheckResponse, error) {
	arr, ok := res.([]interface{})
	if !ok || len(arr) < 3 {
		return domain.CheckResponse{}, fmt.Errorf("unexpected redis result: %v", res)
	}
	allowed := arr[0].(int64) == 1
	remaining := arr[1].(int64)
	retryAfterMs := arr[2].(int64)
	return domain.CheckResponse{
		Allowed:      allowed,
		Remaining:    remaining,
		RetryAfterMs: retryAfterMs,
		Limit:        limit,
	}, nil
}

type DistributedStoreAdapter struct {
	Store *RedisStore
}

func (d *DistributedStoreAdapter) Check(key string, rule domain.Rule, now time.Time, cost int64) domain.CheckResponse {
	return d.Store.CheckNoCtx(key, rule, now, cost)
}

func (d *DistributedStoreAdapter) Close() error {
	return d.Store.Close()
}
