package types_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/testutil/paramcheck"
	"github.com/verana-labs/verana-node/x/di/types"
)

func TestParams_DefaultsMatchGLO(t *testing.T) {
	p := types.DefaultParams()
	require.Equal(t, uint64(0), p.DigestCreationFee)
	require.NoError(t, p.Validate())
	require.NoError(t, types.NewParams(500).Validate())
}

func TestParams_UpdateSetsEveryField(t *testing.T) {
	cur := types.DefaultParams()
	paramcheck.RequireSetters(t, cur, types.NewParams(7), cur.Update)
}

func TestParams_RefusesForeignKeys(t *testing.T) {
	cur := types.DefaultParams()
	for _, key := range []string{"vs_account_fee_period", "vs_creation_fee", "credential_schema_creation_fee"} {
		_, err := cur.Update(types.NewParams(7), []string{key})
		require.ErrorIs(t, err, types.ErrInvalidParams, key)
	}
}
