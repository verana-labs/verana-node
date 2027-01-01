package keeper_test

import (
	"testing"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"
	"github.com/stretchr/testify/require"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	"github.com/verana-labs/verana-node/x/xr/keeper"
	"github.com/verana-labs/verana-node/x/xr/types"
)

func pairOf(r types.ExchangeRateRecord) keeper.PairKey {
	return collections.Join4(int32(r.BaseAssetType), r.BaseAsset, int32(r.QuoteAssetType), r.QuoteAsset)
}

func requireIndexed(t *testing.T, f *fixture, id uint64) {
	t.Helper()
	rec, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	got, err := f.keeper.ExchangeRates.Indexes.Pair.MatchExact(f.ctx, pairOf(rec))
	require.NoError(t, err)
	require.Equal(t, id, got)
}

func priceOf(t *testing.T, f *fixture, amount int64) (math.Int, error) {
	t.Helper()
	return f.keeper.GetPrice(f.ctx, cstypes.PricingAssetType_COIN, "uverana", cstypes.PricingAssetType_FIAT, "USD", math.NewInt(amount))
}

func TestPairIndex_FollowsCreate(t *testing.T) {
	f := initFixture(t)
	first := createRate(t, f, createMsg(t, f), true)
	second := createRate(t, f, genesisPairMsg(t, f), true)
	requireIndexed(t, f, first)
	requireIndexed(t, f, second)

	// the reverse direction is another pair, found under its own id
	reverse := createMsg(t, f)
	reverse.BaseAssetType, reverse.BaseAsset, reverse.QuoteAssetType, reverse.QuoteAsset = reverse.QuoteAssetType, reverse.QuoteAsset, reverse.BaseAssetType, reverse.BaseAsset
	third := createRate(t, f, reverse, true)
	requireIndexed(t, f, third)
	require.NotEqual(t, first, third)
}

func TestPairIndex_AnswersTheLookups(t *testing.T) {
	f := initFixture(t)
	createRate(t, f, genesisPairMsg(t, f), true)
	id := createRate(t, f, createMsg(t, f), true)

	resp, err := keeper.NewQueryServerImpl(f.keeper).GetExchangeRate(f.ctx, &types.QueryGetExchangeRateRequest{
		BaseAssetType: cstypes.PricingAssetType_COIN, BaseAsset: "uverana", QuoteAssetType: cstypes.PricingAssetType_FIAT, QuoteAsset: "USD",
	})
	require.NoError(t, err)
	require.Equal(t, id, resp.ExchangeRate.Id)

	price, err := priceOf(t, f, 100)
	require.NoError(t, err)
	require.Equal(t, math.NewInt(100), price)

	// the entry is read through the index only: with its index entry gone the pair is unknown
	rec, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.NoError(t, f.keeper.ExchangeRates.Indexes.Pair.Unreference(f.ctx, id, func() (types.ExchangeRateRecord, error) { return rec, nil }))
	_, err = priceOf(t, f, 100)
	require.ErrorIs(t, err, types.ErrExchangeRateNotFound)
	_, _, err = f.keeper.GenesisRate(f.ctx)
	require.NoError(t, err)
}

func TestPairIndex_SurvivesUpdatesRescalesAndState(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	id := createRate(t, f, createMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 0)

	_, err := ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 20_000))
	require.NoError(t, err)
	requireIndexed(t, f, id)
	price, err := priceOf(t, f, 100)
	require.NoError(t, err)
	require.Equal(t, math.NewInt(200), price)

	_, err = ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 6))
	require.NoError(t, err)
	requireIndexed(t, f, id)
	price, err = priceOf(t, f, 100)
	require.NoError(t, err)
	require.Equal(t, math.NewInt(200), price)

	_, err = ms.SetExchangeRateState(f.ctx, &types.MsgSetExchangeRateState{Signer: f.authority(t), Id: id, State: false})
	require.NoError(t, err)
	requireIndexed(t, f, id)
	_, err = priceOf(t, f, 100)
	require.ErrorIs(t, err, types.ErrExchangeRateNotActive)
}

func TestPairIndex_RefusesASecondEntryOfAPair(t *testing.T) {
	f := initFixture(t)
	id := createRate(t, f, createMsg(t, f), true)
	rec, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)

	require.ErrorIs(t, f.keeper.ExchangeRates.Set(f.ctx, id+1, rec), collections.ErrConflict)
	_, err = f.keeper.ExchangeRates.Get(f.ctx, id+1)
	require.ErrorIs(t, err, collections.ErrNotFound)
	requireIndexed(t, f, id)
}

func TestPairIndex_RemoveFreesThePair(t *testing.T) {
	f := initFixture(t)
	id := createRate(t, f, createMsg(t, f), true)
	require.NoError(t, f.keeper.ExchangeRates.Remove(f.ctx, id))
	_, err := priceOf(t, f, 100)
	require.ErrorIs(t, err, types.ErrExchangeRateNotFound)
	createRate(t, f, createMsg(t, f), true)
}

func TestPairIndex_BuiltByGenesisImport(t *testing.T) {
	gs := genesisWithFeeEntry()
	f := initFixture(t)
	require.NoError(t, f.keeper.InitGenesis(f.ctx, gs))
	requireIndexed(t, f, 1)
	requireIndexed(t, f, 2)
	_, _, err := f.keeper.GenesisRate(f.ctx)
	require.NoError(t, err)

	// an export imported into a fresh store answers the same lookups
	exported, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	f2 := initFixture(t)
	require.NoError(t, f2.keeper.InitGenesis(f2.ctx, *exported))
	requireIndexed(t, f2, 1)
	requireIndexed(t, f2, 2)

	// and refuses a duplicate pair through the same index
	_, err = keeper.NewMsgServerImpl(f2.keeper).CreateExchangeRate(f2.ctx, genesisPairMsg(t, f2))
	require.ErrorIs(t, err, types.ErrDuplicatePair)
}
