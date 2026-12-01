package keeper_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/gf/types"
)

func TestKeeperGenesis_RefusesInvalidParams(t *testing.T) {
	k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
	gs := *types.DefaultGenesis()
	gs.Params.GfAcceptanceGraceMin = 0
	require.ErrorIs(t, k.InitGenesis(ctx, gs), types.ErrInvalidParams)
}
