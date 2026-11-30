package keeper_test

import (
	"testing"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ac/keeper"
	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

const (
	obSchema    = uint64(5)
	obEcosystem = uint64(7)
)

var (
	validatorCorp = sdk.AccAddress("validator_corp______")
	applicantCorp = sdk.AccAddress("applicant_corp______")
	thirdCorp     = sdk.AccAddress("third_corp__________")
	delegate      = sdk.AccAddress("delegate____________")
	vsAccount     = sdk.AccAddress("vs_account__________")
	escrowAddr    = authtypes.NewModuleAddress(types.ModuleName)
)

// onboardingWorld: corporation 10 (service entry 1) controls ecosystem 7 and
// holds the root entry of schema 5, priced 1000uvna; corporation 20 owns entry 2
// and corporation 30 entry 3.
func onboardingWorld(t *testing.T) (*fixture, types.MsgServer, uint64) {
	t.Helper()
	f := initFixture(t)
	f.useOnboardingMocks()
	o := f.ob
	for id, addr := range map[uint64]sdk.AccAddress{10: validatorCorp, 20: applicantCorp, 30: thirdCorp} {
		o.corps[addr.String()] = id
		o.funders[id] = addr
		o.balances[addr.String()] = sdk.NewCoins(sdk.NewInt64Coin("uvna", 1e9), sdk.NewInt64Coin("uatom", 1e9))
	}
	o.controllers[obEcosystem] = 10
	o.prices["uatom"], o.prices["USD"] = 3, 5
	f.cs.schemas[obSchema] = cstypes.CredentialSchema{
		Id: obSchema, EcosystemId: obEcosystem,
		IssuerOnboardingMode:                cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS,
		VerifierOnboardingMode:              cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		HolderOnboardingMode:                cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS,
		PricingAssetType:                    cstypes.PricingAssetType_COIN,
		PricingAsset:                        "uvna",
		IssuerAccreditationValidityPeriod:   365,
		VerifierAccreditationValidityPeriod: 365,
		DigestAlgorithm:                     "sha384",
	}
	root := validated(1, obSchema, tdtypes.AccreditationRole_ECOSYSTEM, 0)
	root.ValidationFees = 1000
	return f, keeper.NewMsgServerImpl(f.keeper), f.add(t, root)
}

func startMsg(validatorID uint64) *types.MsgStartOnboarding {
	return &types.MsgStartOnboarding{
		Corporation: applicantCorp.String(), Signer: applicantCorp.String(),
		Role: tdtypes.AccreditationRole_ISSUER, ValidatorAccreditationId: validatorID, VsId: 2,
	}
}

func validateMsg(id uint64) *types.MsgValidateOnboarding {
	return &types.MsgValidateOnboarding{
		Corporation: validatorCorp.String(), Signer: validatorCorp.String(), Id: id,
		IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec(),
	}
}

func lastEvent(ctx sdk.Context, typ string) map[string]string {
	var out map[string]string
	for _, e := range ctx.EventManager().Events() {
		if e.Type == typ {
			out = map[string]string{}
			for _, a := range e.Attributes {
				out[a.Key] = a.Value
			}
		}
	}
	return out
}

func TestStartOnboarding(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	resp, err := ms.StartOnboarding(f.ctx, startMsg(rootID))
	require.NoError(t, err)

	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 1200)), f.ob.balance(escrowAddr))
	r, err := f.keeper.GetAccreditation(f.ctx, resp.Id)
	require.NoError(t, err)
	require.Equal(t, types.AccreditationRecord{
		SchemaId: obSchema, Role: tdtypes.AccreditationRole_ISSUER, VsId: 2, Created: testNow.Unix(),
		ValidatorAccreditationId: rootID, OnboardingState: types.OnboardingState_PENDING,
		OnboardingLastStateChange: testNow.Unix(), OnboardingFees: 1000, OnboardingDeposit: 200,
		OnboardingFundingAccount: applicantCorp,
	}, r)
	require.Equal(t, []uint64{resp.Id}, f.td.ids[r.Participation()])
	require.Empty(t, f.ob.consumed)
	ev := lastEvent(f.ctx, types.EventTypeStartOnboarding)
	require.Equal(t, "1000uvna", ev[types.AttributeKeyOnboardingFees])
	require.Equal(t, "200uvna", ev[types.AttributeKeyOnboardingDeposit])
	require.Equal(t, applicantCorp.String(), ev[types.AttributeKeyOnboardingFundingAccount])
	require.Equal(t, "2", ev["vs_id"])
	require.Contains(t, ev, "msg")
}

func TestStartOnboarding_DelegateConsumesTheEscrow(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	f.ob.delegates[delegate.String()+detypes.MsgType_MSG_TYPE_START_ONBOARDING.String()] = true
	msg := startMsg(rootID)
	msg.Signer = delegate.String()
	_, err := ms.StartOnboarding(f.ctx, msg)
	require.NoError(t, err)
	require.Equal(t, []sdk.Coins{sdk.NewCoins(sdk.NewInt64Coin("uvna", 1200))}, f.ob.consumed)
	require.NotContains(t, lastEvent(f.ctx, types.EventTypeStartOnboarding), "msg")
}

func TestStartOnboarding_Pricing(t *testing.T) {
	tests := []struct {
		name          string
		assetType     cstypes.PricingAssetType
		asset         string
		fees, deposit uint64
		escrow        sdk.Coins
	}{
		// 1000uatom: 200 deposit-bound, 800 to the validator; 3000uvna × 0.2 × 2 escrowed.
		{"another coin", cstypes.PricingAssetType_COIN, "uatom", 800, 1200,
			sdk.NewCoins(sdk.NewInt64Coin("uatom", 800), sdk.NewInt64Coin("uvna", 1200))},
		// 1000 cents settled off-chain; 5000uvna × 0.2 × 2 escrowed.
		{"fiat", cstypes.PricingAssetType_FIAT, "USD", 0, 2000, sdk.NewCoins(sdk.NewInt64Coin("uvna", 2000))},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, rootID := onboardingWorld(t)
			cs := f.cs.schemas[obSchema]
			cs.PricingAssetType, cs.PricingAsset = tc.assetType, tc.asset
			f.cs.schemas[obSchema] = cs
			resp, err := ms.StartOnboarding(f.ctx, startMsg(rootID))
			require.NoError(t, err)
			r, err := f.keeper.GetAccreditation(f.ctx, resp.Id)
			require.NoError(t, err)
			require.Equal(t, tc.fees, r.OnboardingFees)
			require.Equal(t, tc.deposit, r.OnboardingDeposit)
			require.Equal(t, tc.escrow, f.ob.balance(escrowAddr))
		})
	}
}

func TestStartOnboarding_Refused(t *testing.T) {
	tests := []struct {
		name  string
		setup func(f *fixture, msg *types.MsgStartOnboarding)
		err   error
	}{
		{"unknown validator", func(_ *fixture, m *types.MsgStartOnboarding) { m.ValidatorAccreditationId = 99 }, types.ErrAccreditationNotFound},
		{"validator participation barred", func(f *fixture, _ *types.MsgStartOnboarding) {
			f.td.barredP[tdtypes.Participation{VsId: 1, SchemaId: obSchema, Role: tdtypes.AccreditationRole_ECOSYSTEM}] = true
		}, types.ErrAccreditationNotActive},
		{"validator corporation barred in the ecosystem", func(f *fixture, _ *types.MsgStartOnboarding) {
			f.ob.controllers[obEcosystem] = 30
			f.td.ecosystemBars[[2]uint64{obEcosystem, 10}] = true
		}, tdtypes.ErrEcosystemBarred},
		{"verifier under the root in grantor mode", func(_ *fixture, m *types.MsgStartOnboarding) {
			m.Role = tdtypes.AccreditationRole_VERIFIER
		}, types.ErrRoleMode},
		{"holder under the root", func(_ *fixture, m *types.MsgStartOnboarding) { m.Role = tdtypes.AccreditationRole_HOLDER }, types.ErrRoleMode},
		{"service entry of another corporation", func(_ *fixture, m *types.MsgStartOnboarding) { m.VsId = 3 }, types.ErrNotOwner},
		{"reward rate over the global rate", func(_ *fixture, m *types.MsgStartOnboarding) {
			r := math.LegacyMustNewDecFromStr("0.11")
			m.VuaRewardRate = &r
		}, types.ErrInvalidOnboarding},
		{"framework not accepted", func(f *fixture, _ *types.MsgStartOnboarding) {
			f.ob.notAccepted[[2]uint64{obEcosystem, 20}] = true
		}, gftypes.ErrGFNotAccepted},
		{"applicant barred in the ecosystem", func(f *fixture, _ *types.MsgStartOnboarding) {
			f.td.ecosystemBars[[2]uint64{obEcosystem, 20}] = true
		}, tdtypes.ErrEcosystemBarred},
		{"applicant corporation barred", func(f *fixture, _ *types.MsgStartOnboarding) { f.td.barredCo[20] = true }, types.ErrBarred},
		{"participation barred", func(f *fixture, _ *types.MsgStartOnboarding) {
			f.td.barredP[tdtypes.Participation{VsId: 2, SchemaId: obSchema, Role: tdtypes.AccreditationRole_ISSUER}] = true
		}, types.ErrBarred},
		{"delegate without authorization", func(_ *fixture, m *types.MsgStartOnboarding) { m.Signer = delegate.String() }, errUnauthorized},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, rootID := onboardingWorld(t)
			msg := startMsg(rootID)
			tc.setup(f, msg)
			_, err := ms.StartOnboarding(f.ctx, msg)
			require.ErrorIs(t, err, tc.err)
			require.True(t, f.ob.balance(escrowAddr).IsZero())
		})
	}
}

func TestStartOnboarding_ControllerIsNotBarred(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	f.td.ecosystemBars[[2]uint64{obEcosystem, 10}] = true
	_, err := ms.StartOnboarding(f.ctx, startMsg(rootID))
	require.NoError(t, err)
}

func TestStartOnboarding_Overlap(t *testing.T) {
	issuer := tdtypes.Participation{VsId: 2, SchemaId: obSchema, Role: tdtypes.AccreditationRole_ISSUER}
	entry := func(validatorID uint64, state types.OnboardingState, until int64) types.AccreditationRecord {
		r := validated(issuer.VsId, issuer.SchemaId, issuer.Role, until)
		r.ValidatorAccreditationId, r.OnboardingState = validatorID, state
		return r
	}
	tests := []struct {
		name    string
		entries func(rootID uint64) []types.AccreditationRecord
		ok      bool
	}{
		{"pending under the validator", func(id uint64) []types.AccreditationRecord {
			return []types.AccreditationRecord{entry(id, types.OnboardingState_PENDING, 0)}
		}, false},
		{"never-ending entry under the validator", func(id uint64) []types.AccreditationRecord {
			return []types.AccreditationRecord{entry(id, types.OnboardingState_VALIDATED, 0)}
		}, false},
		{"current entry and its successor under the validator", func(id uint64) []types.AccreditationRecord {
			return []types.AccreditationRecord{
				entry(id, types.OnboardingState_VALIDATED, unixAt(time.Hour)),
				entry(id, types.OnboardingState_VALIDATED, unixAt(48*time.Hour)),
			}
		}, false},
		{"an expired entry does not count", func(id uint64) []types.AccreditationRecord {
			return []types.AccreditationRecord{
				entry(id, types.OnboardingState_VALIDATED, unixAt(time.Hour)),
				entry(id, types.OnboardingState_VALIDATED, unixAt(-time.Minute)),
			}
		}, true},
		{"participation full", func(uint64) []types.AccreditationRecord {
			var out []types.AccreditationRecord
			for v := uint64(100); v < 108; v++ {
				out = append(out, entry(v, types.OnboardingState_VALIDATED, unixAt(time.Hour)))
			}
			return out
		}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, rootID := onboardingWorld(t)
			for _, r := range tc.entries(rootID) {
				f.add(t, r)
			}
			_, err := ms.StartOnboarding(f.ctx, startMsg(rootID))
			if tc.ok {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, types.ErrOnboardingOverlap)
			}
		})
	}
}

func TestRenewOnboarding(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	r := validated(2, obSchema, tdtypes.AccreditationRole_ISSUER, unixAt(time.Hour))
	r.ValidatorAccreditationId = rootID
	id := f.add(t, r)
	require.Len(t, f.queue(t), 1)

	_, err := ms.RenewOnboarding(f.ctx, &types.MsgRenewOnboarding{Corporation: applicantCorp.String(), Signer: applicantCorp.String(), Id: id})
	require.NoError(t, err)
	got, err := f.keeper.GetAccreditation(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, types.OnboardingState_PENDING, got.OnboardingState)
	require.Equal(t, uint64(1000), got.OnboardingFees)
	require.Equal(t, uint64(200), got.OnboardingDeposit)
	require.Equal(t, []byte(applicantCorp), got.OnboardingFundingAccount)
	require.Empty(t, f.queue(t))
	active, err := f.keeper.IsActive(f.ctx, &got, testNow)
	require.NoError(t, err)
	require.True(t, active)
	require.Equal(t, "200uvna", lastEvent(f.ctx, types.EventTypeRenewOnboarding)[types.AttributeKeyOnboardingDeposit])
}

func TestRenewOnboarding_DelegateConsumesTheEscrow(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	r := validated(2, obSchema, tdtypes.AccreditationRole_ISSUER, unixAt(time.Hour))
	r.ValidatorAccreditationId = rootID
	id := f.add(t, r)
	f.ob.delegates[delegate.String()+detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING.String()] = true
	_, err := ms.RenewOnboarding(f.ctx, &types.MsgRenewOnboarding{Corporation: applicantCorp.String(), Signer: delegate.String(), Id: id})
	require.NoError(t, err)
	require.Equal(t, []sdk.Coins{sdk.NewCoins(sdk.NewInt64Coin("uvna", 1200))}, f.ob.consumed)
}

func TestRenewOnboarding_ValidatorBarredInTheEcosystem(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	r := validated(2, obSchema, tdtypes.AccreditationRole_ISSUER, unixAt(time.Hour))
	r.ValidatorAccreditationId = rootID
	id := f.add(t, r)
	f.ob.controllers[obEcosystem] = 30
	f.td.ecosystemBars[[2]uint64{obEcosystem, 10}] = true
	_, err := ms.RenewOnboarding(f.ctx, &types.MsgRenewOnboarding{Corporation: applicantCorp.String(), Signer: applicantCorp.String(), Id: id})
	require.ErrorIs(t, err, tdtypes.ErrEcosystemBarred)
	require.True(t, f.ob.balance(escrowAddr).IsZero())
}

func TestRenewOnboarding_Refused(t *testing.T) {
	tests := []struct {
		name  string
		entry func(rootID uint64) types.AccreditationRecord
		corp  sdk.AccAddress
		err   error
	}{
		{"pending", func(id uint64) types.AccreditationRecord {
			r := validated(2, obSchema, tdtypes.AccreditationRole_ISSUER, 0)
			r.ValidatorAccreditationId, r.OnboardingState = id, types.OnboardingState_PENDING
			return r
		}, applicantCorp, types.ErrOnboardingState},
		{"entry of another corporation", func(id uint64) types.AccreditationRecord {
			r := validated(2, obSchema, tdtypes.AccreditationRole_ISSUER, 0)
			r.ValidatorAccreditationId = id
			return r
		}, thirdCorp, types.ErrNotOwner},
		{"window ended", func(id uint64) types.AccreditationRecord {
			r := validated(2, obSchema, tdtypes.AccreditationRole_ISSUER, unixAt(-time.Minute))
			r.ValidatorAccreditationId = id
			return r
		}, applicantCorp, types.ErrOnboardingState},
		{"root entry", func(uint64) types.AccreditationRecord {
			return validated(2, obSchema, tdtypes.AccreditationRole_ECOSYSTEM, 0)
		}, applicantCorp, types.ErrAccreditationNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, rootID := onboardingWorld(t)
			id := f.add(t, tc.entry(rootID))
			_, err := ms.RenewOnboarding(f.ctx, &types.MsgRenewOnboarding{Corporation: tc.corp.String(), Signer: tc.corp.String(), Id: id})
			require.ErrorIs(t, err, tc.err)
		})
	}
}

func TestValidateOnboarding(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	resp, err := ms.StartOnboarding(f.ctx, startMsg(rootID))
	require.NoError(t, err)
	before := f.ob.balance(validatorCorp)

	msg := validateMsg(resp.Id)
	msg.ValidationFees, msg.IssuanceFees, msg.VerificationFees = 1, 2, 3
	msg.IssuanceFeeDiscount = math.LegacyMustNewDecFromStr("0.5")
	_, err = ms.ValidateOnboarding(f.ctx, msg)
	require.NoError(t, err)

	// 1000 escrowed fees: 200 deposit-bound, 800 to the validator.
	require.True(t, f.ob.balance(escrowAddr).Sub(sdk.NewCoins(sdk.NewInt64Coin("uvna", 400))...).IsZero())
	require.Equal(t, before.Add(sdk.NewInt64Coin("uvna", 800)), f.ob.balance(validatorCorp))
	require.Equal(t, []mint{
		{tdtypes.Participation{VsId: 1, SchemaId: obSchema, Role: tdtypes.AccreditationRole_ECOSYSTEM}, escrowAddr, math.NewInt(200)},
		{tdtypes.Participation{VsId: 2, SchemaId: obSchema, Role: tdtypes.AccreditationRole_ISSUER}, escrowAddr, math.NewInt(200)},
	}, f.td.mints)
	r, err := f.keeper.GetAccreditation(f.ctx, resp.Id)
	require.NoError(t, err)
	until := testNow.Add(365 * 24 * time.Hour).Unix()
	require.Equal(t, types.OnboardingState_VALIDATED, r.OnboardingState)
	require.Equal(t, testNow.Unix(), r.EffectiveFrom)
	require.Equal(t, until, r.EffectiveUntil)
	require.Equal(t, until, r.OnboardingExp)
	require.Equal(t, [3]uint64{1, 2, 3}, [3]uint64{r.ValidationFees, r.IssuanceFees, r.VerificationFees})
	require.Equal(t, math.LegacyMustNewDecFromStr("0.5"), types.RateDec(r.IssuanceFeeDiscount))
	require.Zero(t, r.OnboardingFees+r.OnboardingDeposit)
	require.Empty(t, r.OnboardingFundingAccount)
	require.Equal(t, [][2]uint64{{uint64(until), resp.Id}}, f.queue(t))
	ev := lastEvent(f.ctx, types.EventTypeValidateOnboarding)
	require.Equal(t, "800uvna", ev[types.AttributeKeyValidatorFees])
	require.Equal(t, "200uvna", ev[types.AttributeKeyValidatorDeposit])
	require.Equal(t, "200uvna", ev[types.AttributeKeyApplicantDeposit])
}

func TestValidateOnboarding_Settlement(t *testing.T) {
	tests := []struct {
		name                   string
		assetType              cstypes.PricingAssetType
		asset                  string
		toValidator            sdk.Coins
		validatorD, applicantD int64
	}{
		{"another coin", cstypes.PricingAssetType_COIN, "uatom", sdk.NewCoins(sdk.NewInt64Coin("uatom", 800)), 600, 600},
		{"fiat", cstypes.PricingAssetType_FIAT, "USD", nil, 1000, 1000},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, rootID := onboardingWorld(t)
			cs := f.cs.schemas[obSchema]
			cs.PricingAssetType, cs.PricingAsset = tc.assetType, tc.asset
			f.cs.schemas[obSchema] = cs
			resp, err := ms.StartOnboarding(f.ctx, startMsg(rootID))
			require.NoError(t, err)
			before := f.ob.balance(validatorCorp)
			_, err = ms.ValidateOnboarding(f.ctx, validateMsg(resp.Id))
			require.NoError(t, err)
			require.Equal(t, before.Add(tc.toValidator...), f.ob.balance(validatorCorp))
			require.Len(t, f.td.mints, 2)
			require.Equal(t, math.NewInt(tc.validatorD), f.td.mints[0].amount)
			require.Equal(t, math.NewInt(tc.applicantD), f.td.mints[1].amount)
		})
	}
}

// Under native pricing the validator's deposit-bound portion of 999uvna at rate
// 0.2 rounds down to 199.
func TestValidateOnboarding_NativeRounding(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	root, err := f.keeper.GetAccreditation(f.ctx, rootID)
	require.NoError(t, err)
	root.ValidationFees = 999
	require.NoError(t, f.keeper.SetAccreditation(f.ctx, rootID, root))
	resp, err := ms.StartOnboarding(f.ctx, startMsg(rootID))
	require.NoError(t, err)
	before := f.ob.balance(validatorCorp)
	_, err = ms.ValidateOnboarding(f.ctx, validateMsg(resp.Id))
	require.NoError(t, err)
	require.Equal(t, before.Add(sdk.NewInt64Coin("uvna", 800)), f.ob.balance(validatorCorp))
	require.Equal(t, math.NewInt(199), f.td.mints[0].amount)
	require.Equal(t, math.NewInt(199), f.td.mints[1].amount)
}

func TestValidateOnboarding_GrantorCapsTheIssuerDiscount(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	cs := f.cs.schemas[obSchema]
	cs.IssuerOnboardingMode = cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS
	f.cs.schemas[obSchema] = cs
	grantor := validated(1, obSchema, tdtypes.AccreditationRole_ISSUER_GRANTOR, 0)
	grantor.ValidatorAccreditationId = rootID
	limit, err := types.RateValue(math.LegacyMustNewDecFromStr("0.3"))
	require.NoError(t, err)
	grantor.IssuanceFeeDiscount = limit
	resp, err := ms.StartOnboarding(f.ctx, startMsg(f.add(t, grantor)))
	require.NoError(t, err)

	msg := validateMsg(resp.Id)
	msg.IssuanceFeeDiscount = math.LegacyMustNewDecFromStr("0.4")
	_, err = ms.ValidateOnboarding(f.ctx, msg)
	require.ErrorIs(t, err, types.ErrInvalidOnboarding)
	msg.IssuanceFeeDiscount = math.LegacyMustNewDecFromStr("0.3")
	_, err = ms.ValidateOnboarding(f.ctx, msg)
	require.NoError(t, err)
}

func TestValidateOnboarding_Renewal(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	r := validated(2, obSchema, tdtypes.AccreditationRole_ISSUER, unixAt(time.Hour))
	r.ValidatorAccreditationId, r.OnboardingExp, r.IssuanceFees = rootID, unixAt(time.Hour), 7
	id := f.add(t, r)
	_, err := ms.RenewOnboarding(f.ctx, &types.MsgRenewOnboarding{Corporation: applicantCorp.String(), Signer: applicantCorp.String(), Id: id})
	require.NoError(t, err)

	msg := validateMsg(id)
	_, err = ms.ValidateOnboarding(f.ctx, msg)
	require.ErrorIs(t, err, types.ErrInvalidOnboarding)
	msg.IssuanceFees = 7
	msg.IssuanceFeeDiscount = math.LegacyMustNewDecFromStr("0.5")
	_, err = ms.ValidateOnboarding(f.ctx, msg)
	require.ErrorIs(t, err, types.ErrInvalidOnboarding)
	msg.IssuanceFeeDiscount = math.LegacyZeroDec()
	early := testNow.Add(30 * time.Minute)
	msg.EffectiveUntil = &early
	_, err = ms.ValidateOnboarding(f.ctx, msg)
	require.ErrorIs(t, err, types.ErrInvalidEffectiveUntil)
	msg.EffectiveUntil = nil
	_, err = ms.ValidateOnboarding(f.ctx, msg)
	require.NoError(t, err)

	got, err := f.keeper.GetAccreditation(f.ctx, id)
	require.NoError(t, err)
	exp := unixAt(time.Hour) + 365*24*3600
	require.Equal(t, exp, got.OnboardingExp)
	require.Equal(t, exp, got.EffectiveUntil)
	require.Equal(t, r.EffectiveFrom, got.EffectiveFrom)
}

func TestValidateOnboarding_Refused(t *testing.T) {
	tests := []struct {
		name  string
		setup func(f *fixture, msg *types.MsgValidateOnboarding)
		err   error
	}{
		{"effective_until in the past", func(_ *fixture, m *types.MsgValidateOnboarding) {
			p := testNow.Add(-time.Second)
			m.EffectiveUntil = &p
		}, types.ErrInvalidEffectiveUntil},
		{"effective_until beyond the onboarding expiration", func(_ *fixture, m *types.MsgValidateOnboarding) {
			p := testNow.Add(366 * 24 * time.Hour)
			m.EffectiveUntil = &p
		}, types.ErrInvalidEffectiveUntil},
		{"digest of another algorithm", func(_ *fixture, m *types.MsgValidateOnboarding) {
			m.OnboardingSummaryDigest = types.DigestSRI("sha512", make([]byte, 64))
		}, types.ErrInvalidOnboarding},
		{"verification discount on an issuer", func(_ *fixture, m *types.MsgValidateOnboarding) {
			m.VerificationFeeDiscount = math.LegacyMustNewDecFromStr("0.1")
		}, types.ErrInvalidOnboarding},
		{"signer of another corporation", func(_ *fixture, m *types.MsgValidateOnboarding) {
			m.Corporation, m.Signer = thirdCorp.String(), thirdCorp.String()
		}, types.ErrNotOwner},
		{"applicant barred", func(f *fixture, _ *types.MsgValidateOnboarding) { f.td.barredCo[20] = true }, types.ErrBarred},
		{"applicant barred in the ecosystem", func(f *fixture, _ *types.MsgValidateOnboarding) {
			f.td.ecosystemBars[[2]uint64{obEcosystem, 20}] = true
		}, tdtypes.ErrEcosystemBarred},
		{"delegate without authorization", func(_ *fixture, m *types.MsgValidateOnboarding) { m.Signer = delegate.String() }, errUnauthorized},
		{"sibling effective under the validator", func(f *fixture, _ *types.MsgValidateOnboarding) {
			r := validated(2, obSchema, tdtypes.AccreditationRole_ISSUER, unixAt(time.Hour))
			r.ValidatorAccreditationId = 1
			f.add(t, r)
		}, types.ErrOnboardingOverlap},
		{"sibling starting within the written window", func(f *fixture, _ *types.MsgValidateOnboarding) {
			r := validated(2, obSchema, tdtypes.AccreditationRole_ISSUER, unixAt(48*time.Hour))
			r.ValidatorAccreditationId, r.EffectiveFrom = 1, unixAt(24*time.Hour)
			f.add(t, r)
		}, types.ErrOnboardingOverlap},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, rootID := onboardingWorld(t)
			resp, err := ms.StartOnboarding(f.ctx, startMsg(rootID))
			require.NoError(t, err)
			msg := validateMsg(resp.Id)
			tc.setup(f, msg)
			_, err = ms.ValidateOnboarding(f.ctx, msg)
			require.ErrorIs(t, err, tc.err)
			require.Empty(t, f.td.mints)
		})
	}
}

func TestValidateOnboarding_NotPending(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	resp, err := ms.StartOnboarding(f.ctx, startMsg(rootID))
	require.NoError(t, err)
	_, err = ms.ValidateOnboarding(f.ctx, validateMsg(resp.Id))
	require.NoError(t, err)
	_, err = ms.ValidateOnboarding(f.ctx, validateMsg(resp.Id))
	require.ErrorIs(t, err, types.ErrOnboardingState)
}

func TestValidateOnboarding_VSAccountOfTheValidator(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	f.ob.vsAccounts[1] = vstypes.VerifiableService{VsAccount: vsAccount.String(), MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING}}
	resp, err := ms.StartOnboarding(f.ctx, startMsg(rootID))
	require.NoError(t, err)
	msg := validateMsg(resp.Id)
	msg.Signer = vsAccount.String()
	_, err = ms.ValidateOnboarding(f.ctx, msg)
	require.NoError(t, err)
	require.Equal(t, []detypes.AccreditationView{{Id: rootID, Active: true}}, f.ob.vsChecks)
}

func TestWithdrawOnboardingRequest(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	f.ob.notAccepted[[2]uint64{obEcosystem, 20}] = true
	f.td.ecosystemBars[[2]uint64{obEcosystem, 20}] = true
	resp, err := ms.StartOnboarding(f.ctx, startMsg(rootID))
	require.ErrorIs(t, err, gftypes.ErrGFNotAccepted)
	delete(f.ob.notAccepted, [2]uint64{obEcosystem, 20})
	delete(f.td.ecosystemBars, [2]uint64{obEcosystem, 20})
	resp, err = ms.StartOnboarding(f.ctx, startMsg(rootID))
	require.NoError(t, err)
	funds := f.ob.balance(applicantCorp)

	// Neither the framework nor the bar holds a withdrawal back.
	f.ob.notAccepted[[2]uint64{obEcosystem, 20}] = true
	f.td.ecosystemBars[[2]uint64{obEcosystem, 20}] = true
	_, err = ms.WithdrawOnboardingRequest(f.ctx, &types.MsgWithdrawOnboardingRequest{Corporation: applicantCorp.String(), Signer: applicantCorp.String(), Id: resp.Id})
	require.NoError(t, err)
	require.Equal(t, funds.Add(sdk.NewInt64Coin("uvna", 1200)), f.ob.balance(applicantCorp))
	require.True(t, f.ob.balance(escrowAddr).IsZero())
	_, err = f.keeper.GetAccreditation(f.ctx, resp.Id)
	require.ErrorIs(t, err, types.ErrAccreditationNotFound)
	require.Empty(t, f.td.ids[tdtypes.Participation{VsId: 2, SchemaId: obSchema, Role: tdtypes.AccreditationRole_ISSUER}])
	ev := lastEvent(f.ctx, types.EventTypeWithdrawOnboardingRequest)
	require.Equal(t, types.OutcomeDeleted, ev[types.AttributeKeyOutcome])
	require.Equal(t, "1000uvna", ev[types.AttributeKeyOnboardingFees])
	require.Equal(t, "200uvna", ev[types.AttributeKeyOnboardingDeposit])
}

func TestWithdrawOnboardingRequest_OtherCoin(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	cs := f.cs.schemas[obSchema]
	cs.PricingAssetType, cs.PricingAsset = cstypes.PricingAssetType_COIN, "uatom"
	f.cs.schemas[obSchema] = cs
	resp, err := ms.StartOnboarding(f.ctx, startMsg(rootID))
	require.NoError(t, err)
	funds := f.ob.balance(applicantCorp)
	_, err = ms.WithdrawOnboardingRequest(f.ctx, &types.MsgWithdrawOnboardingRequest{Corporation: applicantCorp.String(), Signer: applicantCorp.String(), Id: resp.Id})
	require.NoError(t, err)
	require.Equal(t, funds.Add(sdk.NewInt64Coin("uatom", 800), sdk.NewInt64Coin("uvna", 1200)), f.ob.balance(applicantCorp))
	require.True(t, f.ob.balance(escrowAddr).IsZero())
	require.Equal(t, "800uatom", lastEvent(f.ctx, types.EventTypeWithdrawOnboardingRequest)[types.AttributeKeyOnboardingFees])
}

func TestWithdrawOnboardingRequest_Renewal(t *testing.T) {
	for _, tc := range []struct {
		name    string
		until   time.Duration
		outcome string
	}{
		{"window still open", time.Hour, types.OutcomeValidated},
		{"window ended meanwhile", 0, types.OutcomeDeleted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, rootID := onboardingWorld(t)
			r := validated(2, obSchema, tdtypes.AccreditationRole_ISSUER, unixAt(time.Hour))
			r.ValidatorAccreditationId = rootID
			id := f.add(t, r)
			_, err := ms.RenewOnboarding(f.ctx, &types.MsgRenewOnboarding{Corporation: applicantCorp.String(), Signer: applicantCorp.String(), Id: id})
			require.NoError(t, err)
			got, err := f.keeper.GetAccreditation(f.ctx, id)
			require.NoError(t, err)
			got.EffectiveUntil = unixAt(tc.until)
			require.NoError(t, f.keeper.SetAccreditation(f.ctx, id, got))

			_, err = ms.WithdrawOnboardingRequest(f.ctx, &types.MsgWithdrawOnboardingRequest{Corporation: applicantCorp.String(), Signer: applicantCorp.String(), Id: id})
			require.NoError(t, err)
			require.Equal(t, tc.outcome, lastEvent(f.ctx, types.EventTypeWithdrawOnboardingRequest)[types.AttributeKeyOutcome])
			got, err = f.keeper.GetAccreditation(f.ctx, id)
			if tc.outcome == types.OutcomeDeleted {
				require.ErrorIs(t, err, types.ErrAccreditationNotFound)
				return
			}
			require.NoError(t, err)
			require.Equal(t, types.OnboardingState_VALIDATED, got.OnboardingState)
			require.Equal(t, [][2]uint64{{uint64(unixAt(tc.until)), id}}, f.queue(t))
		})
	}
}

func TestWithdrawOnboardingRequest_Refused(t *testing.T) {
	f, ms, rootID := onboardingWorld(t)
	resp, err := ms.StartOnboarding(f.ctx, startMsg(rootID))
	require.NoError(t, err)
	_, err = ms.WithdrawOnboardingRequest(f.ctx, &types.MsgWithdrawOnboardingRequest{Corporation: thirdCorp.String(), Signer: thirdCorp.String(), Id: resp.Id})
	require.ErrorIs(t, err, types.ErrNotOwner)
	_, err = ms.ValidateOnboarding(f.ctx, validateMsg(resp.Id))
	require.NoError(t, err)
	_, err = ms.WithdrawOnboardingRequest(f.ctx, &types.MsgWithdrawOnboardingRequest{Corporation: applicantCorp.String(), Signer: applicantCorp.String(), Id: resp.Id})
	require.ErrorIs(t, err, types.ErrOnboardingState)
}
