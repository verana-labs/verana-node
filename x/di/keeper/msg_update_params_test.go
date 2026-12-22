package keeper_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/di/keeper"
	"github.com/verana-labs/verana-node/x/di/types"
)

func TestMsgUpdateParams(t *testing.T) {
	f := initFixture(t)
	authority, err := f.addressCodec.BytesToString(f.keeper.GetAuthority())
	require.NoError(t, err)
	valid := types.NewParams(500)
	key := []string{"digest_creation_fee"}

	for name, tc := range map[string]struct {
		msg    *types.MsgUpdateParams
		expErr error
	}{
		"invalid signer":        {&types.MsgUpdateParams{Signer: "invalid", Params: valid, Keys: key}, types.ErrInvalidSigner},
		"another account":       {&types.MsgUpdateParams{Signer: corpA, Params: valid, Keys: key}, types.ErrInvalidSigner},
		"no keys":               {&types.MsgUpdateParams{Signer: authority, Params: valid}, types.ErrInvalidParams},
		"unknown key":           {&types.MsgUpdateParams{Signer: authority, Params: valid, Keys: []string{"epoch_length"}}, types.ErrInvalidParams},
		"key of another module": {&types.MsgUpdateParams{Signer: authority, Params: valid, Keys: []string{"vs_account_fee_period"}}, types.ErrInvalidParams},
		"key named twice":       {&types.MsgUpdateParams{Signer: authority, Params: valid, Keys: []string{key[0], key[0]}}, types.ErrInvalidParams},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := f.ms.UpdateParams(f.ctx, tc.msg)
			require.ErrorIs(t, err, tc.expErr)
			require.Equal(t, types.DefaultParams(), f.keeper.GetParams(f.ctx))
		})
	}

	ctx := events.WithProposal(f.ctx)
	_, err = f.ms.UpdateParams(ctx, &types.MsgUpdateParams{Signer: authority, Params: valid, Keys: key})
	require.NoError(t, err)
	require.Equal(t, valid, f.keeper.GetParams(ctx))
	attrs := eventsOf(ctx, types.EventTypeUpdateModuleParameters)
	require.Len(t, attrs, 1)
	require.Equal(t, types.ModuleName, attrs[0]["module"])
	require.Contains(t, attrs[0]["msg"], `"digest_creation_fee":"500"`)
}

func TestParamsQuery(t *testing.T) {
	f := initFixture(t)
	qs := keeper.NewQueryServerImpl(f.keeper)

	resp, err := qs.Params(f.ctx, &types.QueryParamsRequest{})
	require.NoError(t, err)
	require.Equal(t, types.DefaultParams(), resp.Params)

	want := types.NewParams(9)
	require.NoError(t, f.keeper.SetParams(f.ctx, want))
	resp, err = qs.Params(f.ctx, &types.QueryParamsRequest{})
	require.NoError(t, err)
	require.Equal(t, want, resp.Params)

	_, err = qs.Params(f.ctx, nil)
	require.Error(t, err)
}

func TestGenesis_Params(t *testing.T) {
	f := initFixture(t)
	gs := *types.DefaultGenesis()
	gs.Params = types.NewParams(9)
	require.NoError(t, f.keeper.InitGenesis(f.ctx, gs))
	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, gs.Params, got.Params)
}
