package keeper_test

import (
	"testing"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ds/keeper"
	"github.com/verana-labs/verana-node/x/ds/types"
)

func TestMsgUpdateParams(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	authority := f.authority(t)
	blocked := sdk.AccAddress(authtypes.NewModuleAddress("bonded_tokens_pool")).String()
	f.bank.blocked[blocked] = true

	withEdit := func(edit func(p *types.Params)) types.Params {
		p := types.DefaultParams()
		edit(&p)
		return p
	}
	update := func(p types.Params, keys ...string) *types.MsgUpdateParams {
		return &types.MsgUpdateParams{Signer: authority, Params: p, Keys: keys}
	}
	testCases := []struct {
		name   string
		input  *types.MsgUpdateParams
		expErr error
	}{
		{
			name:   "invalid signer",
			input:  &types.MsgUpdateParams{Signer: "invalid", Params: types.DefaultParams(), Keys: []string{"council_budget"}},
			expErr: types.ErrInvalidSigner,
		},
		{
			name:   "no keys",
			input:  update(types.DefaultParams()),
			expErr: types.ErrInvalidParams,
		},
		{
			name:   "unknown key",
			input:  update(types.DefaultParams(), "council_budget", "council_account"),
			expErr: types.ErrInvalidParams,
		},
		{
			name:   "empty value",
			input:  update(types.Params{}, "council_budget"),
			expErr: types.ErrInvalidParams,
		},
		{
			name: "resulting min uptime above target",
			input: update(withEdit(func(p *types.Params) {
				p.ValidatorMinUptime = math.LegacyMustNewDecFromStr("0.995")
			}), "validator_min_uptime"),
			expErr: types.ErrInvalidParams,
		},
		{
			name: "foundation account blocked",
			input: update(withEdit(func(p *types.Params) {
				p.FoundationAccount = blocked
			}), "foundation_account"),
			expErr: types.ErrInvalidParams,
		},
		{
			name: "foundation account the distribution pool",
			input: update(withEdit(func(p *types.Params) {
				p.FoundationAccount = moduleAccount(types.ModuleName)
			}), "foundation_account"),
			expErr: types.ErrInvalidParams,
		},
		{
			name: "foundation account a module account",
			input: update(withEdit(func(p *types.Params) {
				p.FoundationAccount = moduleAccount("transfer")
			}), "foundation_account"),
			expErr: types.ErrInvalidParams,
		},
		{
			name: "foundation account the community pool escrow",
			input: update(withEdit(func(p *types.Params) {
				p.FoundationAccount = moduleAccount("protocolpool_escrow")
			}), "foundation_account"),
			expErr: types.ErrInvalidParams,
		},
		{
			name: "foundation_budget raised with the placeholder account",
			input: update(withEdit(func(p *types.Params) {
				p.FoundationBudget = math.LegacyMustNewDecFromStr("200000")
			}), "foundation_budget"),
			expErr: types.ErrInvalidParams,
		},
		{
			name: "foundation account the community pool",
			input: update(withEdit(func(p *types.Params) {
				p.FoundationAccount = moduleAccount("protocolpool")
			}), "foundation_account"),
		},
		{
			name: "all good",
			input: update(withEdit(func(p *types.Params) {
				p.ValidatorNodeBudget = math.LegacyMustNewDecFromStr("5000")
				p.CouncilBudget = math.LegacyMustNewDecFromStr("100000")
				p.FoundationBudget = math.LegacyMustNewDecFromStr("200000")
				p.FoundationAccount = authority
				p.UnbondingPeriod = 14 * 24 * time.Hour
			}), "validator_node_budget", "council_budget", "foundation_budget", "foundation_account", "unbonding_period"),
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

func moduleAccount(name string) string {
	return sdk.AccAddress(authtypes.NewModuleAddress(name)).String()
}

func TestMsgUpdateParams_TwoUpdatesFromOneSnapshot(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	authority := f.authority(t)

	snapshot, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	node := snapshot
	node.ValidatorNodeBudget = math.LegacyMustNewDecFromStr("5000")
	council := snapshot
	council.CouncilBudget = math.LegacyMustNewDecFromStr("100000")

	_, err = ms.UpdateParams(f.ctx, &types.MsgUpdateParams{Signer: authority, Params: node, Keys: []string{"validator_node_budget"}})
	require.NoError(t, err)
	_, err = ms.UpdateParams(f.ctx, &types.MsgUpdateParams{Signer: authority, Params: council, Keys: []string{"council_budget"}})
	require.NoError(t, err)

	want := snapshot
	want.ValidatorNodeBudget = node.ValidatorNodeBudget
	want.CouncilBudget = council.CouncilBudget
	got, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestMsgUpdateParams_Event(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	authority := f.authority(t)
	ctx := events.WithProposal(sdk.UnwrapSDKContext(f.ctx))

	p := types.DefaultParams()
	p.BondingEnabled = true
	_, err := ms.UpdateParams(ctx, &types.MsgUpdateParams{Signer: authority, Params: p, Keys: []string{"bonding_enabled"}})
	require.NoError(t, err)

	attrs := map[string]string{}
	for _, ev := range ctx.EventManager().Events() {
		if ev.Type == types.EventTypeUpdateModuleParameters {
			for _, a := range ev.Attributes {
				attrs[a.Key] = a.Value
			}
		}
	}
	require.Equal(t, types.ModuleName, attrs["module"])
	require.Contains(t, attrs["msg"], `"signer":"`+authority+`"`)
	require.Contains(t, attrs["msg"], `"bonding_enabled":true`)
	require.Len(t, attrs, 2)
}
