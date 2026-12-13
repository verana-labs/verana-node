package types_test

import (
	"testing"
	"time"

	"cosmossdk.io/math"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/testutil/paramcheck"
	"github.com/verana-labs/verana-node/x/td/types"
)

func TestParams_ValidateRejectsNilDec(t *testing.T) {
	require.Error(t, types.Params{}.Validate())

	p := types.DefaultParams()
	p.TrustDepositRate = math.LegacyDec{}
	require.Error(t, p.Validate())
}

func TestParams_DefaultsMatchGLO(t *testing.T) {
	p := types.DefaultParams()
	require.Equal(t, math.LegacyMustNewDecFromStr("0.05"), p.TrustDepositRate)
	require.Equal(t, math.LegacyMustNewDecFromStr("0.001"), p.TuDecayRate)
	require.Equal(t, 24*time.Hour, p.EpochLength)
	require.Equal(t, math.LegacyMustNewDecFromStr("0.05"), p.VuaRewardRate)
	require.Equal(t, uint64(1_000_000_000_000_000), p.VnaTotalSupply)
	require.Equal(t, math.LegacyNewDec(100), p.TuPegValueGenesis)
	require.NoError(t, p.Validate())
}

func TestParams_Validate(t *testing.T) {
	dec := math.LegacyMustNewDecFromStr
	tests := []struct {
		name  string
		edit  func(p *types.Params)
		valid bool
	}{
		{"default", func(p *types.Params) {}, true},
		{"trust_deposit_rate 0", func(p *types.Params) { p.TrustDepositRate = dec("0") }, true},
		{"trust_deposit_rate 1", func(p *types.Params) { p.TrustDepositRate = dec("1") }, true},
		{"trust_deposit_rate above 1", func(p *types.Params) { p.TrustDepositRate = dec("1.000000000000000001") }, false},
		{"trust_deposit_rate negative", func(p *types.Params) { p.TrustDepositRate = dec("-0.1") }, false},
		{"vua_reward_rate 1", func(p *types.Params) { p.VuaRewardRate = dec("1") }, true},
		{"vua_reward_rate above 1", func(p *types.Params) { p.VuaRewardRate = dec("1.1") }, false},
		{"vua_reward_rate negative", func(p *types.Params) { p.VuaRewardRate = dec("-0.01") }, false},
		{"tu_decay_rate 0", func(p *types.Params) { p.TuDecayRate = dec("0") }, true},
		{"tu_decay_rate 0.01", func(p *types.Params) { p.TuDecayRate = dec("0.01") }, true},
		{"tu_decay_rate above 0.01", func(p *types.Params) { p.TuDecayRate = dec("0.010000000000000001") }, false},
		{"tu_decay_rate negative", func(p *types.Params) { p.TuDecayRate = dec("-0.001") }, false},
		{"network_gas_price zero", func(p *types.Params) { p.NetworkGasPrice = dec("0") }, false},
		{"network_gas_price negative", func(p *types.Params) { p.NetworkGasPrice = dec("-1") }, false},
		{"max_gas value zero", func(p *types.Params) { p.MaxGasPerMsgType[0].MaxGas = 0 }, false},
		{"max_gas value changed", func(p *types.Params) { p.MaxGasPerMsgType[0].MaxGas = 1 }, true},
		{"max_gas key not a type URL", func(p *types.Params) {
			p.MaxGasPerMsgType = append(p.MaxGasPerMsgType, types.MaxGasEntry{MsgTypeUrl: "MsgCreateCredentialSchema", MaxGas: 300000})
		}, false},
		{"max_gas duplicate key", func(p *types.Params) {
			p.MaxGasPerMsgType = append(p.MaxGasPerMsgType, p.MaxGasPerMsgType[0])
		}, false},
		{"max_gas another message type", func(p *types.Params) {
			p.MaxGasPerMsgType = append(p.MaxGasPerMsgType, types.MaxGasEntry{MsgTypeUrl: "/cosmos.bank.v1beta1.MsgSend", MaxGas: 100000})
		}, true},
		{"max_gas missing a message", func(p *types.Params) { p.MaxGasPerMsgType = p.MaxGasPerMsgType[1:] }, false},
		{"max_gas misspelled message", func(p *types.Params) { p.MaxGasPerMsgType[0].MsgTypeUrl += "s" }, false},
		{"max_gas empty", func(p *types.Params) { p.MaxGasPerMsgType = nil }, false},
		{"main_fiat_currency lower case", func(p *types.Params) { p.MainFiatCurrency = "usd" }, false},
		{"main_fiat_currency empty", func(p *types.Params) { p.MainFiatCurrency = "" }, false},
		{"main_fiat_currency four letters", func(p *types.Params) { p.MainFiatCurrency = "USDT" }, false},
		{"main_fiat_currency EUR", func(p *types.Params) { p.MainFiatCurrency = "EUR" }, true},
		{"main_fiat_currency not ISO-4217", func(p *types.Params) { p.MainFiatCurrency = "XYZ" }, false},
		{"USD with 100", func(p *types.Params) {}, true},
		{"JPY with 1", func(p *types.Params) { p.MainFiatCurrency, p.TuPegValueGenesis = "JPY", dec("1") }, true},
		{"KWD with 1000", func(p *types.Params) { p.MainFiatCurrency, p.TuPegValueGenesis = "KWD", dec("1000") }, true},
		{"JPY with 100", func(p *types.Params) { p.MainFiatCurrency = "JPY" }, false},
		{"USD with 1000", func(p *types.Params) { p.TuPegValueGenesis = dec("1000") }, false},
		{"KWD with 100", func(p *types.Params) { p.MainFiatCurrency = "KWD" }, false},
		{"tu_peg_value_genesis zero", func(p *types.Params) { p.TuPegValueGenesis = dec("0") }, false},
		{"tu_peg_value_genesis missing", func(p *types.Params) { p.TuPegValueGenesis = math.LegacyDec{} }, false},
		{"tu_peg_value_genesis fraction", func(p *types.Params) { p.TuPegValueGenesis = dec("100.5") }, false},
		{"epoch_length zero", func(p *types.Params) { p.EpochLength = 0 }, false},
		{"epoch_length below one minute", func(p *types.Params) { p.EpochLength = time.Minute - time.Nanosecond }, false},
		{"epoch_length one minute", func(p *types.Params) { p.EpochLength = time.Minute }, true},
		{"epoch_length sub-second", func(p *types.Params) { p.EpochLength = time.Minute + 500*time.Millisecond }, false},
		{"vna_total_supply zero", func(p *types.Params) { p.VnaTotalSupply = 0 }, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := types.DefaultParams()
			tc.edit(&p)
			if tc.valid {
				require.NoError(t, p.Validate())
			} else {
				require.Error(t, p.Validate())
			}
		})
	}
}

func TestParams_Update(t *testing.T) {
	cur := types.DefaultParams()
	next := types.DefaultParams()
	next.TrustDepositRate = math.LegacyMustNewDecFromStr("0.1")
	next.TuDecayRate = math.LegacyMustNewDecFromStr("0.005")
	next.NetworkGasPrice = math.LegacyMustNewDecFromStr("0.5")

	got, err := cur.Update(next, []string{"trust_deposit_rate", "tu_decay_rate"})
	require.NoError(t, err)
	want := types.DefaultParams()
	want.TrustDepositRate = next.TrustDepositRate
	require.Equal(t, want, got, "tu_decay_rate waits as the pending rate, network_gas_price is not named")

	for _, key := range []string{"main_fiat_currency", "tu_peg_value_genesis", "epoch_length", "vna_total_supply"} {
		_, err := cur.Update(cur, []string{key})
		require.ErrorIs(t, err, types.ErrImmutableParam, key)
	}
	for name, keys := range map[string][]string{"none": nil, "unknown": {"share_value"}, "twice": {"vua_reward_rate", "vua_reward_rate"}} {
		_, err := cur.Update(next, keys)
		require.ErrorIs(t, err, types.ErrInvalidParams, name)
	}
}

func TestParams_UpdateSetsEveryField(t *testing.T) {
	cur := types.DefaultParams()
	changed := types.NewParams(math.LegacyMustNewDecFromStr("0.1"), "EUR", math.LegacyNewDec(50), math.LegacyMustNewDecFromStr("0.005"),
		2*time.Hour, math.LegacyMustNewDecFromStr("0.1"), 1, math.LegacyMustNewDecFromStr("0.5"), []types.MaxGasEntry{{MsgTypeUrl: "/a.B", MaxGas: 1}})
	immutable := []string{"main_fiat_currency", "tu_peg_value_genesis", "epoch_length", "vna_total_supply"}
	paramcheck.RequireSetters(t, cur, changed, cur.Update, append(immutable, types.ParamTuDecayRate)...)

	for _, key := range immutable {
		_, err := cur.Update(changed, []string{key})
		require.ErrorIs(t, err, types.ErrImmutableParam, key)
	}
	// the rate in force stays; the keeper stores the named rate as the pending rate
	got, err := cur.Update(changed, []string{types.ParamTuDecayRate})
	require.NoError(t, err)
	require.Equal(t, cur, got)
}
