package domain

import (
	"testing"
	"time"
)

func TestTokenBucket_AllowsUpToLimit(t *testing.T) {
	alg := &TokenBucketAlgorithm{RefillInterval: time.Second}
	now := time.Now()
	var state interface{}

	for i := int64(0); i < 10; i++ {
		allowed, remaining, _, s := alg.Check(10, 1, state, now)
		state = s
		if !allowed {
			t.Fatalf("request %d should be allowed", i)
		}
		if remaining != 10-1-i {
			t.Fatalf("remaining: got %d, want %d", remaining, 10-1-i)
		}
	}

	allowed, _, retryAfter, _ := alg.Check(10, 1, state, now)
	if allowed {
		t.Fatal("11th request should be denied")
	}
	if retryAfter <= 0 {
		t.Fatal("retryAfter should be positive when denied")
	}
}

func TestTokenBucket_RefillsOverTime(t *testing.T) {
	alg := &TokenBucketAlgorithm{RefillInterval: time.Second}
	now := time.Now()
	var state interface{}

	for i := 0; i < 10; i++ {
		_, _, _, s := alg.Check(10, 1, state, now)
		state = s
	}

	later := now.Add(time.Second)
	allowed, _, _, _ := alg.Check(10, 1, state, later)
	if !allowed {
		t.Fatal("should be allowed after one refill interval")
	}
}

func TestTokenBucket_Cost(t *testing.T) {
	alg := &TokenBucketAlgorithm{RefillInterval: time.Second}
	now := time.Now()
	var state interface{}

	allowed, remaining, _, state := alg.Check(10, 5, state, now)
	if !allowed {
		t.Fatal("cost-5 request should be allowed with limit 10")
	}
	if remaining != 5 {
		t.Fatalf("remaining: got %d, want 5", remaining)
	}

	allowed, _, _, _ = alg.Check(10, 6, state, now)
	if allowed {
		t.Fatal("cost-6 request should be denied when only 5 remain")
	}
}

func TestFixedWindow_AllowsUpToLimit(t *testing.T) {
	alg := &FixedWindowAlgorithm{Window: time.Minute}
	now := time.Now()
	var state interface{}

	for i := int64(0); i < 5; i++ {
		allowed, remaining, _, s := alg.Check(5, 1, state, now)
		state = s
		if !allowed {
			t.Fatalf("request %d should be allowed", i)
		}
		if remaining != 5-1-i {
			t.Fatalf("remaining: got %d, want %d", remaining, 5-1-i)
		}
	}

	allowed, _, retryAfter, _ := alg.Check(5, 1, state, now)
	if allowed {
		t.Fatal("6th request should be denied")
	}
	if retryAfter <= 0 {
		t.Fatal("retryAfter should be positive when denied")
	}
}

func TestFixedWindow_ResetsAfterWindow(t *testing.T) {
	alg := &FixedWindowAlgorithm{Window: time.Minute}
	now := time.Now()
	var state interface{}

	for i := 0; i < 5; i++ {
		_, _, _, s := alg.Check(5, 1, state, now)
		state = s
	}

	later := now.Add(time.Minute + time.Millisecond)
	allowed, _, _, _ := alg.Check(5, 1, state, later)
	if !allowed {
		t.Fatal("should be allowed after window reset")
	}
}

func TestFixedWindow_Cost(t *testing.T) {
	alg := &FixedWindowAlgorithm{Window: time.Minute}
	now := time.Now()
	var state interface{}

	allowed, remaining, _, state := alg.Check(10, 7, state, now)
	if !allowed {
		t.Fatal("cost-7 should be allowed with limit 10")
	}
	if remaining != 3 {
		t.Fatalf("remaining: got %d, want 3", remaining)
	}

	allowed, _, _, _ = alg.Check(10, 4, state, now)
	if allowed {
		t.Fatal("cost-4 should be denied when only 3 remain")
	}
}

func TestSlidingWindow_AllowsUpToLimit(t *testing.T) {
	alg := &SlidingWindowAlgorithm{Window: time.Minute}
	now := time.Now()
	var state interface{}

	for i := 0; i < 10; i++ {
		allowed, _, _, s := alg.Check(10, 1, state, now)
		state = s
		if !allowed {
			t.Fatalf("request %d should be allowed", i)
		}
	}

	allowed, _, _, _ := alg.Check(10, 1, state, now)
	if allowed {
		t.Fatal("11th request should be denied")
	}
}

func TestSlidingWindow_CarriesForwardPreviousWindow(t *testing.T) {
	alg := &SlidingWindowAlgorithm{Window: time.Minute}
	base := time.Now()
	var state interface{}

	for i := 0; i < 10; i++ {
		_, _, _, s := alg.Check(10, 1, state, base)
		state = s
	}

	atRollover := base.Add(90 * time.Second)
	_, _, _, state = alg.Check(10, 1, state, atRollover)

	later := atRollover.Add(30 * time.Second)
	allowed := 0
	for i := 0; i < 6; i++ {
		ok, _, _, s := alg.Check(10, 1, state, later)
		state = s
		if ok {
			allowed++
		}
	}
	if allowed != 5 {
		t.Fatalf("expected 5 allowed at 50%% window overlap, got %d", allowed)
	}
}

func TestSlidingWindow_StaleDataIgnored(t *testing.T) {
	alg := &SlidingWindowAlgorithm{Window: time.Minute}
	base := time.Now()
	var state interface{}

	for i := 0; i < 10; i++ {
		_, _, _, s := alg.Check(10, 1, state, base)
		state = s
	}

	farFuture := base.Add(3 * time.Minute)
	allowed, _, _, _ := alg.Check(10, 1, state, farFuture)
	if !allowed {
		t.Fatal("should be allowed when previous data is too old")
	}
}
