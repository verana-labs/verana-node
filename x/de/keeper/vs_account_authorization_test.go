package keeper_test

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/de/keeper"
	"github.com/verana-labs/verana-node/x/de/types"
)

var vsDigest = []types.MsgType{types.MsgType_MSG_TYPE_STORE_DIGEST}

func vsConfig(account string, fee sdk.Coins) types.VSAccountConfig {
	return types.VSAccountConfig{VsAccount: account, MsgTypes: vsDigest, FeeSpendLimit: fee}
}

// configuredEntry is entry id of testCorpID as Set VS Account Authorization left it.
func configuredEntry(id uint64, cfg types.VSAccountConfig) *types.VerifiableServiceView {
	return &types.VerifiableServiceView{
		Id: id, CorporationId: testCorpID, VsAccount: cfg.VsAccount,
		MsgTypes: cfg.MsgTypes, Period: cfg.Period, FeeSpendLimit: cfg.FeeSpendLimit,
	}
}

func (f *fixture) setVSAccount(ctx context.Context, vs *types.VerifiableServiceView, cfg types.VSAccountConfig) error {
	return f.keeper.SetVSAccountAuthorization(ctx, testCorpID, vs, &cfg)
}

func (f *fixture) feeAllowanceTotal(t *testing.T, account string) sdk.Coins {
	t.Helper()
	fg, err := f.keeper.FeeGrants.Get(f.ctx, collections.Join(testCorpID, account))
	if err != nil {
		require.ErrorIs(t, err, collections.ErrNotFound)
		_, err := f.feegrants.GetAllowance(f.ctx, sdk.MustAccAddressFromBech32(corpPolicyAddr(testCorpID)), sdk.MustAccAddressFromBech32(account))
		require.Error(t, err)
		return nil
	}
	return fg.SpendLimit
}

func TestSetVSAccountAuthorization_SlotRefused(t *testing.T) {
	f := initFixture(t)
	sponsored := corpPolicyAddr(5)
	require.NoError(t, f.setVSAccount(f.ctx, configuredEntry(testVsID, types.VSAccountConfig{VsAccount: sponsored}), vsConfig(sponsored, uvna(1))))
	require.NoError(t, f.setVSAccount(f.ctx, configuredEntry(testVsID, vsConfig(sponsored, uvna(1))), vsConfig(sponsored, nil)))

	// Once the corporation sponsors the corporation of that policy_address, its slot is taken.
	require.NoError(t, f.keeper.Sponsorships.Set(f.ctx, collections.Join(testCorpID, uint64(5)), types.Sponsorship{SponsorCorporationId: testCorpID, SponsoredCorporationId: 5}))
	err := f.setVSAccount(f.ctx, configuredEntry(testVsID, types.VSAccountConfig{VsAccount: sponsored}), vsConfig(sponsored, uvna(1)))
	require.ErrorIs(t, err, types.ErrSponsorshipSlotTaken)
	require.Nil(t, f.feeAllowanceTotal(t, sponsored))
}

func TestHasVSOperatorAuthorization(t *testing.T) {
	f := initFixture(t)
	account := acc("vs_operator_________")
	has, err := f.keeper.HasVSOperatorAuthorization(f.ctx, testCorpID, sdk.MustAccAddressFromBech32(account))
	require.NoError(t, err)
	require.False(t, has)
	require.NoError(t, f.keeper.VSOAByCorpOp.Set(f.ctx, collections.Join(testCorpID, strings.ToUpper(account)), 1))
	has, err = f.keeper.HasVSOperatorAuthorization(f.ctx, testCorpID, sdk.MustAccAddressFromBech32(account))
	require.NoError(t, err)
	require.True(t, has)
	has, err = f.keeper.HasVSOperatorAuthorization(f.ctx, testCorpID+1, sdk.MustAccAddressFromBech32(account))
	require.NoError(t, err)
	require.False(t, has)
}

func TestSetVSAccountAuthorization_FeeAllowance(t *testing.T) {
	f := initFixture(t)
	ctx := sdk.UnwrapSDKContext(f.ctx)
	first, second := acc("first_vs_account____"), acc("second_vs_account___")
	atom := func(n int64) sdk.Coins { return sdk.NewCoins(sdk.NewInt64Coin("uatom", n)) }

	// Two entries of the account add their contributions.
	cfgA := vsConfig(first, uvna(5))
	require.NoError(t, f.setVSAccount(f.ctx, configuredEntry(1, types.VSAccountConfig{VsAccount: first}), cfgA))
	attrs := lastEvent(ctx, types.EventTypeSetVSAccountAuthorization)
	require.Equal(t, first, attrs[types.AttributeKeyVsAccount])
	require.Equal(t, uvna(5).String(), attrs[types.AttributeKeyFeeAllowanceTotal])
	require.Equal(t, strconv.FormatInt(int64(f.vs.period/time.Second), 10), attrs[types.AttributeKeyFeeAllowancePeriod])
	cfgB := vsConfig(first, uvna(3).Add(atom(4)...))
	require.NoError(t, f.setVSAccount(f.ctx, configuredEntry(2, types.VSAccountConfig{VsAccount: first}), cfgB))
	require.Equal(t, uvna(8).Add(atom(4)...), f.feeAllowanceTotal(t, first))

	// The on-chain allowance covers every message type, periodic on vs_account_fee_period.
	a, err := f.feegrants.GetAllowance(f.ctx, sdk.MustAccAddressFromBech32(corpPolicyAddr(testCorpID)), sdk.MustAccAddressFromBech32(first))
	require.NoError(t, err)
	allowed := a.(*feegrant.AllowedMsgAllowance)
	urls, err := types.MsgTypeURLs(types.FeeAllowanceMsgTypes())
	require.NoError(t, err)
	require.Equal(t, urls, allowed.AllowedMessages)
	inner, err := allowed.GetAllowance()
	require.NoError(t, err)
	require.Equal(t, f.vs.period, inner.(*feegrant.PeriodicAllowance).Period)
	require.Equal(t, uvna(8).Add(atom(4)...), inner.(*feegrant.PeriodicAllowance).PeriodSpendLimit)

	// A changed contribution adjusts the total by the per-denom difference.
	cfgB2 := vsConfig(first, uvna(6).Add(atom(1)...))
	require.NoError(t, f.setVSAccount(f.ctx, configuredEntry(2, cfgB), cfgB2))
	require.Equal(t, uvna(11).Add(atom(1)...), f.feeAllowanceTotal(t, first))
	require.NotContains(t, lastEvent(ctx, types.EventTypeSetVSAccountAuthorization), types.AttributeKeyFormerVsAccount)

	// Unchanged values touch nothing and emit nothing.
	ctx = ctx.WithEventManager(sdk.NewEventManager())
	require.NoError(t, f.setVSAccount(ctx, configuredEntry(2, cfgB2), cfgB2))
	require.Empty(t, eventAttrs(ctx, types.EventTypeSetVSAccountAuthorization))

	// Removing the last contribution of an account revokes its allowance.
	require.NoError(t, f.setVSAccount(ctx, configuredEntry(1, cfgA), vsConfig(second, nil)))
	require.NoError(t, f.setVSAccount(ctx, configuredEntry(2, cfgB2), vsConfig(first, nil)))
	require.Nil(t, f.feeAllowanceTotal(t, first))
	attrs = lastEvent(ctx, types.EventTypeSetVSAccountAuthorization)
	require.Equal(t, "0", attrs[types.AttributeKeyFeeAllowanceTotal])
	require.NotContains(t, attrs, types.AttributeKeyFeeAllowancePeriod)
}

// Entries 1 (A, 5uvna), 2 (A, 3uvna) and 3 (B, 7uvna); every moved total is reported.
func TestSetVSAccountAuthorization_MoveReportsBothAllowances(t *testing.T) {
	f := initFixture(t)
	ctx := sdk.UnwrapSDKContext(f.ctx)
	a, b := acc("account_a___________"), acc("account_b___________")
	cfg1, cfg2, cfg3 := vsConfig(a, uvna(5)), vsConfig(a, uvna(3)), vsConfig(b, uvna(7))
	require.NoError(t, f.setVSAccount(ctx, configuredEntry(1, types.VSAccountConfig{VsAccount: a}), cfg1))
	require.NoError(t, f.setVSAccount(ctx, configuredEntry(2, types.VSAccountConfig{VsAccount: a}), cfg2))
	require.NoError(t, f.setVSAccount(ctx, configuredEntry(3, types.VSAccountConfig{VsAccount: b}), cfg3))

	// Entry 1 moves to B without a contribution: only A's allowance changed.
	ctx = ctx.WithEventManager(sdk.NewEventManager())
	require.NoError(t, f.setVSAccount(ctx, configuredEntry(1, cfg1), vsConfig(b, nil)))
	attrs := lastEvent(ctx, types.EventTypeSetVSAccountAuthorization)
	require.Equal(t, b, attrs[types.AttributeKeyVsAccount])
	require.Equal(t, a, attrs[types.AttributeKeyFormerVsAccount])
	require.Equal(t, uvna(3).String(), attrs[types.AttributeKeyFormerFeeAllowanceTotal])
	require.NotContains(t, attrs, types.AttributeKeyFeeAllowanceTotal)
	require.Contains(t, attrs, types.AttributeKeyFeeAllowancePeriod)
	require.Equal(t, uvna(3), f.feeAllowanceTotal(t, a))
	require.Equal(t, uvna(7), f.feeAllowanceTotal(t, b))

	// Entry 2 moves to B with 1uvna: B grows to 8 and A is revoked.
	ctx = ctx.WithEventManager(sdk.NewEventManager())
	require.NoError(t, f.setVSAccount(ctx, configuredEntry(2, cfg2), vsConfig(b, uvna(1))))
	attrs = lastEvent(ctx, types.EventTypeSetVSAccountAuthorization)
	require.Equal(t, uvna(8).String(), attrs[types.AttributeKeyFeeAllowanceTotal])
	require.Equal(t, a, attrs[types.AttributeKeyFormerVsAccount])
	require.Equal(t, "0", attrs[types.AttributeKeyFormerFeeAllowanceTotal])
	require.Nil(t, f.feeAllowanceTotal(t, a))
	require.Equal(t, uvna(8), f.feeAllowanceTotal(t, b))
}

func TestSetVSAccountAuthorization_Budget(t *testing.T) {
	f := initFixture(t)
	ctx := sdk.UnwrapSDKContext(f.ctx)
	now := ctx.BlockTime()
	account := acc("vs_account__________")
	hour, day := time.Hour, 24*time.Hour

	cfg := types.VSAccountConfig{VsAccount: account, MsgTypes: vsDigest, SpendLimit: uvna(10), Period: &hour}
	require.NoError(t, f.setVSAccount(f.ctx, configuredEntry(testVsID, types.VSAccountConfig{VsAccount: account}), cfg))
	end := now.Add(hour)
	require.Equal(t, types.VsAccountBudget{SpendLimit: uvna(10), RemainingSpend: uvna(10), Expiration: &end}, f.vs.budgets[testVsID])
	requireBudgetEvent(t, ctx, "10uvna", "10uvna", end.UTC().Format(time.RFC3339))
	require.NoError(t, f.keeper.ConsumeVSAccountSpend(f.ctx, testVsID, uvna(4)))

	// Same limit, same period: the balance is kept.
	ctx = ctx.WithEventManager(sdk.NewEventManager())
	require.NoError(t, f.setVSAccount(ctx, configuredEntry(testVsID, cfg), cfg))
	require.Equal(t, uvna(6), f.vs.budgets[testVsID].RemainingSpend)
	require.Empty(t, eventAttrs(ctx, types.EventTypeSetVSAccountAuthorization))

	// Same limit, new period: only the cycle end moves.
	cfgDay := cfg
	cfgDay.Period = &day
	require.NoError(t, f.setVSAccount(ctx, configuredEntry(testVsID, cfg), cfgDay))
	endDay := now.Add(day)
	require.Equal(t, types.VsAccountBudget{SpendLimit: uvna(10), RemainingSpend: uvna(6), Expiration: &endDay}, f.vs.budgets[testVsID])
	requireBudgetEvent(t, ctx, "10uvna", "6uvna", endDay.UTC().Format(time.RFC3339))

	// The same limit without a period keeps the spent balance and clears the cycle end.
	require.NoError(t, f.keeper.ConsumeVSAccountSpend(f.ctx, testVsID, uvna(6)))
	cfgNoPeriod := cfg
	cfgNoPeriod.Period = nil
	require.NoError(t, f.setVSAccount(ctx, configuredEntry(testVsID, cfgDay), cfgNoPeriod))
	require.Equal(t, types.VsAccountBudget{SpendLimit: uvna(10), RemainingSpend: sdk.NewCoins()}, f.vs.budgets[testVsID])
	requireBudgetEvent(t, ctx, "10uvna", "", "")

	// A new limit restarts the balance; no period means no expiration.
	cfgNew := types.VSAccountConfig{VsAccount: account, MsgTypes: vsDigest, SpendLimit: uvna(20)}
	require.NoError(t, f.setVSAccount(ctx, configuredEntry(testVsID, cfgNoPeriod), cfgNew))
	require.Equal(t, types.VsAccountBudget{SpendLimit: uvna(20), RemainingSpend: uvna(20)}, f.vs.budgets[testVsID])
	requireBudgetEvent(t, ctx, "20uvna", "20uvna", "")

	// No limit deletes the budget.
	require.NoError(t, f.setVSAccount(ctx, configuredEntry(testVsID, cfgNew), vsConfig(account, nil)))
	require.Empty(t, f.vs.budgets)
	attrs := lastEvent(ctx, types.EventTypeSetVSAccountAuthorization)
	require.Equal(t, "true", attrs[types.AttributeKeyBudgetDeleted])
	require.NotContains(t, attrs, types.AttributeKeySpendLimit)
}

// requireBudgetEvent checks the budget the last Set VS Account Authorization
// event reports; an empty value must be absent.
func requireBudgetEvent(t *testing.T, ctx sdk.Context, spendLimit, remaining, expiration string) {
	t.Helper()
	attrs := lastEvent(ctx, types.EventTypeSetVSAccountAuthorization)
	require.Equal(t, spendLimit, attrs[types.AttributeKeySpendLimit])
	for key, want := range map[string]string{types.AttributeKeyRemainingSpend: remaining, types.AttributeKeyExpiration: expiration} {
		if want == "" {
			require.NotContains(t, attrs, key)
		} else {
			require.Equal(t, want, attrs[key])
		}
	}
}

func TestRevokeVSAccountAuthorization(t *testing.T) {
	f := initFixture(t)
	ctx := sdk.UnwrapSDKContext(f.ctx)
	account := acc("vs_account__________")

	// An entry without configuration, or one whose configuration holds no
	// contribution and no budget, changes nothing and emits nothing.
	require.NoError(t, f.keeper.RevokeVSAccountAuthorization(ctx, configuredEntry(testVsID, types.VSAccountConfig{VsAccount: account})))
	require.NoError(t, f.keeper.RevokeVSAccountAuthorization(ctx, configuredEntry(testVsID, vsConfig(account, nil))))
	require.Empty(t, eventAttrs(ctx, types.EventTypeRevokeVSAccountAuthorization))

	cfg := types.VSAccountConfig{VsAccount: account, MsgTypes: vsDigest, SpendLimit: uvna(10), FeeSpendLimit: uvna(5)}
	require.NoError(t, f.setVSAccount(f.ctx, configuredEntry(testVsID, types.VSAccountConfig{VsAccount: account}), cfg))
	require.NoError(t, f.setVSAccount(f.ctx, configuredEntry(testVsID+1, types.VSAccountConfig{VsAccount: account}), vsConfig(account, uvna(2))))

	require.NoError(t, f.keeper.RevokeVSAccountAuthorization(ctx, configuredEntry(testVsID, cfg)))
	require.Equal(t, uvna(2), f.feeAllowanceTotal(t, account))
	require.NotContains(t, f.vs.budgets, testVsID)
	attrs := lastEvent(ctx, types.EventTypeRevokeVSAccountAuthorization)
	require.Equal(t, "9", attrs["vs_id"])
	require.Equal(t, account, attrs[types.AttributeKeyVsAccount])
	require.Equal(t, "true", attrs[types.AttributeKeyBudgetDeleted])
	require.Equal(t, uvna(2).String(), attrs[types.AttributeKeyFeeAllowanceTotal])
	require.Contains(t, attrs, types.AttributeKeyFeeAllowancePeriod)

	// A contribution larger than the recorded total aborts.
	require.ErrorIs(t, f.keeper.RevokeVSAccountAuthorization(ctx, configuredEntry(testVsID, cfg)), types.ErrInvalidVSAccountConfig)
}

func TestVSAccountFeeAllowance(t *testing.T) {
	f := initFixture(t)
	account := acc("vs_account__________")
	total, err := f.keeper.VSAccountFeeAllowance(f.ctx, testCorpID, account)
	require.NoError(t, err)
	require.Empty(t, total)
	require.NoError(t, f.setVSAccount(f.ctx, configuredEntry(testVsID, types.VSAccountConfig{VsAccount: account}), vsConfig(account, uvna(5))))
	total, err = f.keeper.VSAccountFeeAllowance(f.ctx, testCorpID, account)
	require.NoError(t, err)
	require.Equal(t, uvna(5), total)

	// The running total stays with the FeeGrant when the on-chain allowance is revoked directly.
	require.NoError(t, f.feegrants.RevokeAllowance(f.ctx, sdk.MustAccAddressFromBech32(corpPolicyAddr(testCorpID)), sdk.MustAccAddressFromBech32(account)))
	total, err = f.keeper.VSAccountFeeAllowance(f.ctx, testCorpID, account)
	require.NoError(t, err)
	require.Equal(t, uvna(5), total)
}

func TestVSAccountExclusivity(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	account := acc("vs_account__________")
	f.vs.accounts[account] = testCorpID
	corporation := corpPolicyAddr(testCorpID)

	// A VS account of the corporation cannot become its delegate, in any spelling.
	for _, grantee := range []string{account, strings.ToUpper(account)} {
		_, err := ms.GrantDelegateAuthorization(f.ctx, &types.MsgGrantDelegateAuthorization{
			Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
		})
		require.ErrorIs(t, err, types.ErrVSOperatorAuthzExists)
		require.EqualError(t, err, "grantee is a VS account of the corporation")
	}
	// Nor a VS operator of one of its participants.
	err := f.keeper.GrantVSOperatorAuthorization(f.ctx, testCorpID, account, types.ParticipantAuthorizationRecord{ParticipantId: 1, MsgTypes: []types.MsgType{mtIssuance}})
	require.ErrorIs(t, err, types.ErrVSOperatorAuthzExists)

	// The VS account of another corporation is not this corporation's.
	f.vs.accounts[account] = testCorpID + 1
	_, err = ms.GrantDelegateAuthorization(f.ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: account, MsgTypes: []types.MsgType{mtEcosystem},
	})
	require.NoError(t, err)
	operator := acc("vs_operator_________")
	f.vs.accounts[operator] = testCorpID + 1
	require.NoError(t, f.keeper.GrantVSOperatorAuthorization(f.ctx, testCorpID, operator, types.ParticipantAuthorizationRecord{ParticipantId: 1, MsgTypes: []types.MsgType{mtIssuance}}))
}
