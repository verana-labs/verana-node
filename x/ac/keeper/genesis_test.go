package keeper_test

import (
	"bytes"
	"testing"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func TestGenesis(t *testing.T) {
	f := initFixture(t)
	f.cs.algorithms[5] = "sha512"
	at := func(d time.Duration) *time.Time {
		v := testNow.Add(d)
		return &v
	}
	created := testNow.Add(-48 * time.Hour)
	half := math.LegacyMustNewDecFromStr("0.5")
	gs := types.GenesisState{
		Params: types.NewParams(3),
		Accreditations: []types.Accreditation{
			{Id: 2, SchemaId: 5, Role: tdtypes.AccreditationRole_ECOSYSTEM, VsId: 1, Created: created,
				EffectiveFrom: at(-time.Hour), EffectiveUntil: at(time.Hour), OnboardingState: types.OnboardingState_VALIDATED,
				OnboardingLastStateChange: created, IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()},
			{Id: 4, SchemaId: 5, Role: tdtypes.AccreditationRole_ISSUER, VsId: 2, Created: created,
				EffectiveFrom: at(-time.Hour), EffectiveUntil: at(2 * time.Hour), OnboardingState: types.OnboardingState_PENDING,
				OnboardingExp: at(time.Hour), OnboardingLastStateChange: created, ValidatorAccreditationId: 2,
				ValidationFees: 1, IssuanceFees: 2, VerificationFees: 3, OnboardingFees: 4, OnboardingDeposit: 5,
				OnboardingFundingAccount: sdk.AccAddress("funding_account_____").String(),
				OnboardingSummaryDigest:  types.DigestSRI("sha512", bytes.Repeat([]byte{1}, 64)),
				IssuanceFeeDiscount:      half, VerificationFeeDiscount: math.LegacyOneDec(), VuaRewardRate: &half},
			{Id: 7, SchemaId: 5, Role: tdtypes.AccreditationRole_VERIFIER, VsId: 2, Created: created, ValidatorAccreditationId: 2,
				OnboardingState: types.OnboardingState_PENDING, OnboardingLastStateChange: created,
				IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()},
		},
		NextAccreditationId: 9,
	}
	require.NoError(t, gs.Validate())
	require.NoError(t, f.keeper.InitGenesis(f.ctx, gs))

	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, &gs, got)
	require.Equal(t, [][2]uint64{{uint64(testNow.Add(time.Hour).Unix()), 2}}, f.queue(t), "the queue is rebuilt, without the pending entry")
	require.Empty(t, f.td.ids, "deposits come with their own module's genesis")
	require.Empty(t, f.cs.roots, "roots come with their own module's genesis")

	require.Equal(t, uint64(9), f.add(t, validated(3, 5, tdtypes.AccreditationRole_ISSUER, 0)), "ids continue from next_accreditation_id")
}

func TestGenesisDigestTakesTheSchemaAlgorithm(t *testing.T) {
	f := initFixture(t)
	f.cs.algorithms[5] = "sha384"
	created := testNow.Add(-time.Hour)
	entry := types.Accreditation{Id: 1, SchemaId: 5, Role: tdtypes.AccreditationRole_ISSUER, VsId: 1, Created: created,
		OnboardingState: types.OnboardingState_PENDING, OnboardingLastStateChange: created, ValidatorAccreditationId: 2,
		IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec(),
		OnboardingSummaryDigest: types.DigestSRI("sha512", bytes.Repeat([]byte{1}, 64))}
	gs := types.GenesisState{Params: types.DefaultParams(), Accreditations: []types.Accreditation{entry}, NextAccreditationId: 2}
	require.NoError(t, gs.Validate())
	require.Error(t, f.keeper.InitGenesis(f.ctx, gs), "a sha512 digest on a sha384 schema")

	gs.Accreditations[0].SchemaId = 6
	require.ErrorIs(t, f.keeper.InitGenesis(f.ctx, gs), cstypes.ErrCredentialSchemaNotFound)
}

func TestGenesisRefusesInvalidState(t *testing.T) {
	created := testNow.Add(-time.Hour)
	beforeEpoch, epochStart := time.Unix(-20, 0).UTC(), time.Unix(-10, 0).UTC()
	valid := func() types.GenesisState {
		return types.GenesisState{Params: types.DefaultParams(), NextAccreditationId: 2, Accreditations: []types.Accreditation{{
			Id: 1, SchemaId: 5, Role: tdtypes.AccreditationRole_ISSUER, VsId: 1, Created: created,
			EffectiveFrom: &created, OnboardingState: types.OnboardingState_VALIDATED, OnboardingLastStateChange: created,
			ValidatorAccreditationId: 2, IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec(),
		}}}
	}
	for _, tc := range []struct {
		name, want string
		mutate     func(*types.GenesisState)
	}{
		{"params out of range", "accreditation_max_entries_per_participation must be from 2 to 64", func(gs *types.GenesisState) {
			gs.Params = types.NewParams(0)
		}},
		{"effective_until before 1970", "must be a whole second after the Unix epoch", func(gs *types.GenesisState) {
			gs.Accreditations[0].EffectiveFrom, gs.Accreditations[0].EffectiveUntil = &beforeEpoch, &epochStart
		}},
		{"unspecified onboarding state", "invalid onboarding_state", func(gs *types.GenesisState) {
			gs.Accreditations[0].OnboardingState = types.OnboardingState_UNSPECIFIED
		}},
		{"id not below next_accreditation_id", "is not below next_accreditation_id", func(gs *types.GenesisState) {
			gs.NextAccreditationId = 0
		}},
		{"escrow without a funding account", "names its onboarding_funding_account", func(gs *types.GenesisState) {
			gs.Accreditations[0].OnboardingState, gs.Accreditations[0].OnboardingDeposit = types.OnboardingState_PENDING, 6
		}},
		{"duplicate id", "duplicate accreditation id 1", func(gs *types.GenesisState) {
			gs.Accreditations = append(gs.Accreditations, gs.Accreditations[0])
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			gs := valid()
			tc.mutate(&gs)
			require.ErrorContains(t, gs.Validate(), tc.want)
			require.ErrorContains(t, f.keeper.InitGenesis(f.ctx, gs), tc.want)
			_, err := f.keeper.GetStoredAccreditation(f.ctx, 1)
			require.ErrorIs(t, err, types.ErrAccreditationNotFound, "nothing is stored")
			require.Empty(t, f.queue(t))
			params, err := f.keeper.Params.Get(f.ctx)
			require.NoError(t, err)
			require.Equal(t, types.DefaultParams(), params)
		})
	}
}

func TestGenesisDefault(t *testing.T) {
	f := initFixture(t)
	require.Equal(t, []string{types.ModuleName}, f.auth.created, "genesis creates the escrow account")
	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, types.DefaultGenesis(), got)
}
