package keeper_test

import (
	stdmath "math"
	"testing"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func TestCreateEcosystem_Happy(t *testing.T) {
	f := newFixture(t)

	resp, err := f.ms.CreateEcosystem(f.ctx, validCreateMsg())
	require.NoError(t, err)
	require.Equal(t, uint64(1), resp.EcosystemId)

	ec, err := f.k.GetEcosystem(f.ctx, 1)
	require.NoError(t, err)
	require.Equal(t, types.Ecosystem{Id: 1, VsId: 1, Created: blockTime, Language: "en", ActiveVersion: 1}, ec)
	owner, err := f.k.EcosystemCorporationID(f.ctx, 1)
	require.NoError(t, err)
	require.Equal(t, uint64(1), owner)

	require.Equal(t, 1, f.gf.createCalls)
	require.Equal(t, uint64(1), f.gf.createArgs.ecID)
	require.Equal(t, "https://example.com/ec.pdf", f.gf.createArgs.docURL)
	require.Equal(t, "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb", f.gf.createArgs.docDigestSRI)

	// a zero fee debits nothing and names no funding account
	require.Zero(t, f.del.debitCalls)
	require.Nil(t, f.bank.sent)
	require.Equal(t, 1, f.del.spendCalls)
	require.True(t, f.del.spent.IsZero())

	require.Equal(t, map[string]string{
		"module": types.ModuleName, "ecosystem_id": "1", "gfv_id": "11", "gfd_id": "21",
		"creation_fee": "0", "now": "2026-06-01T12:00:00Z",
	}, eventAttrs(f.ctx, types.EventTypeCreateEcosystem))
}

func TestCreateEcosystem_FeesToPool(t *testing.T) {
	f := newFixture(t)
	f.xr.Rate = 2
	f.gf.docFee = math.NewInt(100)
	f.del.payer = sdk.AccAddress("sponsor_policy______")
	require.NoError(t, f.k.SetParams(f.ctx, types.NewParams(250)))

	_, err := f.ms.CreateEcosystem(f.ctx, validCreateMsg())
	require.NoError(t, err)
	require.Equal(t, []uint64{250}, f.xr.Priced)

	// ecosystem_creation_fee (250 x 2) and gf_document_creation_fee (100) in one debit
	fee := sdk.NewCoins(sdk.NewInt64Coin(tdtypes.BondDenom, 600))
	require.Equal(t, detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM, f.del.debitMsgType)
	require.Equal(t, fee, f.del.debitTotals)
	require.Equal(t, f.del.payer, f.bank.from)
	require.Equal(t, dstypes.ModuleName, f.bank.module)
	require.Equal(t, fee, f.bank.sent)
	require.Equal(t, detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM, f.del.spendMsgType)
	require.Equal(t, fee, f.del.spent)
	attrs := eventAttrs(f.ctx, types.EventTypeCreateEcosystem)
	require.Equal(t, "600", attrs["creation_fee"])
	require.Equal(t, f.del.payer.String(), attrs["funding_account"])
}

// A fee of 0 reads no rate, even while the rate is unusable.
func TestCreateEcosystem_ZeroFeeNeedsNoRate(t *testing.T) {
	f := newFixture(t)
	f.xr.Err = xrtypes.ErrExchangeRateExpired
	_, err := f.ms.CreateEcosystem(f.ctx, validCreateMsg())
	require.NoError(t, err)
	require.Zero(t, f.del.debitCalls)
	require.Nil(t, f.bank.sent)
}

// Only the document fee is greater than 0: the stale rate refuses it.
func TestCreateEcosystem_DocumentFeeNeedsRate(t *testing.T) {
	f := newFixture(t)
	f.gf.docFeeErr = xrtypes.ErrExchangeRateExpired
	_, err := f.ms.CreateEcosystem(f.ctx, validCreateMsg())
	requireRegisteredError(t, err, xrtypes.ErrExchangeRateExpired)
	require.Nil(t, f.bank.sent)
}

func TestCreateEcosystem_GroupPath(t *testing.T) {
	f := newFixture(t)
	f.gf.docFee = math.NewInt(500)
	msg := validCreateMsg()
	msg.Signer = tkCorp

	_, err := f.ms.CreateEcosystem(f.ctx, msg)
	require.NoError(t, err)
	require.Zero(t, f.del.calls)
	require.Zero(t, f.del.spendCalls)
	require.Equal(t, 1, f.del.debitCalls)
	require.Contains(t, eventAttrs(f.ctx, types.EventTypeCreateEcosystem)["msg"], `"vs_id":"1"`)
}

func TestCreateEcosystem_SharedIdentifier(t *testing.T) {
	f := newFixture(t)
	for want := uint64(1); want <= 2; want++ {
		resp, err := f.ms.CreateEcosystem(f.ctx, validCreateMsg())
		require.NoError(t, err)
		require.Equal(t, want, resp.EcosystemId)
	}
}

// On the group-proposal path the event carries the message; a delegate's
// transaction carries it itself.
func TestEcosystemEvents_GroupPathCarriesMsg(t *testing.T) {
	f := withEcosystem(t)
	keepertest.RequireEventMsg(t, f.ctx, types.EventTypeCreateEcosystem, nil)

	create := validCreateMsg()
	create.Signer = tkCorp
	_, err := f.ms.CreateEcosystem(f.ctx, create)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, f.ctx, types.EventTypeCreateEcosystem, create)

	update := updateMsg(3, nil)
	update.Signer = tkCorp
	_, err = f.ms.UpdateEcosystem(f.ctx, update)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, f.ctx, types.EventTypeUpdateEcosystem, update)

	archive := archiveMsg(true)
	archive.Signer = tkCorp
	_, err = f.ms.ArchiveEcosystem(f.ctx, archive)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, f.ctx, types.EventTypeArchiveEcosystem, archive)
}

func TestCreateEcosystem_Refused(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*fixture, *types.MsgCreateEcosystem)
		wantErr error
	}{
		{"missing vs_id", func(_ *fixture, m *types.MsgCreateEcosystem) { m.VsId = 0 }, types.ErrInvalidSubject},
		{"bad language", func(_ *fixture, m *types.MsgCreateEcosystem) { m.Language = "not a tag" }, types.ErrInvalidLanguage},
		{"corporation not registered", func(_ *fixture, m *types.MsgCreateEcosystem) { m.Corporation = tkOp }, cotypes.ErrCorporationNotRegistered},
		{"delegate not authorized", func(f *fixture, _ *types.MsgCreateEcosystem) { f.del.err = detypes.ErrAuthzNotFound }, detypes.ErrAuthzNotFound},
		{"service entry not found", func(_ *fixture, m *types.MsgCreateEcosystem) { m.VsId = 9 }, vstypes.ErrVerifiableServiceNotFound},
		{"service entry of another corporation", func(_ *fixture, m *types.MsgCreateEcosystem) { m.VsId = 2 }, types.ErrVerifiableServiceNotOwned},
		{"no valid exchange rate", func(f *fixture, _ *types.MsgCreateEcosystem) {
			require.NoError(t, f.k.SetParams(f.ctx, types.NewParams(1)))
			f.xr.Err = xrtypes.ErrExchangeRateExpired
		}, xrtypes.ErrExchangeRateExpired},
		{"no funding account can pay", func(f *fixture, _ *types.MsgCreateEcosystem) {
			f.gf.docFee = math.NewInt(500)
			f.del.debitErr = detypes.ErrNoFundingAccount
		}, detypes.ErrNoFundingAccount},
		{"delegate spend limit", func(f *fixture, _ *types.MsgCreateEcosystem) {
			f.gf.docFee = math.NewInt(500)
			f.del.spendErr = detypes.ErrAuthzSpendLimitExceeded
		}, detypes.ErrAuthzSpendLimitExceeded},
		{"id counter exhausted", func(f *fixture, _ *types.MsgCreateEcosystem) {
			require.NoError(t, f.k.Counter.Set(f.ctx, "ec", stdmath.MaxUint64))
		}, types.ErrInvalidSubject},
		{"governance framework seed fails", func(f *fixture, _ *types.MsgCreateEcosystem) { f.gf.createErr = gftypes.ErrInvalidVersion }, gftypes.ErrInvalidVersion},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			msg := validCreateMsg()
			tc.mutate(f, msg)
			_, err := f.ms.CreateEcosystem(f.ctx, msg)
			requireRegisteredError(t, err, tc.wantErr)
			require.Nil(t, eventAttrs(f.ctx, types.EventTypeCreateEcosystem))
		})
	}
}
