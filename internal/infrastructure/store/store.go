package store

import (
	"time"

	"rate-limiter/internal/domain"
)

type Store interface {
	Check(key string, rule domain.Rule, now time.Time, cost int64) domain.CheckResponse
	Close() error
}
