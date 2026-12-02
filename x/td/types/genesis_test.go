package types_test

import (
	"testing"
	"time"

	"cosmossdk.io/math"

	"github.com/stretchr/testify/require"
	"github.com/verana-labs/verana-node/x/td/types"
)

func TestGenesisState_Validate(t *testing.T) {
	invalidParams := types.DefaultParams()
	invalidParams.TuDecayRate = math.LegacyMustNewDecFromStr("0.02")
	pending := func(s string) *math.LegacyDec {
		d := math.LegacyMustNewDecFromStr(s)
		return &d
	}
	origin := time.Unix(1_700_000_000, 0).UTC()
	beforeUnix := time.Unix(-1, 0).UTC()
	subSecond := time.Unix(1_700_000_000, 1).UTC()
	closed := uint64(3)
	// 106751 daily epochs fit in a time.Duration
	lastInRange, lastOutOfRange := uint64(106_750), uint64(106_751)

	tests := []struct {
		desc     string
		genState *types.GenesisState
		valid    bool
	}{
		{
			desc:     "default is valid",
			genState: types.DefaultGenesis(),
			valid:    true,
		},

		{
			desc: "invalid parameter",
			genState: &types.GenesisState{
				Params:        invalidParams,
				TuPegValue:    types.DefaultTuPegValueGenesis,
				TrustDeposits: []types.TrustDeposit{},
			},
			valid: false,
		},
		{
			desc:     "exported gas price",
			genState: &types.GenesisState{Params: types.DefaultParams(), TuPegValue: types.DefaultTuPegValueGenesis, NetworkGasPriceNative: pending("0.000000000000000001")},
			valid:    true,
		},
		{
			desc:     "zero gas price",
			genState: &types.GenesisState{Params: types.DefaultParams(), TuPegValue: types.DefaultTuPegValueGenesis, NetworkGasPriceNative: pending("0")},
			valid:    false,
		},
		{
			desc:     "negative gas price",
			genState: &types.GenesisState{Params: types.DefaultParams(), TuPegValue: types.DefaultTuPegValueGenesis, NetworkGasPriceNative: pending("-0.25")},
			valid:    false,
		},
		{
			desc: "pending decay rate in range",
			genState: &types.GenesisState{
				Params:             types.DefaultParams(),
				TuPegValue:         types.DefaultTuPegValueGenesis,
				PendingTuDecayRate: pending("0.002"),
			},
			valid: true,
		},
		{
			desc: "pending decay rate above 0.01",
			genState: &types.GenesisState{
				Params:             types.DefaultParams(),
				TuPegValue:         types.DefaultTuPegValueGenesis,
				PendingTuDecayRate: pending("0.02"),
			},
			valid: false,
		},
		{
			desc: "missing peg value",
			genState: &types.GenesisState{
				Params: types.DefaultParams(),
			},
			valid: false,
		},
		{
			desc: "peg value below the genesis peg with no closed epoch",
			genState: &types.GenesisState{
				Params:     types.DefaultParams(),
				TuPegValue: math.LegacyMustNewDecFromStr("99.9"),
			},
			valid: false,
		},
		{
			desc: "decayed peg value after closed epochs",
			genState: &types.GenesisState{
				Params:          types.DefaultParams(),
				TuPegValue:      math.LegacyMustNewDecFromStr("99.7002999"),
				EpochOrigin:     &origin,
				LastClosedEpoch: &closed,
			},
			valid: true,
		},
		{
			desc: "peg value above the genesis peg",
			genState: &types.GenesisState{
				Params:          types.DefaultParams(),
				TuPegValue:      math.LegacyMustNewDecFromStr("100.1"),
				EpochOrigin:     &origin,
				LastClosedEpoch: &closed,
			},
			valid: false,
		},
		{
			desc: "negative peg value",
			genState: &types.GenesisState{
				Params:          types.DefaultParams(),
				TuPegValue:      math.LegacyMustNewDecFromStr("-1"),
				EpochOrigin:     &origin,
				LastClosedEpoch: &closed,
			},
			valid: false,
		},
		{
			desc: "closed epoch without origin",
			genState: &types.GenesisState{
				Params:          types.DefaultParams(),
				TuPegValue:      math.LegacyMustNewDecFromStr("99.9"),
				LastClosedEpoch: &closed,
			},
			valid: false,
		},
		{
			desc: "peg value decayed to 0 after closed epochs",
			genState: &types.GenesisState{
				Params:          types.DefaultParams(),
				TuPegValue:      math.LegacyZeroDec(),
				EpochOrigin:     &origin,
				LastClosedEpoch: &closed,
			},
			valid: true,
		},
		{
			desc: "origin with a fraction of a second",
			genState: &types.GenesisState{
				Params:      types.DefaultParams(),
				TuPegValue:  types.DefaultTuPegValueGenesis,
				EpochOrigin: &subSecond,
			},
			valid: false,
		},
		{
			desc: "origin before 1970",
			genState: &types.GenesisState{
				Params:      types.DefaultParams(),
				TuPegValue:  types.DefaultTuPegValueGenesis,
				EpochOrigin: &beforeUnix,
			},
			valid: false,
		},
		{
			desc: "last closed epoch at the end of the range",
			genState: &types.GenesisState{
				Params:          types.DefaultParams(),
				TuPegValue:      math.LegacyMustNewDecFromStr("99.9"),
				EpochOrigin:     &origin,
				LastClosedEpoch: &lastInRange,
			},
			valid: true,
		},
		{
			desc: "last closed epoch beyond the range",
			genState: &types.GenesisState{
				Params:          types.DefaultParams(),
				TuPegValue:      math.LegacyMustNewDecFromStr("99.9"),
				EpochOrigin:     &origin,
				LastClosedEpoch: &lastOutOfRange,
			},
			valid: false,
		},

		{
			desc:     "valid ledger entries",
			genState: ledgerGenesis(func(gs *types.GenesisState) {}),
			valid:    true,
		},
		{
			desc:     "trust deposit of corporation 0",
			genState: ledgerGenesis(func(gs *types.GenesisState) { gs.TrustDeposits[0].CorporationId = 0 }),
		},
		{
			desc: "duplicate trust deposit",
			genState: ledgerGenesis(func(gs *types.GenesisState) {
				gs.TrustDeposits = append(gs.TrustDeposits, gs.TrustDeposits[0])
			}),
		},
		{
			desc:     "negative trust units",
			genState: ledgerGenesis(func(gs *types.GenesisState) { gs.TrustDeposits[0].Tu = math.LegacyNewDec(-1) }),
		},
		{
			desc: "unrepaid fiat without unrepaid trust units",
			genState: ledgerGenesis(func(gs *types.GenesisState) {
				gs.TrustDeposits[0].UnrepaidSlash = math.LegacyZeroDec()
			}),
		},
		{
			desc: "participation without role",
			genState: ledgerGenesis(func(gs *types.GenesisState) {
				gs.ParticipationTrustDeposits[1].Role = types.AccreditationRole_UNSPECIFIED
			}),
		},
		{
			desc: "duplicate participation trust deposit",
			genState: ledgerGenesis(func(gs *types.GenesisState) {
				gs.ParticipationTrustDeposits = append(gs.ParticipationTrustDeposits, gs.ParticipationTrustDeposits[1])
			}),
		},
		{
			desc: "empty participation trust deposit",
			genState: ledgerGenesis(func(gs *types.GenesisState) {
				gs.ParticipationTrustDeposits[1].Tu = math.LegacyZeroDec()
				gs.ParticipationTrustDeposits[1].FiatCost = math.LegacyZeroDec()
				gs.ParticipationTrustDeposits[1].AccreditationIds = nil
			}),
		},
		{
			desc: "duplicate accreditation id",
			genState: ledgerGenesis(func(gs *types.GenesisState) {
				gs.ParticipationTrustDeposits[1].AccreditationIds = []uint64{7, 7}
			}),
		},
		{
			desc:     "ecosystem bar without participations",
			genState: ledgerGenesis(func(gs *types.GenesisState) { gs.EcosystemBars[0].Participations = nil }),
		},
		{
			desc: "ecosystem bar listing a participation that is not barred",
			genState: ledgerGenesis(func(gs *types.GenesisState) {
				gs.EcosystemBars[0].Participations = []types.Participation{gs.ParticipationTrustDeposits[1].Participation()}
			}),
		},
		{
			desc: "ecosystem bar listing an unknown participation",
			genState: ledgerGenesis(func(gs *types.GenesisState) {
				gs.EcosystemBars[0].Participations = []types.Participation{{VsId: 9, SchemaId: 9, Role: types.AccreditationRole_HOLDER}}
			}),
		},
		{
			desc:     "barred participation listed by no bar",
			genState: ledgerGenesis(func(gs *types.GenesisState) { gs.EcosystemBars = nil }),
		},
		{
			desc: "barred participation listed by two bars",
			genState: ledgerGenesis(func(gs *types.GenesisState) {
				gs.EcosystemBars = append(gs.EcosystemBars, types.EcosystemBar{EcosystemId: 5, CorporationId: 2, Participations: gs.EcosystemBars[0].Participations})
			}),
		},
		{
			desc: "deposit holding only a cost basis",
			genState: ledgerGenesis(func(gs *types.GenesisState) {
				gs.ParticipationTrustDeposits[1].Tu = math.LegacyZeroDec()
				gs.ParticipationTrustDeposits[1].AccreditationIds = nil
			}),
			valid: true,
		},
		{
			desc: "duplicate ecosystem bar",
			genState: ledgerGenesis(func(gs *types.GenesisState) {
				gs.EcosystemBars = append(gs.EcosystemBars, gs.EcosystemBars[0])
			}),
		},
	}

	for _, tc := range tests {
		t.Run(tc.desc, func(t *testing.T) {
			err := tc.genState.Validate()
			if tc.valid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}

// ledgerGenesis returns a valid genesis with a slashed trust deposit, a slashed
// and a plain participation, and the bar of the slashed one, changed by edit.
func ledgerGenesis(edit func(*types.GenesisState)) *types.GenesisState {
	dec := math.LegacyMustNewDecFromStr
	gs := types.DefaultGenesis()
	gs.TrustDeposits = []types.TrustDeposit{{
		CorporationId: 1, Tu: dec("10"), FiatCost: dec("12.5"), UnrepaidSlash: dec("1"), UnrepaidFiat: dec("2"), SlashCount: 1,
	}}
	gs.ParticipationTrustDeposits = []types.ParticipationTrustDeposit{
		{VsId: 1, SchemaId: 2, Role: types.AccreditationRole_ISSUER, Tu: dec("4"), FiatCost: dec("5"), UnrepaidSlash: dec("3"), UnrepaidFiat: dec("3.5"), SlashCount: 1},
		{VsId: 1, SchemaId: 3, Role: types.AccreditationRole_VERIFIER, Tu: dec("7"), FiatCost: dec("9.5"), UnrepaidSlash: math.LegacyZeroDec(), UnrepaidFiat: math.LegacyZeroDec(), AccreditationIds: []uint64{7}},
	}
	gs.EcosystemBars = []types.EcosystemBar{{EcosystemId: 5, CorporationId: 1, Participations: []types.Participation{gs.ParticipationTrustDeposits[0].Participation()}}}
	edit(gs)
	return gs
}
