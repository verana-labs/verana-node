package app_test

import (
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	ibctransfertypes "github.com/cosmos/ibc-go/v11/modules/apps/transfer/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/app"
	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// tdChain is a seated chain whose genesis exchange rate prices 1 USD at 10^6 uvna.
func tdChain(t *testing.T) (*liveChain, []corp) {
	t.Helper()
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	genesis := time.Unix(0, 0).UTC()
	mutate(t, a, gs, xrtypes.ModuleName, func(x *xrtypes.GenesisState) {
		x.ExchangeRates = []xrtypes.ExchangeRate{{
			Id: 1, BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: tdtypes.DefaultMainFiatCurrency,
			QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: tdtypes.BondDenom,
			Rate: 1_000_000, AnchorRate: 1_000_000, ValidityDuration: 365 * 24 * time.Hour, Expires: genesis.AddDate(10, 0, 0), State: true, Updated: genesis,
		}}
		x.NextExchangeRateId = 1
	})
	require.NoError(t, initChain(t, a, gs))
	c := &liveChain{app: a, now: genesis}
	c.block(t)
	return c, corps
}

// state writes between blocks, as a module would.
func (c *liveChain) state() sdk.Context {
	return c.app.NewUncachedContext(false, cmtproto.Header{Height: c.height, Time: c.now})
}

func (c *liveChain) corporationID(t *testing.T, co corp) uint64 {
	t.Helper()
	view, err := c.app.CoKeeper.GetCorporationByPolicyAddress(c.app.NewContext(true), co.policy.String())
	require.NoError(t, err)
	return view.Id
}

func (c *liveChain) trustDeposit(t *testing.T, id uint64) tdtypes.TrustDeposit {
	t.Helper()
	resp, err := c.app.TrustdepositKeeper.GetTrustDeposit(c.app.NewContext(true), &tdtypes.QueryGetTrustDepositRequest{CorporationId: id})
	require.NoError(t, err)
	return resp.TrustDeposit
}

func eventOf(res *abci.ExecTxResult, typ string) (abci.Event, bool) {
	for _, ev := range res.Events {
		if ev.Type == typ {
			return ev, true
		}
	}
	return abci.Event{}, false
}

func TestTrustDeposit_CouncilSlashesAndExcludes(t *testing.T) {
	c, corps := tdChain(t)
	id := c.corporationID(t, corps[1])
	dec := math.LegacyMustNewDecFromStr
	zero := math.LegacyZeroDec()
	require.NoError(t, c.app.TrustdepositKeeper.TrustDeposit.Set(c.state(), id, tdtypes.TrustDeposit{
		CorporationId: id, Tu: dec("10"), FiatCost: dec("12.5"), UnrepaidSlash: zero, UnrepaidFiat: zero,
	}))

	res := c.block(t, c.signed(t, corps[2].key, &tdtypes.MsgSlashTrustDeposit{Signer: corps[2].member().String(), CorporationId: id, Percent: zero}))
	require.Equal(t, tdtypes.ModuleName, res.TxResults[0].Codespace, res.TxResults[0].Log)
	require.Equal(t, tdtypes.ErrInvalidSigner.ABCICode(), res.TxResults[0].Code, "the signer is checked before the percent")

	exec := c.councilVote(t, corps, []int{0, 1}, &tdtypes.MsgSlashTrustDeposit{Signer: app.CouncilAuthority, CorporationId: id, Percent: dec("0.4")})
	ev, ok := eventOf(exec, tdtypes.EventTypeSlashTrustDeposit)
	require.True(t, ok)
	require.Equal(t, "4.000000000000000000", attr(ev, tdtypes.AttributeKeyTuAmount))
	require.NotEmpty(t, attr(ev, "msg"))
	td := c.trustDeposit(t, id)
	require.Equal(t, dec("6"), td.Tu)
	require.Equal(t, dec("4"), td.UnrepaidSlash)
	require.Equal(t, dec("5"), td.UnrepaidFiat)
	require.False(t, td.Excluded)

	exec = c.councilVote(t, corps, []int{0, 1}, &tdtypes.MsgSetCorporationExclusion{Signer: app.CouncilAuthority, CorporationId: id, Excluded: true})
	_, ok = eventOf(exec, tdtypes.EventTypeSetCorporationExclusion)
	require.True(t, ok)
	require.True(t, c.trustDeposit(t, id).Excluded)
}

func TestTrustDeposit_RepaySlashThroughTheCorporationGroup(t *testing.T) {
	c, corps := tdChain(t)
	co := corps[1]
	id := c.corporationID(t, co)
	dec := math.LegacyMustNewDecFromStr
	zero := math.LegacyZeroDec()
	p := tdtypes.Participation{VsId: 11, SchemaId: 21, Role: tdtypes.AccreditationRole_ISSUER}
	c.app.TrustdepositKeeper.SetVerifiableServiceKeeper(&keepertest.MockTDServiceKeeper{Owners: map[uint64]uint64{p.VsId: id}})
	ctx := c.state()
	require.NoError(t, c.app.CredentialschemaKeeper.SetCredentialSchema(ctx, cstypes.CredentialSchema{Id: p.SchemaId, EcosystemId: 31, DigestAlgorithm: "sha384"}))
	require.NoError(t, c.app.TrustdepositKeeper.TrustDeposit.Set(ctx, id, tdtypes.TrustDeposit{
		CorporationId: id, Tu: dec("10"), FiatCost: dec("10"), UnrepaidSlash: zero, UnrepaidFiat: zero,
	}))
	require.NoError(t, c.app.TrustdepositKeeper.ParticipationTrustDeposit.Set(ctx, p.Key(), tdtypes.ParticipationTrustDeposit{
		VsId: p.VsId, SchemaId: p.SchemaId, Role: p.Role, Tu: dec("10"), FiatCost: dec("10"), UnrepaidSlash: zero, UnrepaidFiat: zero,
	}))
	change, err := c.app.TrustdepositKeeper.RecordEcosystemSlash(ctx, p, dec("1"), dec("0.5"), false)
	require.NoError(t, err)
	require.Equal(t, uint64(31), change.EcosystemID, "the bar sits under the ecosystem of the schema")
	require.ErrorIs(t, c.app.TrustdepositKeeper.CheckEcosystemBar(ctx, 31, id), tdtypes.ErrEcosystemBarred)
	require.NoError(t, c.app.TrustdepositKeeper.TrustDeposit.Set(ctx, id, tdtypes.TrustDeposit{
		CorporationId: id, Tu: dec("7"), FiatCost: dec("9.25"), UnrepaidSlash: dec("2"), UnrepaidFiat: dec("0.25"), SlashCount: 1,
	}))

	funds := sdk.NewCoins(sdk.NewInt64Coin(tdtypes.BondDenom, 1_000_000))
	require.NoError(t, c.app.BankKeeper.MintCoins(ctx, ibctransfertypes.ModuleName, funds))
	require.NoError(t, c.app.BankKeeper.SendCoinsFromModuleToAccount(ctx, ibctransfertypes.ModuleName, co.policy, funds))
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	balance := func(addr sdk.AccAddress) int64 {
		return c.app.BankKeeper.GetBalance(c.app.NewContext(true), addr, tdtypes.BondDenom).Amount.Int64()
	}
	pool0, policy0 := balance(pool), balance(co.policy)
	// each transaction also pays its network fee to the pool
	fee := txFee[0].Amount.Int64()

	res := c.block(t, c.signed(t, corps[2].key, &tdtypes.MsgRepaySlash{Corporation: co.policy.String(), Signer: corps[2].member().String()}))
	require.Equal(t, detypes.ModuleName, res.TxResults[0].Codespace, res.TxResults[0].Log)
	require.Equal(t, detypes.ErrAuthzNotFound.ABCICode(), res.TxResults[0].Code)

	res = c.block(t, c.asCorp(t, co, &tdtypes.MsgRepaySlash{Corporation: co.policy.String(), Signer: co.policy.String()}))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	_, ok := lastProposal(t, res.TxResults[0])
	require.True(t, ok)
	ev, ok := eventOf(res.TxResults[0], tdtypes.EventTypeRepaySlash)
	require.True(t, ok)
	require.Equal(t, "250000", attr(ev, tdtypes.AttributeKeyRepayAmount))
	require.Equal(t, co.policy.String(), attr(ev, tdtypes.AttributeKeyFundingAccount))
	require.NotEmpty(t, attr(ev, "msg"))
	require.Equal(t, pool0+250_000+2*fee, balance(pool))
	require.Equal(t, policy0-250_000, balance(co.policy))
	td := c.trustDeposit(t, id)
	require.Equal(t, dec("9"), td.Tu)
	require.True(t, td.UnrepaidSlash.IsZero())

	res = c.block(t, c.asCorp(t, co, &tdtypes.MsgRepaySlash{Corporation: co.policy.String(), Signer: co.policy.String(), VsId: p.VsId, SchemaId: p.SchemaId, Role: p.Role}))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	_, ok = lastProposal(t, res.TxResults[0])
	require.True(t, ok)
	require.Equal(t, pool0+750_000+3*fee, balance(pool))
	require.NoError(t, c.app.TrustdepositKeeper.CheckEcosystemBar(c.app.NewContext(true), 31, id), "the repayment lifts the bar")
	td = c.trustDeposit(t, id)
	require.Equal(t, dec("10"), td.Tu)
	require.Equal(t, dec("10"), td.FiatCost)
}

func TestTrustDeposit_RepaySlashByADelegate(t *testing.T) {
	c, corps := tdChain(t)
	co := corps[1]
	id := c.corporationID(t, co)
	dec := math.LegacyMustNewDecFromStr
	ctx := c.state()
	require.NoError(t, c.app.TrustdepositKeeper.TrustDeposit.Set(ctx, id, tdtypes.TrustDeposit{
		CorporationId: id, Tu: dec("7"), FiatCost: dec("9.25"), UnrepaidSlash: dec("2"), UnrepaidFiat: dec("0.25"), SlashCount: 1,
	}))
	funds := sdk.NewCoins(sdk.NewInt64Coin(tdtypes.BondDenom, 1_000_000))
	require.NoError(t, c.app.BankKeeper.MintCoins(ctx, ibctransfertypes.ModuleName, funds))
	require.NoError(t, c.app.BankKeeper.SendCoinsFromModuleToAccount(ctx, ibctransfertypes.ModuleName, co.policy, funds))

	grant := func(delegate corp, limit sdk.Coins) {
		res := c.block(t, c.asCorp(t, co, &detypes.MsgGrantDelegateAuthorization{
			Corporation: co.policy.String(), Signer: co.policy.String(), Grantee: delegate.member().String(),
			MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_REPAY_SLASH}, AuthzSpendLimit: limit,
		}))
		requireExecuted(t, res.TxResults[0])
		res = c.block(t, c.signed(t, delegate.key, acceptCGF(t, c, co, delegate.member())))
		require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	}
	repay := func(delegate corp) *abci.ExecTxResult {
		return c.block(t, c.signed(t, delegate.key, &tdtypes.MsgRepaySlash{Corporation: co.policy.String(), Signer: delegate.member().String()})).TxResults[0]
	}
	balance := func(addr sdk.AccAddress) int64 {
		return c.app.BankKeeper.GetBalance(c.app.NewContext(true), addr, tdtypes.BondDenom).Amount.Int64()
	}
	policy0 := balance(co.policy)

	other := corps[0]
	grant(other, sdk.NewCoins(sdk.NewInt64Coin("ufoo", 1_000_000)))
	res := repay(other)
	require.Equal(t, detypes.ModuleName, res.Codespace, res.Log)
	require.Equal(t, detypes.ErrAuthzSpendLimitExceeded.ABCICode(), res.Code, "a spend limit that omits uvna does not cover the repayment")
	require.Equal(t, policy0, balance(co.policy))
	require.Equal(t, dec("2"), c.trustDeposit(t, id).UnrepaidSlash)

	delegate := corps[2]
	grant(delegate, sdk.NewCoins(sdk.NewInt64Coin(tdtypes.BondDenom, 300_000)))
	res = repay(delegate)
	require.Zero(t, res.Code, res.Log)
	ev, ok := eventOf(res, tdtypes.EventTypeRepaySlash)
	require.True(t, ok)
	require.Equal(t, "250000", attr(ev, tdtypes.AttributeKeyRepayAmount))
	require.Empty(t, attr(ev, "msg"), "a delegate's own transaction carries no msg")
	require.Equal(t, policy0-250_000, balance(co.policy))
	require.True(t, c.trustDeposit(t, id).UnrepaidSlash.IsZero())
	da, err := c.app.DeKeeper.DelegateAuthorizations.Get(c.app.NewContext(true), collections.Join(id, delegate.member()))
	require.NoError(t, err)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin(tdtypes.BondDenom, 50_000)), da.RemainingSpend)
}
