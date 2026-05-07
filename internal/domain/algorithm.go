package domain

import "time"

type AlgorithmType string

const (
	TokenBucket   AlgorithmType = "token_bucket"
	SlidingWindow AlgorithmType = "sliding_window"
	FixedWindow   AlgorithmType = "fixed_window"
)

type Algorithm interface {
	Check(limit int64, cost int64, state interface{}, now time.Time) (allowed bool, remaining int64, retryAfter time.Duration, newState interface{})
}
