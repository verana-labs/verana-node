package types_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/testutil/paramcheck"
	"github.com/verana-labs/verana-node/x/co/types"
)

func TestParams_DefaultsMatchGLO(t *testing.T) {
	p := types.DefaultParams()
	require.Equal(t, uint64(0), p.CorporationCreationFee)
	require.NoError(t, p.Validate())
}

func TestParams_UpdateSetsEveryField(t *testing.T) {
	cur := types.DefaultParams()
	paramcheck.RequireSetters(t, cur, types.NewParams(7), cur.Update)
}

func TestParams_RefusesForeignKeys(t *testing.T) {
	cur := types.DefaultParams()
	for _, key := range []string{"vs_creation_fee", "ecosystem_creation_fee", "vs_registration_deposit"} {
		_, err := cur.Update(types.NewParams(7), []string{key})
		require.ErrorIs(t, err, types.ErrInvalidParams, key)
	}
}
