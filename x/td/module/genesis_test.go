package trustdeposit_test

import (
	"fmt"
	stdmath "math"
	"testing"
	"time"

	"cosmossdk.io/math"
	"github.com/stretchr/testify/require"
	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/testutil/nullify"
	trustdeposit "github.com/verana-labs/verana-node/x/td/module"
	"github.com/verana-labs/verana-node/x/td/types"
)

func TestGenesis(t *testing.T) {
	genesisState := types.GenesisState{
		Params:     types.DefaultParams(),
		TuPegValue: types.DefaultTuPegValueGenesis,
		TrustDeposits: []types.TrustDepositRecord{
			{
				CorporationId: 1,
				Share:         math.LegacyNewDec(100),
				Deposit:       1000,
				Refunded:      50,
			},
			{
				CorporationId: 2,
				Share:         math.LegacyNewDec(200),
				Deposit:       2000,
				Refunded:      100,
			},
		},
	}

	k, ctx := keepertest.TrustdepositKeeper(t)
	trustdeposit.InitGenesis(ctx, k, genesisState)
	got := trustdeposit.ExportGenesis(ctx, k)
	require.NotNil(t, got)

	// Use nullify to ignore fields that are updated by the keeper (timestamps, etc.)
	nullify.Fill(&genesisState)
	nullify.Fill(got)

	// Verify params
	require.Equal(t, genesisState.Params, got.Params)

	// Verify trust deposits (may need to sort since map iteration is non-deterministic)
	require.ElementsMatch(t, genesisState.TrustDeposits, got.TrustDeposits)

	// Verify that trust deposits were correctly stored in the keeper
	for _, td := range genesisState.TrustDeposits {
		stored, err := k.TrustDeposit.Get(ctx, td.CorporationId)
		require.NoError(t, err)
		require.Equal(t, td.CorporationId, stored.CorporationId)
		require.Equal(t, td.Share, stored.Share)
		require.Equal(t, td.Deposit, stored.Deposit)
		require.Equal(t, td.Refunded, stored.Refunded)
	}
}

// TestGenesisRoundtripPreservesSlashState verifies cumulative slash state survives
// export/import so the slash-unpaid gate is not erased on a genesis round-trip.
func TestGenesisRoundtripPreservesSlashState(t *testing.T) {
	k, ctx := keepertest.TrustdepositKeeper(t)
	ts := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)
	td := types.TrustDeposit{
		CorporationId:  7,
		Share:          math.LegacyNewDec(500),
		Deposit:        500,
		Refunded:       20,
		SlashedDeposit: 300,
		RepaidDeposit:  100,
		LastSlashed:    &ts,
		SlashCount:     2,
	}
	require.NoError(t, k.TrustDeposit.Set(ctx, td.CorporationId, td))

	exported := trustdeposit.ExportGenesis(ctx, k)
	newK, newCtx := keepertest.TrustdepositKeeper(t)
	trustdeposit.InitGenesis(newCtx, newK, *exported)

	got, err := newK.TrustDeposit.Get(newCtx, td.CorporationId)
	require.NoError(t, err)
	require.Equal(t, uint64(300), got.SlashedDeposit)
	require.Equal(t, uint64(100), got.RepaidDeposit)
	require.Equal(t, uint64(2), got.SlashCount)
	require.NotNil(t, got.LastSlashed)
	require.True(t, got.LastSlashed.Equal(ts))
}

// TestEmptyGenesis tests the initialization with empty genesis state
func TestEmptyGenesis(t *testing.T) {
	genesisState := types.GenesisState{
		Params:        types.DefaultParams(),
		TuPegValue:    types.DefaultTuPegValueGenesis,
		TrustDeposits: []types.TrustDepositRecord{},
	}

	k, ctx := keepertest.TrustdepositKeeper(t)
	trustdeposit.InitGenesis(ctx, k, genesisState)
	exported := trustdeposit.ExportGenesis(ctx, k)

	require.Equal(t, genesisState.Params, exported.Params)
	require.Empty(t, exported.TrustDeposits)
}

// [TUG] an exported genesis carries network_gas_price_native unchanged, whatever the rate now.
func TestInitGenesisKeepsExportedNetworkGasPriceNative(t *testing.T) {
	price := math.LegacyMustNewDecFromStr("0.123456789012345678")
	gs := types.GenesisState{Params: types.DefaultParams(), TuPegValue: types.DefaultTuPegValueGenesis, NetworkGasPriceNative: &price}
	k, ctx, xr, _ := keepertest.TrustdepositKeeperWithIndex(t)
	xr.Rate = 7
	trustdeposit.InitGenesis(ctx, k, gs)
	require.Equal(t, price, *trustdeposit.ExportGenesis(ctx, k).NetworkGasPriceNative)
}

// A carried network_gas_price_native of 0 or less is refused: the clamp could never lift it.
func TestInitGenesisRefusesNonPositiveNetworkGasPriceNative(t *testing.T) {
	for _, v := range []string{"0", "-0.25"} {
		price := math.LegacyMustNewDecFromStr(v)
		gs := types.GenesisState{Params: types.DefaultParams(), TuPegValue: types.DefaultTuPegValueGenesis, NetworkGasPriceNative: &price}
		k, ctx := keepertest.TrustdepositKeeper(t)
		require.PanicsWithValue(t, "network_gas_price_native must be positive: "+price.String(), func() { trustdeposit.InitGenesis(ctx, k, gs) }, v)
	}
}

// TestImportExportGenesisWithTrustDeposits tests that import/export preserves state
func TestImportExportGenesisWithTrustDeposits(t *testing.T) {
	// Create keeper and context
	k, ctx := keepertest.TrustdepositKeeper(t)

	// Create trust deposits directly with the keeper (keyed by corporation_id)
	td1 := types.TrustDeposit{
		CorporationId: 1,
		Share:         math.LegacyNewDec(100),
		Deposit:       1000,
		Refunded:      50,
	}

	td2 := types.TrustDeposit{
		CorporationId: 2,
		Share:         math.LegacyNewDec(200),
		Deposit:       2000,
		Refunded:      100,
	}

	// Save trust deposits
	require.NoError(t, k.TrustDeposit.Set(ctx, td1.CorporationId, td1))
	require.NoError(t, k.TrustDeposit.Set(ctx, td2.CorporationId, td2))

	// Export genesis
	exported := trustdeposit.ExportGenesis(ctx, k)

	// Verify exported genesis contains the trust deposits
	require.Len(t, exported.TrustDeposits, 2)

	// Initialize a new keeper with the exported genesis
	newK, newCtx := keepertest.TrustdepositKeeper(t)
	trustdeposit.InitGenesis(newCtx, newK, *exported)

	// Verify the trust deposits were correctly imported
	storedTd1, err := newK.TrustDeposit.Get(newCtx, td1.CorporationId)
	require.NoError(t, err)
	require.Equal(t, td1, storedTd1)

	storedTd2, err := newK.TrustDeposit.Get(newCtx, td2.CorporationId)
	require.NoError(t, err)
	require.Equal(t, td2, storedTd2)
}

func TestGenesisRoundtripPendingTuDecayRate(t *testing.T) {
	k, ctx := keepertest.TrustdepositKeeper(t)
	trustdeposit.InitGenesis(ctx, k, *types.DefaultGenesis())
	require.Nil(t, trustdeposit.ExportGenesis(ctx, k).PendingTuDecayRate)

	pending := math.LegacyMustNewDecFromStr("0.002")
	gs := *types.DefaultGenesis()
	gs.PendingTuDecayRate = &pending
	k2, ctx2 := keepertest.TrustdepositKeeper(t)
	trustdeposit.InitGenesis(ctx2, k2, gs)
	got := trustdeposit.ExportGenesis(ctx2, k2)
	require.NotNil(t, got.PendingTuDecayRate)
	require.Equal(t, pending, *got.PendingTuDecayRate)
}

func TestGenesisFirstEpochOrigin(t *testing.T) {
	k, ctx := keepertest.TrustdepositKeeper(t)
	genesisTime := time.Unix(1_700_000_123, 500).UTC()
	ctx = ctx.WithBlockTime(genesisTime)

	trustdeposit.InitGenesis(ctx, k, *types.DefaultGenesis())
	got := trustdeposit.ExportGenesis(ctx, k)

	require.Equal(t, types.DefaultTuPegValueGenesis, got.TuPegValue)
	require.Equal(t, time.Unix(1_700_000_123, 0).UTC(), *got.EpochOrigin)
	require.Nil(t, got.LastClosedEpoch)
	require.Nil(t, got.PendingTuDecayRate)
}

func TestGenesisRoundtripTuIndex(t *testing.T) {
	origin := time.Unix(1_700_000_000, 0).UTC()
	closed := uint64(41)
	gs := *types.DefaultGenesis()
	gs.TuPegValue = math.LegacyMustNewDecFromStr("95.9")
	gs.EpochOrigin = &origin
	gs.LastClosedEpoch = &closed

	k, ctx := keepertest.TrustdepositKeeper(t)
	ctx = ctx.WithBlockTime(origin.Add(400 * 24 * time.Hour))
	trustdeposit.InitGenesis(ctx, k, gs)
	got := trustdeposit.ExportGenesis(ctx, k)

	require.Equal(t, gs.TuPegValue, got.TuPegValue)
	require.Equal(t, origin, *got.EpochOrigin)
	require.Equal(t, closed, *got.LastClosedEpoch)
}

func TestGenesisEpochOriginAfterGenesisTime(t *testing.T) {
	origin := time.Unix(1_700_000_000, 0).UTC()
	gs := *types.DefaultGenesis()
	gs.EpochOrigin = &origin

	k, ctx := keepertest.TrustdepositKeeper(t)
	ctx = ctx.WithBlockTime(origin.Add(-time.Second))
	require.Panics(t, func() { trustdeposit.InitGenesis(ctx, k, gs) })
}

func TestInitGenesis_RefusesInvalidState(t *testing.T) {
	origin := time.Unix(1_700_000_000, 0).UTC()
	subSecond := origin.Add(750 * time.Millisecond)
	last := uint64(stdmath.MaxUint64)
	for _, tc := range []struct {
		desc string
		edit func(*types.GenesisState)
		want string
	}{
		{"epoch_length zero", func(gs *types.GenesisState) { gs.Params.EpochLength = 0 }, "epoch_length must be at least"},
		{"peg value above tu_peg_value_genesis", func(gs *types.GenesisState) {
			gs.Params.MainFiatCurrency, gs.Params.TuPegValueGenesis = "JPY", math.LegacyOneDec()
		}, "tu_peg_value must be in [0, 1.000000000000000000]"},
		{"epoch_origin with a fraction of a second", func(gs *types.GenesisState) { gs.EpochOrigin = &subSecond }, "epoch_origin must be whole seconds"},
		{"last closed epoch beyond the range", func(gs *types.GenesisState) {
			gs.TuPegValue = math.LegacyMustNewDecFromStr("99.9")
			gs.EpochOrigin, gs.LastClosedEpoch = &origin, &last
		}, "last_closed_epoch out of range"},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			k, ctx := keepertest.TrustdepositKeeper(t)
			gs := *types.DefaultGenesis()
			tc.edit(&gs)
			defer func() { require.Contains(t, fmt.Sprint(recover()), tc.want) }()
			trustdeposit.InitGenesis(ctx.WithBlockTime(origin.Add(24*time.Hour)), k, gs)
		})
	}
}

func TestGenesisEndBlockExport(t *testing.T) {
	k, ctx := keepertest.TrustdepositKeeper(t)
	genesisTime := time.Unix(1_700_000_000, 400).UTC()
	trustdeposit.InitGenesis(ctx.WithBlockTime(genesisTime), k, *types.DefaultGenesis())

	am := trustdeposit.NewAppModule(nil, k, nil, nil)
	require.NoError(t, am.EndBlock(ctx.WithBlockTime(genesisTime.Add(2*24*time.Hour+time.Hour))))
	got := trustdeposit.ExportGenesis(ctx, k)

	require.NoError(t, got.Validate())
	require.Equal(t, math.LegacyMustNewDecFromStr("99.8001"), got.TuPegValue)
	require.Equal(t, time.Unix(1_700_000_000, 0).UTC(), *got.EpochOrigin)
	require.Equal(t, uint64(1), *got.LastClosedEpoch)

	// the import keeps the grid whatever its genesis time
	k2, ctx2 := keepertest.TrustdepositKeeper(t)
	ctx2 = ctx2.WithBlockTime(genesisTime)
	trustdeposit.InitGenesis(ctx2, k2, *got)
	require.NoError(t, trustdeposit.NewAppModule(nil, k2, nil, nil).EndBlock(ctx2.WithBlockTime(genesisTime.Add(3*24*time.Hour))))
	again := trustdeposit.ExportGenesis(ctx2, k2)
	require.Equal(t, uint64(2), *again.LastClosedEpoch)
	require.Equal(t, math.LegacyMustNewDecFromStr("99.7002999"), again.TuPegValue)
}

func TestInitGenesis_RefusesInvalidParams(t *testing.T) {
	k, ctx := keepertest.TrustdepositKeeper(t)
	gs := *types.DefaultGenesis()
	gs.Params.EpochLength = 0
	require.Panics(t, func() { trustdeposit.InitGenesis(ctx, k, gs) })

	k, ctx = keepertest.TrustdepositKeeper(t)
	gs = *types.DefaultGenesis()
	pending := math.LegacyMustNewDecFromStr("0.9")
	gs.PendingTuDecayRate = &pending
	require.Panics(t, func() { trustdeposit.InitGenesis(ctx, k, gs) })
}
