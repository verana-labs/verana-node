package types_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/testutil/paramcheck"
	"github.com/verana-labs/verana-node/x/gf/types"
)

func TestParams_DefaultsMatchGLO(t *testing.T) {
	p := types.DefaultParams()
	require.Equal(t, 30*24*time.Hour, p.GfAcceptanceGraceMin)
	require.Equal(t, uint64(0), p.GfDocumentCreationFee)
	require.NoError(t, p.Validate())
}

func TestParams_Validate(t *testing.T) {
	require.ErrorIs(t, types.NewParams(0, 0).Validate(), types.ErrInvalidParams)
	require.ErrorIs(t, types.NewParams(-time.Second, 0).Validate(), types.ErrInvalidParams)
	require.ErrorIs(t, types.NewParams(1500*time.Millisecond, 0).Validate(), types.ErrInvalidParams)
	require.NoError(t, types.NewParams(time.Second, 0).Validate())
	require.NoError(t, types.NewParams(time.Second, 500).Validate())
}

func TestParams_UpdateSetsEveryField(t *testing.T) {
	cur := types.DefaultParams()
	paramcheck.RequireSetters(t, cur, types.NewParams(time.Hour, 9), cur.Update)
}

func TestParams_RefusesForeignKeys(t *testing.T) {
	cur := types.DefaultParams()
	for _, key := range []string{"digest_creation_fee", "credential_schema_creation_fee", "vs_creation_fee"} {
		_, err := cur.Update(types.NewParams(time.Hour, 9), []string{key})
		require.ErrorIs(t, err, types.ErrInvalidParams, key)
	}
}
