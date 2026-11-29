package keeper_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ec/keeper"
	"github.com/verana-labs/verana-node/x/ec/types"
)

func TestEcAsGFEcosystemKeeper_GetEcosystemView(t *testing.T) {
	f := withEcosystem(t)
	adapter := keeper.NewEcAsGFEcosystemKeeper(f.k)

	view, ok := adapter.GetEcosystemView(f.ctx, 1)
	require.True(t, ok)
	require.Equal(t, uint64(1), view.CorporationID)
	require.Equal(t, "en", view.Language)
	require.Equal(t, uint32(1), view.ActiveVersion)

	// the corporation follows the identifier entry
	f.vs.owners[1] = 7
	view, ok = adapter.GetEcosystemView(f.ctx, 1)
	require.True(t, ok)
	require.Equal(t, uint64(7), view.CorporationID)

	_, ok = adapter.GetEcosystemView(f.ctx, 999)
	require.False(t, ok)
}

func TestEcAsGFEcosystemKeeper_SetEcosystemActiveVersion(t *testing.T) {
	f := withEcosystem(t)
	adapter := keeper.NewEcAsGFEcosystemKeeper(f.k)

	deadline := blockTime.Add(30 * 24 * time.Hour)
	require.NoError(t, adapter.SetEcosystemActiveVersion(f.ctx, 1, 5, deadline))
	ec, err := f.k.GetEcosystem(f.ctx, 1)
	require.NoError(t, err)
	require.Equal(t, uint32(5), ec.ActiveVersion)
	require.Equal(t, deadline, *ec.AcceptanceDeadline)

	// a later activation replaces the deadline, later or earlier, and the view carries it
	for _, d := range []time.Time{deadline.Add(time.Hour), deadline.Add(-time.Hour)} {
		require.NoError(t, adapter.SetEcosystemActiveVersion(f.ctx, 1, 6, d))
		view, ok := adapter.GetEcosystemView(f.ctx, 1)
		require.True(t, ok)
		require.Equal(t, uint32(6), view.ActiveVersion)
		require.Equal(t, d, *view.AcceptanceDeadline)
	}
	require.ErrorIs(t, adapter.SetEcosystemActiveVersion(f.ctx, 999, 5, deadline), types.ErrEcosystemNotFound)
}
