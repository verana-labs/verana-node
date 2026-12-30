package keeper_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/de/keeper"
	"github.com/verana-labs/verana-node/x/de/types"
)

// [AUTHZ-CHECK-1] step 2: a period-bearing delegate authorization auto-renews on
// the first check after expiry instead of returning ErrAuthzExpired (#324).
func TestDelegateAuthzPeriodRenewal(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	qs := keeper.NewQueryServerImpl(f.keeper)
	corporation := acc("corp________________")
	grantee := acc("grantee_____________")
	now := ctx.BlockTime()

	period := time.Hour
	exp := now.Add(time.Hour)
	spend := sdk.NewCoins(sdk.NewInt64Coin("uvna", 100))

	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation:           corporation,
		Signer:                corporation,
		Grantee:               grantee,
		MsgTypes:              []types.MsgType{mtEcosystem},
		AuthzSpendLimit:       spend,
		AuthzSpendLimitPeriod: &period,
		Expiration:            &exp,
	})
	require.NoError(t, err)

	key := &types.QueryGetDelegateAuthorizationRequest{CorporationId: testCorpID, Delegate: grantee}
	got, err := qs.GetDelegateAuthorization(ctx, key)
	require.NoError(t, err)
	// Seeded at grant time.
	require.Equal(t, spend, got.DelegateAuthorization.RemainingSpend)

	// Check well past expiry: must succeed (auto-renew), not abort.
	checkAt := now.Add(90 * time.Minute)
	require.NoError(t, f.keeper.CheckDelegateAuthorization(ctx, testCorpID, grantee, mtEcosystem, checkAt))

	got, err = qs.GetDelegateAuthorization(ctx, key)
	require.NoError(t, err)
	require.True(t, got.DelegateAuthorization.Expiration.After(checkAt), "expiration rolled forward")
	require.Equal(t, spend, got.DelegateAuthorization.RemainingSpend, "remaining reset on renewal")
}

// A non-period authorization still aborts once expired.
func TestDelegateAuthzExpiresWithoutPeriod(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	corporation := acc("corp________________")
	grantee := acc("grantee_____________")
	now := ctx.BlockTime()
	exp := now.Add(time.Hour)

	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem}, Expiration: &exp,
	})
	require.NoError(t, err)

	err = f.keeper.CheckDelegateAuthorization(ctx, testCorpID, grantee, mtEcosystem, now.Add(2*time.Hour))
	require.ErrorIs(t, err, types.ErrAuthzExpired)
}

// The current message type must be in msg_types; no list holds UNSPECIFIED.
func TestDelegateAuthzMsgTypeMembership(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	corporation := acc("corp________________")
	grantee := acc("grantee_____________")
	now := ctx.BlockTime()

	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
	})
	require.NoError(t, err)

	require.NoError(t, f.keeper.CheckDelegateAuthorization(ctx, testCorpID, grantee, mtEcosystem, now))
	err = f.keeper.CheckDelegateAuthorization(ctx, testCorpID, grantee, mtSchema, now)
	require.ErrorIs(t, err, types.ErrAuthzMsgTypeNotFound)
	require.Equal(t, "de/1107", abciCode(err))
	require.ErrorIs(t, f.keeper.CheckDelegateAuthorization(ctx, testCorpID, grantee, types.MsgType_MSG_TYPE_UNSPECIFIED, now), types.ErrAuthzMsgTypeNotFound)

	// The client gets the registered code.
	codespace, code, _ := errorsmod.ABCIInfo(f.keeper.CheckDelegateAuthorization(ctx, testCorpID, grantee, mtSchema, now), false)
	require.Equal(t, types.ModuleName, codespace)
	require.Equal(t, types.ErrAuthzMsgTypeNotFound.ABCICode(), code)
}

// abciCode is the codespace/code a client receives for err.
func abciCode(err error) string {
	codespace, code, _ := errorsmod.ABCIInfo(err, false)
	return fmt.Sprintf("%s/%d", codespace, code)
}

// [MOD-DE-MSG-1] FeeGrant seeds remaining_spend at grant.
func TestFeeGrantSeedsRemaining(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	k := f.keeper
	grantee := acc("grantee_____________")
	corpID := uint64(7)
	spend := sdk.NewCoins(sdk.NewInt64Coin("uvna", 500))

	require.NoError(t, k.GrantFeeAllowance(ctx, corpID, grantee, []types.MsgType{mtEcosystem}, nil, spend, nil))
	fg, err := k.FeeGrants.Get(ctx, collections.Join(corpID, grantee))
	require.NoError(t, err)
	require.Equal(t, spend, fg.RemainingSpend)
}

// [AUTHZ-CHECK-1] step 3: ConsumeDelegateSpend debits remaining_spend and rejects
// over-limit spends and an empty delegate.
func TestConsumeDelegateSpend(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	qs := keeper.NewQueryServerImpl(f.keeper)
	corporation := acc("corp________________")
	grantee := acc("grantee_____________")
	now := ctx.BlockTime()

	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
		AuthzSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 100)),
	})
	require.NoError(t, err)

	// Debit 60 -> remaining 40.
	require.NoError(t, f.keeper.ConsumeDelegateSpend(ctx, testCorpID, grantee, mtEcosystem, now, sdk.NewCoins(sdk.NewInt64Coin("uvna", 60))))
	got, err := qs.GetDelegateAuthorization(ctx, &types.QueryGetDelegateAuthorizationRequest{CorporationId: testCorpID, Delegate: grantee})
	require.NoError(t, err)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 40)), got.DelegateAuthorization.RemainingSpend)

	// Debit another 60 -> exceeds remaining 40.
	require.ErrorIs(t,
		f.keeper.ConsumeDelegateSpend(ctx, testCorpID, grantee, mtEcosystem, now, sdk.NewCoins(sdk.NewInt64Coin("uvna", 60))),
		types.ErrAuthzSpendLimitExceeded)

	// A denom the limit does not list is not covered.
	require.ErrorIs(t, f.keeper.ConsumeDelegateSpend(ctx, testCorpID, grantee, mtEcosystem, now,
		sdk.NewCoins(sdk.NewInt64Coin("uvna", 10), sdk.NewInt64Coin("uusd", 500))), types.ErrAuthzSpendLimitExceeded)
	got, err = qs.GetDelegateAuthorization(ctx, &types.QueryGetDelegateAuthorizationRequest{CorporationId: testCorpID, Delegate: grantee})
	require.NoError(t, err)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 40)), got.DelegateAuthorization.RemainingSpend)

	// Empty delegate is not a path.
	require.ErrorIs(t,
		f.keeper.ConsumeDelegateSpend(ctx, testCorpID, "", mtEcosystem, now, sdk.NewCoins(sdk.NewInt64Coin("uvna", 999))),
		types.ErrAuthzNotFound)
}

// [AUTHZ-CHECK-1] step 4: GF-CHECK-2 runs for the delegate's authorization and
// its failure aborts both the check and the spend.
func TestDelegateAuthzGFCheck2(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	corporation := acc("corp________________")
	grantee := acc("grantee_____________")
	now := ctx.BlockTime()
	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
	})
	require.NoError(t, err)

	require.NoError(t, f.keeper.CheckDelegateAuthorization(ctx, testCorpID, grantee, mtEcosystem, now))
	require.Equal(t, 1, f.gf.calls)
	require.Equal(t, testCorpID, f.gf.gotCorpID)
	require.Equal(t, grantee, f.gf.gotAuthz.Delegate)
	require.Equal(t, now, f.gf.gotNow)

	f.gf.err = errors.New("accept corporation governance framework version 2")
	require.ErrorIs(t, f.keeper.CheckDelegateAuthorization(ctx, testCorpID, grantee, mtEcosystem, now), f.gf.err)
	require.ErrorIs(t, f.keeper.ConsumeDelegateSpend(ctx, testCorpID, grantee, mtEcosystem, now, sdk.NewCoins(sdk.NewInt64Coin("uvna", 1))), f.gf.err)
}

// GF-CHECK-2 does not apply on the group-proposal path, and runs only once
// steps 1 to 3 pass.
func TestDelegateAuthzGFCheck2NotApplied(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	f.gf.err = errors.New("not accepted")
	corporation := acc("corp________________")
	now := ctx.BlockTime()

	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: acc("grantee_____________"), MsgTypes: []types.MsgType{mtEcosystem},
	})
	require.NoError(t, err)
	require.ErrorIs(t, f.keeper.CheckDelegateAuthorization(ctx, testCorpID, acc("stranger____________"), mtEcosystem, now), types.ErrAuthzNotFound)
	require.Zero(t, f.gf.calls)
}

// [AUTHZ-CHECK-1] an empty delegate is rejected, not skipped.
func TestCheckDelegateAuthorization_EmptyDelegate(t *testing.T) {
	f, _, ctx := setupMsgServer(t)

	require.ErrorIs(t,
		f.keeper.CheckDelegateAuthorization(ctx, testCorpID, "", mtEcosystem, ctx.BlockTime()),
		types.ErrAuthzNotFound)
}

// Only the messages that offer a group-proposal path accept delegate ==
// corporation; the shared check grants no such bypass.
func TestCheckDelegateAuthorization_CorporationAsDelegate(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	corporation := acc("corp________________")

	require.ErrorIs(t,
		f.keeper.CheckDelegateAuthorization(ctx, testCorpID, corporation, mtEcosystem, ctx.BlockTime()),
		types.ErrAuthzNotFound)
	require.ErrorIs(t,
		f.keeper.ConsumeDelegateSpend(ctx, testCorpID, corporation, mtEcosystem, ctx.BlockTime(), sdk.NewCoins(sdk.NewInt64Coin("uvna", 1))),
		types.ErrAuthzNotFound)
}

// No spend_limit configured -> ConsumeDelegateSpend is a no-op (unlimited).
func TestConsumeDelegateSpend_NoLimit(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	corporation := acc("corp________________")
	grantee := acc("grantee_____________")
	now := ctx.BlockTime()
	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
	})
	require.NoError(t, err)
	require.NoError(t, f.keeper.ConsumeDelegateSpend(ctx, testCorpID, grantee, mtEcosystem, now, sdk.NewCoins(sdk.NewInt64Coin("uvna", 999))))
}

// The queries return the entry as the first check after the cycle would leave it, and write nothing.
func TestDelegateAuthzQueriesRenewedBalance(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	qs := keeper.NewQueryServerImpl(f.keeper)
	corporation := acc("corp________________")
	grantee := acc("grantee_____________")
	period, now := time.Hour, ctx.BlockTime()
	exp := now.Add(time.Hour)
	spend := sdk.NewCoins(sdk.NewInt64Coin("uvna", 100))
	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
		AuthzSpendLimit: spend, AuthzSpendLimitPeriod: &period, Expiration: &exp,
	})
	require.NoError(t, err)
	require.NoError(t, f.keeper.ConsumeDelegateSpend(ctx, testCorpID, grantee, mtEcosystem, now, sdk.NewCoins(sdk.NewInt64Coin("uvna", 70))))

	at := func(d time.Duration) sdk.Context { return ctx.WithBlockTime(now.Add(d)) }
	key := &types.QueryGetDelegateAuthorizationRequest{CorporationId: testCorpID, Delegate: grantee}
	list := &types.QueryListDelegateAuthorizationsRequest{CorporationId: testCorpID}
	stored, err := qs.GetDelegateAuthorization(ctx, key)
	require.NoError(t, err)

	// inside the cycle: as stored
	got, err := qs.GetDelegateAuthorization(at(30*time.Minute), key)
	require.NoError(t, err)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 30)), got.DelegateAuthorization.RemainingSpend)
	require.Equal(t, stored, got)

	// past the end: the full limit and the end of the cycle the check would open
	late := at(90 * time.Minute)
	got, err = qs.GetDelegateAuthorization(late, key)
	require.NoError(t, err)
	require.Equal(t, spend, got.DelegateAuthorization.RemainingSpend)
	require.Equal(t, late.BlockTime().Add(period), *got.DelegateAuthorization.Expiration)
	listed, err := qs.ListDelegateAuthorizations(late, list)
	require.NoError(t, err)
	require.Len(t, listed.DelegateAuthorizations, 1)
	require.Equal(t, got.DelegateAuthorization, listed.DelegateAuthorizations[0])

	// nothing was written
	again, err := qs.GetDelegateAuthorization(ctx, key)
	require.NoError(t, err)
	require.Equal(t, stored, again)
}

// An authorization without a period that expired is returned as stored.
func TestDelegateAuthzQueriesExpiredWithoutPeriod(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	qs := keeper.NewQueryServerImpl(f.keeper)
	corporation, grantee := acc("corp________________"), acc("grantee_____________")
	exp := ctx.BlockTime().Add(time.Hour)
	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem}, Expiration: &exp,
	})
	require.NoError(t, err)
	got, err := qs.GetDelegateAuthorization(ctx.WithBlockTime(exp.Add(time.Hour)), &types.QueryGetDelegateAuthorizationRequest{CorporationId: testCorpID, Delegate: grantee})
	require.NoError(t, err)
	require.Equal(t, exp, *got.DelegateAuthorization.Expiration)
}
