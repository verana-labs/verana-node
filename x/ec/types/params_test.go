package types_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/testutil/paramcheck"
	"github.com/verana-labs/verana-node/x/ec/types"
)

func TestParams_RoundTrip(t *testing.T) {
	want := types.NewParams(12)
	bz, err := want.Marshal()
	require.NoError(t, err)

	var got types.Params
	require.NoError(t, got.Unmarshal(bz))
	require.Equal(t, want, got)
	require.NoError(t, got.Validate())
}

func TestParams_UpdateSetsEveryField(t *testing.T) {
	cur := types.DefaultParams()
	paramcheck.RequireSetters(t, cur, types.NewParams(7), cur.Update)
}

func TestParams_RefusesForeignKeys(t *testing.T) {
	cur := types.DefaultParams()
	for _, key := range []string{"corporation_creation_fee", "vs_creation_fee", "ecosystem_creation_deposit"} {
		_, err := cur.Update(types.NewParams(7), []string{key})
		require.ErrorIs(t, err, types.ErrInvalidParams, key)
	}
}
