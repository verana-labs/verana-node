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

	valid := types.NewParams(500, 30*24*time.Hour, 8, 2048)
	all := []string{"vs_creation_fee", "vid_rotation_max_transition", "vs_max_published_credentials", "vs_max_document_size"}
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
			input:  &types.MsgUpdateParams{Signer: authority, Params: valid, Keys: []string{"vs_creation_fee", "trust_deposit_rate"}},
			expErr: types.ErrInvalidParams,
		},
		{
			name:   "key of another module",
			input:  &types.MsgUpdateParams{Signer: authority, Params: valid, Keys: []string{"vs_account_fee_period"}},
			expErr: types.ErrInvalidParams,
		},
		{
			name:   "vid_rotation_max_transition zero",
			input:  &types.MsgUpdateParams{Signer: authority, Params: types.NewParams(0, 0, 0, 0), Keys: []string{"vid_rotation_max_transition"}},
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
	fee := snapshot
	fee.VsCreationFee = 500
	window := snapshot
	window.VidRotationMaxTransition = 12 * time.Hour

	_, err = ms.UpdateParams(f.ctx, &types.MsgUpdateParams{Signer: authority, Params: fee, Keys: []string{"vs_creation_fee"}})
	require.NoError(t, err)
	_, err = ms.UpdateParams(f.ctx, &types.MsgUpdateParams{Signer: authority, Params: window, Keys: []string{"vid_rotation_max_transition"}})
	require.NoError(t, err)

	want := snapshot
	want.VsCreationFee = 500
	want.VidRotationMaxTransition = 12 * time.Hour
	got, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestMsgUpdateParams_EmitsMsg(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	authority := f.authority(t)
	msg := &types.MsgUpdateParams{Signer: authority, Params: types.NewParams(500, time.Hour, 8, 2048), Keys: []string{"vs_creation_fee"}}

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
	require.Contains(t, attrs["msg"], `"vs_creation_fee":"500"`)
	require.Contains(t, attrs["msg"], authority)
}
