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
	testCases := []struct {
		name   string
		input  *types.MsgUpdateParams
		expErr error
	}{
		{
			name:   "invalid signer",
			input:  &types.MsgUpdateParams{Signer: "invalid", Params: valid},
			expErr: types.ErrInvalidSigner,
		},
		{
			name:   "empty params",
			input:  &types.MsgUpdateParams{Signer: authority, Params: types.Params{}},
			expErr: types.ErrInvalidParams,
		},
		{
			name:   "vs_account_fee_period zero",
			input:  &types.MsgUpdateParams{Signer: authority, Params: types.NewParams(0, 0, time.Hour, 0)},
			expErr: types.ErrInvalidParams,
		},
		{
			name:  "all good",
			input: &types.MsgUpdateParams{Signer: authority, Params: valid},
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

func TestMsgUpdateParams_EmitsMsg(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	authority := f.authority(t)
	msg := &types.MsgUpdateParams{Signer: authority, Params: types.NewParams(500, 10000, time.Hour, 2*time.Hour)}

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
