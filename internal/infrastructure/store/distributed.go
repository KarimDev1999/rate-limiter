package store

import (
	"context"
	"time"

	"rate-limiter/internal/cluster"
	"rate-limiter/internal/domain"
)

type DistributedStore struct {
	local   *MemoryStore
	cluster *cluster.ClusterManager
}

func NewDistributedStore(cm *cluster.ClusterManager) *DistributedStore {
	return &DistributedStore{
		local:   NewMemoryStore(),
		cluster: cm,
	}
}

func (d *DistributedStore) Check(key string, rule domain.Rule, now time.Time, cost int64) domain.CheckResponse {
	if d.cluster != nil && !d.cluster.IsLocal(key) {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()

		resp, err := d.cluster.Check(ctx, key, rule, cost)
		if err == nil {
			return resp
		}
	}

	return d.local.Check(key, rule, now, cost)
}

func (d *DistributedStore) Close() error {
	return nil
}
