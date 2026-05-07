package store

import (
	"hash/fnv"
	"sync"
	"time"

	"rate-limiter/internal/domain"
)

const (
	defaultShards   = 256
	entryTTL        = 5 * time.Minute
	janitorInterval = time.Minute
)

type StoreEntry struct {
	State      interface{}
	LastAccess time.Time
}

type Shard struct {
	mu      sync.Mutex
	entries map[string]*StoreEntry
}

type MemoryStore struct {
	shards   []*Shard
	done     chan struct{}
	stopOnce sync.Once
}

func NewMemoryStore() *MemoryStore {
	shards := make([]*Shard, defaultShards)
	for i := range shards {
		shards[i] = &Shard{entries: make(map[string]*StoreEntry)}
	}
	m := &MemoryStore{shards: shards, done: make(chan struct{})}
	go m.janitor()
	return m
}

func (m *MemoryStore) janitor() {
	ticker := time.NewTicker(janitorInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			cutoff := time.Now().Add(-entryTTL)
			for _, shard := range m.shards {
				shard.mu.Lock()
				for key, entry := range shard.entries {
					if entry.LastAccess.Before(cutoff) {
						delete(shard.entries, key)
					}
				}
				shard.mu.Unlock()
			}
		case <-m.done:
			return
		}
	}
}

func (m *MemoryStore) Check(key string, rule domain.Rule, now time.Time, cost int64) domain.CheckResponse {
	shard := m.getShard(key)
	alg := algorithmFor(rule)

	shard.mu.Lock()
	defer shard.mu.Unlock()

	var state interface{}
	if entry, ok := shard.entries[key]; ok {
		state = entry.State
	}

	allowed, remaining, retryAfter, newState := alg.Check(rule.Limit, cost, state, now)
	shard.entries[key] = &StoreEntry{State: newState, LastAccess: now}

	return domain.CheckResponse{
		Allowed:      allowed,
		Remaining:    remaining,
		RetryAfterMs: int64(retryAfter.Milliseconds()),
		Limit:        rule.Limit,
	}
}

func (m *MemoryStore) Close() error {
	m.stopOnce.Do(func() { close(m.done) })
	return nil
}

func (m *MemoryStore) getShard(key string) *Shard {
	h := fnv.New32a()
	h.Write([]byte(key))
	return m.shards[h.Sum32()%defaultShards]
}

func algorithmFor(rule domain.Rule) domain.Algorithm {
	switch rule.Algorithm {
	case domain.TokenBucket:
		interval := rule.Window
		if interval == 0 {
			interval = time.Second
		}
		return &domain.TokenBucketAlgorithm{RefillInterval: interval}
	case domain.SlidingWindow:
		return &domain.SlidingWindowAlgorithm{Window: rule.Window}
	case domain.FixedWindow:
		return &domain.FixedWindowAlgorithm{Window: rule.Window}
	default:
		return &domain.FixedWindowAlgorithm{Window: rule.Window}
	}
}
