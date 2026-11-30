package keeper

import (
	"context"
	"errors"
	"time"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/gogoproto/proto"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

const day = int64(24 * time.Hour / time.Second)

// authorize resolves the corporation of a delegable message: the group path, or
// a delegate authorized for msgType ([AUTHZ-CHECK]).
func (k Keeper) authorize(ctx sdk.Context, corporation, signer string, msgType detypes.MsgType) (types.CorporationView, bool, error) {
	co, group, err := k.co.ResolveSigner(ctx, corporation, signer)
	if err != nil || group {
		return co, group, err
	}
	if err := k.de.CheckDelegateAuthorization(ctx, co.Id, signer, msgType, ctx.BlockTime()); err != nil {
		return types.CorporationView{}, false, err
	}
	return co, false, nil
}

func (k Keeper) schema(ctx sdk.Context, id uint64) (cstypes.CredentialSchema, error) {
	return k.cs.GetCredentialSchemaById(ctx, id)
}

// checkEcosystem runs [GF-CHECK-3] and then [BAR-CHECK-1] for corporationID
// acting under cs.
func (k Keeper) checkEcosystem(ctx sdk.Context, cs *cstypes.CredentialSchema, corporationID uint64) error {
	if err := k.gf.CheckEcosystemGFAcceptance(ctx, cs.EcosystemId, corporationID, ctx.BlockTime()); err != nil {
		return err
	}
	return k.checkEcosystemBar(ctx, cs.EcosystemId, corporationID)
}

// checkEcosystemBar is [BAR-CHECK-1]; the controller of the ecosystem is exempt.
func (k Keeper) checkEcosystemBar(ctx context.Context, ecosystemID, corporationID uint64) error {
	controller, err := k.ec.EcosystemCorporationID(ctx, ecosystemID)
	if err != nil {
		return err
	}
	if controller == corporationID {
		return nil
	}
	return k.td.CheckEcosystemBar(ctx, ecosystemID, corporationID)
}

// checkNotBarred refuses a barred corporation or participation.
func (k Keeper) checkNotBarred(ctx context.Context, corporationID uint64, p tdtypes.Participation) error {
	barred, err := k.td.CorporationBarred(ctx, corporationID)
	if err != nil {
		return err
	}
	if barred {
		return errorsmod.Wrapf(types.ErrBarred, "corporation %d", corporationID)
	}
	barred, err = k.td.ParticipationBarred(ctx, p)
	if err != nil {
		return err
	}
	if barred {
		return errorsmod.Wrapf(types.ErrBarred, "participation %s", p.String())
	}
	return nil
}

// activeValidator loads validator entry id, which MUST be an active
// accreditation, and returns it with its corporation.
func (k Keeper) activeValidator(ctx sdk.Context, id uint64) (types.AccreditationRecord, uint64, error) {
	v, err := k.GetAccreditation(ctx, id)
	if err != nil {
		return v, 0, errorsmod.Wrapf(types.ErrValidatorNotActive, "validator accreditation %d does not exist", id)
	}
	active, err := k.IsActive(ctx, &v, ctx.BlockTime())
	if err != nil {
		return v, 0, err
	}
	if !active {
		return v, 0, errorsmod.Wrapf(types.ErrValidatorNotActive, "accreditation %d", id)
	}
	corporationID, err := k.Corporation(ctx, &v)
	return v, corporationID, err
}

// validatorRole is the role of the validator the onboarding mode of cs requires
// for role ([MOD-AC-MSG-1-2-2]).
func validatorRole(role tdtypes.AccreditationRole, cs *cstypes.CredentialSchema) (tdtypes.AccreditationRole, bool) {
	switch role {
	case tdtypes.AccreditationRole_ISSUER:
		switch cs.IssuerOnboardingMode {
		case cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS:
			return tdtypes.AccreditationRole_ISSUER_GRANTOR, true
		case cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS:
			return tdtypes.AccreditationRole_ECOSYSTEM, true
		}
	case tdtypes.AccreditationRole_ISSUER_GRANTOR:
		if cs.IssuerOnboardingMode == cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS {
			return tdtypes.AccreditationRole_ECOSYSTEM, true
		}
	case tdtypes.AccreditationRole_VERIFIER:
		switch cs.VerifierOnboardingMode {
		case cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS:
			return tdtypes.AccreditationRole_VERIFIER_GRANTOR, true
		case cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS:
			return tdtypes.AccreditationRole_ECOSYSTEM, true
		}
	case tdtypes.AccreditationRole_VERIFIER_GRANTOR:
		if cs.VerifierOnboardingMode == cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS {
			return tdtypes.AccreditationRole_ECOSYSTEM, true
		}
	case tdtypes.AccreditationRole_HOLDER:
		if cs.HolderOnboardingMode == cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS {
			return tdtypes.AccreditationRole_ISSUER, true
		}
	}
	return tdtypes.AccreditationRole_UNSPECIFIED, false
}

func checkRoleMode(role, validator tdtypes.AccreditationRole, cs *cstypes.CredentialSchema) error {
	want, ok := validatorRole(role, cs)
	if !ok || validator != want {
		return errorsmod.Wrapf(types.ErrRoleMode, "%s under a %s validator of schema %d", role, validator, cs.Id)
	}
	return nil
}

func nativePricing(cs *cstypes.CredentialSchema) bool {
	return cs.PricingAssetType == cstypes.PricingAssetType_COIN && cs.PricingAsset == tdtypes.BondDenom
}

// feeDenom is the denom of onboarding_fees; FIAT-priced fees are 0.
func feeDenom(cs *cstypes.CredentialSchema) string {
	if cs.PricingAssetType == cstypes.PricingAssetType_COIN {
		return cs.PricingAsset
	}
	return tdtypes.BondDenom
}

// onboardingAmounts returns validation_fees_in_denom and
// validation_trust_deposit_in_native_denom of [MOD-AC-MSG-1-2-3].
func (k Keeper) onboardingAmounts(ctx context.Context, cs *cstypes.CredentialSchema, validationFees uint64) (uint64, uint64, error) {
	rate := k.td.GetParams(ctx).TrustDepositRate
	fees := math.NewIntFromUint64(validationFees)
	bound := math.LegacyNewDecFromInt(fees).Mul(rate).TruncateInt()
	if nativePricing(cs) {
		return validationFees, bound.Uint64(), nil
	}
	native, err := k.xr.GetPrice(ctx, cs.PricingAssetType, cs.PricingAsset, cstypes.PricingAssetType_COIN, tdtypes.BondDenom, fees)
	if err != nil {
		return 0, 0, err
	}
	deposit := math.LegacyNewDecFromInt(native).Mul(rate).MulInt64(2).TruncateInt()
	if !deposit.IsUint64() {
		return 0, 0, errorsmod.Wrapf(types.ErrInvalidOnboarding, "deposit %s overflows", deposit)
	}
	if cs.PricingAssetType != cstypes.PricingAssetType_COIN {
		return 0, deposit.Uint64(), nil
	}
	return fees.Sub(bound).Uint64(), deposit.Uint64(), nil
}

// escrowCoins is fees in the fee denom plus deposit in native denom, merged
// under native pricing.
func escrowCoins(cs *cstypes.CredentialSchema, fees, deposit uint64) sdk.Coins {
	return sdk.NewCoins(sdk.NewCoin(feeDenom(cs), math.NewIntFromUint64(fees))).
		Add(sdk.NewCoins(sdk.NewCoin(tdtypes.BondDenom, math.NewIntFromUint64(deposit)))...)
}

// escrow debits totals from the funding account of corporationID ([FUND-CHECK-1])
// into the escrow account and returns that account, nil when totals is zero.
func (k Keeper) escrow(ctx context.Context, corporationID uint64, msgType detypes.MsgType, totals sdk.Coins) (sdk.AccAddress, error) {
	if totals.IsZero() {
		return nil, nil
	}
	funder, err := k.de.ResolveDebitAccount(ctx, corporationID, msgType, totals)
	if err != nil {
		return nil, err
	}
	return funder, k.bank.SendCoinsFromAccountToModule(ctx, funder, types.ModuleName, totals)
}

// checkStartOverlap is [MOD-AC-MSG-1-2-4]: no running process and no
// never-ending entry under the validator, at most two current entries under it
// and at most accreditation_max_entries_per_participation in the participation.
func (k Keeper) checkStartOverlap(ctx context.Context, p tdtypes.Participation, validatorID uint64, now time.Time) error {
	d, err := k.td.GetParticipation(ctx, p)
	if errors.Is(err, tdtypes.ErrParticipationTrustDepositNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	params, err := k.Params.Get(ctx)
	if err != nil {
		return err
	}
	var underValidator, current uint32
	for _, id := range d.AccreditationIds {
		e, err := k.GetAccreditation(ctx, id)
		if err != nil {
			return err
		}
		pending := e.OnboardingState == types.OnboardingState_PENDING
		live := pending || e.EffectiveUntil == 0 || e.EffectiveUntil > now.Unix()
		if e.ValidatorAccreditationId == validatorID {
			if pending {
				return errorsmod.Wrapf(types.ErrOnboardingOverlap, "accreditation %d is already pending under validator %d", id, validatorID)
			}
			if e.EffectiveUntil == 0 {
				return errorsmod.Wrapf(types.ErrOnboardingOverlap, "accreditation %d under validator %d never expires", id, validatorID)
			}
			if live {
				underValidator++
			}
		}
		if live {
			current++
		}
	}
	if underValidator >= 2 {
		return errorsmod.Wrapf(types.ErrOnboardingOverlap, "two entries already name validator %d", validatorID)
	}
	if current >= params.AccreditationMaxEntriesPerParticipation {
		return errorsmod.Wrapf(types.ErrOnboardingOverlap, "participation %s holds %d entries", p.String(), current)
	}
	return nil
}

// validityPeriod is the validity of role under cs, in seconds; 0 never expires.
func validityPeriod(role tdtypes.AccreditationRole, cs *cstypes.CredentialSchema) int64 {
	var days uint32
	switch role {
	case tdtypes.AccreditationRole_ISSUER_GRANTOR:
		days = cs.IssuerGrantorAccreditationValidityPeriod
	case tdtypes.AccreditationRole_VERIFIER_GRANTOR:
		days = cs.VerifierGrantorAccreditationValidityPeriod
	case tdtypes.AccreditationRole_ISSUER:
		days = cs.IssuerAccreditationValidityPeriod
	case tdtypes.AccreditationRole_VERIFIER:
		days = cs.VerifierAccreditationValidityPeriod
	case tdtypes.AccreditationRole_HOLDER:
		days = cs.HolderAccreditationValidityPeriod
	}
	return int64(days) * day
}

// onboardingExp is the onboarding expiration of [MOD-AC-MSG-3-2-1], 0 for none.
func onboardingExp(a *types.AccreditationRecord, cs *cstypes.CredentialSchema, now int64) int64 {
	period := validityPeriod(a.Role, cs)
	switch {
	case period == 0:
		return 0
	case a.OnboardingExp == 0:
		return now + period
	default:
		return a.OnboardingExp + period
	}
}

// effectiveUntil checks the requested effective_until of [MOD-AC-MSG-3-2-1] and
// returns the value to write: the request, else exp.
func effectiveUntil(requested *time.Time, a *types.AccreditationRecord, exp, now int64) (int64, error) {
	if requested == nil {
		return exp, nil
	}
	until := requested.Unix()
	floor := now
	if a.EffectiveUntil != 0 {
		floor = a.EffectiveUntil
	}
	if until <= floor {
		return 0, errorsmod.Wrapf(types.ErrInvalidEffectiveUntil, "must be later than %s", time.Unix(floor, 0).UTC())
	}
	if exp != 0 && until > exp {
		return 0, errorsmod.Wrapf(types.ErrInvalidEffectiveUntil, "must not be later than the onboarding expiration %s", time.Unix(exp, 0).UTC())
	}
	return until, nil
}

// checkDiscounts is the discount part of [MOD-AC-MSG-3-2-1] for a first validation.
func checkDiscounts(a, validator *types.AccreditationRecord, cs *cstypes.CredentialSchema, issuance, verification math.LegacyDec) error {
	one := math.LegacyOneDec()
	maxIssuance, maxVerification := math.LegacyZeroDec(), math.LegacyZeroDec()
	switch a.Role {
	case tdtypes.AccreditationRole_ISSUER_GRANTOR:
		maxIssuance = one
	case tdtypes.AccreditationRole_ISSUER:
		maxIssuance = one
		if cs.IssuerOnboardingMode == cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS {
			maxIssuance = types.RateDec(validator.IssuanceFeeDiscount)
		}
	case tdtypes.AccreditationRole_VERIFIER_GRANTOR:
		maxVerification = one
	case tdtypes.AccreditationRole_VERIFIER:
		maxVerification = one
		if cs.VerifierOnboardingMode == cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS {
			maxVerification = types.RateDec(validator.VerificationFeeDiscount)
		}
	}
	if issuance.GT(maxIssuance) {
		return errorsmod.Wrapf(types.ErrInvalidOnboarding, "issuance_fee_discount of a %s entry must be between 0 and %s", a.Role, maxIssuance)
	}
	if verification.GT(maxVerification) {
		return errorsmod.Wrapf(types.ErrInvalidOnboarding, "verification_fee_discount of a %s entry must be between 0 and %s", a.Role, maxVerification)
	}
	return nil
}

// checkValidateOverlap is [MOD-AC-MSG-3-2-4] for entry id: no other validated
// entry of its participation under the same validator is effective now, or
// becomes effective before until.
func (k Keeper) checkValidateOverlap(ctx context.Context, id uint64, a *types.AccreditationRecord, until, now int64) error {
	d, err := k.td.GetParticipation(ctx, a.Participation())
	if err != nil {
		return err
	}
	for _, other := range d.AccreditationIds {
		if other == id {
			continue
		}
		p, err := k.GetAccreditation(ctx, other)
		if err != nil {
			return err
		}
		if p.EffectiveFrom == 0 || p.ValidatorAccreditationId != a.ValidatorAccreditationId {
			continue
		}
		effectiveNow := p.EffectiveFrom <= now && (p.EffectiveUntil == 0 || p.EffectiveUntil > now)
		startsBefore := p.EffectiveFrom > now && until != 0 && p.EffectiveFrom < until
		if effectiveNow || startsBefore {
			return errorsmod.Wrapf(types.ErrOnboardingOverlap, "accreditation %d overlaps under validator %d", other, a.ValidatorAccreditationId)
		}
	}
	return nil
}

// settlement is what Validate Onboarding pays out of the escrow.
type settlement struct {
	toValidator             sdk.Coins
	validatorFundingAccount sdk.AccAddress
	validatorDeposit        math.Int
	applicantDeposit        math.Int
}

// settle pays out the escrow of a ([MOD-AC-MSG-3-3]): the fees net of the
// validator's deposit-bound portion to the validator's funding account, and the
// two deposit-bound amounts as trust units.
func (k Keeper) settle(ctx sdk.Context, a, validator *types.AccreditationRecord, validatorCorporationID uint64, cs *cstypes.CredentialSchema) (settlement, error) {
	fees := math.NewIntFromUint64(a.OnboardingFees)
	deposit := math.NewIntFromUint64(a.OnboardingDeposit)
	var s settlement
	if nativePricing(cs) {
		s.validatorDeposit = math.LegacyNewDecFromInt(fees).Mul(k.td.GetParams(ctx).TrustDepositRate).TruncateInt()
		s.applicantDeposit = deposit
		fees = fees.Sub(s.validatorDeposit)
	} else {
		s.validatorDeposit = deposit.QuoRaw(2)
		s.applicantDeposit = deposit.Sub(s.validatorDeposit)
	}
	s.toValidator = sdk.NewCoins(sdk.NewCoin(feeDenom(cs), fees))
	if !s.toValidator.IsZero() {
		var err error
		if s.validatorFundingAccount, err = k.de.ResolveCreditAccount(ctx, validatorCorporationID); err != nil {
			return s, err
		}
		if err := k.bank.SendCoinsFromModuleToAccount(ctx, types.ModuleName, s.validatorFundingAccount, s.toValidator); err != nil {
			return s, err
		}
	}
	escrow := authtypes.NewModuleAddress(types.ModuleName)
	if s.validatorDeposit.IsPositive() {
		p := tdtypes.Participation{VsId: validator.VsId, SchemaId: cs.Id, Role: validator.Role}
		if _, _, err := k.td.MintTrustUnits(ctx, p, escrow, s.validatorDeposit); err != nil {
			return s, err
		}
	}
	if s.applicantDeposit.IsPositive() {
		if _, _, err := k.td.MintTrustUnits(ctx, a.Participation(), escrow, s.applicantDeposit); err != nil {
			return s, err
		}
	}
	return s, nil
}

// refund returns the escrow of a to the account that funded it ([MOD-AC-MSG-6-3]).
func (k Keeper) refund(ctx context.Context, a *types.AccreditationRecord, cs *cstypes.CredentialSchema) error {
	refund := escrowCoins(cs, a.OnboardingFees, a.OnboardingDeposit)
	if refund.IsZero() {
		return nil
	}
	return k.bank.SendCoinsFromModuleToAccount(ctx, types.ModuleName, a.OnboardingFundingAccount, refund)
}

// onboardingAttributes adds the escrowed amounts and their funder.
func onboardingAttributes(ev *events.Event, cs *cstypes.CredentialSchema, fees, deposit uint64, funder sdk.AccAddress) *events.Event {
	return ev.Coins(types.AttributeKeyOnboardingFees, sdk.NewCoins(sdk.NewCoin(feeDenom(cs), math.NewIntFromUint64(fees)))).
		Uint(types.AttributeKeyOnboardingDeposit, deposit).
		Addr(types.AttributeKeyOnboardingFundingAccount, funder)
}

// emit emits ev, with the parameters of msg on the group-proposal path.
func emit(ctx sdk.Context, cdc codec.Codec, ev *events.Event, group bool, msg proto.Message) error {
	if group {
		if err := ev.Msg(cdc, msg); err != nil {
			return err
		}
	}
	ev.Emit(ctx)
	return nil
}

// positive omits a zero amount from an event.
func positive(v math.Int) math.Int {
	if v.IsPositive() {
		return v
	}
	return math.Int{}
}

func unixTime(s int64) *time.Time {
	if s == 0 {
		return nil
	}
	t := time.Unix(s, 0).UTC()
	return &t
}
