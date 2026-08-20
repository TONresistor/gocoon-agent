package access

import (
	"sync"
	"time"
)

type rateTracker struct {
	mu sync.Mutex
	m  map[int64][]time.Time
}

const rateWindow = time.Hour

func newRateTracker() *rateTracker {
	return &rateTracker{m: map[int64][]time.Time{}}
}

func (t *rateTracker) allow(_ int64, user int64, limit int, now time.Time) bool {
	if limit <= 0 {
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	k := user
	cutoff := now.Add(-rateWindow)
	kept := t.m[k][:0]
	for _, ts := range t.m[k] {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= limit {
		t.m[k] = kept
		return false
	}
	kept = append(kept, now)
	t.m[k] = kept
	return true
}
