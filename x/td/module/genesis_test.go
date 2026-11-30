package trustdeposit_test

import (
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
	dec := math.LegacyMustNewDecFromStr
	genesisState := *types.DefaultGenesis()
	genesisState.TrustDeposits = []types.TrustDeposit{
		{CorporationId: 1, Tu: dec("10"), FiatCost: dec("12.5"), UnrepaidSlash: dec("1"), UnrepaidFiat: dec("2"), SlashCount: 1},
		{CorporationId: 2, Tu: dec("0.000000000000000001"), FiatCost: dec("0.1"), UnrepaidSlash: math.LegacyZeroDec(), UnrepaidFiat: math.LegacyZeroDec(), Excluded: true},
	}
	genesisState.ParticipationTrustDeposits = []types.ParticipationTrustDeposit{
		{VsId: 1, SchemaId: 2, Role: types.AccreditationRole_ISSUER, Tu: dec("4"), FiatCost: dec("5"), UnrepaidSlash: dec("3"), UnrepaidFiat: dec("3.5"), SlashCount: 1},
		{VsId: 1, SchemaId: 3, Role: types.AccreditationRole_VERIFIER, Tu: dec("7"), FiatCost: dec("9.5"), UnrepaidSlash: math.LegacyZeroDec(), UnrepaidFiat: math.LegacyZeroDec(), AccreditationIds: []uint64{7, 3}},
	}
	genesisState.EcosystemBars = []types.EcosystemBar{
		{EcosystemId: 5, CorporationId: 1, Participations: []types.Participation{genesisState.ParticipationTrustDeposits[0].Participation()}},
	}
	require.NoError(t, genesisState.Validate())

	k, ctx := keepertest.TrustdepositKeeper(t)
	trustdeposit.InitGenesis(ctx, k, genesisState)
	got := trustdeposit.ExportGenesis(ctx, k)
	require.NotNil(t, got)

	nullify.Fill(&genesisState)
	nullify.Fill(got)
	require.Equal(t, genesisState.Params, got.Params)
	require.Equal(t, genesisState.TrustDeposits, got.TrustDeposits)
	require.Equal(t, genesisState.ParticipationTrustDeposits, got.ParticipationTrustDeposits)
	require.Equal(t, genesisState.EcosystemBars, got.EcosystemBars)
}

// TestEmptyGenesis tests the initialization with empty genesis state
func TestEmptyGenesis(t *testing.T) {
	genesisState := types.GenesisState{
		Params:        types.DefaultParams(),
		TuPegValue:    types.DefaultTuPegValueGenesis,
		TrustDeposits: []types.TrustDeposit{},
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
