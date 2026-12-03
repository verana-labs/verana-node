package types_test

import (
	"bytes"
	"testing"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ac/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func TestGenesisState_Validate(t *testing.T) {
	require.NoError(t, types.DefaultGenesis().Validate())

	created := time.Unix(1000, 0).UTC()
	from, until := created.Add(time.Hour), created.Add(2*time.Hour)
	entry := func(mut func(*types.Accreditation)) types.Accreditation {
		a := types.Accreditation{
			Id: 4, SchemaId: 5, Role: tdtypes.AccreditationRole_ISSUER, VsId: 2, Created: created,
			EffectiveFrom: &from, EffectiveUntil: &until, OnboardingState: types.OnboardingState_VALIDATED,
			OnboardingLastStateChange: created, ValidatorAccreditationId: 3,
			IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec(),
		}
		if mut != nil {
			mut(&a)
		}
		return a
	}
	gs := func(next uint64, as ...types.Accreditation) types.GenesisState {
		return types.GenesisState{Params: types.DefaultParams(), Accreditations: as, NextAccreditationId: next}
	}
	halfSecond, tooLarge := created.Add(time.Second/2), math.LegacyMustNewDecFromStr("1.000000000000000001")

	testCases := []struct {
		name  string
		gs    types.GenesisState
		valid bool
		is    error
	}{
		{name: "valid", gs: gs(6, entry(nil), entry(func(a *types.Accreditation) { a.Id = 5 })), valid: true},
		{name: "pending, never validated", gs: gs(5, entry(func(a *types.Accreditation) {
			a.OnboardingState, a.EffectiveFrom, a.EffectiveUntil = types.OnboardingState_PENDING, nil, nil
		})), valid: true},
		{name: "pending renewal with nothing escrowed", gs: gs(5, entry(func(a *types.Accreditation) {
			a.OnboardingState = types.OnboardingState_PENDING
		})), valid: true},
		{name: "root entry", gs: gs(5, entry(func(a *types.Accreditation) {
			a.Role, a.ValidatorAccreditationId = tdtypes.AccreditationRole_ECOSYSTEM, 0
		})), valid: true},
		{name: "full pending entry", gs: gs(5, entry(func(a *types.Accreditation) {
			one := math.LegacyOneDec()
			a.OnboardingState, a.OnboardingFees, a.OnboardingDeposit = types.OnboardingState_PENDING, 5, 6
			a.OnboardingFundingAccount = sdk.AccAddress("funding_account_____").String()
			a.OnboardingSummaryDigest = types.DigestSRI("sha384", bytes.Repeat([]byte{1}, 48))
			a.IssuanceFeeDiscount, a.VuaRewardRate = one, &one
		})), valid: true},
		{name: "invalid params", gs: types.GenesisState{Params: types.NewParams(1), NextAccreditationId: 1}},
		{name: "duplicate id", gs: gs(5, entry(nil), entry(nil))},
		{name: "id not below next", gs: gs(1, entry(nil))},
		{name: "id zero", gs: gs(5, entry(func(a *types.Accreditation) { a.Id = 0 }))},
		{name: "schema_id zero", gs: gs(5, entry(func(a *types.Accreditation) { a.SchemaId = 0 }))},
		{name: "vs_id zero", gs: gs(5, entry(func(a *types.Accreditation) { a.VsId = 0 }))},
		{name: "role unspecified", gs: gs(5, entry(func(a *types.Accreditation) { a.Role = tdtypes.AccreditationRole_UNSPECIFIED }))},
		{name: "state unspecified", gs: gs(5, entry(func(a *types.Accreditation) { a.OnboardingState = types.OnboardingState_UNSPECIFIED }))},
		{name: "validated without effective_from", gs: gs(5, entry(func(a *types.Accreditation) { a.EffectiveFrom = nil }))},
		{name: "effective_until not after effective_from", gs: gs(5, entry(func(a *types.Accreditation) { a.EffectiveUntil = &from }))},
		{name: "root with a validator", gs: gs(5, entry(func(a *types.Accreditation) { a.Role = tdtypes.AccreditationRole_ECOSYSTEM }))},
		{name: "validator not before the entry", gs: gs(5, entry(func(a *types.Accreditation) { a.ValidatorAccreditationId = 4 }))},
		{name: "non-root without a validator", gs: gs(5, entry(func(a *types.Accreditation) { a.ValidatorAccreditationId = 0 }))},
		{name: "pending root", gs: gs(5, entry(func(a *types.Accreditation) {
			a.Role, a.ValidatorAccreditationId, a.OnboardingState = tdtypes.AccreditationRole_ECOSYSTEM, 0, types.OnboardingState_PENDING
		}))},
		{name: "validated with onboarding fees", gs: gs(5, entry(func(a *types.Accreditation) { a.OnboardingFees = 1 }))},
		{name: "validated with an onboarding deposit", gs: gs(5, entry(func(a *types.Accreditation) { a.OnboardingDeposit = 1 }))},
		{name: "validated with a funding account", gs: gs(5, entry(func(a *types.Accreditation) {
			a.OnboardingFundingAccount = sdk.AccAddress("funding_account_____").String()
		}))},
		{name: "pending fees without a funding account", is: types.ErrInvalidAccreditation, gs: gs(5, entry(func(a *types.Accreditation) {
			a.OnboardingState, a.OnboardingFees = types.OnboardingState_PENDING, 5
		}))},
		{name: "pending deposit without a funding account", is: types.ErrInvalidAccreditation, gs: gs(5, entry(func(a *types.Accreditation) {
			a.OnboardingState, a.OnboardingDeposit = types.OnboardingState_PENDING, 6
		}))},
		{name: "effective_until without effective_from", gs: gs(5, entry(func(a *types.Accreditation) {
			a.OnboardingState, a.EffectiveFrom = types.OnboardingState_PENDING, nil
		}))},
		{name: "created unset", gs: gs(5, entry(func(a *types.Accreditation) { a.Created = time.Time{} }))},
		{name: "time before the epoch", gs: gs(5, entry(func(a *types.Accreditation) { a.OnboardingExp = ptr(time.Unix(-1, 0).UTC()) }))},
		{name: "fractional second", gs: gs(5, entry(func(a *types.Accreditation) { a.OnboardingLastStateChange = halfSecond }))},
		{name: "discount above one", gs: gs(5, entry(func(a *types.Accreditation) { a.VerificationFeeDiscount = tooLarge }))},
		{name: "negative reward rate", gs: gs(5, entry(func(a *types.Accreditation) { a.VuaRewardRate = ptr(math.LegacyNewDec(-1)) }))},
		{name: "invalid funding account", gs: gs(5, entry(func(a *types.Accreditation) {
			a.OnboardingState, a.OnboardingFundingAccount = types.OnboardingState_PENDING, "verana1invalid"
		}))},
		{name: "digest of the wrong size", gs: gs(5, entry(func(a *types.Accreditation) {
			a.OnboardingSummaryDigest = types.DigestSRI("sha512", bytes.Repeat([]byte{1}, 48))
		}))},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.gs.Validate()
			if tc.valid {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			if tc.is != nil {
				require.ErrorIs(t, err, tc.is)
			}
		})
	}
}

func ptr[T any](v T) *T { return &v }
