package moderation

import (
	"sync"
	"time"
)

type tracker struct {
	mu        sync.Mutex
	m         map[userKey]*userHist
	lastSweep time.Time
}

type userKey struct {
	chat int64
	user int64
}

type userHist struct {
	times    []time.Time
	lastText string
	run      int
}

const (
	maxWindowTimes = 30
	histTTL        = 5 * time.Minute
	sweepInterval  = histTTL
)

func newTracker() *tracker {
	return &tracker{m: map[userKey]*userHist{}}
}

func (t *tracker) observe(msg Message) evalState {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.lastSweep.IsZero() {
		t.lastSweep = msg.Now
	} else if msg.Now.Sub(t.lastSweep) >= sweepInterval {
		t.sweepLocked(msg.Now)
		t.lastSweep = msg.Now
	}

	k := userKey{chat: msg.ChatID, user: msg.UserID}
	h := t.m[k]
	cutoff := msg.Now.Add(-histTTL)
	if h == nil {
		h = &userHist{}
		t.m[k] = h
	}

	kept := h.times[:0]
	for _, ts := range h.times {
		if !ts.Before(cutoff) {
			kept = append(kept, ts)
		}
	}
	h.times = kept
	h.times = append(h.times, msg.Now)
	if len(h.times) > maxWindowTimes {
		h.times = h.times[len(h.times)-maxWindowTimes:]
	}

	if msg.Text != "" && msg.Text == h.lastText {
		h.run++
	} else {
		h.run = 1
	}
	h.lastText = msg.Text

	snap := make([]time.Time, len(h.times))
	copy(snap, h.times)
	return evalState{windowTimes: snap, sameTextRun: h.run}
}

func (t *tracker) sweepLocked(now time.Time) {
	cutoff := now.Add(-histTTL)
	for k, h := range t.m {
		if len(h.times) == 0 || h.times[len(h.times)-1].Before(cutoff) {
			delete(t.m, k)
		}
	}
}
