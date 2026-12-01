package keeper_test

import (
	"testing"

	"cosmossdk.io/math"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/td/types"
)

func TestParamsQuery(t *testing.T) {
	keeper, ctx := keepertest.TrustdepositKeeper(t)
	params := types.DefaultParams()
	require.NoError(t, keeper.SetParams(ctx, params))

	response, err := keeper.Params(ctx, &types.QueryParamsRequest{})
	require.NoError(t, err)
	require.Equal(t, &types.QueryParamsResponse{Params: params}, response)

	pending := math.LegacyMustNewDecFromStr("0.002")
	require.NoError(t, keeper.PendingTuDecayRate.Set(ctx, pending))
	response, err = keeper.Params(ctx, &types.QueryParamsRequest{})
	require.NoError(t, err)
	require.Equal(t, &types.QueryParamsResponse{Params: params, PendingTuDecayRate: &pending}, response)
}
