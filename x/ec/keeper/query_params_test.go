package keeper_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ec/types"
)

func TestParamsQuery(t *testing.T) {
	f := newFixture(t)
	want := types.NewParams(9)
	require.NoError(t, f.k.SetParams(f.ctx, want))

	resp, err := f.qs.Params(f.ctx, &types.QueryParamsRequest{})
	require.NoError(t, err)
	require.Equal(t, &types.QueryParamsResponse{Params: want}, resp)
}
