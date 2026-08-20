package cli

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
)

func TestToolAccessLevel(t *testing.T) {
	perm := permissions.Permission{
		Admin:   permissions.WhereAll,
		Trusted: permissions.WhereDM,
		Anyone:  permissions.WhereGroup,
	}
	require.Equal(t, toolAccessTrusted, toolAccessLevel(perm, permissions.WhereDM))
	require.Equal(t, toolAccessAll, toolAccessLevel(perm, permissions.WhereGroup))
}

func TestSetToolAccessLevelPreservesHeartbeat(t *testing.T) {
	perm := permissions.Permission{
		Admin:   permissions.WhereHeartbeat,
		Trusted: permissions.WhereHeartbeat,
		Anyone:  permissions.WhereHeartbeat,
	}

	require.NoError(t, setToolAccessLevel(&perm, permissions.WhereDM, toolAccessTrusted))
	require.NoError(t, setToolAccessLevel(&perm, permissions.WhereGroup, toolAccessAll))

	require.Equal(t, permissions.WhereAll, perm.Admin)
	require.Equal(t, permissions.WhereHeartbeat|permissions.WhereDM, perm.Trusted)
	require.Equal(t, permissions.WhereHeartbeat|permissions.WhereGroup, perm.Anyone)
}

func TestSetToolAccessLevelAdminOnlyClearsLowerAccess(t *testing.T) {
	perm := permissions.Permission{
		Admin:   permissions.WhereAll,
		Trusted: permissions.WhereAll,
		Anyone:  permissions.WhereAll,
	}

	require.NoError(t, setToolAccessLevel(&perm, permissions.WhereDM, toolAccessAdmin))

	require.True(t, perm.Admin.Allows(permissions.WhereDM))
	require.False(t, perm.Trusted.Allows(permissions.WhereDM))
	require.False(t, perm.Anyone.Allows(permissions.WhereDM))
	require.True(t, perm.Trusted.Allows(permissions.WhereHeartbeat))
	require.True(t, perm.Anyone.Allows(permissions.WhereHeartbeat))
}

func TestSetToolAccessLevelRejectsUnknownValue(t *testing.T) {
	perm := permissions.Permission{}
	require.Error(t, setToolAccessLevel(&perm, permissions.WhereDM, "unknown"))
}
