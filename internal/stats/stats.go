package stats

import (
	"sync/atomic"
)

type Stats struct {
	TotalRequests   atomic.Int64
	AllowedRequests atomic.Int64
	DeniedRequests  atomic.Int64
	ActiveRequests  atomic.Int64
}

var global = &Stats{}

func Global() *Stats {
	return global
}

func (s *Stats) Record(allowed bool) {
	s.TotalRequests.Add(1)
	if allowed {
		s.AllowedRequests.Add(1)
	} else {
		s.DeniedRequests.Add(1)
	}
}

func (s *Stats) Enter() {
	s.ActiveRequests.Add(1)
}

func (s *Stats) Exit() {
	s.ActiveRequests.Add(-1)
}

func (s *Stats) Snapshot() Snapshot {
	return Snapshot{
		TotalRequests:   s.TotalRequests.Load(),
		AllowedRequests: s.AllowedRequests.Load(),
		DeniedRequests:  s.DeniedRequests.Load(),
		ActiveRequests:  s.ActiveRequests.Load(),
	}
}

type Snapshot struct {
	TotalRequests   int64 `json:"total_requests"`
	AllowedRequests int64 `json:"allowed_requests"`
	DeniedRequests  int64 `json:"denied_requests"`
	ActiveRequests  int64 `json:"active_requests"`
}
