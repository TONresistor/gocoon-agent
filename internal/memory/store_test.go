package memory

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "history.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestAppendAndRecent(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	require.NoError(t, s.Append(ctx, "dm:42", RoleUser, "salut"))
	require.NoError(t, s.Append(ctx, "dm:42", RoleAssistant, "bonjour"))
	require.NoError(t, s.Append(ctx, "dm:42", RoleUser, "ça va ?"))

	msgs, err := s.Recent(ctx, "dm:42", 10)
	require.NoError(t, err)
	require.Len(t, msgs, 3)
	require.Equal(t, RoleUser, msgs[0].Role)
	require.Equal(t, "salut", msgs[0].Content)
	require.Equal(t, RoleAssistant, msgs[1].Role)
	require.Equal(t, "bonjour", msgs[1].Content)
	require.Equal(t, RoleUser, msgs[2].Role)
	require.Equal(t, "ça va ?", msgs[2].Content)
}

func TestRecentLimit(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	for i := range 25 {
		require.NoError(t, s.Append(ctx, "dm:1", RoleUser, string(rune('a'+i%26))))
	}
	msgs, err := s.Recent(ctx, "dm:1", 10)
	require.NoError(t, err)
	require.Len(t, msgs, 10)
}

func TestRecentIsolatesSessions(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	require.NoError(t, s.Append(ctx, "dm:1", RoleUser, "alice"))
	require.NoError(t, s.Append(ctx, "dm:2", RoleUser, "bob"))

	a, err := s.Recent(ctx, "dm:1", 10)
	require.NoError(t, err)
	require.Len(t, a, 1)
	require.Equal(t, "alice", a[0].Content)

	b, err := s.Recent(ctx, "dm:2", 10)
	require.NoError(t, err)
	require.Len(t, b, 1)
	require.Equal(t, "bob", b[0].Content)
}

func TestRecentIsolatesSurfacesForSameUser(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	require.NoError(t, s.Append(ctx, "dm:42", RoleUser, "from telegram dm"))
	require.NoError(t, s.Append(ctx, "group:42", RoleUser, "from group"))

	dm, err := s.Recent(ctx, "dm:42", 10)
	require.NoError(t, err)
	require.Len(t, dm, 1)
	require.Equal(t, "from telegram dm", dm[0].Content)

	group, err := s.Recent(ctx, "group:42", 10)
	require.NoError(t, err)
	require.Len(t, group, 1)
	require.Equal(t, "from group", group[0].Content)
}

func TestRecentChronologicalOrder(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	require.NoError(t, s.Append(ctx, "dm:7", RoleUser, "first"))
	time.Sleep(2 * time.Millisecond)
	require.NoError(t, s.Append(ctx, "dm:7", RoleUser, "second"))
	time.Sleep(2 * time.Millisecond)
	require.NoError(t, s.Append(ctx, "dm:7", RoleUser, "third"))

	msgs, err := s.Recent(ctx, "dm:7", 10)
	require.NoError(t, err)
	require.Equal(t, []string{"first", "second", "third"},
		[]string{msgs[0].Content, msgs[1].Content, msgs[2].Content})
}

func TestEmptyRecent(t *testing.T) {
	s := newStore(t)
	msgs, err := s.Recent(context.Background(), "dm:999", 10)
	require.NoError(t, err)
	require.Empty(t, msgs)
}

func TestRejectInvalidRole(t *testing.T) {
	s := newStore(t)
	err := s.Append(context.Background(), "dm:1", "invalid", "x")
	require.Error(t, err)
}

func TestPruneMessagesKeepsLatestPerSession(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		require.NoError(t, s.Append(ctx, "dm:1", RoleUser, fmt.Sprintf("a-%d", i)))
	}
	for i := 0; i < 3; i++ {
		require.NoError(t, s.Append(ctx, "group:2", RoleUser, fmt.Sprintf("b-%d", i)))
	}

	n, err := s.PruneMessages(ctx, 2)
	require.NoError(t, err)
	require.Equal(t, int64(3+1), n, "dm:1 drops 3 of 5, group:2 drops 1 of 3")

	a, err := s.Recent(ctx, "dm:1", 100)
	require.NoError(t, err)
	require.Len(t, a, 2)
	require.Equal(t, "a-3", a[0].Content)
	require.Equal(t, "a-4", a[1].Content)

	b, err := s.Recent(ctx, "group:2", 100)
	require.NoError(t, err)
	require.Len(t, b, 2)
	require.Equal(t, "b-1", b[0].Content)
	require.Equal(t, "b-2", b[1].Content)
}

func TestPruneMessagesNoopCases(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		require.NoError(t, s.Append(ctx, "dm:1", RoleUser, fmt.Sprintf("m-%d", i)))
	}

	n, err := s.PruneMessages(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, int64(0), n)

	n, err = s.PruneMessages(ctx, 0)
	require.NoError(t, err)
	require.Equal(t, int64(0), n)
	msgs, err := s.Recent(ctx, "dm:1", 100)
	require.NoError(t, err)
	require.Len(t, msgs, 3)
}

func TestThinkingPrefDefaultOn(t *testing.T) {
	s := newStore(t)
	on, err := s.GetThinking(context.Background(), 42)
	require.NoError(t, err)
	require.True(t, on, "default thinking pref must be ON")
}

func TestThinkingPrefRoundTrip(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	require.NoError(t, s.SetThinking(ctx, 42, false))
	on, err := s.GetThinking(ctx, 42)
	require.NoError(t, err)
	require.False(t, on)

	require.NoError(t, s.SetThinking(ctx, 42, true))
	on, err = s.GetThinking(ctx, 42)
	require.NoError(t, err)
	require.True(t, on)
}

func TestConcurrentAppendsDoNotFail(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()

	const goroutines = 32
	const perGoroutine = 50

	var wg sync.WaitGroup
	errs := make(chan error, goroutines*perGoroutine)
	for g := range goroutines {
		wg.Add(1)
		go func(gid int) {
			defer wg.Done()
			sessionKey := fmt.Sprintf("dm:%d", 1000+gid)
			for i := range perGoroutine {
				role := RoleUser
				if i%2 == 1 {
					role = RoleAssistant
				}
				if err := s.Append(ctx, sessionKey, role, fmt.Sprintf("g%d-i%d", gid, i)); err != nil {
					errs <- err
					return
				}
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent Append failed: %v", err)
	}

	for g := range goroutines {
		msgs, err := s.Recent(ctx, fmt.Sprintf("dm:%d", 1000+g), perGoroutine+10)
		require.NoError(t, err)
		require.Len(t, msgs, perGoroutine)
	}
}

func TestPrefIsolatesUsers(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	require.NoError(t, s.SetThinking(ctx, 1, false))
	a, _ := s.GetThinking(ctx, 1)
	b, _ := s.GetThinking(ctx, 2)
	require.False(t, a)
	require.True(t, b, "user 2 untouched, must default ON")
}
