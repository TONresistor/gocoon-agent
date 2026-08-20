package runtime

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type fakeRuntime struct {
	startErr error
	stopErr  error
	started  int
	stopped  int
}

func (f *fakeRuntime) Start(ctx context.Context, sink EventSink) error {
	f.started++
	sink.Emit(Event{Kind: EventInfo, Message: "fake startup step"})
	return f.startErr
}

func (f *fakeRuntime) Stop(ctx context.Context) error {
	f.stopped++
	return f.stopErr
}

func TestServiceStartStop(t *testing.T) {
	rt := &fakeRuntime{}
	svc := New(Config{Runtime: rt, LogCapacity: 8})

	require.Equal(t, StateStopped, svc.Status().State)
	require.NoError(t, svc.Start(context.Background()))
	require.Equal(t, 1, rt.started)

	running := svc.Status()
	require.Equal(t, StateRunning, running.State)
	require.Empty(t, running.LastError)
	require.False(t, running.StartedAt.IsZero())
	require.True(t, running.StoppedAt.IsZero())
	require.Len(t, running.Events, 3)
	require.Equal(t, "fake startup step", running.Events[1].Message)

	require.NoError(t, svc.Stop(context.Background()))
	require.Equal(t, 1, rt.stopped)

	stopped := svc.Status()
	require.Equal(t, StateStopped, stopped.State)
	require.False(t, stopped.StoppedAt.IsZero())
	require.Empty(t, stopped.LastError)
}

func TestServiceStartFailure(t *testing.T) {
	startErr := errors.New("boom")
	rt := &fakeRuntime{startErr: startErr}
	svc := New(Config{Runtime: rt, LogCapacity: 4})

	err := svc.Start(context.Background())
	require.ErrorIs(t, err, startErr)

	status := svc.Status()
	require.Equal(t, StateError, status.State)
	require.Equal(t, "boom", status.LastError)
	require.Equal(t, EventError, status.Events[len(status.Events)-1].Kind)
	require.Equal(t, "runtime start failed", status.Events[len(status.Events)-1].Message)
}

func TestServiceGuardsInvalidTransitions(t *testing.T) {
	rt := &fakeRuntime{}
	svc := New(Config{Runtime: rt})

	require.ErrorIs(t, svc.Stop(context.Background()), ErrNotRunning)
	require.NoError(t, svc.Start(context.Background()))
	require.ErrorIs(t, svc.Start(context.Background()), ErrAlreadyRunning)
	require.NoError(t, svc.Stop(context.Background()))
}

func TestLogBufferKeepsNewestEventsInOrder(t *testing.T) {
	buf := NewLogBuffer(3)
	buf.Append(Event{Message: "one"})
	buf.Append(Event{Message: "two"})
	buf.Append(Event{Message: "three"})
	buf.Append(Event{Message: "four"})
	buf.Append(Event{Message: "five"})

	got := buf.Snapshot()
	require.Len(t, got, 3)
	require.Equal(t, "three", got[0].Message)
	require.Equal(t, "four", got[1].Message)
	require.Equal(t, "five", got[2].Message)
}
