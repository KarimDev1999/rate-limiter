package cluster

import (
	"sort"
	"sync"
	"time"
)

type LeaderElector struct {
	mu       sync.RWMutex
	nodeID   string
	members  map[string]time.Time
	leaderID string
	onChange func(string)
}

func NewLeaderElector(nodeID string, onChange func(string)) *LeaderElector {
	return &LeaderElector{
		nodeID:   nodeID,
		members:  make(map[string]time.Time),
		onChange: onChange,
	}
}

func (e *LeaderElector) AddMember(nodeID string) {
	e.mu.Lock()
	e.members[nodeID] = time.Now()
	changed, newLeader := e.recalculate()
	e.mu.Unlock()
	if changed && e.onChange != nil {
		e.onChange(newLeader)
	}
}

func (e *LeaderElector) RemoveMember(nodeID string) {
	e.mu.Lock()
	delete(e.members, nodeID)
	changed, newLeader := e.recalculate()
	e.mu.Unlock()
	if changed && e.onChange != nil {
		e.onChange(newLeader)
	}
}

func (e *LeaderElector) Heartbeat(nodeID string) {
	e.mu.Lock()
	e.members[nodeID] = time.Now()
	changed, newLeader := e.recalculate()
	e.mu.Unlock()
	if changed && e.onChange != nil {
		e.onChange(newLeader)
	}
}

func (e *LeaderElector) Leader() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.leaderID
}

func (e *LeaderElector) IsLeader() bool {
	return e.Leader() == e.nodeID
}

func (e *LeaderElector) recalculate() (bool, string) {
	if len(e.members) == 0 {
		return false, ""
	}

	cutoff := time.Now().Add(-10 * time.Second)
	active := make([]string, 0, len(e.members))
	for id, lastSeen := range e.members {
		if lastSeen.After(cutoff) {
			active = append(active, id)
		}
	}

	if len(active) == 0 {
		return false, ""
	}

	sort.Strings(active)
	newLeader := active[0]

	if newLeader != e.leaderID {
		e.leaderID = newLeader
		return true, newLeader
	}
	return false, ""
}
