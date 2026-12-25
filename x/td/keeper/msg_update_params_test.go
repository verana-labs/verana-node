package keeper_test

import (
	"testing"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/td/types"
)

func TestMsgUpdateParams(t *testing.T) {
	k, ms, ctx, _ := setupMsgServer(t)
	params := types.DefaultParams()
	require.NoError(t, k.SetParams(ctx, params))
	wctx := sdk.UnwrapSDKContext(ctx)

	withEdit := func(edit func(p *types.Params)) types.Params {
		p := types.DefaultParams()
		edit(&p)
		return p
	}
	update := func(p types.Params, keys ...string) *types.MsgUpdateParams {
		return &types.MsgUpdateParams{Signer: k.GetAuthority(), Params: p, Keys: keys}
	}

	testCases := []struct {
		name   string
		input  *types.MsgUpdateParams
		expErr error
	}{
		{
			name:   "invalid signer",
			input:  &types.MsgUpdateParams{Signer: "invalid", Params: params, Keys: []string{"network_gas_price"}},
			expErr: types.ErrInvalidSigner,
		},
		{
			name:   "no keys",
			input:  update(params),
			expErr: types.ErrInvalidParams,
		},
		{
			name:   "unknown key",
			input:  update(params, "network_gas_price", "share_value"),
			expErr: types.ErrInvalidParams,
		},
		{
			name:   "key named twice",
			input:  update(params, "network_gas_price", "network_gas_price"),
			expErr: types.ErrInvalidParams,
		},
		{
			name: "trust_deposit_rate above 1",
			input: update(withEdit(func(p *types.Params) {
				p.TrustDepositRate = math.LegacyMustNewDecFromStr("1.01")
			}), "trust_deposit_rate"),
			expErr: types.ErrInvalidParams,
		},
		{
			name: "network_gas_price unset",
			input: update(withEdit(func(p *types.Params) {
				p.NetworkGasPrice = math.LegacyDec{}
			}), "network_gas_price"),
			expErr: types.ErrInvalidParams,
		},
		{
			name: "tu_decay_rate above 0.01",
			input: update(withEdit(func(p *types.Params) {
				p.TuDecayRate = math.LegacyMustNewDecFromStr("0.02")
			}), "tu_decay_rate"),
			expErr: types.ErrInvalidParams,
		},
		{
			name: "tu_decay_rate negative",
			input: update(withEdit(func(p *types.Params) {
				p.TuDecayRate = math.LegacyMustNewDecFromStr("-0.001")
			}), "tu_decay_rate"),
			expErr: types.ErrInvalidParams,
		},
		{
			name: "tu_decay_rate empty",
			input: update(withEdit(func(p *types.Params) {
				p.TuDecayRate = math.LegacyDec{}
			}), "tu_decay_rate"),
			expErr: types.ErrInvalidParams,
		},
		{
			name: "main_fiat_currency is immutable",
			input: update(withEdit(func(p *types.Params) {
				p.MainFiatCurrency = "EUR"
			}), "main_fiat_currency"),
			expErr: types.ErrImmutableParam,
		},
		{
			name:   "main_fiat_currency is refused even unchanged",
			input:  update(params, "network_gas_price", "main_fiat_currency"),
			expErr: types.ErrImmutableParam,
		},
		{
			name: "tu_peg_value_genesis is immutable",
			input: update(withEdit(func(p *types.Params) {
				p.TuPegValueGenesis = math.LegacyNewDec(1000)
			}), "tu_peg_value_genesis"),
			expErr: types.ErrImmutableParam,
		},
		{
			name: "epoch_length is immutable",
			input: update(withEdit(func(p *types.Params) {
				p.EpochLength = time.Hour
			}), "epoch_length"),
			expErr: types.ErrImmutableParam,
		},
		{
			name: "epoch_length zero is refused as immutable",
			input: update(withEdit(func(p *types.Params) {
				p.EpochLength = 0
			}), "epoch_length"),
			expErr: types.ErrImmutableParam,
		},
		{
			name: "vna_total_supply is immutable",
			input: update(withEdit(func(p *types.Params) {
				p.VnaTotalSupply = 1
			}), "vna_total_supply"),
			expErr: types.ErrImmutableParam,
		},
		{
			name: "mutable values",
			input: update(withEdit(func(p *types.Params) {
				p.TrustDepositRate = math.LegacyMustNewDecFromStr("0.1")
				p.VuaRewardRate = math.LegacyMustNewDecFromStr("0.02")
				p.NetworkGasPrice = math.LegacyMustNewDecFromStr("0.5")
				p.MaxGasPerMsgType[0].MaxGas = 200000
			}), "trust_deposit_rate", "vua_reward_rate", "network_gas_price", "max_gas_per_msg_type"),
		},
		{
			name: "max_gas_per_msg_type must list every VPR and group message",
			input: update(withEdit(func(p *types.Params) {
				p.MaxGasPerMsgType = p.MaxGasPerMsgType[1:]
			}), "max_gas_per_msg_type"),
			expErr: types.ErrInvalidParams,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			before := k.GetParams(wctx)
			_, err := ms.UpdateParams(wctx, tc.input)
			if tc.expErr != nil {
				require.ErrorIs(t, err, tc.expErr)
				require.Equal(t, before, k.GetParams(wctx))
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.input.Params, k.GetParams(wctx))
		})
	}
}

func TestMsgUpdateParams_TwoUpdatesFromOneSnapshot(t *testing.T) {
	k, ms, ctx, _ := setupMsgServer(t)
	wctx := sdk.UnwrapSDKContext(ctx)
	require.NoError(t, k.SetParams(wctx, types.DefaultParams()))

	snapshot := k.GetParams(wctx)
	gas := snapshot
	gas.NetworkGasPrice = math.LegacyMustNewDecFromStr("0.5")
	rate := snapshot
	rate.TrustDepositRate = math.LegacyMustNewDecFromStr("0.1")

	_, err := ms.UpdateParams(wctx, &types.MsgUpdateParams{Signer: k.GetAuthority(), Params: gas, Keys: []string{"network_gas_price"}})
	require.NoError(t, err)
	_, err = ms.UpdateParams(wctx, &types.MsgUpdateParams{Signer: k.GetAuthority(), Params: rate, Keys: []string{"trust_deposit_rate"}})
	require.NoError(t, err)

	want := snapshot
	want.NetworkGasPrice = gas.NetworkGasPrice
	want.TrustDepositRate = rate.TrustDepositRate
	require.Equal(t, want, k.GetParams(wctx))

	// a message carrying only the named value
	_, err = ms.UpdateParams(wctx, &types.MsgUpdateParams{Signer: k.GetAuthority(), Params: types.Params{VuaRewardRate: math.LegacyMustNewDecFromStr("0.02")}, Keys: []string{"vua_reward_rate"}})
	require.NoError(t, err)
	want.VuaRewardRate = math.LegacyMustNewDecFromStr("0.02")
	require.Equal(t, want, k.GetParams(wctx))
}

func TestMsgUpdateParams_Event(t *testing.T) {
	k, ms, ctx, _ := setupMsgServer(t)
	wctx := events.WithProposal(sdk.UnwrapSDKContext(ctx))
	require.NoError(t, k.SetParams(wctx, types.DefaultParams()))
	attrsOf := func() map[string]string {
		attrs := map[string]string{}
		for _, a := range lastEvent(t, wctx, types.EventTypeUpdateModuleParameters).Attributes {
			attrs[a.Key] = a.Value
		}
		return attrs
	}

	next := types.DefaultParams()
	next.NetworkGasPrice = math.LegacyMustNewDecFromStr("0.5")
	_, err := ms.UpdateParams(wctx, &types.MsgUpdateParams{Signer: k.GetAuthority(), Params: next, Keys: []string{"network_gas_price"}})
	require.NoError(t, err)
	attrs := attrsOf()
	require.Equal(t, types.ModuleName, attrs["module"])
	require.Contains(t, attrs["msg"], `"signer":"`+k.GetAuthority()+`"`)
	require.Contains(t, attrs["msg"], `"network_gas_price":"0.500000000000000000"`)
	require.Contains(t, attrs["msg"], `"keys":["network_gas_price"]`)
	require.Len(t, attrs, 2)

	next.TuDecayRate = math.LegacyMustNewDecFromStr("0.002")
	_, err = ms.UpdateParams(wctx, &types.MsgUpdateParams{Signer: k.GetAuthority(), Params: next, Keys: []string{"tu_decay_rate"}})
	require.NoError(t, err)
	attrs = attrsOf()
	require.Equal(t, "0.002000000000000000", attrs[types.AttributeKeyPendingTuDecayRate])
	require.Contains(t, attrs["msg"], `"tu_decay_rate":"0.002000000000000000"`)
	require.Len(t, attrs, 3)
}

func TestMsgUpdateParams_PendingTuDecayRate(t *testing.T) {
	k, ms, ctx, _ := setupMsgServer(t)
	wctx := sdk.UnwrapSDKContext(ctx)
	require.NoError(t, k.SetParams(wctx, types.DefaultParams()))
	inForce := types.DefaultParams().TuDecayRate

	send := func(p types.Params, keys ...string) error {
		_, err := ms.UpdateParams(wctx, &types.MsgUpdateParams{Signer: k.GetAuthority(), Params: p, Keys: keys})
		return err
	}
	withRate := func(rate string) types.Params {
		p := k.GetParams(wctx)
		p.TuDecayRate = math.LegacyMustNewDecFromStr(rate)
		return p
	}
	requirePending := func(rate string) {
		pending, found, err := k.GetPendingTuDecayRate(wctx)
		require.NoError(t, err)
		require.Equal(t, rate != "", found)
		if found {
			require.Equal(t, math.LegacyMustNewDecFromStr(rate), pending)
		}
		require.Equal(t, inForce, k.GetParams(wctx).TuDecayRate)
	}

	require.NoError(t, send(withRate("0.005"), "tu_decay_rate"))
	requirePending("0.005")

	// a second change in the same epoch replaces it
	require.NoError(t, send(withRate("0.003"), "tu_decay_rate"))
	requirePending("0.003")

	// an update of another key keeps it
	p := withRate("0.009")
	p.NetworkGasPrice = math.LegacyMustNewDecFromStr("0.5")
	require.NoError(t, send(p, "network_gas_price"))
	requirePending("0.003")
	require.Equal(t, p.NetworkGasPrice, k.GetParams(wctx).NetworkGasPrice)
	require.Equal(t, "0.003000000000000000", attrValue(lastEvent(t, wctx, types.EventTypeUpdateModuleParameters), types.AttributeKeyPendingTuDecayRate))

	// the rate in force cancels it
	require.NoError(t, send(withRate(inForce.String()), "tu_decay_rate"))
	requirePending("")
	require.Equal(t, "", attrValue(lastEvent(t, wctx, types.EventTypeUpdateModuleParameters), types.AttributeKeyPendingTuDecayRate))
}

func TestMsgUpdateParams_StaleTuDecayRateKept(t *testing.T) {
	k, ms, ctx, _ := setupMsgServer(t)
	wctx := sdk.UnwrapSDKContext(ctx)
	require.NoError(t, k.SetParams(wctx, types.DefaultParams()))

	draft := k.GetParams(wctx)
	draft.NetworkGasPrice = math.LegacyMustNewDecFromStr("0.5")

	// a boundary applies a pending rate before the draft executes
	before := k.GetParams(wctx)
	before.TuDecayRate = math.LegacyMustNewDecFromStr("0.005")
	require.NoError(t, k.SetParams(wctx, before))

	_, err := ms.UpdateParams(wctx, &types.MsgUpdateParams{Signer: k.GetAuthority(), Params: draft, Keys: []string{"network_gas_price"}})
	require.NoError(t, err)
	want := before
	want.NetworkGasPrice = draft.NetworkGasPrice
	require.Equal(t, want, k.GetParams(wctx))
	_, found, err := k.GetPendingTuDecayRate(wctx)
	require.NoError(t, err)
	require.False(t, found)
}

func lastEvent(t *testing.T, ctx sdk.Context, eventType string) sdk.Event {
	t.Helper()
	events := ctx.EventManager().Events()
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Type == eventType {
			return events[i]
		}
	}
	t.Fatalf("event %s not emitted", eventType)
	return sdk.Event{}
}

func attrValue(ev sdk.Event, key string) string {
	for _, a := range ev.Attributes {
		if a.Key == key {
			return a.Value
		}
	}
	return ""
}
