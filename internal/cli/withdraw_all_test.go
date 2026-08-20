package cli

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWithdrawProgressLabelHidesTechnicalSteps(t *testing.T) {
	_, show := withdrawProgressLabel(withdrawEvent{
		Stage: withdrawStageResolve, Status: withdrawEventStatusStarted, Message: "Resolving",
	})
	require.False(t, show)
}

func TestWithdrawProgressLabelShowsLongWait(t *testing.T) {
	got, show := withdrawProgressLabel(withdrawEvent{
		Stage: withdrawStageWaitRefund, Status: withdrawEventStatusStarted, Message: "Waiting",
	})
	require.True(t, show)
	require.Equal(t, "… Waiting", got)
}

func TestWithdrawProgressLabelUsesConciseMarkers(t *testing.T) {
	tests := []struct {
		status string
		want   string
	}{
		{withdrawEventStatusOK, "✓ Complete"},
		{withdrawEventStatusSkipped, "– Wallet empty"},
		{withdrawEventStatusWarn, "! Retry"},
		{withdrawEventStatusError, "✗ Failed"},
	}
	for _, test := range tests {
		message := map[string]string{
			withdrawEventStatusOK:      "Complete",
			withdrawEventStatusSkipped: "Wallet empty",
			withdrawEventStatusWarn:    "Retry",
			withdrawEventStatusError:   "Failed",
		}[test.status]
		got, show := withdrawProgressLabel(withdrawEvent{Stage: withdrawStageComplete, Status: test.status, Message: message})
		require.True(t, show)
		require.Equal(t, test.want, got)
	}
}
