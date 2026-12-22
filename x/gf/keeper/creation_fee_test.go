package keeper_test

import (
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/gf/keeper"
	"github.com/verana-labs/verana-node/x/gf/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// feeKeeper is a keeper whose gf_document_creation_fee is 20 minor fiat units, priced at 3 native units each.
func feeKeeper(t *testing.T, del types.DelegationKeeper) (keeper.Keeper, *keepertest.RateFake, *keepertest.BankFake, sdk.Context) {
	t.Helper()
	rate, bank := keepertest.NewRateFake(), keepertest.NewBankFake()
	rate.Rate = 3
	corp := &mockCorporation{view: types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en"}, found: true}
	k, ctx := keepertest.GfKeeperWithFees(t, del, &mockEcosystem{}, corp, rate, bank)
	ctx = ctx.WithBlockTime(genesisTime)
	require.NoError(t, k.InitGenesis(ctx, *types.DefaultGenesis()))
	params := types.DefaultParams()
	params.GfDocumentCreationFee = 20
	require.NoError(t, k.SetParams(ctx, params))
	return k, rate, bank, ctx
}

func TestAddGovernanceFrameworkDocument_CreationFee(t *testing.T) {
	fee := sdk.NewCoins(sdk.NewInt64Coin("uvna", 60))
	payer := sdk.AccAddress([]byte("funding_account_____"))

	t.Run("a new document is paid by the funding account of the corporation", func(t *testing.T) {
		del := &recordingDelegation{payer: payer}
		k, rate, bank, ctx := feeKeeper(t, del)
		bank.Fund(payer, 100)
		_, err := keeper.NewMsgServerImpl(k).AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.NoError(t, err)
		require.Equal(t, []uint64{20}, rate.Priced)
		require.Equal(t, detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT, del.debitMsgType)
		require.Equal(t, uint64(1), del.debitCorpID)
		require.Equal(t, fee, del.debitTotals)
		require.Equal(t, 1, del.spendCalls)
		require.Equal(t, fee, del.spent)
		require.Equal(t, []keepertest.BankSend{{From: payer, Module: dstypes.ModuleName, Amount: fee}}, bank.Sends)
		attrs := eventAttrs(ctx, types.EventTypeAddGovernanceFrameworkDocument)
		require.Equal(t, "60", attrs[types.AttributeKeyCreationFee])
		require.Equal(t, payer.String(), attrs[types.AttributeKeyFundingAccount])
	})

	t.Run("the group path counts no delegate spend", func(t *testing.T) {
		del := &recordingDelegation{payer: payer}
		k, _, bank, ctx := feeKeeper(t, del)
		bank.Fund(payer, 100)
		_, err := keeper.NewMsgServerImpl(k).AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testCorp, 0, 1))
		require.NoError(t, err)
		require.Equal(t, fee, del.debitTotals)
		require.Zero(t, del.spendCalls)
	})

	t.Run("a document that replaces one pays nothing", func(t *testing.T) {
		del := &recordingDelegation{payer: payer}
		k, rate, bank, ctx := feeKeeper(t, del)
		bank.Fund(payer, 100)
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.NoError(t, err)

		again := validMsg(testCorp, testDelegate, 0, 1)
		again.DocUrl = "https://example.com/gf-v1-bis.html"
		del.debitTotals, del.spent, rate.Priced = nil, nil, nil
		ctx = ctx.WithEventManager(sdk.NewEventManager())
		_, err = ms.AddGovernanceFrameworkDocument(ctx, again)
		require.NoError(t, err)
		require.Empty(t, rate.Priced)
		require.Nil(t, del.debitTotals)
		require.Len(t, bank.Sends, 1)
		attrs := eventAttrs(ctx, types.EventTypeAddGovernanceFrameworkDocument)
		require.NotContains(t, attrs, types.AttributeKeyCreationFee)
		require.NotContains(t, attrs, types.AttributeKeyFundingAccount)
	})

	t.Run("a fee of 0 needs no rate and debits nothing", func(t *testing.T) {
		del := &recordingDelegation{payer: payer}
		k, rate, bank, ctx := feeKeeper(t, del)
		require.NoError(t, k.SetParams(ctx, types.DefaultParams()))
		rate.Err = xrtypes.ErrExchangeRateExpired
		_, err := keeper.NewMsgServerImpl(k).AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.NoError(t, err)
		require.Nil(t, del.debitTotals)
		require.Empty(t, bank.Sends)
		attrs := eventAttrs(ctx, types.EventTypeAddGovernanceFrameworkDocument)
		require.Equal(t, "0", attrs[types.AttributeKeyCreationFee])
		require.NotContains(t, attrs, types.AttributeKeyFundingAccount)
	})

	t.Run("a fee greater than 0 needs a usable rate", func(t *testing.T) {
		k, rate, bank, ctx := feeKeeper(t, &recordingDelegation{payer: payer})
		rate.Err = xrtypes.ErrExchangeRateExpired
		_, err := keeper.NewMsgServerImpl(k).AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.ErrorIs(t, err, xrtypes.ErrExchangeRateExpired)
		require.Empty(t, bank.Sends)
	})

	t.Run("no funding account can pay", func(t *testing.T) {
		k, _, bank, ctx := feeKeeper(t, &recordingDelegation{debitErr: detypes.ErrNoFundingAccount})
		_, err := keeper.NewMsgServerImpl(k).AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.ErrorIs(t, err, detypes.ErrNoFundingAccount)
		require.Empty(t, bank.Sends)
	})
}

func TestAddGovernanceFrameworkDocumentNetwork_CreationFee(t *testing.T) {
	fee := sdk.NewCoins(sdk.NewInt64Coin("uvna", 60))

	t.Run("the council account pays a new document", func(t *testing.T) {
		del := &recordingDelegation{}
		k, _, bank, ctx := feeKeeper(t, del)
		council := sdk.MustAccAddressFromBech32(k.GetAuthority())
		bank.Fund(council, 60)
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.AddGovernanceFrameworkDocument(ctx, networkDoc(k.GetAuthority(), "fr", 2))
		require.NoError(t, err)
		require.Equal(t, []keepertest.BankSend{{From: council, Module: dstypes.ModuleName, Amount: fee}}, bank.Sends)
		require.Nil(t, del.debitTotals, "the network path resolves no corporation")
		attrs := eventAttrs(ctx, types.EventTypeAddGovernanceFrameworkDocument)
		require.Equal(t, "60", attrs[types.AttributeKeyCreationFee])
		require.Equal(t, council.String(), attrs[types.AttributeKeyFundingAccount])

		// replacing the document of the draft pays nothing
		bank.Sends = nil
		_, err = ms.AddGovernanceFrameworkDocument(ctx, networkDoc(k.GetAuthority(), "fr", 2))
		require.NoError(t, err)
		require.Empty(t, bank.Sends)
	})

	t.Run("the council account must hold the fee", func(t *testing.T) {
		k, _, bank, ctx := feeKeeper(t, &recordingDelegation{})
		bank.Fund(sdk.MustAccAddressFromBech32(k.GetAuthority()), 59)
		_, err := keeper.NewMsgServerImpl(k).AddGovernanceFrameworkDocument(ctx, networkDoc(k.GetAuthority(), "fr", 2))
		require.ErrorIs(t, err, sdkerrors.ErrInsufficientFunds)
		require.Empty(t, bank.Sends)
	})
}
