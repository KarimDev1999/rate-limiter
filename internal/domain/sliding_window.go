package domain

import "time"

type SlidingWindowState struct {
	CurrentCount int64
	PrevCount    int64
	WindowStart  time.Time
}

type SlidingWindowAlgorithm struct {
	Window time.Duration
}

func (s *SlidingWindowAlgorithm) Check(limit int64, cost int64, state interface{}, now time.Time) (bool, int64, time.Duration, interface{}) {
	window, ok := state.(*SlidingWindowState)
	windowDuration := s.Window
	if windowDuration == 0 {
		windowDuration = time.Minute
	}

	if !ok || window == nil {
		window = &SlidingWindowState{WindowStart: now}
	}

	elapsed := now.Sub(window.WindowStart)
	if elapsed >= windowDuration {
		prevCount := int64(0)
		if elapsed < windowDuration*2 {
			prevCount = window.CurrentCount
		}
		window = &SlidingWindowState{
			PrevCount:   prevCount,
			WindowStart: now,
		}
		elapsed = 0
	}

	weight := 1.0 - (float64(elapsed) / float64(windowDuration))
	weightedCount := int64(float64(window.PrevCount)*weight) + window.CurrentCount

	if weightedCount+cost <= limit {
		window.CurrentCount += cost
		remaining := limit - weightedCount - cost
		return true, remaining, 0, window
	}

	timeLeft := windowDuration - elapsed
	return false, 0, timeLeft, window
}
