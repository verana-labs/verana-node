package keeper_test

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/di/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func storeMsg(signer string, d []byte, vsID uint64, expires *time.Time) *types.MsgStoreDigest {
	return &types.MsgStoreDigest{Corporation: corpA, Signer: signer, Digest: d, VsId: vsID, Expires: expires}
}

func TestStoreDigest_Paths(t *testing.T) {
	f := initFixture(t)
	exp := f.now.Add(time.Hour)

	// Group-proposal path: stored with no schema, event carries msg.
	_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(1), 10, &exp))
	require.NoError(t, err)
	got, err := f.keeper.Digests.Get(f.ctx, digest(1))
	require.NoError(t, err)
	require.Equal(t, types.DigestRecord{VsId: 10, Created: f.now.Unix(), Expires: exp.Unix()}, got)
	ev := lastEvent(f.ctx, types.EventTypeStoreDigest)
	require.Equal(t, base64.StdEncoding.EncodeToString(digest(1)), ev[types.AttributeKeyDigest])
	require.Equal(t, "10", ev["vs_id"])
	require.Equal(t, exp.Format(time.RFC3339), ev[types.AttributeKeyExpires])
	require.Contains(t, ev["msg"], `"vs_id":"10"`)
	has, err := f.keeper.ExpiryQueue.Has(f.ctx, collections.Join(uint64(exp.Unix()), digest(1)))
	require.NoError(t, err)
	require.True(t, has)

	// Delegate path: refused without an authorization, then stored, without msg.
	_, err = f.ms.StoreDigest(f.ctx, storeMsg(delegate, digest(2), 10, nil))
	require.ErrorIs(t, err, detypes.ErrAuthzNotFound)
	f.allow(1, delegate, detypes.MsgType_MSG_TYPE_STORE_DIGEST)
	_, err = f.ms.StoreDigest(f.ctx, storeMsg(delegate, digest(2), 10, nil))
	require.NoError(t, err)
	ev = lastEvent(f.ctx, types.EventTypeStoreDigest)
	require.NotContains(t, ev, "msg")
	require.NotContains(t, ev, types.AttributeKeyExpires)

	// VS account of the entry, in any bech32 spelling: AUTHZ-CHECK-3 with no
	// accreditation, then AUTHZ-CHECK-4.
	_, err = f.ms.StoreDigest(f.ctx, storeMsg(strings.ToUpper(vsAccount), digest(3), 10, nil))
	require.NoError(t, err)
	require.Equal(t, vsCall{1, vsAccount, nil, 10, detypes.MsgType_MSG_TYPE_STORE_DIGEST}, f.de.vsCalls[len(f.de.vsCalls)-1])
	f.de.feeErr = detypes.ErrVSAccountFeeGrantNotEnabled
	_, err = f.ms.StoreDigest(f.ctx, storeMsg(vsAccount, digest(4), 10, nil))
	require.ErrorIs(t, err, detypes.ErrVSAccountFeeGrantNotEnabled)
}

func TestStoreDigest_Refused(t *testing.T) {
	f := initFixture(t)
	past, now := f.now.Add(-time.Second), f.now
	tests := []struct {
		name string
		msg  *types.MsgStoreDigest
		err  error
	}{
		{"unregistered corporation", &types.MsgStoreDigest{Corporation: addr("nobody"), Signer: addr("nobody"), Digest: digest(1), VsId: 10}, cotypes.ErrCorporationNotRegistered},
		{"unknown entry", storeMsg(corpA, digest(1), 99, nil), vstypes.ErrVerifiableServiceNotFound},
		{"entry of another corporation", storeMsg(corpA, digest(1), 30, nil), types.ErrNotEntryOwner},
		{"expires in the past", storeMsg(corpA, digest(1), 10, &past), types.ErrInvalidExpires},
		{"expires now", storeMsg(corpA, digest(1), 10, &now), types.ErrInvalidExpires},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.ms.StoreDigest(f.ctx, tc.msg)
			require.ErrorIs(t, err, tc.err)
		})
	}
	// The VS account of an entry of another corporation stores nothing for A.
	_, err := f.ms.StoreDigest(f.ctx, storeMsg(vsAccount, digest(1), 20, nil))
	require.ErrorIs(t, err, types.ErrNotEntryOwner)
	has, err := f.keeper.Digests.Has(f.ctx, digest(1))
	require.NoError(t, err)
	require.False(t, has)
}

func TestStoreDigest_ExistingIsNoOp(t *testing.T) {
	f := initFixture(t)
	exp := f.now.Add(time.Hour)
	_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(1), 10, &exp))
	require.NoError(t, err)

	// Another corporation storing the same digest changes nothing and emits nothing.
	f.ctx = f.ctx.WithEventManager(sdk.NewEventManager())
	later := f.now.Add(2 * time.Hour)
	_, err = f.ms.StoreDigest(f.ctx, &types.MsgStoreDigest{Corporation: corpC, Signer: corpC, Digest: digest(1), VsId: 30, Expires: &later})
	require.NoError(t, err)
	got, err := f.keeper.Digests.Get(f.ctx, digest(1))
	require.NoError(t, err)
	require.Equal(t, types.DigestRecord{VsId: 10, Created: f.now.Unix(), Expires: exp.Unix()}, got)
	require.Nil(t, lastEvent(f.ctx, types.EventTypeStoreDigest))
	has, err := f.keeper.ExpiryQueue.Has(f.ctx, collections.Join(uint64(later.Unix()), digest(1)))
	require.NoError(t, err)
	require.False(t, has)
}

func TestMsgValidateBasic(t *testing.T) {
	frac := time.Date(2026, 1, 1, 0, 0, 0, 1, time.UTC)
	last, beyond := time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC), time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	lastFrac := last.Add(500 * time.Millisecond)
	tests := []struct {
		name string
		msg  sdk.HasValidateBasic
		err  error
	}{
		{"valid sha384", storeMsg(corpA, digest(1), 10, nil), nil},
		{"valid sha512", storeMsg(corpA, make([]byte, 64), 10, nil), nil},
		{"absent digest", storeMsg(corpA, nil, 10, nil), types.ErrInvalidDigest},
		{"sha256 size", storeMsg(corpA, make([]byte, 32), 10, nil), types.ErrInvalidDigest},
		{"no vs_id", storeMsg(corpA, digest(1), 0, nil), types.ErrInvalidRequest},
		{"fractional expires", storeMsg(corpA, digest(1), 10, &frac), types.ErrInvalidExpires},
		{"fractional expires in the last second of 9999", storeMsg(corpA, digest(1), 10, &lastFrac), types.ErrInvalidExpires},
		{"expires after 9999", storeMsg(corpA, digest(1), 10, &beyond), types.ErrInvalidExpires},
		{"expires in the last second of 9999", storeMsg(corpA, digest(1), 10, &last), nil},
		{"bad corporation", &types.MsgStoreDigest{Corporation: "x", Signer: corpA, Digest: digest(1), VsId: 10}, types.ErrInvalidRequest},
		{"revoke", revokeMsg(corpA, corpA, digest(1), 3), nil},
		{"revoke, bad signer", revokeMsg(corpA, "x", digest(1), 0), types.ErrInvalidRequest},
		{"revoke, sha256 size", revokeMsg(corpA, corpA, make([]byte, 32), 0), types.ErrInvalidDigest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.err == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tc.err)
		})
	}
}

func TestStoreCredentialDigest(t *testing.T) {
	f := initFixture(t)
	exp := f.now.Add(90 * time.Minute)
	require.NoError(t, f.keeper.StoreCredentialDigest(f.ctx, digest(1), 10, 7, exp))

	// No event (the issuance event is the anchor).
	require.Nil(t, lastEvent(f.ctx, types.EventTypeStoreDigest))
	vsID, schemaID, found, err := f.keeper.DigestAnchor(f.ctx, digest(1))
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, [2]uint64{10, 7}, [2]uint64{vsID, schemaID})
	got, err := f.keeper.Digests.Get(f.ctx, digest(1))
	require.NoError(t, err)
	require.Equal(t, exp.Unix(), got.Expires)

	// An existing digest is kept as it is.
	require.NoError(t, f.keeper.StoreCredentialDigest(f.ctx, digest(1), 30, 8, exp))
	vsID, schemaID, _, err = f.keeper.DigestAnchor(f.ctx, digest(1))
	require.NoError(t, err)
	require.Equal(t, [2]uint64{10, 7}, [2]uint64{vsID, schemaID})

	_, _, found, err = f.keeper.DigestAnchor(f.ctx, digest(2))
	require.NoError(t, err)
	require.False(t, found)
	require.ErrorIs(t, f.keeper.StoreCredentialDigest(f.ctx, make([]byte, 32), 10, 7, exp), types.ErrInvalidDigest)
	require.ErrorIs(t, f.keeper.StoreCredentialDigest(f.ctx, digest(3), 10, 0, exp), types.ErrInvalidRequest)
	require.ErrorIs(t, f.keeper.StoreCredentialDigest(f.ctx, digest(3), 0, 7, exp), types.ErrInvalidRequest)
	require.ErrorIs(t, f.keeper.StoreCredentialDigest(f.ctx, digest(3), 10, 7, time.Time{}), types.ErrInvalidExpires)
	require.ErrorIs(t, f.keeper.StoreCredentialDigest(f.ctx, digest(3), 10, 7, f.now), types.ErrInvalidExpires)
	require.ErrorIs(t, f.keeper.StoreCredentialDigest(f.ctx, digest(3), 10, 7, exp.Add(time.Millisecond)), types.ErrInvalidExpires)
	require.ErrorIs(t, f.keeper.StoreCredentialDigest(f.ctx, digest(3), 10, 7, time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)), types.ErrInvalidExpires)
	require.Equal(t, 1, queueLen(t, f))
}

// feeFixture is a fixture whose digest_creation_fee is 10 minor fiat units, priced at 3 native units each.
func feeFixture(t *testing.T) *fixture {
	t.Helper()
	f := initFixture(t)
	f.xr.Rate = 3
	f.bank.Fund(f.de.payer, 1000)
	require.NoError(t, f.keeper.SetParams(f.ctx, types.Params{DigestCreationFee: 10}))
	return f
}

func TestStoreDigest_CreationFee(t *testing.T) {
	fee := sdk.NewCoins(sdk.NewInt64Coin("uvna", 30))
	spendOf := func(f *fixture) []debit { return f.de.debits }

	t.Run("group path pays from the funding account and counts no spend", func(t *testing.T) {
		f := feeFixture(t)
		_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(1), 10, nil))
		require.NoError(t, err)
		require.Equal(t, []debit{{1, detypes.MsgType_MSG_TYPE_STORE_DIGEST, fee}}, spendOf(f))
		require.Equal(t, fee, f.bank.Sent("ds"))
		require.Equal(t, f.de.payer, f.bank.Sends[0].From)
		require.Empty(t, f.de.delegateSpent)
		require.Empty(t, f.de.vsSpent)
		ev := lastEvent(f.ctx, types.EventTypeStoreDigest)
		require.Equal(t, "30", ev[types.AttributeKeyCreationFee])
		require.Equal(t, f.de.payer.String(), ev[types.AttributeKeyFundingAccount])
	})

	t.Run("delegate path counts the fee in the delegate spend", func(t *testing.T) {
		f := feeFixture(t)
		f.allow(1, delegate, detypes.MsgType_MSG_TYPE_STORE_DIGEST)
		_, err := f.ms.StoreDigest(f.ctx, storeMsg(delegate, digest(1), 10, nil))
		require.NoError(t, err)
		require.Equal(t, []sdk.Coins{fee}, f.de.delegateSpent)
		require.Empty(t, f.de.vsSpent)
		require.Equal(t, fee, f.bank.Sent("ds"))
	})

	t.Run("VS account path counts the fee in the budget of the entry", func(t *testing.T) {
		f := feeFixture(t)
		_, err := f.ms.StoreDigest(f.ctx, storeMsg(vsAccount, digest(1), 10, nil))
		require.NoError(t, err)
		require.Equal(t, map[uint64]sdk.Coins{10: fee}, f.de.vsSpent)
		require.Empty(t, f.de.delegateSpent)
		require.Equal(t, fee, f.bank.Sent("ds"))
	})

	t.Run("an entry that exists pays nothing and reads no rate", func(t *testing.T) {
		f := feeFixture(t)
		_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(1), 10, nil))
		require.NoError(t, err)
		f.xr.Priced, f.xr.Err = nil, xrtypes.ErrExchangeRateExpired
		f.de.debits, f.bank.Sends = nil, nil
		f.ctx = f.ctx.WithEventManager(sdk.NewEventManager())

		_, err = f.ms.StoreDigest(f.ctx, &types.MsgStoreDigest{Corporation: corpC, Signer: corpC, Digest: digest(1), VsId: 30})
		require.NoError(t, err)
		require.Empty(t, f.xr.Priced)
		require.Empty(t, f.de.debits)
		require.Empty(t, f.bank.Sends)
		require.Nil(t, lastEvent(f.ctx, types.EventTypeStoreDigest))
	})

	t.Run("a due entry that is not swept yet counts as absent", func(t *testing.T) {
		f := feeFixture(t)
		exp := f.now.Add(time.Hour)
		_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(1), 10, &exp))
		require.NoError(t, err)
		f.ctx = f.ctx.WithBlockTime(exp).WithEventManager(sdk.NewEventManager())
		_, err = f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(1), 10, nil))
		require.NoError(t, err)
		require.Len(t, f.bank.Sends, 2)
	})

	t.Run("a fee of 0 reads no rate and debits nothing", func(t *testing.T) {
		f := feeFixture(t)
		require.NoError(t, f.keeper.SetParams(f.ctx, types.DefaultParams()))
		f.xr.Err = xrtypes.ErrExchangeRateExpired
		_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(1), 10, nil))
		require.NoError(t, err)
		require.Empty(t, f.de.debits)
		require.Empty(t, f.bank.Sends)
		ev := lastEvent(f.ctx, types.EventTypeStoreDigest)
		require.Equal(t, "0", ev[types.AttributeKeyCreationFee])
		require.NotContains(t, ev, types.AttributeKeyFundingAccount)
	})

	refused := map[string]struct {
		setup func(*fixture)
		err   error
	}{
		"a fee greater than 0 needs a usable rate": {func(f *fixture) { f.xr.Err = xrtypes.ErrExchangeRateExpired }, xrtypes.ErrExchangeRateExpired},
		"no funding account can pay":               {func(f *fixture) { f.de.debitErr = detypes.ErrNoFundingAccount }, detypes.ErrNoFundingAccount},
	}
	for name, tc := range refused {
		t.Run(name, func(t *testing.T) {
			f := feeFixture(t)
			tc.setup(f)
			_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(1), 10, nil))
			require.ErrorIs(t, err, tc.err)
			require.Empty(t, f.bank.Sends)
			has, err := f.keeper.Digests.Has(f.ctx, digest(1))
			require.NoError(t, err)
			require.False(t, has, "a refused store writes nothing")
		})
	}
}

// A digest stored for an issuance, by the module call, pays no creation fee.
func TestStoreCredentialDigest_PaysNoFee(t *testing.T) {
	f := feeFixture(t)
	f.xr.Err = xrtypes.ErrExchangeRateExpired
	require.NoError(t, f.keeper.StoreCredentialDigest(f.ctx, digest(1), 10, 7, f.now.Add(time.Hour)))
	require.Empty(t, f.xr.Priced)
	require.Empty(t, f.de.debits)
	require.Empty(t, f.bank.Sends)
	has, err := f.keeper.Digests.Has(f.ctx, digest(1))
	require.NoError(t, err)
	require.True(t, has)
}
