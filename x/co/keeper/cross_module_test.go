package keeper_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/co/types"
)

func TestCoAsGFCorporationKeeper(t *testing.T) {
	grp := &mockGroup{policy: tkPolicy}
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, grp, &mockGF{})
	ms := keeper.NewMsgServerImpl(k)
	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err)

	adapter := keeper.NewCoAsGFCorporationKeeper(k)

	// ResolveSigner hit, group path.
	view, group, err := adapter.ResolveSigner(ctx, tkPolicy, tkPolicy)
	require.NoError(t, err)
	require.True(t, group)
	require.Equal(t, uint64(1), view.Id)
	require.Equal(t, uint32(1), view.ActiveVersion)

	// Miss.
	_, _, err = adapter.ResolveSigner(ctx, "cosmos1nobody", tkOp)
	require.ErrorIs(t, err, types.ErrCorporationNotRegistered)

	// GetByID hit + miss.
	view, ok := adapter.GetByID(ctx, 1)
	require.True(t, ok)
	require.Equal(t, tkPolicy, view.PolicyAddress)
	_, ok = adapter.GetByID(ctx, 999)
	require.False(t, ok)

	// SetActiveVersion happy path.
	require.NoError(t, adapter.SetActiveVersion(ctx, 1, 5))
	co, err := k.Corporation.Get(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, uint32(5), co.ActiveVersion)

	// SetActiveVersion on missing corp returns error.
	require.Error(t, adapter.SetActiveVersion(ctx, 999, 5))
}
