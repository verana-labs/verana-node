package keeper_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/vs/keeper"
	"github.com/verana-labs/verana-node/x/vs/types"
)

func TestMsgUpdateParams(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	authority := f.authority(t)

	valid := types.NewParams(500, 10000, 30*24*time.Hour, 12*time.Hour)
	all := []string{"vs_registration_deposit", "ecosystem_creation_deposit", "vid_rotation_max_transition", "vs_account_fee_period"}
	testCases := []struct {
		name   string
		input  *types.MsgUpdateParams
		expErr error
	}{
		{
			name:   "invalid signer",
			input:  &types.MsgUpdateParams{Signer: "invalid", Params: valid, Keys: all},
			expErr: types.ErrInvalidSigner,
		},
		{
			name:   "empty params",
			input:  &types.MsgUpdateParams{Signer: authority, Params: types.Params{}, Keys: all},
			expErr: types.ErrInvalidParams,
		},
		{
			name:   "no keys",
			input:  &types.MsgUpdateParams{Signer: authority, Params: valid},
			expErr: types.ErrInvalidParams,
		},
		{
			name:   "unknown key",
			input:  &types.MsgUpdateParams{Signer: authority, Params: valid, Keys: []string{"vs_registration_deposit", "trust_deposit_rate"}},
			expErr: types.ErrInvalidParams,
		},
		{
			name:   "vs_account_fee_period zero",
			input:  &types.MsgUpdateParams{Signer: authority, Params: types.NewParams(0, 0, time.Hour, 0), Keys: []string{"vs_account_fee_period"}},
			expErr: types.ErrInvalidParams,
		},
		{
			name:  "all good",
			input: &types.MsgUpdateParams{Signer: authority, Params: valid, Keys: all},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			before, err := f.keeper.Params.Get(f.ctx)
			require.NoError(t, err)
			_, err = ms.UpdateParams(f.ctx, tc.input)
			after, gerr := f.keeper.Params.Get(f.ctx)
			require.NoError(t, gerr)
			if tc.expErr != nil {
				require.ErrorIs(t, err, tc.expErr)
				require.Equal(t, before, after)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.input.Params, after)
		})
	}
}

func TestMsgUpdateParams_TwoUpdatesFromOneSnapshot(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	authority := f.authority(t)

	snapshot, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	deposit := snapshot
	deposit.VsRegistrationDeposit = 500
	period := snapshot
	period.VsAccountFeePeriod = 12 * time.Hour

	_, err = ms.UpdateParams(f.ctx, &types.MsgUpdateParams{Signer: authority, Params: deposit, Keys: []string{"vs_registration_deposit"}})
	require.NoError(t, err)
	_, err = ms.UpdateParams(f.ctx, &types.MsgUpdateParams{Signer: authority, Params: period, Keys: []string{"vs_account_fee_period"}})
	require.NoError(t, err)

	want := snapshot
	want.VsRegistrationDeposit = 500
	want.VsAccountFeePeriod = 12 * time.Hour
	got, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestMsgUpdateParams_EmitsMsg(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	authority := f.authority(t)
	msg := &types.MsgUpdateParams{Signer: authority, Params: types.NewParams(500, 10000, time.Hour, 2*time.Hour), Keys: []string{"vs_registration_deposit"}}

	// A direct call carries no msg; a council proposal does.
	_, err := ms.UpdateParams(f.ctx, msg)
	require.NoError(t, err)
	attrs, ok := f.event(types.EventTypeUpdateModuleParameters)
	require.True(t, ok)
	require.NotContains(t, attrs, "msg")

	f.resetEvents()
	f.ctx = events.WithProposal(f.ctx)
	_, err = ms.UpdateParams(f.ctx, msg)
	require.NoError(t, err)
	attrs, ok = f.event(types.EventTypeUpdateModuleParameters)
	require.True(t, ok)
	require.Equal(t, types.ModuleName, attrs["module"])
	require.Contains(t, attrs["msg"], `"vs_registration_deposit":"500"`)
	require.Contains(t, attrs["msg"], authority)
}

func TestVsAccountFeePeriod(t *testing.T) {
	f := initFixture(t)
	period, err := f.keeper.VsAccountFeePeriod(f.ctx)
	require.NoError(t, err)
	require.Equal(t, types.DefaultVsAccountFeePeriod, period)

	require.NoError(t, f.keeper.Params.Set(f.ctx, types.NewParams(0, 0, time.Hour, 6*time.Hour)))
	period, err = f.keeper.VsAccountFeePeriod(f.ctx)
	require.NoError(t, err)
	require.Equal(t, 6*time.Hour, period)
}
