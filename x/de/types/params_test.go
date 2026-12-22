package types_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/testutil/paramcheck"
	"github.com/verana-labs/verana-node/x/de/types"
)

func TestParams_DefaultsMatchGLO(t *testing.T) {
	p := types.DefaultParams()
	require.Equal(t, 24*time.Hour, p.VsAccountFeePeriod)
	require.NoError(t, p.Validate())
}

func TestParams_Validate(t *testing.T) {
	for name, d := range map[string]time.Duration{"zero": 0, "negative": -time.Hour, "sub-second": 1500 * time.Millisecond} {
		require.ErrorIs(t, types.NewParams(d).Validate(), types.ErrInvalidParams, name)
	}
	require.NoError(t, types.NewParams(time.Second).Validate())
}

func TestParams_UpdateSetsEveryField(t *testing.T) {
	cur := types.DefaultParams()
	paramcheck.RequireSetters(t, cur, types.NewParams(2*time.Hour), cur.Update)
}

func TestParams_RefusesForeignKeys(t *testing.T) {
	cur := types.DefaultParams()
	for _, key := range []string{"vs_creation_fee", "vid_rotation_max_transition", "digest_creation_fee"} {
		_, err := cur.Update(types.NewParams(2*time.Hour), []string{key})
		require.ErrorIs(t, err, types.ErrInvalidParams, key)
	}
}

func TestGenesisState_ValidateParams(t *testing.T) {
	require.NoError(t, types.DefaultGenesis().Validate())
	gs := types.DefaultGenesis()
	gs.Params.VsAccountFeePeriod = 0
	require.ErrorIs(t, gs.Validate(), types.ErrInvalidParams)
}
