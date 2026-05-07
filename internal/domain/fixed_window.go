package domain

import "time"

type WindowState struct {
	CurrentCount int64
	WindowStart  time.Time
}

type FixedWindowAlgorithm struct {
	Window time.Duration
}

func (f *FixedWindowAlgorithm) Check(limit int64, cost int64, state interface{}, now time.Time) (bool, int64, time.Duration, interface{}) {
	window, ok := state.(*WindowState)
	windowDuration := f.Window
	if windowDuration == 0 {
		windowDuration = time.Minute
	}

	if !ok || window == nil || now.Sub(window.WindowStart) >= windowDuration {
		window = &WindowState{
			CurrentCount: 0,
			WindowStart:  now,
		}
	}

	if window.CurrentCount+cost <= limit {
		window.CurrentCount += cost
		remaining := limit - window.CurrentCount
		return true, remaining, 0, window
	}

	timeLeft := windowDuration - now.Sub(window.WindowStart)
	return false, 0, timeLeft, window
}
