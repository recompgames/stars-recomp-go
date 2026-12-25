package netplay

import (
	"sync"
	"time"
)

// turnClock holds the time at which the turn is made even if orders are missing.
type turnClock struct {
	every time.Duration // 0: wait for everybody
	at    time.Time
}

// restart begins a new year.
func (t *turnClock) restart(now time.Time) {
	t.at = time.Time{}
	if t.every > 0 {
		t.at = now.Add(t.every)
	}
}

func (t *turnClock) passed(now time.Time) bool { return !t.at.IsZero() && !now.Before(t.at) }

const (
	maxFailures = 5
	failureTime = time.Minute
	maxRemotes  = 1024 // how many remote ids are remembered
)

// attempts counts the failed Hello and password attempts of each remote id.
type attempts struct {
	mu     sync.Mutex
	failed map[string][]time.Time // the last maxFailures, oldest first
}

// blocked says whether id has failed too often within the last minute.
func (a *attempts) blocked(id string, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	f := a.failed[id]
	return len(f) == maxFailures && now.Sub(f[0]) < failureTime
}

func (a *attempts) fail(id string, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.failed == nil {
		a.failed = map[string][]time.Time{}
	}
	if _, known := a.failed[id]; !known && len(a.failed) >= maxRemotes {
		var oldest string
		var when time.Time
		for other, f := range a.failed {
			last := f[len(f)-1]
			if now.Sub(last) >= failureTime {
				delete(a.failed, other)
			} else if when.IsZero() || last.Before(when) {
				oldest, when = other, last
			}
		}
		if len(a.failed) >= maxRemotes {
			delete(a.failed, oldest)
		}
	}
	f := append(a.failed[id], now)
	a.failed[id] = f[max(0, len(f)-maxFailures):]
}
