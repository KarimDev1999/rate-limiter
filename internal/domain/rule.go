package domain

import (
	"fmt"
	"time"
)

type Rule struct {
	Name      string        `yaml:"name"`
	Limit     int64         `yaml:"limit"`
	Window    time.Duration `yaml:"window"`
	Algorithm AlgorithmType `yaml:"algorithm"`
}

func (r Rule) Validate() error {
	if r.Name == "" {
		return fmt.Errorf("rule name is required")
	}
	if r.Limit <= 0 {
		return fmt.Errorf("rule %q: limit must be positive", r.Name)
	}
	switch r.Algorithm {
	case TokenBucket, SlidingWindow, FixedWindow:
		return nil
	default:
		return fmt.Errorf("rule %q: unknown algorithm %q", r.Name, r.Algorithm)
	}
}

type CheckRequest struct {
	Key  string
	Rule string
	Cost int64
}

type CheckResponse struct {
	Allowed      bool
	Remaining    int64
	RetryAfterMs int64
	Limit        int64
}
