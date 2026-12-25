package trustdeposit_test

import (
	"fmt"
	stdmath "math"
	"testing"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"
	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/td/keeper"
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

	require.Equal(t, genesisState.Params, got.Params)
	require.Equal(t, fmt.Sprint(genesisState.TrustDeposits), fmt.Sprint(got.TrustDeposits))
	require.Equal(t, fmt.Sprint(genesisState.ParticipationTrustDeposits), fmt.Sprint(got.ParticipationTrustDeposits))
	require.Equal(t, genesisState.EcosystemBars, got.EcosystemBars)
	require.Len(t, got.TrustDeposits, 2)
	require.Len(t, got.ParticipationTrustDeposits, 2)
	require.Len(t, got.EcosystemBars, 1)
}

func TestGenesis_ReimportsEvolvedState(t *testing.T) {
	k, ctx, m := keepertest.TrustdepositKeeperWithMocks(t)
	ms := keeper.NewMsgServerImpl(k)
	corp := sdk.AccAddress("corporation_policy_address______").String()
	id := m.Corporation.IDFor(corp)
	m.Service.Owners[11], m.Service.Owners[12] = id, id
	m.Schema.Ecosystems[21], m.Schema.Ecosystems[22] = 31, 31
	m.Delegation.DebitAccount = sdk.AccAddress("funding_account_____")
	m.ExchangeRate.Rate = 3
	issuer := types.Participation{VsId: 11, SchemaId: 21, Role: types.AccreditationRole_ISSUER}
	verifier := types.Participation{VsId: 12, SchemaId: 22, Role: types.AccreditationRole_VERIFIER}
	holder := types.Participation{VsId: 12, SchemaId: 21, Role: types.AccreditationRole_HOLDER}
	dec := math.LegacyMustNewDecFromStr
	src := sdk.AccAddress("source______________")

	require.NoError(t, k.AddParticipationAccreditation(ctx, issuer, 5))
	for p, amount := range map[types.Participation]int64{issuer: 1000, verifier: 7, holder: 1} {
		_, _, err := k.MintTrustUnits(ctx, p, src, math.NewInt(amount))
		require.NoError(t, err)
	}
	_, err := k.RecordEcosystemSlash(ctx, issuer, dec("0.5"), dec("0.3"), true)
	require.NoError(t, err)
	_, err = k.RecordEcosystemSlash(ctx, verifier, dec("0.01"), math.LegacyZeroDec(), false)
	require.NoError(t, err)
	_, err = k.SetParticipationExclusion(ctx, types.Participation{VsId: 12, SchemaId: 22, Role: types.AccreditationRole_ISSUER}, true)
	require.NoError(t, err)
	_, err = ms.SlashTrustDeposit(ctx, &types.MsgSlashTrustDeposit{Signer: k.GetAuthority(), CorporationId: id, Percent: dec("0.333333333333333333"), Exclude: true})
	require.NoError(t, err)
	_, err = ms.RepaySlash(ctx, &types.MsgRepaySlash{Corporation: corp, Signer: corp, VsId: verifier.VsId, SchemaId: verifier.SchemaId, Role: verifier.Role})
	require.NoError(t, err)
	_, err = ms.RepaySlash(ctx, &types.MsgRepaySlash{Corporation: corp, Signer: corp})
	require.NoError(t, err)
	_, err = ms.SetCorporationExclusion(ctx, &types.MsgSetCorporationExclusion{Signer: k.GetAuthority(), CorporationId: id, Excluded: false})
	require.NoError(t, err)
	for _, excluded := range []bool{true, false} {
		_, err = ms.SetCorporationExclusion(ctx, &types.MsgSetCorporationExclusion{Signer: k.GetAuthority(), CorporationId: 99, Excluded: excluded})
		require.NoError(t, err)
	}
	require.NoError(t, k.RemoveParticipationAccreditation(ctx, issuer, 5))

	exported := trustdeposit.ExportGenesis(ctx, k)
	require.Len(t, exported.TrustDeposits, 2)
	require.Len(t, exported.ParticipationTrustDeposits, 4)
	require.Len(t, exported.EcosystemBars, 1)

	k2, ctx2 := keepertest.TrustdepositKeeper(t)
	trustdeposit.InitGenesis(ctx2, k2, *exported)
	require.Equal(t, fmt.Sprint(exported), fmt.Sprint(trustdeposit.ExportGenesis(ctx2, k2)))
}

func TestInitGenesis_RefusesInvalidLedger(t *testing.T) {
	dec := math.LegacyMustNewDecFromStr
	zero := math.LegacyZeroDec()
	issuer := types.Participation{VsId: 11, SchemaId: 21, Role: types.AccreditationRole_ISSUER}
	barred := types.ParticipationTrustDeposit{VsId: 11, SchemaId: 21, Role: types.AccreditationRole_ISSUER, Tu: dec("1"), FiatCost: dec("1"), UnrepaidSlash: dec("5"), UnrepaidFiat: dec("5"), SlashCount: 1}
	for _, tc := range []struct {
		desc string
		edit func(*types.GenesisState)
		want string
	}{
		{"barred participation listed by no bar", func(gs *types.GenesisState) {
			gs.ParticipationTrustDeposits = []types.ParticipationTrustDeposit{barred}
		}, "is listed by no ecosystem bar"},
		{"two trust deposits for one corporation", func(gs *types.GenesisState) {
			gs.TrustDeposits = []types.TrustDeposit{
				{CorporationId: 1, Tu: dec("10"), FiatCost: dec("10"), UnrepaidSlash: dec("5"), UnrepaidFiat: dec("5"), SlashCount: 1},
				{CorporationId: 1, Tu: dec("10"), FiatCost: dec("10"), UnrepaidSlash: zero, UnrepaidFiat: zero},
			}
		}, "duplicate trust deposit for corporation_id 1"},
		{"role outside the enum", func(gs *types.GenesisState) {
			gs.ParticipationTrustDeposits = []types.ParticipationTrustDeposit{
				{VsId: 11, SchemaId: 21, Role: types.AccreditationRole(262), Tu: dec("3"), FiatCost: dec("3"), UnrepaidSlash: zero, UnrepaidFiat: zero},
			}
		}, "invalid role 262"},
		{"empty participation deposit", func(gs *types.GenesisState) {
			gs.ParticipationTrustDeposits = []types.ParticipationTrustDeposit{
				{VsId: 11, SchemaId: 21, Role: types.AccreditationRole_ISSUER, Tu: zero, FiatCost: zero, UnrepaidSlash: zero, UnrepaidFiat: zero},
			}
		}, "is empty"},
		{"trust deposit of corporation 0", func(gs *types.GenesisState) {
			gs.TrustDeposits = []types.TrustDeposit{{CorporationId: 0, Tu: zero, FiatCost: zero, UnrepaidSlash: zero, UnrepaidFiat: zero}}
		}, "trust deposit with corporation_id 0"},
		{"ecosystem bar listing nothing", func(gs *types.GenesisState) {
			gs.EcosystemBars = []types.EcosystemBar{{EcosystemId: 31, CorporationId: 1}}
		}, "lists no participation"},
		{"ecosystem bar listing a participation that is not barred", func(gs *types.GenesisState) {
			d := barred
			d.UnrepaidSlash, d.UnrepaidFiat = zero, zero
			gs.ParticipationTrustDeposits = []types.ParticipationTrustDeposit{d}
			gs.EcosystemBars = []types.EcosystemBar{{EcosystemId: 31, CorporationId: 1, Participations: []types.Participation{issuer}}}
		}, "which is not a barred participation trust deposit"},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			k, ctx := keepertest.TrustdepositKeeper(t)
			gs := *types.DefaultGenesis()
			tc.edit(&gs)
			defer func() { require.Contains(t, fmt.Sprint(recover()), tc.want) }()
			trustdeposit.InitGenesis(ctx, k, gs)
		})
	}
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

// A carried network_gas_price_native of 0 or less is refused: the clamp could never lift it.
func TestInitGenesisRefusesNonPositiveNetworkGasPriceNative(t *testing.T) {
	for _, v := range []string{"0", "-0.25"} {
		price := math.LegacyMustNewDecFromStr(v)
		gs := types.GenesisState{Params: types.DefaultParams(), TuPegValue: types.DefaultTuPegValueGenesis, NetworkGasPriceNative: &price}
		k, ctx := keepertest.TrustdepositKeeper(t)
		require.PanicsWithValue(t, "invalid td genesis state: network_gas_price_native must be positive: "+price.String(), func() { trustdeposit.InitGenesis(ctx, k, gs) }, v)
	}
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

func TestGenesisExportsLastBlockTime(t *testing.T) {
	k, ctx := keepertest.TrustdepositKeeper(t)
	genesisTime := time.Unix(1_700_000_000, 0).UTC()
	trustdeposit.InitGenesis(ctx.WithBlockTime(genesisTime), k, *types.DefaultGenesis())

	last := genesisTime.Add(90*time.Second + 5)
	require.Equal(t, last, *trustdeposit.ExportGenesis(ctx.WithBlockTime(last), k).LastBlockTime)
	require.Nil(t, trustdeposit.ExportGenesis(ctx.WithBlockTime(time.Time{}), k).LastBlockTime)
}
