package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// StartOnboarding implements [MOD-AC-MSG-1].
func (ms msgServer) StartOnboarding(goCtx context.Context, msg *types.MsgStartOnboarding) (*types.MsgStartOnboardingResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()
	const msgType = detypes.MsgType_MSG_TYPE_START_ONBOARDING

	// [MOD-AC-MSG-1-2-1]
	co, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, msgType)
	if err != nil {
		return nil, err
	}
	validator, err := ms.GetCurrentAccreditation(ctx, msg.ValidatorAccreditationId)
	if err != nil {
		return nil, err
	}
	cs, controller, err := ms.schemaContext(ctx, validator.SchemaId)
	if err != nil {
		return nil, err
	}
	if err := ms.ecosystemChecks(ctx, &cs, controller, co.Id); err != nil {
		return nil, err
	}
	if msg.VuaRewardRate != nil {
		if max := ms.td.GetParams(ctx).VuaRewardRate; msg.VuaRewardRate.GT(max) {
			return nil, errorsmod.Wrapf(types.ErrInvalidOnboarding, "vua_reward_rate must not exceed %s", max)
		}
	}
	if err := ms.checkServiceOwner(ctx, msg.VsId, co.Id); err != nil {
		return nil, err
	}

	// [MOD-AC-MSG-1-2-2]
	validatorCorporationID, err := ms.activeValidator(ctx, msg.ValidatorAccreditationId, &validator)
	if err != nil {
		return nil, err
	}
	if err := ms.checkEcosystemBar(ctx, &cs, controller, validatorCorporationID); err != nil {
		return nil, err
	}
	if err := checkRoleMode(msg.Role, validator.Role, &cs); err != nil {
		return nil, err
	}

	// [MOD-AC-MSG-1-2-3] to [MOD-AC-MSG-1-2-5]
	fees, deposit, err := ms.onboardingAmounts(ctx, &cs, validator.ValidationFees)
	if err != nil {
		return nil, err
	}
	p := tdtypes.Participation{VsId: msg.VsId, SchemaId: cs.Id, Role: msg.Role}
	if err := ms.checkStartOverlap(ctx, p, msg.ValidatorAccreditationId, now); err != nil {
		return nil, err
	}
	if err := ms.checkNotBarred(ctx, co.Id, p); err != nil {
		return nil, err
	}

	// [MOD-AC-MSG-1-3]
	totals := escrowCoins(&cs, fees, deposit)
	funder, err := ms.escrow(ctx, co.Id, msgType, totals)
	if err != nil {
		return nil, err
	}
	if !group {
		if err := ms.de.ConsumeDelegateSpend(ctx, co.Id, msg.Signer, msgType, now, totals); err != nil {
			return nil, err
		}
	}
	r := types.AccreditationRecord{
		SchemaId:                  cs.Id,
		Role:                      msg.Role,
		VsId:                      msg.VsId,
		Created:                   now.Unix(),
		ValidationFees:            msg.ValidationFees,
		IssuanceFees:              msg.IssuanceFees,
		VerificationFees:          msg.VerificationFees,
		ValidatorAccreditationId:  msg.ValidatorAccreditationId,
		OnboardingState:           types.OnboardingState_PENDING,
		OnboardingLastStateChange: now.Unix(),
		OnboardingFees:            fees,
		OnboardingDeposit:         deposit,
		OnboardingFundingAccount:  funder,
	}
	if msg.VuaRewardRate != nil {
		v, err := types.RateValue(*msg.VuaRewardRate)
		if err != nil {
			return nil, errorsmod.Wrap(types.ErrInvalidOnboarding, err.Error())
		}
		r.VuaRewardRate = &types.Rate{Value: v}
	}
	id, err := ms.AddAccreditation(ctx, r)
	if err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeStartOnboarding).
		Uint(events.AttrAccreditationID, id).
		Uint(events.AttrSchemaID, cs.Id).
		Enum(events.AttrRole, msg.Role).
		Uint(types.AttributeKeyValidatorAccreditationID, msg.ValidatorAccreditationId).
		Uint(events.AttrVsID, msg.VsId)
	onboardingAttributes(ev, &cs, fees, deposit, funder).Time(events.AttrNow, now)
	if err := ms.emit(ctx, ev, group, msg); err != nil {
		return nil, err
	}
	return &types.MsgStartOnboardingResponse{Id: id}, nil
}

// RenewOnboarding implements [MOD-AC-MSG-2].
func (ms msgServer) RenewOnboarding(goCtx context.Context, msg *types.MsgRenewOnboarding) (*types.MsgRenewOnboardingResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()
	const msgType = detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING

	// [MOD-AC-MSG-2-2-1]
	co, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, msgType)
	if err != nil {
		return nil, err
	}
	a, err := ms.GetCurrentAccreditation(ctx, msg.Id)
	if err != nil {
		return nil, err
	}
	cs, controller, err := ms.schemaContext(ctx, a.SchemaId)
	if err != nil {
		return nil, err
	}
	if err := ms.ecosystemChecks(ctx, &cs, controller, co.Id); err != nil {
		return nil, err
	}
	if a.OnboardingState != types.OnboardingState_VALIDATED {
		return nil, errorsmod.Wrapf(types.ErrOnboardingState, "accreditation %d is %s", msg.Id, a.OnboardingState)
	}

	// [MOD-AC-MSG-2-2-2]
	owner, err := ms.Corporation(ctx, &a)
	if err != nil {
		return nil, err
	}
	if owner != co.Id {
		return nil, errorsmod.Wrapf(types.ErrNotAuthorized, "accreditation %d is not an entry of corporation %d", msg.Id, co.Id)
	}
	// [MOD-AC-MSG-2-2-4] first, so that a barred entry is refused as such.
	if err := ms.checkNotBarred(ctx, co.Id, a.Participation()); err != nil {
		return nil, err
	}
	if !a.InWindow(now) {
		return nil, errorsmod.Wrapf(types.ErrAccreditationNotActive, "accreditation %d", msg.Id)
	}
	validator, err := ms.GetCurrentAccreditation(ctx, a.ValidatorAccreditationId)
	if err != nil {
		return nil, err
	}
	validatorCorporationID, err := ms.activeValidator(ctx, a.ValidatorAccreditationId, &validator)
	if err != nil {
		return nil, err
	}
	if err := ms.checkEcosystemBar(ctx, &cs, controller, validatorCorporationID); err != nil {
		return nil, err
	}
	if err := checkRoleMode(a.Role, validator.Role, &cs); err != nil {
		return nil, err
	}
	// The first rule of [MOD-AC-MSG-1-2-4] holds for a renewal too.
	if err := ms.checkNoRunningProcess(ctx, a.Participation(), a.ValidatorAccreditationId); err != nil {
		return nil, err
	}

	// [MOD-AC-MSG-2-2-3]
	fees, deposit, err := ms.onboardingAmounts(ctx, &cs, validator.ValidationFees)
	if err != nil {
		return nil, err
	}

	// [MOD-AC-MSG-2-3]
	totals := escrowCoins(&cs, fees, deposit)
	funder, err := ms.escrow(ctx, co.Id, msgType, totals)
	if err != nil {
		return nil, err
	}
	if !group {
		if err := ms.de.ConsumeDelegateSpend(ctx, co.Id, msg.Signer, msgType, now, totals); err != nil {
			return nil, err
		}
	}
	a.OnboardingState = types.OnboardingState_PENDING
	a.OnboardingLastStateChange = now.Unix()
	a.OnboardingFees = fees
	a.OnboardingDeposit = deposit
	a.OnboardingFundingAccount = funder
	if err := ms.SetAccreditation(ctx, msg.Id, a); err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeRenewOnboarding).Uint(events.AttrAccreditationID, msg.Id)
	onboardingAttributes(ev, &cs, fees, deposit, funder).Time(events.AttrNow, now)
	if err := ms.emit(ctx, ev, group, msg); err != nil {
		return nil, err
	}
	return &types.MsgRenewOnboardingResponse{}, nil
}

// ValidateOnboarding implements [MOD-AC-MSG-3].
func (ms msgServer) ValidateOnboarding(goCtx context.Context, msg *types.MsgValidateOnboarding) (*types.MsgValidateOnboardingResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	// [MOD-AC-MSG-3-2-1]
	a, err := ms.GetCurrentAccreditation(ctx, msg.Id)
	if err != nil {
		return nil, err
	}
	validator, err := ms.GetCurrentAccreditation(ctx, a.ValidatorAccreditationId)
	if err != nil {
		return nil, err
	}
	co, group, err := ms.authorizeValidator(ctx, msg, a.ValidatorAccreditationId, &validator)
	if err != nil {
		return nil, err
	}
	cs, controller, err := ms.schemaContext(ctx, a.SchemaId)
	if err != nil {
		return nil, err
	}
	if err := ms.ecosystemChecks(ctx, &cs, controller, co.Id); err != nil {
		return nil, err
	}
	if a.OnboardingState != types.OnboardingState_PENDING {
		return nil, errorsmod.Wrapf(types.ErrOnboardingState, "accreditation %d is %s", msg.Id, a.OnboardingState)
	}
	renewal := a.EffectiveFrom != 0
	if renewal && a.EffectiveUntil != 0 && a.EffectiveUntil <= now.Unix() {
		return nil, errorsmod.Wrapf(types.ErrInvalidWindow, "the window of accreditation %d has ended; withdraw the request", msg.Id)
	}
	if renewal && (msg.ValidationFees != a.ValidationFees || msg.IssuanceFees != a.IssuanceFees || msg.VerificationFees != a.VerificationFees) {
		return nil, errorsmod.Wrap(types.ErrInvalidOnboarding, "a renewal keeps the fees of the entry")
	}
	var digest []byte
	if msg.OnboardingSummaryDigest != "" {
		if digest, err = types.ParseDigestSRI(msg.OnboardingSummaryDigest, cs.DigestAlgorithm); err != nil {
			return nil, errorsmod.Wrap(types.ErrInvalidOnboarding, err.Error())
		}
	}
	issuanceDiscount, err := types.RateValue(msg.IssuanceFeeDiscount)
	if err != nil {
		return nil, errorsmod.Wrap(types.ErrInvalidOnboarding, err.Error())
	}
	verificationDiscount, err := types.RateValue(msg.VerificationFeeDiscount)
	if err != nil {
		return nil, errorsmod.Wrap(types.ErrInvalidOnboarding, err.Error())
	}
	if renewal {
		if issuanceDiscount != a.IssuanceFeeDiscount || verificationDiscount != a.VerificationFeeDiscount {
			return nil, errorsmod.Wrap(types.ErrInvalidOnboarding, "a renewal keeps the discounts of the entry")
		}
	} else if err := checkDiscounts(&a, &validator, &cs, msg.IssuanceFeeDiscount, msg.VerificationFeeDiscount); err != nil {
		return nil, err
	}
	exp := onboardingExp(&a, &cs, now.Unix())
	until, err := effectiveUntil(msg.EffectiveUntil, &a, exp, now.Unix())
	if err != nil {
		return nil, err
	}

	// [MOD-AC-MSG-3-2-2]
	validatorCorporationID, err := ms.activeValidator(ctx, a.ValidatorAccreditationId, &validator)
	if err != nil {
		return nil, err
	}
	if validatorCorporationID != co.Id {
		return nil, errorsmod.Wrapf(types.ErrNotAuthorized, "validator accreditation %d is not an entry of corporation %d", a.ValidatorAccreditationId, co.Id)
	}
	applicantCorporationID, err := ms.Corporation(ctx, &a)
	if err != nil {
		return nil, err
	}
	if err := ms.checkNotBarred(ctx, applicantCorporationID, a.Participation()); err != nil {
		return nil, err
	}
	if err := ms.checkEcosystemBar(ctx, &cs, controller, applicantCorporationID); err != nil {
		return nil, err
	}

	// [MOD-AC-MSG-3-2-4]
	if err := ms.checkValidateOverlap(ctx, msg.Id, &a, until, now.Unix()); err != nil {
		return nil, err
	}

	// [MOD-AC-MSG-3-3]
	s, err := ms.settle(ctx, &a, &validator, validatorCorporationID, &cs)
	if err != nil {
		return nil, err
	}
	a.OnboardingState = types.OnboardingState_VALIDATED
	a.OnboardingLastStateChange = now.Unix()
	a.OnboardingFees = 0
	a.OnboardingDeposit = 0
	a.OnboardingFundingAccount = nil
	if digest != nil {
		a.OnboardingSummaryDigest = digest
	}
	a.OnboardingExp = exp
	a.EffectiveUntil = until
	if !renewal {
		a.ValidationFees = msg.ValidationFees
		a.IssuanceFees = msg.IssuanceFees
		a.VerificationFees = msg.VerificationFees
		a.EffectiveFrom = now.Unix()
		a.IssuanceFeeDiscount = issuanceDiscount
		a.VerificationFeeDiscount = verificationDiscount
	}
	if err := ms.SetAccreditation(ctx, msg.Id, a); err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeValidateOnboarding).
		Uint(events.AttrAccreditationID, msg.Id).
		OptTime(types.AttributeKeyEffectiveFrom, types.TimeOf(a.EffectiveFrom)).
		OptTime(types.AttributeKeyEffectiveUntil, types.TimeOf(a.EffectiveUntil)).
		OptTime(types.AttributeKeyOnboardingExp, types.TimeOf(a.OnboardingExp)).
		Str(types.AttributeKeyValidatorFees, s.toValidator.String()).
		Addr(types.AttributeKeyValidatorFundingAccount, s.validatorFundingAccount).
		Str(types.AttributeKeyValidatorDeposit, sdk.NewCoin(tdtypes.BondDenom, s.validatorDeposit).String()).
		Str(types.AttributeKeyApplicantDeposit, sdk.NewCoin(tdtypes.BondDenom, s.applicantDeposit).String()).
		Time(events.AttrNow, now)
	if err := ms.emit(ctx, ev, group, msg); err != nil {
		return nil, err
	}
	return &types.MsgValidateOnboardingResponse{}, nil
}

// authorizeValidator runs the authorization of [MOD-AC-MSG-3-2-1]: the group
// path, the VS account of the validator entry ([AUTHZ-CHECK-3] and
// [AUTHZ-CHECK-4]) or a delegate ([AUTHZ-CHECK-1]).
func (ms msgServer) authorizeValidator(ctx sdk.Context, msg *types.MsgValidateOnboarding, validatorID uint64, validator *types.AccreditationRecord) (types.CorporationView, bool, error) {
	const msgType = detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING
	co, group, err := ms.co.ResolveSigner(ctx, msg.Corporation, msg.Signer)
	if err != nil || group {
		return co, group, err
	}
	signer, err := sdk.AccAddressFromBech32(msg.Signer)
	if err != nil {
		return types.CorporationView{}, false, err
	}
	vs, err := ms.vs.GetVerifiableService(ctx, validator.VsId)
	if err != nil {
		return types.CorporationView{}, false, err
	}
	if !detypes.SameAccount(vs.VsAccount, msg.Signer) {
		if err := ms.de.CheckDelegateAuthorization(ctx, co.Id, msg.Signer, msgType, ctx.BlockTime()); err != nil {
			return types.CorporationView{}, false, err
		}
		return co, false, nil
	}
	active, err := ms.IsActive(ctx, validator, ctx.BlockTime())
	if err != nil {
		return types.CorporationView{}, false, err
	}
	perm := &detypes.AccreditationView{Id: validatorID, Active: active}
	if err := ms.vsAccountAuthorized(ctx, co.Id, msg.Corporation, signer.String(), perm, vsView(&vs), msgType); err != nil {
		return types.CorporationView{}, false, err
	}
	return co, false, nil
}

// WithdrawOnboardingRequest implements [MOD-AC-MSG-6].
func (ms msgServer) WithdrawOnboardingRequest(goCtx context.Context, msg *types.MsgWithdrawOnboardingRequest) (*types.MsgWithdrawOnboardingRequestResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	// [MOD-AC-MSG-6-2-1]
	co, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST)
	if err != nil {
		return nil, err
	}
	a, err := ms.GetCurrentAccreditation(ctx, msg.Id)
	if err != nil {
		return nil, err
	}
	owner, err := ms.Corporation(ctx, &a)
	if err != nil {
		return nil, err
	}
	if owner != co.Id {
		return nil, errorsmod.Wrapf(types.ErrNotAuthorized, "accreditation %d is not an entry of corporation %d", msg.Id, co.Id)
	}
	if a.OnboardingState != types.OnboardingState_PENDING {
		return nil, errorsmod.Wrapf(types.ErrOnboardingState, "accreditation %d is %s", msg.Id, a.OnboardingState)
	}

	// [MOD-AC-MSG-6-3]
	fees, deposit, err := ms.refundOnboardingEscrow(ctx, &a)
	if err != nil {
		return nil, err
	}
	funder := a.OnboardingFundingAccount
	outcome := types.OutcomeDeleted
	if a.EffectiveFrom == 0 || (a.EffectiveUntil != 0 && a.EffectiveUntil <= now.Unix()) {
		_, err = ms.DeleteAccreditation(ctx, msg.Id)
	} else {
		outcome = types.OutcomeValidated
		a.OnboardingState = types.OnboardingState_VALIDATED
		a.OnboardingLastStateChange = now.Unix()
		a.OnboardingFees = 0
		a.OnboardingDeposit = 0
		a.OnboardingFundingAccount = nil
		err = ms.SetAccreditation(ctx, msg.Id, a)
	}
	if err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeWithdrawOnboardingRequest).
		Uint(events.AttrAccreditationID, msg.Id).
		Uint(events.AttrVsID, a.VsId).
		Uint(events.AttrSchemaID, a.SchemaId).
		Enum(events.AttrRole, a.Role).
		Str(types.AttributeKeyOutcome, outcome).
		Str(types.AttributeKeyOnboardingFees, fees.String()).
		Str(types.AttributeKeyOnboardingDeposit, deposit.String()).
		Addr(types.AttributeKeyOnboardingFundingAccount, funder).
		Time(events.AttrNow, now)
	if err := ms.emit(ctx, ev, group, msg); err != nil {
		return nil, err
	}
	return &types.MsgWithdrawOnboardingRequestResponse{}, nil
}
