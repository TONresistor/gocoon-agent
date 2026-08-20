package runtime

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOwnedServicePreventsConcurrentRuntime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runtime.lock")
	firstRuntime := &fakeRuntime{}
	secondRuntime := &fakeRuntime{}
	first := NewOwnedService(New(Config{Runtime: firstRuntime}), path)
	second := NewOwnedService(New(Config{Runtime: secondRuntime}), path)

	require.NoError(t, first.Start(context.Background()))
	require.ErrorIs(t, second.Start(context.Background()), ErrOwnedElsewhere)
	require.Equal(t, 0, secondRuntime.started)
	require.NoError(t, first.Stop(context.Background()))
	require.NoError(t, second.Start(context.Background()))
	require.Equal(t, 1, secondRuntime.started)
	require.NoError(t, second.Stop(context.Background()))
}

func TestOwnedServiceReleasesLockAfterStartFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runtime.lock")
	failing := NewOwnedService(New(Config{Runtime: &fakeRuntime{startErr: errors.New("boom")}}), path)
	healthyRuntime := &fakeRuntime{}
	healthy := NewOwnedService(New(Config{Runtime: healthyRuntime}), path)

	require.Error(t, failing.Start(context.Background()))
	require.NoError(t, healthy.Start(context.Background()))
	require.NoError(t, healthy.Stop(context.Background()))
}
