package keeper_test

import (
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	feegrant "github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/de/types"
)

// [MOD-DE-MSG-5-5] The aggregate allowance is re-granted on every recompute,
// each time with a fresh period budget.

func uvna(n int64) sdk.Coins { return sdk.NewCoins(sdk.NewInt64Coin("uvna", n)) }

// periodic returns the PeriodicAllowance realized for (corp, grantee).
func periodic(t *testing.T, f *fixture, corpID uint64, grantee string) *feegrant.PeriodicAllowance {
	t.Helper()
	pa, ok := innerAllowance(t, slot(f, corpID, grantee)).(*feegrant.PeriodicAllowance)
	require.True(t, ok)
	return pa
}

// spendFee draws fee from the allowance the way UseGrantedFees does: the
// SDK's own Accept, then the mutated allowance is written back.
func spendFee(t *testing.T, f *fixture, ctx sdk.Context, corpID uint64, grantee string, fee sdk.Coins) {
	t.Helper()
	wrapped, ok := slot(f, corpID, grantee).(*feegrant.AllowedMsgAllowance)
	require.True(t, ok)
	inner := innerAllowance(t, wrapped)
	remove, err := inner.Accept(ctx, fee, nil)
	require.NoError(t, err)
	require.False(t, remove)
	require.NoError(t, wrapped.SetAllowance(inner))
}

// [MOD-DE-MSG-1-4] A re-grant seeds the period budget with the spend limit.
func TestGrantFeeAllowance_RegrantResetsBudget(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	k := f.keeper
	grantee := acc("grantee_____________")
	period := time.Hour
	reset := ctx.BlockTime().Add(period)
	require.NoError(t, k.GrantFeeAllowance(ctx, 7, grantee, []types.MsgType{mtEcosystem}, &reset, uvna(10), &period))
	spendFee(t, f, ctx, 7, grantee, uvna(7))

	reset2 := ctx.BlockTime().Add(2 * period)
	require.NoError(t, k.GrantFeeAllowance(ctx, 7, grantee, []types.MsgType{mtEcosystem}, &reset2, uvna(10), &period))

	pa := periodic(t, f, 7, grantee)
	require.Equal(t, uvna(10), pa.PeriodCanSpend)
	require.True(t, pa.PeriodReset.Equal(reset2))
}
