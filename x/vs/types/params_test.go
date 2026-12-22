package types_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/testutil/paramcheck"
	"github.com/verana-labs/verana-node/x/vs/types"
)

func TestParams_DefaultsMatchGLO(t *testing.T) {
	p := types.DefaultParams()
	require.Equal(t, 180*24*time.Hour, p.VidRotationMaxTransition)
	require.Equal(t, uint64(0), p.VsCreationFee)
	require.NoError(t, p.Validate())
}

func TestParams_Validate(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(p *types.Params)
		valid bool
	}{
		{"default", func(p *types.Params) {}, true},
		{"vs_creation_fee zero", func(p *types.Params) { p.VsCreationFee = 0 }, true},
		{"vs_creation_fee set", func(p *types.Params) { p.VsCreationFee = 500 }, true},
		{"vid_rotation_max_transition zero", func(p *types.Params) { p.VidRotationMaxTransition = 0 }, false},
		{"vid_rotation_max_transition negative", func(p *types.Params) { p.VidRotationMaxTransition = -time.Second }, false},
		{"vid_rotation_max_transition sub-second", func(p *types.Params) { p.VidRotationMaxTransition = 1500 * time.Millisecond }, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := types.DefaultParams()
			tc.edit(&p)
			if tc.valid {
				require.NoError(t, p.Validate())
			} else {
				require.ErrorIs(t, p.Validate(), types.ErrInvalidParams)
			}
		})
	}
}

func TestParams_UpdateSetsEveryField(t *testing.T) {
	cur := types.DefaultParams()
	paramcheck.RequireSetters(t, cur, types.NewParams(1, time.Hour), cur.Update)
}

func TestParams_RefusesForeignKeys(t *testing.T) {
	cur := types.DefaultParams()
	for _, key := range []string{"vs_account_fee_period", "digest_creation_fee", "ecosystem_creation_fee", "vs_registration_deposit", "ecosystem_creation_deposit"} {
		_, err := cur.Update(types.NewParams(1, time.Hour), []string{key})
		require.ErrorIs(t, err, types.ErrInvalidParams, key)
	}
}
