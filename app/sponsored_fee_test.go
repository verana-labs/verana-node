package app

import (
	"fmt"
	"testing"
	"time"

	"cosmossdk.io/collections"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	ibctransfertypes "github.com/cosmos/ibc-go/v11/modules/apps/transfer/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/events"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	dekeeper "github.com/verana-labs/verana-node/x/de/keeper"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// The sponsored-fees rule through the real ante chain: exec signs with the
// corporation as fee granter; its sponsor pays when its balance and its
// allowance to the corporation allow, else the corporation pays.
func TestSponsoredFees(t *testing.T) {
	sponsor := sdk.AccAddress([]byte("sponsor_policy______"))
	cases := []struct {
		name       string
		coversFees bool
		sponsorBal int64
		allowance  feegrant.FeeAllowanceI
		payer      string
	}{
		{"sponsor pays", true, 5 * envFee, &feegrant.BasicAllowance{SpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", envFee+500))}, "sponsor"},
		{"sponsor allowance short", true, 5 * envFee, &feegrant.BasicAllowance{SpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", envFee-1))}, "corp"},
		{"sponsor balance short", true, envFee - 1, &feegrant.BasicAllowance{}, "corp"},
		{"sponsorship pays no fees", false, 5 * envFee, &feegrant.BasicAllowance{}, "corp"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newFeeGranterEnv(t)
			a := e.app
			ctx := e.nextBlockCtx()
			require.NoError(t, a.BankKeeper.SendCoins(ctx, e.other, sponsor, sdk.NewCoins(sdk.NewInt64Coin("uvna", tc.sponsorBal))))
			sp := cotypes.Corporation{Id: 9, PolicyAddress: sponsor.String(), Did: "did:example:sponsor", AcceptedNgfVersion: 1}
			require.NoError(t, a.CoKeeper.Corporation.Set(ctx, sp.Id, sp))
			require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, sp.PolicyAddress, sp.Id))
			corp, err := a.CoKeeper.GetCorporationByPolicyAddress(ctx, e.corp.String())
			require.NoError(t, err)
			corp.SponsorCorporationId = sp.Id
			require.NoError(t, a.CoKeeper.Corporation.Set(ctx, corp.Id, corp))
			require.NoError(t, a.DeKeeper.Sponsorships.Set(ctx, collections.Join(sp.Id, corp.Id), detypes.Sponsorship{
				SponsorCorporationId: sp.Id, SponsoredCorporationId: corp.Id, CoversFees: tc.coversFees,
			}))
			require.NoError(t, a.FeeGrantKeeper.GrantAllowance(ctx, sponsor, e.corp, tc.allowance))
			e.finalize(t)

			payer, other := e.corp, sponsor
			if tc.payer == "sponsor" {
				payer, other = sponsor, e.corp
			}
			send := &banktypes.MsgSend{FromAddress: e.execAddr().String(), ToAddress: e.other.String(), Amount: sdk.NewCoins(sdk.NewInt64Coin("uvna", 1))}
			bz := e.signedTx(t, e.exec, e.corp, send)
			payerBefore, otherBefore := e.uvna(payer), e.uvna(other)
			allowanceBefore, err := a.FeeGrantKeeper.GetAllowance(e.app.NewContext(true), sponsor, e.corp)
			require.NoError(t, err)

			res := e.finalize(t, bz)[0]
			require.Zero(t, res.Code, res.Log)
			require.Equal(t, payerBefore-envFee, e.uvna(payer))
			require.Equal(t, otherBefore, e.uvna(other))
			allowanceAfter, err := a.FeeGrantKeeper.GetAllowance(e.app.NewContext(true), sponsor, e.corp)
			if tc.payer == "sponsor" {
				require.NoError(t, err)
				require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 500)), allowanceAfter.(*feegrant.BasicAllowance).SpendLimit, "the sponsor allowance pays the required fee only")
				return
			}
			require.NoError(t, err)
			require.Equal(t, allowanceBefore, allowanceAfter)
		})
	}
}

// A covers_fees sponsorship allowance covers the message types of max_gas_per_msg_type.
func TestGrantSponsorship_AllowanceFilter(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	sponsor := sdk.AccAddress([]byte("sponsor_policy______"))
	sp := cotypes.Corporation{Id: 9, PolicyAddress: sponsor.String(), Did: "did:example:sponsor", AcceptedNgfVersion: 1}
	require.NoError(t, a.CoKeeper.Corporation.Set(ctx, sp.Id, sp))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, sp.PolicyAddress, sp.Id))
	params := a.TrustdepositKeeper.GetParams(ctx)
	params.MaxGasPerMsgType = []tdtypes.MaxGasEntry{
		{MsgTypeUrl: "/verana.ec.v1.MsgCreateEcosystem", MaxGas: 300000},
		{MsgTypeUrl: "/cosmos.group.v1.MsgVote", MaxGas: 100000},
	}
	require.NoError(t, a.TrustdepositKeeper.SetParams(ctx, params))

	_, err := dekeeper.NewMsgServerImpl(a.DeKeeper).GrantSponsorship(events.WithProposalPolicy(ctx, sponsor), &detypes.MsgGrantSponsorship{
		Signer: sponsor.String(), SponsoredCorporationId: 4, CoversFees: true,
	})
	require.NoError(t, err)

	got, err := a.FeeGrantKeeper.GetAllowance(ctx, sponsor, e.corp)
	require.NoError(t, err)
	allowed, ok := got.(*feegrant.AllowedMsgAllowance)
	require.True(t, ok)
	require.Equal(t, []string{"/verana.ec.v1.MsgCreateEcosystem", "/cosmos.group.v1.MsgVote"}, allowed.AllowedMessages)
}

// withSponsor makes corporation 9 the elected sponsor of the env corporation, holding
// balance, with s and allowance as its sponsorship and its allowance to the corporation.
func (e *feeGranterEnv) withSponsor(t *testing.T, s detypes.Sponsorship, allowance feegrant.FeeAllowanceI, balance sdk.Coins) sdk.AccAddress {
	t.Helper()
	a := e.app
	ctx := e.nextBlockCtx()
	sponsor := sdk.AccAddress([]byte("sponsor_policy______"))
	require.NoError(t, a.BankKeeper.SendCoins(ctx, e.other, sponsor, balance))
	sp := cotypes.Corporation{Id: 9, PolicyAddress: sponsor.String(), Did: "did:example:sponsor", AcceptedNgfVersion: 1}
	require.NoError(t, a.CoKeeper.Corporation.Set(ctx, sp.Id, sp))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, sp.PolicyAddress, sp.Id))
	corp, err := a.CoKeeper.GetCorporationByPolicyAddress(ctx, e.corp.String())
	require.NoError(t, err)
	corp.SponsorCorporationId = sp.Id
	require.NoError(t, a.CoKeeper.Corporation.Set(ctx, corp.Id, corp))
	s.SponsorCorporationId, s.SponsoredCorporationId = sp.Id, corp.Id
	require.NoError(t, a.DeKeeper.Sponsorships.Set(ctx, collections.Join(sp.Id, corp.Id), s))
	if allowance != nil {
		require.NoError(t, a.FeeGrantKeeper.GrantAllowance(ctx, sponsor, e.corp, allowance))
	}
	e.finalize(t)
	return sponsor
}

// committed reads the last committed state.
func (e *feeGranterEnv) committed() sdk.Context {
	return e.app.NewUncachedContext(false, cmtproto.Header{Height: e.height, Time: e.now})
}

func (e *feeGranterEnv) committedUvna(addr sdk.AccAddress) int64 {
	return e.app.BankKeeper.GetBalance(e.committed(), addr, "uvna").Amount.Int64()
}

func (e *feeGranterEnv) sponsorAllowance(t *testing.T, sponsor sdk.AccAddress) feegrant.FeeAllowanceI {
	t.Helper()
	a, err := e.app.FeeGrantKeeper.GetAllowance(e.committed(), sponsor, e.corp)
	require.NoError(t, err)
	return a
}

// paidFee returns the fee and the fee payer of the tx event.
func paidFee(t *testing.T, events []abci.Event) (int64, string) {
	t.Helper()
	for _, ev := range events {
		attrs := map[string]string{}
		for _, a := range ev.Attributes {
			attrs[a.Key] = a.Value
		}
		if payer, ok := attrs[sdk.AttributeKeyFeePayer]; ok && ev.Type == sdk.EventTypeTx {
			fee, err := sdk.ParseCoinsNormalized(attrs[sdk.AttributeKeyFee])
			require.NoError(t, err)
			return fee.AmountOf("uvna").Int64(), payer
		}
	}
	t.Fatal("no fee event")
	return 0, ""
}

func (e *feeGranterEnv) send() *banktypes.MsgSend {
	return &banktypes.MsgSend{FromAddress: e.execAddr().String(), ToAddress: e.other.String(), Amount: sdk.NewCoins(sdk.NewInt64Coin("uvna", 1))}
}

func TestSponsoredFees_OutsideSponsorFilter(t *testing.T) {
	e := newFeeGranterEnv(t)
	filtered, err := feegrant.NewAllowedMsgAllowance(&feegrant.BasicAllowance{}, []string{"/verana.ec.v1.MsgCreateEcosystem"})
	require.NoError(t, err)
	sponsor := e.withSponsor(t, detypes.Sponsorship{CoversFees: true}, filtered, vna(5000))
	sponsor0, corp0, allowance0 := e.committedUvna(sponsor), e.committedUvna(e.corp), e.sponsorAllowance(t, sponsor)

	res := e.finalize(t, e.signedTx(t, e.exec, e.corp, e.send()))[0]
	require.Zero(t, res.Code, res.Log)
	fee, payer := paidFee(t, res.Events)
	require.Equal(t, e.corp.String(), payer)
	require.Equal(t, corp0-fee, e.committedUvna(e.corp))
	require.Equal(t, sponsor0, e.committedUvna(sponsor))
	require.Equal(t, allowance0, e.sponsorAllowance(t, sponsor))
}

// The sponsor pays the fee of a transaction once, whatever its number of messages.
func TestSponsoredFees_ManyMessages(t *testing.T) {
	e := newFeeGranterEnv(t)
	sponsor := e.withSponsor(t, detypes.Sponsorship{CoversFees: true}, &feegrant.BasicAllowance{SpendLimit: vna(1_000_000)}, vna(1_000_000))
	sponsor0, corp0 := e.committedUvna(sponsor), e.committedUvna(e.corp)

	res := e.finalize(t, e.signedTx(t, e.exec, e.corp, e.send(), e.send(), e.send()))[0]
	require.Zero(t, res.Code, res.Log)
	fee, payer := paidFee(t, res.Events)
	require.Equal(t, sponsor.String(), payer)
	require.Equal(t, sponsor0-fee, e.committedUvna(sponsor))
	require.Equal(t, corp0, e.committedUvna(e.corp))
	require.Equal(t, vna(1_000_000-fee), e.sponsorAllowance(t, sponsor).(*feegrant.BasicAllowance).SpendLimit)
}

func TestSponsoredFees_PeriodicSponsorship(t *testing.T) {
	e := newFeeGranterEnv(t)
	period, exp := time.Hour, e.now.Add(time.Hour)
	limit := vna(1_000_000)
	allowance := &feegrant.PeriodicAllowance{Period: period, PeriodSpendLimit: limit, PeriodCanSpend: limit, PeriodReset: exp}
	sponsor := e.withSponsor(t, detypes.Sponsorship{
		SpendLimit: limit, RemainingSpend: limit, Period: &period, Expiration: &exp, CoversFees: true, FeeSpendLimit: limit,
	}, allowance, vna(1_000_000))
	sponsor0 := e.committedUvna(sponsor)

	res := e.finalize(t, e.signedTx(t, e.exec, e.corp, e.send()))[0]
	require.Zero(t, res.Code, res.Log)
	fee, payer := paidFee(t, res.Events)
	require.Equal(t, sponsor.String(), payer)
	require.Equal(t, sponsor0-fee, e.committedUvna(sponsor))
	require.Equal(t, vna(1_000_000-fee), e.sponsorAllowance(t, sponsor).(*feegrant.PeriodicAllowance).PeriodCanSpend)
}

// A sponsor that cannot pay and a corporation without funds: the transaction is
// rejected at admission and at delivery, and nothing is charged.
func TestSponsoredFees_NobodyCanPay(t *testing.T) {
	e := newFeeGranterEnv(t)
	sponsor := e.withSponsor(t, detypes.Sponsorship{CoversFees: true}, &feegrant.BasicAllowance{}, vna(1))
	ctx := e.nextBlockCtx()
	a := e.app
	require.NoError(t, a.BankKeeper.SendCoins(ctx, e.corp, e.other, a.BankKeeper.GetAllBalances(ctx, e.corp)))
	e.finalize(t)
	allowance0 := e.sponsorAllowance(t, sponsor)

	bz := e.signedTx(t, e.exec, e.corp, e.send())
	check, err := a.CheckTx(&abci.RequestCheckTx{Tx: bz, Type: abci.CheckTxType_New})
	require.NoError(t, err)
	require.Equal(t, sdkerrors.ErrInsufficientFunds.ABCICode(), check.Code, check.Log)

	res := e.finalize(t, bz)[0]
	require.Equal(t, sdkerrors.ErrInsufficientFunds.ABCICode(), res.Code, res.Log)
	require.Equal(t, int64(1), e.committedUvna(sponsor))
	require.Zero(t, e.committedUvna(e.corp))
	require.Equal(t, allowance0, e.sponsorAllowance(t, sponsor))
}

// Simulation and CheckTx take the sponsored path without changing the committed state.
func TestSponsoredFees_SimulateAndCheckTx(t *testing.T) {
	e := newFeeGranterEnv(t)
	sponsor := e.withSponsor(t, detypes.Sponsorship{CoversFees: true}, &feegrant.BasicAllowance{}, vna(1_000_000))
	sponsor0, corp0 := e.committedUvna(sponsor), e.committedUvna(e.corp)
	bz := e.signedTx(t, e.exec, e.corp, e.send())

	_, sim, err := e.app.Simulate(bz)
	require.NoError(t, err)
	fee, payer := paidFee(t, sim.Events)
	require.Equal(t, sponsor.String(), payer)
	require.Equal(t, sponsor0, e.uvna(sponsor))

	check, err := e.app.CheckTx(&abci.RequestCheckTx{Tx: bz, Type: abci.CheckTxType_New})
	require.NoError(t, err)
	require.Zero(t, check.Code, check.Log)
	require.Equal(t, sponsor0-fee, e.uvna(sponsor), "CheckTx charges the sponsor in the check state")
	require.Equal(t, corp0, e.uvna(e.corp))
	require.Equal(t, sponsor0, e.committedUvna(sponsor))
	require.Equal(t, corp0, e.committedUvna(e.corp))
}

// A sponsorship revoked after CheckTx: delivery falls back to the corporation.
func TestSponsoredFees_RevokedBetweenCheckAndDeliver(t *testing.T) {
	e := newFeeGranterEnv(t)
	sponsor := e.withSponsor(t, detypes.Sponsorship{CoversFees: true}, &feegrant.BasicAllowance{}, vna(1_000_000))
	sponsor0 := e.committedUvna(sponsor)
	bz := e.signedTx(t, e.exec, e.corp, e.send())
	check, err := e.app.CheckTx(&abci.RequestCheckTx{Tx: bz, Type: abci.CheckTxType_New})
	require.NoError(t, err)
	require.Zero(t, check.Code, check.Log)
	require.Less(t, e.uvna(sponsor), sponsor0, "the sponsor pays at CheckTx")

	ctx := e.nextBlockCtx()
	_, err = dekeeper.NewMsgServerImpl(e.app.DeKeeper).RevokeSponsorship(ctx, &detypes.MsgRevokeSponsorship{
		Corporation: sponsor.String(), Signer: sponsor.String(), SponsoredCorporationId: 4,
	})
	require.NoError(t, err)
	e.finalize(t)
	corp0 := e.committedUvna(e.corp)

	res := e.finalize(t, bz)[0]
	require.Zero(t, res.Code, res.Log)
	fee, payer := paidFee(t, res.Events)
	require.Equal(t, e.corp.String(), payer)
	require.Equal(t, corp0-fee, e.committedUvna(e.corp))
	require.Equal(t, sponsor0, e.committedUvna(sponsor))
}

// The sponsored-fees rule and FUND-CHECK read only the denoms they debit, so
// dust denoms sent to the sponsor and to the corporation do not raise the gas.
func TestSponsoredFees_GasIndependentOfDenomCount(t *testing.T) {
	measure := func(dust int) (txGas, sponsorGas, ownGas uint64) {
		e := newFeeGranterEnv(t)
		sponsor := e.withSponsor(t, detypes.Sponsorship{CoversFees: true}, &feegrant.BasicAllowance{}, vna(1_000_000))
		a := e.app
		ctx := e.nextBlockCtx()
		var coins sdk.Coins
		for i := 0; i < dust; i++ {
			coins = coins.Add(sdk.NewInt64Coin(fmt.Sprintf("dust%03d", i), 1))
		}
		if dust > 0 {
			require.NoError(t, a.BankKeeper.MintCoins(ctx, ibctransfertypes.ModuleName, coins.Add(coins...)))
			require.NoError(t, a.BankKeeper.SendCoinsFromModuleToAccount(ctx, ibctransfertypes.ModuleName, sponsor, coins))
			require.NoError(t, a.BankKeeper.SendCoinsFromModuleToAccount(ctx, ibctransfertypes.ModuleName, e.corp, coins))
		}
		e.finalize(t)

		debit := func(totals sdk.Coins) (uint64, sdk.AccAddress) {
			ctx := e.nextBlockCtx().WithGasMeter(storetypes.NewInfiniteGasMeter())
			payer, err := a.DeKeeper.ResolveDebitAccount(ctx, 4, detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM, totals)
			require.NoError(t, err)
			return ctx.GasMeter().GasConsumed(), payer
		}
		sponsorGas, payer := debit(vna(10))
		require.Equal(t, sponsor, payer)
		ownGas, payer = debit(vna(2_000_000))
		require.Equal(t, e.corp, payer)

		res := e.finalize(t, e.signedTx(t, e.exec, e.corp, e.send()))[0]
		require.Zero(t, res.Code, res.Log)
		_, feePayer := paidFee(t, res.Events)
		require.Equal(t, sponsor.String(), feePayer)
		return uint64(res.GasUsed), sponsorGas, ownGas
	}
	tx0, sp0, own0 := measure(0)
	tx1, sp1, own1 := measure(300)
	t.Logf("tx gas %d -> %d, sponsor debit %d -> %d, own debit %d -> %d", tx0, tx1, sp0, sp1, own0, own1)
	require.Equal(t, tx0, tx1)
	require.Equal(t, sp0, sp1)
	require.Equal(t, own0, own1)
}

func vna(n int64) sdk.Coins { return sdk.NewCoins(sdk.NewInt64Coin("uvna", n)) }
