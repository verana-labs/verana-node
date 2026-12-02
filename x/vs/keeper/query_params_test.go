package keeper_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/vs/keeper"
	"github.com/verana-labs/verana-node/x/vs/types"
)

func TestParamsQuery(t *testing.T) {
	f := initFixture(t)
	qs := keeper.NewQueryServerImpl(f.keeper)

	want := types.NewParams(7, 9, time.Hour, time.Minute)
	require.NoError(t, f.keeper.Params.Set(f.ctx, want))
	resp, err := qs.Params(f.ctx, &types.QueryParamsRequest{})
	require.NoError(t, err)
	require.Equal(t, &types.QueryParamsResponse{Params: want}, resp)

	_, err = qs.Params(f.ctx, nil)
	require.Error(t, err)
}
