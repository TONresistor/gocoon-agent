package bot

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestModEscalator_DedupAndCap(t *testing.T) {
	e := newModEscalator(1)
	started := make(chan struct{})
	release := make(chan struct{})

	require.Equal(t, "", e.try(modEscalationKey{1, 1}, func() {
		close(started)
		<-release
	}))
	<-started

	require.Equal(t, "inflight", e.try(modEscalationKey{1, 1}, func() { t.Error("deduped run must not execute") }))

	require.Equal(t, "at_capacity", e.try(modEscalationKey{1, 2}, func() { t.Error("at-capacity run must not execute") }))

	close(release)
	require.Eventually(t, func() bool {
		return e.try(modEscalationKey{1, 3}, func() {}) == ""
	}, time.Second, 5*time.Millisecond, "slot must free once the in-flight escalation completes")
}
