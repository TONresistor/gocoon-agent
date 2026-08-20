package moderation

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTracker_SweepsStaleEntries(t *testing.T) {
	tr := newTracker()
	base := time.Now()

	tr.observe(Message{ChatID: 1, UserID: 1, Text: "hi", Now: base})

	tr.observe(Message{ChatID: 1, UserID: 2, Text: "yo", Now: base.Add(2 * histTTL)})

	tr.mu.Lock()
	_, stalePresent := tr.m[userKey{chat: 1, user: 1}]
	_, activePresent := tr.m[userKey{chat: 1, user: 2}]
	size := len(tr.m)
	tr.mu.Unlock()

	require.False(t, stalePresent, "stale one-shot user must be garbage-collected")
	require.True(t, activePresent, "the active user must remain")
	require.Equal(t, 1, size, "only the active user should remain")
}

func TestTracker_NoSweepWithinInterval(t *testing.T) {
	tr := newTracker()
	base := time.Now()

	tr.observe(Message{ChatID: 1, UserID: 1, Text: "a", Now: base})
	tr.observe(Message{ChatID: 1, UserID: 2, Text: "b", Now: base.Add(time.Second)})

	tr.mu.Lock()
	size := len(tr.m)
	tr.mu.Unlock()
	require.Equal(t, 2, size, "no eviction within sweepInterval")
}
