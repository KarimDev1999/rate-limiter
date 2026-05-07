package domain

import "time"

type BucketState struct {
	Tokens     float64
	LastRefill time.Time
}

type TokenBucketAlgorithm struct {
	RefillInterval time.Duration
}

func (t *TokenBucketAlgorithm) Check(limit int64, cost int64, state interface{}, now time.Time) (bool, int64, time.Duration, interface{}) {
	bucket, ok := state.(*BucketState)
	if !ok || bucket == nil {
		bucket = &BucketState{
			Tokens:     float64(limit),
			LastRefill: now,
		}
	}

	refillInterval := t.RefillInterval
	if refillInterval == 0 {
		refillInterval = time.Second
	}

	elapsed := now.Sub(bucket.LastRefill).Seconds()
	intervalSec := refillInterval.Seconds()
	tokensToAdd := elapsed / intervalSec
	bucket.Tokens = min(float64(limit), bucket.Tokens+tokensToAdd)
	bucket.LastRefill = now

	fCost := float64(cost)
	if bucket.Tokens >= fCost {
		bucket.Tokens -= fCost
		remaining := int64(bucket.Tokens)
		return true, remaining, 0, bucket
	}

	deficit := fCost - bucket.Tokens
	waitSec := deficit / float64(limit) * intervalSec
	return false, 0, time.Duration(waitSec * 1e9), bucket
}
