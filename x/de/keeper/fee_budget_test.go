package keeper_test

import (
	"testing"
	"time"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"
	feegrant "github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// [MOD-DE-MSG-5-5] The aggregate allowance is re-granted with a fresh period
// budget when its total or its message types change, and kept otherwise.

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

func TestRecomputeFeeAllowance_RealizesPeriodicAllowance(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	vsOp := acc("vsop________________")
	now := ctx.BlockTime()
	require.NoError(t, f.keeper.GrantVSOperatorAuthorization(ctx, 1, vsOp, feegrantRecord(10, 10)))

	pa := periodic(t, f, 1, vsOp)
	require.Equal(t, vstypes.DefaultVsAccountFeePeriod, pa.Period)
	require.Equal(t, uvna(10), pa.PeriodSpendLimit)
	require.Equal(t, uvna(10), pa.PeriodCanSpend)
	require.True(t, pa.PeriodReset.Equal(now.Add(vstypes.DefaultVsAccountFeePeriod)))
	require.Nil(t, pa.Basic.SpendLimit)
	require.Nil(t, pa.Basic.Expiration)
}

// The period is read from vs_account_fee_period when the allowance is adjusted.
func TestRecomputeFeeAllowance_UsesVsAccountFeePeriod(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	vsOp := acc("vsop________________")
	f.vs.period = 6 * time.Hour
	require.NoError(t, f.keeper.GrantVSOperatorAuthorization(ctx, 1, vsOp, feegrantRecord(10, 10)))

	pa := periodic(t, f, 1, vsOp)
	require.Equal(t, 6*time.Hour, pa.Period)
	require.True(t, pa.PeriodReset.Equal(ctx.BlockTime().Add(6*time.Hour)))
}

// A recompute mid-period refreshes the budget and starts a new period.
func TestRecomputeFeeAllowance_ResetsBudget(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	k := f.keeper
	vsOp := acc("vsop________________")
	require.NoError(t, k.GrantVSOperatorAuthorization(ctx, 1, vsOp, feegrantRecord(10, 10)))
	spendFee(t, f, ctx, 1, vsOp, uvna(7))

	later := ctx.WithBlockTime(ctx.BlockTime().Add(10 * time.Minute))
	require.NoError(t, k.GrantVSOperatorAuthorization(later, 1, vsOp, feegrantRecord(11, 5)))

	reset := later.BlockTime().Add(vstypes.DefaultVsAccountFeePeriod)
	pa := periodic(t, f, 1, vsOp)
	require.Equal(t, uvna(15), pa.PeriodSpendLimit)
	require.Equal(t, uvna(15), pa.PeriodCanSpend)
	require.True(t, pa.PeriodReset.Equal(reset))
	fg, err := k.FeeGrants.Get(ctx, collections.Join(uint64(1), vsOp))
	require.NoError(t, err)
	require.Equal(t, uvna(15), fg.RemainingSpend)
	require.True(t, fg.Expiration.Equal(reset))
}

// A recompute that changes nothing keeps the running budget and its reset.
func TestRecomputeFeeAllowance_UnchangedKeepsBudget(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	k := f.keeper
	vsOp := acc("vsop________________")
	reset := ctx.BlockTime().Add(vstypes.DefaultVsAccountFeePeriod)
	require.NoError(t, k.GrantVSOperatorAuthorization(ctx, 1, vsOp, feegrantRecord(10, 10)))
	spendFee(t, f, ctx, 1, vsOp, uvna(7))

	later := ctx.WithBlockTime(ctx.BlockTime().Add(10 * time.Minute)).WithEventManager(sdk.NewEventManager())
	require.NoError(t, k.SyncVSOperatorAuthorization(later, 10))
	require.NoError(t, k.GrantVSOperatorAuthorization(later, 1, vsOp, types.ParticipantAuthorizationRecord{ParticipantId: 11, MsgTypes: []types.MsgType{mtIssuance}}))

	pa := periodic(t, f, 1, vsOp)
	require.Equal(t, uvna(3), pa.PeriodCanSpend)
	require.True(t, pa.PeriodReset.Equal(reset))
	require.Empty(t, eventAttrs(later, types.EventTypeGrantFeeAllowance))
}

// An unchanged recompute realizes the entry again when its allowance is gone.
func TestRecomputeFeeAllowance_UnchangedRestoresEmptySlot(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	k := f.keeper
	vsOp := acc("vsop________________")
	require.NoError(t, k.GrantVSOperatorAuthorization(ctx, 1, vsOp, feegrantRecord(10, 10)))
	delete(f.feegrants.grants, feegrantKey(slotAddrs(1, vsOp)))

	later := ctx.WithBlockTime(ctx.BlockTime().Add(time.Hour))
	require.NoError(t, k.SyncVSOperatorAuthorization(later, 10))

	pa := periodic(t, f, 1, vsOp)
	require.Equal(t, uvna(10), pa.PeriodCanSpend)
	require.True(t, pa.PeriodReset.Equal(later.BlockTime().Add(vstypes.DefaultVsAccountFeePeriod)))
}

// A stale window-end pop (the window was extended) must not refill the budget.
func TestEndBlock_StalePopKeepsBudget(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	k := f.keeper
	vsOp := acc("vsop________________")
	now := ctx.BlockTime()
	until1 := now.Add(time.Hour)
	until2 := now.Add(3 * time.Hour)
	f.participants.views[10] = types.ParticipantView{Active: true, EffectiveUntil: &until1}
	require.NoError(t, k.GrantVSOperatorAuthorization(ctx, 1, vsOp, feegrantRecord(10, 10)))
	spendFee(t, f, ctx, 1, vsOp, uvna(7))

	f.participants.views[10] = types.ParticipantView{Active: true, EffectiveUntil: &until2}
	require.NoError(t, k.EndBlock(ctx.WithBlockTime(until1)))

	pa := periodic(t, f, 1, vsOp)
	require.Equal(t, uvna(3), pa.PeriodCanSpend)
	require.True(t, pa.PeriodReset.Equal(now.Add(vstypes.DefaultVsAccountFeePeriod)))
}

// Other message types with the same total are a change.
func TestRecomputeFeeAllowance_MsgTypesChangeRegrants(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	k := f.keeper
	vsOp := acc("vsop________________")
	presentation := types.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION
	f.participants.views[11] = types.ParticipantView{}
	require.NoError(t, k.GrantVSOperatorAuthorization(ctx, 1, vsOp, feegrantRecord(10, 5)))
	rec := feegrantRecord(11, 5)
	rec.MsgTypes = []types.MsgType{presentation}
	require.NoError(t, k.GrantVSOperatorAuthorization(ctx, 1, vsOp, rec))
	spendFee(t, f, ctx, 1, vsOp, uvna(3))

	f.participants.views[10] = types.ParticipantView{}
	f.participants.views[11] = types.ParticipantView{Active: true}
	require.NoError(t, k.SyncVSOperatorAuthorization(ctx, 11))

	require.Equal(t, uvna(5), periodic(t, f, 1, vsOp).PeriodCanSpend)
	fg, err := k.FeeGrants.Get(ctx, collections.Join(uint64(1), vsOp))
	require.NoError(t, err)
	require.Equal(t, []types.MsgType{presentation}, fg.MsgTypes)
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
