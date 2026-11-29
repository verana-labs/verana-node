package keeper_test

import (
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

func TestSetVSAccountAuthorization_Refused(t *testing.T) {
	account := acc("vs_account__________")
	hour := time.Hour
	testCases := []struct {
		name  string
		setup func(f *fixture)
		cfg   types.VSAccountConfig
		err   error
	}{
		{"own policy address", nil, vsConfig(corpPolicyAddr(testCorpID), nil), types.ErrOwnPolicyAddress},
		{"policy address of a sponsored corporation", func(f *fixture) {
			require.NoError(t, f.keeper.Sponsorships.Set(f.ctx, collections.Join(testCorpID, uint64(5)), types.Sponsorship{SponsorCorporationId: testCorpID, SponsoredCorporationId: 5}))
		}, vsConfig(corpPolicyAddr(5), nil), types.ErrSponsorshipSlotTaken},
		{"message type not permitted", nil, types.VSAccountConfig{VsAccount: account, MsgTypes: []types.MsgType{types.MsgType_MSG_TYPE_UPDATE_CORPORATION}}, types.ErrInvalidMsgType},
		{"zero fee contribution", nil, vsConfig(account, sdk.Coins{sdk.NewInt64Coin("uvna", 0)}), types.ErrInvalidVSAccountConfig},
		{"period without spend limit", nil, types.VSAccountConfig{VsAccount: account, MsgTypes: vsDigest, Period: &hour}, types.ErrInvalidVSAccountConfig},
		{"delegate of the corporation", func(f *fixture) {
			require.NoError(t, f.keeper.DelegateAuthorizations.Set(f.ctx, collections.Join(testCorpID, sdk.MustAccAddressFromBech32(account)), types.DelegateAuthorization{}))
		}, vsConfig(account, nil), types.ErrDelegateAuthzExistsMutex},
		{"VS account of another corporation", func(f *fixture) { f.vs.accounts[account] = testCorpID + 1 }, vsConfig(account, nil), types.ErrInvalidVSAccountConfig},
		{"VS operator of a participant in another spelling", func(f *fixture) {
			require.NoError(t, f.keeper.VSOAByCorpOp.Set(f.ctx, collections.Join(testCorpID, strings.ToUpper(account)), 1))
		}, vsConfig(account, nil), types.ErrVSOperatorAuthzExists},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			if tc.setup != nil {
				tc.setup(f)
			}
			err := f.keeper.SetVSAccountAuthorization(f.ctx, testCorpID, configuredEntry(testVsID, types.VSAccountConfig{VsAccount: tc.cfg.VsAccount}), tc.cfg)
			require.ErrorIs(t, err, tc.err)
			require.Empty(t, f.vs.budgets)
		})
	}
}

func TestSetVSAccountAuthorization_FeeAllowance(t *testing.T) {
	f := initFixture(t)
	ctx := sdk.UnwrapSDKContext(f.ctx)
	first, second := acc("first_vs_account____"), acc("second_vs_account___")
	atom := func(n int64) sdk.Coins { return sdk.NewCoins(sdk.NewInt64Coin("uatom", n)) }

	// Two entries of the account add their contributions.
	cfgA := vsConfig(first, uvna(5))
	require.NoError(t, f.keeper.SetVSAccountAuthorization(f.ctx, testCorpID, configuredEntry(1, types.VSAccountConfig{VsAccount: first}), cfgA))
	require.Equal(t, uvna(5).String(), lastEvent(ctx, types.EventTypeSetVSAccountAuthorization)[types.AttributeKeyFeeAllowanceTotal])
	cfgB := vsConfig(first, uvna(3).Add(atom(4)...))
	require.NoError(t, f.keeper.SetVSAccountAuthorization(f.ctx, testCorpID, configuredEntry(2, types.VSAccountConfig{VsAccount: first}), cfgB))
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
	require.NoError(t, f.keeper.SetVSAccountAuthorization(f.ctx, testCorpID, configuredEntry(2, cfgB), cfgB2))
	require.Equal(t, uvna(11).Add(atom(1)...), f.feeAllowanceTotal(t, first))

	// Moving entry 2 to another account moves its contribution.
	cfgB3 := vsConfig(second, uvna(2))
	require.NoError(t, f.keeper.SetVSAccountAuthorization(f.ctx, testCorpID, configuredEntry(2, cfgB2), cfgB3))
	require.Equal(t, uvna(5), f.feeAllowanceTotal(t, first))
	require.Equal(t, uvna(2), f.feeAllowanceTotal(t, second))

	// Unchanged values touch nothing and emit nothing.
	ctx = ctx.WithEventManager(sdk.NewEventManager())
	require.NoError(t, f.keeper.SetVSAccountAuthorization(ctx, testCorpID, configuredEntry(2, cfgB3), cfgB3))
	require.Empty(t, eventAttrs(ctx, types.EventTypeSetVSAccountAuthorization))
	require.Equal(t, uvna(2), f.feeAllowanceTotal(t, second))

	// Removing the last contribution revokes the allowance.
	require.NoError(t, f.keeper.SetVSAccountAuthorization(ctx, testCorpID, configuredEntry(2, cfgB3), vsConfig(second, nil)))
	require.Nil(t, f.feeAllowanceTotal(t, second))
	require.Equal(t, "0", lastEvent(ctx, types.EventTypeSetVSAccountAuthorization)[types.AttributeKeyFeeAllowanceTotal])
}

func TestSetVSAccountAuthorization_Budget(t *testing.T) {
	f := initFixture(t)
	ctx := sdk.UnwrapSDKContext(f.ctx)
	now := ctx.BlockTime()
	account := acc("vs_account__________")
	hour, day := time.Hour, 24*time.Hour

	cfg := types.VSAccountConfig{VsAccount: account, MsgTypes: vsDigest, SpendLimit: uvna(10), Period: &hour}
	require.NoError(t, f.keeper.SetVSAccountAuthorization(f.ctx, testCorpID, configuredEntry(testVsID, types.VSAccountConfig{VsAccount: account}), cfg))
	end := now.Add(hour)
	require.Equal(t, types.VsAccountBudget{SpendLimit: uvna(10), RemainingSpend: uvna(10), Expiration: &end}, f.vs.budgets[testVsID])
	require.Equal(t, end.UTC().Format(time.RFC3339), lastEvent(ctx, types.EventTypeSetVSAccountAuthorization)[types.AttributeKeyExpiration])
	require.NoError(t, f.keeper.ConsumeVSAccountSpend(f.ctx, testVsID, uvna(4)))

	// Same limit, same period: the balance is kept.
	require.NoError(t, f.keeper.SetVSAccountAuthorization(f.ctx, testCorpID, configuredEntry(testVsID, cfg), cfg))
	require.Equal(t, uvna(6), f.vs.budgets[testVsID].RemainingSpend)

	// Same limit, new period: only the cycle end moves.
	cfgDay := cfg
	cfgDay.Period = &day
	require.NoError(t, f.keeper.SetVSAccountAuthorization(f.ctx, testCorpID, configuredEntry(testVsID, cfg), cfgDay))
	endDay := now.Add(day)
	require.Equal(t, types.VsAccountBudget{SpendLimit: uvna(10), RemainingSpend: uvna(6), Expiration: &endDay}, f.vs.budgets[testVsID])

	// A new limit restarts the balance; no period means no expiration.
	cfgNew := types.VSAccountConfig{VsAccount: account, MsgTypes: vsDigest, SpendLimit: uvna(20)}
	require.NoError(t, f.keeper.SetVSAccountAuthorization(f.ctx, testCorpID, configuredEntry(testVsID, cfgDay), cfgNew))
	require.Equal(t, types.VsAccountBudget{SpendLimit: uvna(20), RemainingSpend: uvna(20)}, f.vs.budgets[testVsID])

	// No limit deletes the budget.
	require.NoError(t, f.keeper.SetVSAccountAuthorization(f.ctx, testCorpID, configuredEntry(testVsID, cfgNew), vsConfig(account, nil)))
	require.Empty(t, f.vs.budgets)
	require.Equal(t, "true", lastEvent(ctx, types.EventTypeSetVSAccountAuthorization)[types.AttributeKeyBudgetDeleted])
}

func TestRevokeVSAccountAuthorization(t *testing.T) {
	f := initFixture(t)
	ctx := sdk.UnwrapSDKContext(f.ctx)
	account := acc("vs_account__________")

	// An entry without configuration is a no-op.
	require.NoError(t, f.keeper.RevokeVSAccountAuthorization(ctx, configuredEntry(testVsID, types.VSAccountConfig{VsAccount: account})))
	require.Empty(t, eventAttrs(ctx, types.EventTypeRevokeVSAccountAuthorization))

	cfg := types.VSAccountConfig{VsAccount: account, MsgTypes: vsDigest, SpendLimit: uvna(10), FeeSpendLimit: uvna(5)}
	require.NoError(t, f.keeper.SetVSAccountAuthorization(f.ctx, testCorpID, configuredEntry(testVsID, types.VSAccountConfig{VsAccount: account}), cfg))
	require.NoError(t, f.keeper.SetVSAccountAuthorization(f.ctx, testCorpID, configuredEntry(testVsID+1, types.VSAccountConfig{VsAccount: account}), vsConfig(account, uvna(2))))

	require.NoError(t, f.keeper.RevokeVSAccountAuthorization(ctx, configuredEntry(testVsID, cfg)))
	require.Equal(t, uvna(2), f.feeAllowanceTotal(t, account))
	require.NotContains(t, f.vs.budgets, testVsID)
	attrs := lastEvent(ctx, types.EventTypeRevokeVSAccountAuthorization)
	require.Equal(t, "9", attrs["vs_id"])
	require.Equal(t, "true", attrs[types.AttributeKeyBudgetDeleted])
	require.Equal(t, uvna(2).String(), attrs[types.AttributeKeyFeeAllowanceTotal])

	// A contribution larger than the recorded total aborts.
	require.ErrorIs(t, f.keeper.RevokeVSAccountAuthorization(ctx, configuredEntry(testVsID, cfg)), types.ErrInvalidVSAccountConfig)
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
}
