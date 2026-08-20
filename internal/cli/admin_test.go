package cli

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAdminCommandSetStatusReset(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	require.NoError(t, executeAdminCommand("set", "123456789"))
	require.NoError(t, executeAdminCommand("status"))

	mem, err := openDefaultMemory()
	require.NoError(t, err)
	id, ok, err := mem.GetAdminChatID(context.Background())
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, int64(123456789), id)
	require.NoError(t, mem.Close())

	require.NoError(t, executeAdminCommand("reset", "--yes"))

	mem, err = openDefaultMemory()
	require.NoError(t, err)
	_, ok, err = mem.GetAdminChatID(context.Background())
	require.NoError(t, err)
	require.False(t, ok)
	require.NoError(t, mem.Close())
}

func TestAdminCommandRejectsInvalidID(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	require.Error(t, executeAdminCommand("set", "-100123"))
	require.Error(t, executeAdminCommand("set", "abc"))
}

func executeAdminCommand(args ...string) error {
	cmd := NewAdminCmd()
	cmd.SetArgs(args)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	return cmd.Execute()
}
