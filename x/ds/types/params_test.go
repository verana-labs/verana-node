package types_test

import (
	"testing"
	"time"

	"cosmossdk.io/math"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/testutil/paramcheck"
	"github.com/verana-labs/verana-node/x/ds/types"
)

func TestParams_DefaultsMatchGLO(t *testing.T) {
	p := types.DefaultParams()
	require.Equal(t, math.LegacyMustNewDecFromStr("0.99"), p.ValidatorTargetUptime)
	require.Equal(t, math.LegacyMustNewDecFromStr("0.90"), p.ValidatorMinUptime)
	require.Equal(t, 28*24*time.Hour, p.UnbondingPeriod)
	require.False(t, p.BondingEnabled)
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
		{"budgets set", func(p *types.Params) {
			p.ValidatorNodeBudget, p.CouncilBudget, p.FoundationBudget = dec("5000"), dec("100000"), dec("200000")
			p.FoundationAccount = authtypes.NewModuleAddress("treasury").String()
		}, true},
		{"foundation_budget paid to the placeholder", func(p *types.Params) { p.FoundationBudget = dec("0.000000000000000001") }, false},
		{"other budgets with the placeholder", func(p *types.Params) {
			p.ValidatorNodeBudget, p.CouncilBudget = dec("5000"), dec("100000")
		}, true},
		{"validator_node_budget negative", func(p *types.Params) { p.ValidatorNodeBudget = dec("-1") }, false},
		{"council_budget negative", func(p *types.Params) { p.CouncilBudget = dec("-1") }, false},
		{"foundation_budget negative", func(p *types.Params) { p.FoundationBudget = dec("-1") }, false},
		{"foundation_budget nil", func(p *types.Params) { p.FoundationBudget = math.LegacyDec{} }, false},
		{"uptimes equal", func(p *types.Params) { p.ValidatorMinUptime, p.ValidatorTargetUptime = dec("0.95"), dec("0.95") }, true},
		{"uptimes 0 and 1", func(p *types.Params) { p.ValidatorMinUptime, p.ValidatorTargetUptime = dec("0"), dec("1") }, true},
		{"min above target", func(p *types.Params) { p.ValidatorMinUptime, p.ValidatorTargetUptime = dec("0.99"), dec("0.9") }, false},
		{"target above 1", func(p *types.Params) { p.ValidatorTargetUptime = dec("1.01") }, false},
		{"min negative", func(p *types.Params) { p.ValidatorMinUptime = dec("-0.1") }, false},
		{"foundation_account invalid", func(p *types.Params) { p.FoundationAccount = "not-an-account" }, false},
		{"foundation_account empty", func(p *types.Params) { p.FoundationAccount = "" }, false},
		{"foundation_account the distribution pool", func(p *types.Params) {
			p.FoundationAccount = authtypes.NewModuleAddress(types.ModuleName).String()
		}, false},
		{"vna_holder_max_yield_rate negative", func(p *types.Params) { p.VnaHolderMaxYieldRate = dec("-0.01") }, false},
		{"vna_holder_max_yield_rate above 1", func(p *types.Params) { p.VnaHolderMaxYieldRate = dec("1.5") }, true},
		{"unbonding_period zero", func(p *types.Params) { p.UnbondingPeriod = 0 }, false},
		{"unbonding_period sub-second", func(p *types.Params) { p.UnbondingPeriod = 1500 * time.Millisecond }, false},
		{"bonding_enabled", func(p *types.Params) { p.BondingEnabled = true }, true},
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

func TestParams_ValidateNamesFirstInvalidField(t *testing.T) {
	p := types.DefaultParams()
	p.ValidatorNodeBudget = math.LegacyNewDec(-1)
	p.CouncilBudget = math.LegacyNewDec(-1)
	p.VnaHolderMaxYieldRate = math.LegacyNewDec(-1)
	for i := 0; i < 50; i++ {
		require.ErrorContains(t, p.Validate(), "validator_node_budget must be >= 0")
	}
}

func TestParams_UpdateSetsEveryField(t *testing.T) {
	cur := types.DefaultParams()
	changed := types.NewParams(math.LegacyNewDec(1), math.LegacyMustNewDecFromStr("0.98"), math.LegacyMustNewDecFromStr("0.8"),
		math.LegacyNewDec(2), math.LegacyNewDec(3), authtypes.NewModuleAddress("other").String(), math.LegacyMustNewDecFromStr("0.1"),
		time.Hour, true)
	paramcheck.RequireSetters(t, cur, changed, cur.Update)
}
