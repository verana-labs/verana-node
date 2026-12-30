package keeper_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	"github.com/verana-labs/verana-node/x/xr/types"
)

func genesisWithFeeEntry() types.GenesisState {
	return types.GenesisState{
		Params: types.DefaultParams(),
		ExchangeRates: []types.ExchangeRate{{
			Id:               1,
			BaseAssetType:    cstypes.PricingAssetType_FIAT,
			BaseAsset:        "USD",
			QuoteAssetType:   cstypes.PricingAssetType_COIN,
			QuoteAsset:       "uvna",
			Rate:             1_000_000,
			AnchorRate:       1_000_000,
			ValidityDuration: 24 * time.Hour,
			Updated:          testNow,
			Expires:          testNow.Add(24 * time.Hour),
			State:            true,
		}, {
			Id:               2,
			BaseAssetType:    cstypes.PricingAssetType_FIAT,
			BaseAsset:        "EUR",
			QuoteAssetType:   cstypes.PricingAssetType_COIN,
			QuoteAsset:       "uvna",
			Rate:             1_100_000,
			AnchorRate:       1_100_000,
			ValidityDuration: time.Hour,
			Updated:          testNow,
			Expires:          testNow.Add(time.Hour),
		}},
		NextExchangeRateId: 2,
		ExchangeRateAuthorizations: []types.ExchangeRateAuthorization{
			{XrId: 1, Feeder: testAccount("feeder"), Expiration: testNow.Add(365 * 24 * time.Hour), MinInterval: time.Minute, MaxDeviationBps: 1000},
			{XrId: 2, Feeder: testAccount("feeder"), Expiration: testNow.Add(time.Hour)},
		},
	}
}

func TestGenesis(t *testing.T) {
	genesisState := types.GenesisState{
		Params: types.DefaultParams(),
	}

	f := initFixture(t)
	err := f.keeper.InitGenesis(f.ctx, genesisState)
	require.NoError(t, err)
	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.NotNil(t, got)

	require.EqualExportedValues(t, genesisState.Params, got.Params)
}

func TestGenesisRoundtrip(t *testing.T) {
	gs := genesisWithFeeEntry()
	f := initFixture(t)
	require.NoError(t, f.keeper.InitGenesis(f.ctx, gs))

	rate, scale, err := f.keeper.GenesisRate(f.ctx)
	require.NoError(t, err)
	require.Equal(t, uint64(1_000_000), rate)
	require.Equal(t, uint32(0), scale)

	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, gs.ExchangeRates, got.ExchangeRates)
	require.Equal(t, gs.NextExchangeRateId, got.NextExchangeRateId)
	require.ElementsMatch(t, gs.ExchangeRateAuthorizations, got.ExchangeRateAuthorizations)

	f2 := initFixture(t)
	require.NoError(t, f2.keeper.InitGenesis(f2.ctx, *got))
	again, err := f2.keeper.ExportGenesis(f2.ctx)
	require.NoError(t, err)
	require.Equal(t, got, again)
}

func TestGenesis_FeeEntryAuthorizationNeedsMaxDeviation(t *testing.T) {
	gs := genesisWithFeeEntry()
	gs.ExchangeRateAuthorizations[0].MaxDeviationBps = 0
	require.NoError(t, gs.Validate())
	f := initFixture(t)
	err := f.keeper.InitGenesis(f.ctx, gs)
	require.ErrorIs(t, err, types.ErrInvalidMaxDeviation)
	require.ErrorContains(t, err, "of the genesis exchange rate needs max_deviation_bps")
}

func TestGenesis_FeeEntryAuthorizationNeedsMinInterval(t *testing.T) {
	gs := genesisWithFeeEntry()
	gs.ExchangeRateAuthorizations[0].MinInterval = 0
	f := initFixture(t)
	err := f.keeper.InitGenesis(f.ctx, gs)
	require.ErrorIs(t, err, types.ErrInvalidMinInterval)
	require.ErrorContains(t, err, "of the genesis exchange rate needs min_interval")

	// another entry may leave it unset
	gs = genesisWithFeeEntry()
	gs.ExchangeRateAuthorizations[1].MinInterval = 0
	f = initFixture(t)
	require.NoError(t, f.keeper.InitGenesis(f.ctx, gs))
}

func TestGenesis_CarriesTheAnchor(t *testing.T) {
	gs := genesisWithFeeEntry()
	f := initFixture(t)
	f.at(testNow.Add(5 * epochLength))
	gs.ExchangeRates[1].Rate, gs.ExchangeRates[1].AnchorRate, gs.ExchangeRates[1].AnchorEpoch = 1_000_000, 900_000, 4
	require.NoError(t, f.keeper.InitGenesis(f.ctx, gs))

	xr, err := f.keeper.ExchangeRates.Get(f.ctx, 2)
	require.NoError(t, err)
	require.Equal(t, uint64(900_000), xr.AnchorRate)
	require.Equal(t, uint64(4), xr.AnchorEpoch)

	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, gs.ExchangeRates, got.ExchangeRates)
}

func TestInitGenesis_RefusesAnAnchorEpochInTheFuture(t *testing.T) {
	gs := genesisWithFeeEntry()
	gs.ExchangeRates[0].AnchorEpoch = 1
	f := initFixture(t)
	require.ErrorContains(t, f.keeper.InitGenesis(f.ctx, gs), "anchor_epoch 1 is above the current epoch 0")

	f.at(testNow.Add(epochLength))
	require.NoError(t, f.keeper.InitGenesis(f.ctx, gs))
}

func TestInitGenesis_Validates(t *testing.T) {
	for name, tc := range map[string]struct {
		mutate func(*types.GenesisState)
		want   string
	}{
		"zero rate":           {func(gs *types.GenesisState) { gs.ExchangeRates[0].Rate = 0 }, "rate must be greater than 0"},
		"zero anchor_rate":    {func(gs *types.GenesisState) { gs.ExchangeRates[0].AnchorRate = 0 }, "anchor_rate must be greater than 0"},
		"rate_scale above 18": {func(gs *types.GenesisState) { gs.ExchangeRates[0].RateScale = 20 }, "rate_scale must be <= 18"},
		"validity beyond uint32 seconds": {func(gs *types.GenesisState) {
			gs.ExchangeRates[1].ValidityDuration = time.Duration(1<<32)*time.Second + time.Minute
		}, "invalid validity_duration"},
		"unset updated":                 {func(gs *types.GenesisState) { gs.ExchangeRates[1].Updated = time.Time{} }, "must set updated and expires"},
		"max_deviation_bps above 10000": {func(gs *types.GenesisState) { gs.ExchangeRateAuthorizations[1].MaxDeviationBps = 20000 }, "must be in range (0, 10000], got 20000"},
		"next id below the highest id":  {func(gs *types.GenesisState) { gs.NextExchangeRateId = 0 }, "is less than the highest exchange rate id"},
		"duplicate pair of the fee entry": {func(gs *types.GenesisState) {
			gs.ExchangeRates[1].BaseAsset = "USD"
			gs.ExchangeRateAuthorizations[1].MaxDeviationBps = 100
		}, "duplicate exchange rate pair"},
	} {
		t.Run(name, func(t *testing.T) {
			gs := genesisWithFeeEntry()
			tc.mutate(&gs)
			f := initFixture(t)
			require.ErrorContains(t, f.keeper.InitGenesis(f.ctx, gs), tc.want)
		})
	}
}

func TestInitGenesis_RefusesInvalidParams(t *testing.T) {
	f := initFixture(t)
	gs := *types.DefaultGenesis()
	gs.Params.TwapWindow = 0
	require.ErrorIs(t, f.keeper.InitGenesis(f.ctx, gs), types.ErrInvalidParams)
}
