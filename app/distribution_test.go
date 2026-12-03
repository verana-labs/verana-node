package app_test

import (
	"testing"
	"time"

	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/app"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	poakeeper "github.com/verana-labs/verana-node/x/poa/keeper"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// DIST-1 with the real keepers: the genesis validator signs every block of epoch 0, a validator seated in block 10
// misses two of the blocks it is measured over, then council, foundation and the burn of the rest.
func TestEpochBoundary_PaysOutThePool(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	at := time.Unix(0, 0).UTC()
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	foundation := sdk.AccAddress(ed25519.GenPrivKey().PubKey().Address())
	mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.Params.EpochLength = time.Minute })
	// 1 minor unit of fiat = 10^6 uvna
	mutate(t, a, gs, xrtypes.ModuleName, func(g *xrtypes.GenesisState) {
		g.ExchangeRates = []xrtypes.ExchangeRate{{
			Id: 1, BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: tdtypes.DefaultMainFiatCurrency,
			QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: tdtypes.BondDenom,
			Rate: 1_000_000, ValidityDuration: 365 * 24 * time.Hour, Expires: at.AddDate(10, 0, 0), State: true, Updated: at,
		}}
		g.NextExchangeRateId = 1
	})
	mutate(t, a, gs, dstypes.ModuleName, func(g *dstypes.GenesisState) {
		g.Params.ValidatorNodeBudget = math.LegacyNewDec(100)
		g.Params.CouncilBudget = math.LegacyNewDec(30)
		g.Params.FoundationBudget = math.LegacyNewDec(20)
		g.Params.FoundationAccount = foundation.String()
	})
	mutate(t, a, gs, banktypes.ModuleName, func(g *banktypes.GenesisState) {
		g.Balances = append(g.Balances, banktypes.Balance{Address: pool.String(), Coins: sdk.NewCoins(sdk.NewInt64Coin(tdtypes.BondDenom, 500_000_000))})
	})
	app.SetGenesisTotalSupply(a.AppCodec(), gs)
	require.NoError(t, initChain(t, a, gs))

	first, seated := sdk.ConsAddress(corps[0].cons.PubKey().Address()), ed25519.GenPrivKey()
	vote := func(cons sdk.ConsAddress, flag cmtproto.BlockIDFlag) abci.VoteInfo {
		return abci.VoteInfo{Validator: abci.Validator{Address: cons, Power: 1}, BlockIdFlag: flag}
	}
	var height int64
	block := func(votes ...abci.VoteInfo) *abci.ResponseFinalizeBlock {
		height++
		res, err := a.FinalizeBlock(&abci.RequestFinalizeBlock{Height: height, Time: at.Add(time.Duration(height) * time.Second), DecidedLastCommit: abci.CommitInfo{Votes: votes}})
		require.NoError(t, err)
		_, err = a.Commit()
		require.NoError(t, err)
		return res
	}
	block()
	for height < 9 {
		block(vote(first, cmtproto.BlockIDFlagCommit))
	}
	pk, err := codectypes.NewAnyWithValue(seated.PubKey())
	require.NoError(t, err)
	ctx := a.NewUncachedContext(false, cmtproto.Header{Height: height + 1, Time: at.Add(time.Duration(height+1) * time.Second)})
	_, err = poakeeper.NewMsgServerImpl(a.PoaKeeper).AddValidator(ctx, &poatypes.MsgAddValidator{
		Authority: app.CouncilAuthority, ValidatorAddress: corps[1].policy.String(), Description: poatypes.Description{Moniker: "m"}, Pubkey: pk,
	})
	require.NoError(t, err)
	// bonded in block 10, the seat reaches the last commit of block 13
	for height < 12 {
		block(vote(first, cmtproto.BlockIDFlagCommit))
	}
	for height < 59 {
		flag := cmtproto.BlockIDFlagCommit
		if height == 20 || height == 30 {
			flag = cmtproto.BlockIDFlagAbsent
		}
		block(vote(first, cmtproto.BlockIDFlagCommit), vote(sdk.ConsAddress(seated.PubKey().Address()), flag))
	}
	supply := a.BankKeeper.GetSupply(a.NewContext(true), tdtypes.BondDenom).Amount
	// block 60 is the boundary block of epoch 0: 58 blocks counted, block 1 has no last commit
	res := block(vote(first, cmtproto.BlockIDFlagCommit), vote(sdk.ConsAddress(seated.PubKey().Address()), cmtproto.BlockIDFlagCommit))

	ctx = a.NewContext(true)
	balance := func(addr sdk.AccAddress) math.Int {
		return a.BankKeeper.GetBalance(ctx, addr, tdtypes.BondDenom).Amount
	}
	// 100 × 10^6 in full; 47 of 58 blocks at 45/47 = (0.957446... − 0.90) / 0.09 of it
	require.Equal(t, math.NewInt(100_000_000), balance(corps[0].policy))
	require.Equal(t, math.NewInt(51_724_137), balance(corps[1].policy))
	require.Equal(t, math.NewInt(30_000_000), balance(sdk.MustAccAddressFromBech32(app.CouncilAuthority)))
	require.Equal(t, math.NewInt(20_000_000), balance(foundation))
	require.True(t, balance(pool).IsZero())
	burned := math.NewInt(500_000_000 - 100_000_000 - 51_724_137 - 30_000_000 - 20_000_000)
	require.Equal(t, supply.Sub(burned), a.BankKeeper.GetSupply(ctx, tdtypes.BondDenom).Amount)

	pays := map[string][3]string{}
	var closed []string
	for _, ev := range res.Events {
		switch {
		case ev.Type == dstypes.EventTypePayValidator:
			pays[attr(ev, dstypes.AttributeKeyValidator)] = [3]string{attr(ev, dstypes.AttributeKeySignedBlocks), attr(ev, dstypes.AttributeKeyMemberBlocks), attr(ev, dstypes.AttributeKeyValidatorPayout)}
		case ev.Type == dstypes.EventTypeCloseEpoch && attr(ev, sdk.AttributeKeyModule) == dstypes.ModuleName:
			closed = append(closed, attr(ev, dstypes.AttributeKeyEpochBlocks), attr(ev, dstypes.AttributeKeyBurned))
		}
	}
	require.Equal(t, map[string][3]string{
		corps[0].policy.String(): {"58", "58", "100000000"},
		corps[1].policy.String(): {"45", "47", "51724137"},
	}, pays)
	require.Equal(t, []string{"58", burned.String()}, closed)
}
