package keeper_test

import (
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/de/keeper"
	"github.com/verana-labs/verana-node/x/de/types"
)

func TestMsgUpdateParams(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	authority, err := f.addressCodec.BytesToString(f.keeper.GetAuthority())
	require.NoError(t, err)
	valid := types.NewParams(12 * time.Hour)
	key := []string{"vs_account_fee_period"}

	for name, tc := range map[string]struct {
		msg    *types.MsgUpdateParams
		expErr error
	}{
		"invalid signer":            {&types.MsgUpdateParams{Signer: "invalid", Params: valid, Keys: key}, types.ErrInvalidSigner},
		"another account":           {&types.MsgUpdateParams{Signer: acc("someone_else_______"), Params: valid, Keys: key}, types.ErrInvalidSigner},
		"no keys":                   {&types.MsgUpdateParams{Signer: authority, Params: valid}, types.ErrInvalidParams},
		"unknown key":               {&types.MsgUpdateParams{Signer: authority, Params: valid, Keys: []string{"epoch_length"}}, types.ErrInvalidParams},
		"key of another module":     {&types.MsgUpdateParams{Signer: authority, Params: valid, Keys: []string{"vs_creation_fee"}}, types.ErrInvalidParams},
		"key named twice":           {&types.MsgUpdateParams{Signer: authority, Params: valid, Keys: []string{key[0], key[0]}}, types.ErrInvalidParams},
		"vs_account_fee_period 0":   {&types.MsgUpdateParams{Signer: authority, Params: types.NewParams(0), Keys: key}, types.ErrInvalidParams},
		"vs_account_fee_period 1.5": {&types.MsgUpdateParams{Signer: authority, Params: types.NewParams(1500 * time.Millisecond), Keys: key}, types.ErrInvalidParams},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ms.UpdateParams(f.ctx, tc.msg)
			require.ErrorIs(t, err, tc.expErr)
			require.Equal(t, types.DefaultParams(), f.keeper.GetParams(f.ctx))
		})
	}

	ctx := events.WithProposal(sdk.UnwrapSDKContext(f.ctx))
	_, err = ms.UpdateParams(ctx, &types.MsgUpdateParams{Signer: authority, Params: valid, Keys: key})
	require.NoError(t, err)
	require.Equal(t, valid, f.keeper.GetParams(ctx))
	attrs := eventAttrs(ctx, types.EventTypeUpdateModuleParameters)
	require.Len(t, attrs, 1)
	require.Equal(t, types.ModuleName, attrs[0]["module"])
	require.Contains(t, attrs[0]["msg"], `"vs_account_fee_period":"43200s"`)
}

func TestParamsQuery(t *testing.T) {
	f := initFixture(t)
	qs := keeper.NewQueryServerImpl(f.keeper)

	resp, err := qs.Params(f.ctx, &types.QueryParamsRequest{})
	require.NoError(t, err)
	require.Equal(t, types.DefaultParams(), resp.Params)

	want := types.NewParams(6 * time.Hour)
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
	gs.Params = types.NewParams(6 * time.Hour)
	require.NoError(t, f.keeper.InitGenesis(f.ctx, gs))
	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, gs.Params, got.Params)

	gs.Params = types.NewParams(0)
	require.ErrorIs(t, f.keeper.InitGenesis(f.ctx, gs), types.ErrInvalidParams)
}
