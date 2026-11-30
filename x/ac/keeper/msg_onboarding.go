package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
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
	validator, err := ms.GetAccreditation(ctx, msg.ValidatorAccreditationId)
	if err != nil {
		return nil, errorsmod.Wrapf(types.ErrValidatorNotActive, "validator accreditation %d does not exist", msg.ValidatorAccreditationId)
	}
	cs, err := ms.schema(ctx, validator.SchemaId)
	if err != nil {
		return nil, err
	}
	if err := ms.checkEcosystem(ctx, &cs, co.Id); err != nil {
		return nil, err
	}
	if msg.VuaRewardRate != nil {
		if max := ms.td.GetParams(ctx).VuaRewardRate; msg.VuaRewardRate.GT(max) {
			return nil, errorsmod.Wrapf(types.ErrInvalidOnboarding, "vua_reward_rate must not exceed %s", max)
		}
	}
	owner, err := ms.vs.GetVerifiableServiceCorporationID(ctx, msg.VsId)
	if err != nil {
		return nil, err
	}
	if owner != co.Id {
		return nil, errorsmod.Wrapf(types.ErrNotOwner, "verifiable service %d is not owned by corporation %d", msg.VsId, co.Id)
	}

	// [MOD-AC-MSG-1-2-2]
	_, validatorCorporationID, err := ms.activeValidator(ctx, msg.ValidatorAccreditationId)
	if err != nil {
		return nil, err
	}
	if err := ms.checkEcosystemBar(ctx, cs.EcosystemId, validatorCorporationID); err != nil {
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
	if err := emit(ctx, ms.cdc, ev, group, msg); err != nil {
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
	a, err := ms.GetAccreditation(ctx, msg.Id)
	if err != nil {
		return nil, err
	}
	cs, err := ms.schema(ctx, a.SchemaId)
	if err != nil {
		return nil, err
	}
	if err := ms.checkEcosystem(ctx, &cs, co.Id); err != nil {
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
		return nil, errorsmod.Wrapf(types.ErrNotOwner, "accreditation %d is not an entry of corporation %d", msg.Id, co.Id)
	}
	active, err := ms.IsActive(ctx, &a, now)
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, errorsmod.Wrapf(types.ErrOnboardingState, "accreditation %d is not active", msg.Id)
	}
	validator, validatorCorporationID, err := ms.activeValidator(ctx, a.ValidatorAccreditationId)
	if err != nil {
		return nil, err
	}
	if err := ms.checkEcosystemBar(ctx, cs.EcosystemId, validatorCorporationID); err != nil {
		return nil, err
	}
	if err := checkRoleMode(a.Role, validator.Role, &cs); err != nil {
		return nil, err
	}

	// [MOD-AC-MSG-2-2-3] and [MOD-AC-MSG-2-2-4]
	fees, deposit, err := ms.onboardingAmounts(ctx, &cs, validator.ValidationFees)
	if err != nil {
		return nil, err
	}
	if err := ms.checkNotBarred(ctx, co.Id, a.Participation()); err != nil {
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
	if err := emit(ctx, ms.cdc, ev, group, msg); err != nil {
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
	a, err := ms.GetAccreditation(ctx, msg.Id)
	if err != nil {
		return nil, err
	}
	validator, err := ms.GetAccreditation(ctx, a.ValidatorAccreditationId)
	if err != nil {
		return nil, errorsmod.Wrapf(types.ErrValidatorNotActive, "validator accreditation %d does not exist", a.ValidatorAccreditationId)
	}
	co, group, err := ms.authorizeValidator(ctx, msg, a.ValidatorAccreditationId, &validator)
	if err != nil {
		return nil, err
	}
	cs, err := ms.schema(ctx, a.SchemaId)
	if err != nil {
		return nil, err
	}
	if err := ms.checkEcosystem(ctx, &cs, co.Id); err != nil {
		return nil, err
	}
	if a.OnboardingState != types.OnboardingState_PENDING {
		return nil, errorsmod.Wrapf(types.ErrOnboardingState, "accreditation %d is %s", msg.Id, a.OnboardingState)
	}
	renewal := a.EffectiveFrom != 0
	if renewal && (msg.ValidationFees != a.ValidationFees || msg.IssuanceFees != a.IssuanceFees || msg.VerificationFees != a.VerificationFees) {
		return nil, errorsmod.Wrap(types.ErrInvalidOnboarding, "a renewal keeps the fees of the entry")
	}
	var digest []byte
	if msg.OnboardingSummaryDigest != "" {
		if digest, err = types.ParseDigestSRI(msg.OnboardingSummaryDigest); err != nil {
			return nil, errorsmod.Wrap(types.ErrInvalidOnboarding, err.Error())
		}
		if types.DigestSRI(cs.DigestAlgorithm, digest) != msg.OnboardingSummaryDigest {
			return nil, errorsmod.Wrapf(types.ErrInvalidOnboarding, "onboarding_summary_digest must use the %s algorithm of schema %d", cs.DigestAlgorithm, cs.Id)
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
	_, validatorCorporationID, err := ms.activeValidator(ctx, a.ValidatorAccreditationId)
	if err != nil {
		return nil, err
	}
	if validatorCorporationID != co.Id {
		return nil, errorsmod.Wrapf(types.ErrNotOwner, "validator accreditation %d is not an entry of corporation %d", a.ValidatorAccreditationId, co.Id)
	}
	applicantCorporationID, err := ms.Corporation(ctx, &a)
	if err != nil {
		return nil, err
	}
	if err := ms.checkNotBarred(ctx, applicantCorporationID, a.Participation()); err != nil {
		return nil, err
	}
	if err := ms.checkEcosystemBar(ctx, cs.EcosystemId, applicantCorporationID); err != nil {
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
		OptTime(types.AttributeKeyEffectiveFrom, unixTime(a.EffectiveFrom)).
		OptTime(types.AttributeKeyEffectiveUntil, unixTime(a.EffectiveUntil)).
		OptTime(types.AttributeKeyOnboardingExp, unixTime(a.OnboardingExp)).
		Coins(types.AttributeKeyValidatorFees, s.toValidator).
		Addr(types.AttributeKeyValidatorFundingAccount, s.validatorFundingAccount).
		Int(types.AttributeKeyValidatorDeposit, positive(s.validatorDeposit)).
		Int(types.AttributeKeyApplicantDeposit, positive(s.applicantDeposit)).
		Time(events.AttrNow, now)
	if err := emit(ctx, ms.cdc, ev, group, msg); err != nil {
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
	if vs.VsAccount == "" || vs.VsAccount != signer.String() {
		err := ms.de.CheckDelegateAuthorization(ctx, co.Id, msg.Signer, msgType, ctx.BlockTime())
		return co, false, err
	}
	active, err := ms.IsActive(ctx, validator, ctx.BlockTime())
	if err != nil {
		return types.CorporationView{}, false, err
	}
	view := &detypes.VerifiableServiceView{
		Id: vs.Id, CorporationId: vs.CorporationId, VsAccount: vs.VsAccount,
		MsgTypes: vs.MsgTypes, Period: vs.Period, FeeSpendLimit: vs.FeeSpendLimit,
	}
	perm := &detypes.AccreditationView{Id: validatorID, Active: active}
	if err := ms.de.CheckVSAccountAuthorization(ctx, co.Id, signer.String(), perm, view, msgType); err != nil {
		return types.CorporationView{}, false, err
	}
	return co, false, ms.de.CheckVSAccountFeeGrant(ctx, msg.Corporation, view)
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
	a, err := ms.GetAccreditation(ctx, msg.Id)
	if err != nil {
		return nil, err
	}
	owner, err := ms.Corporation(ctx, &a)
	if err != nil {
		return nil, err
	}
	if owner != co.Id {
		return nil, errorsmod.Wrapf(types.ErrNotOwner, "accreditation %d is not an entry of corporation %d", msg.Id, co.Id)
	}
	if a.OnboardingState != types.OnboardingState_PENDING {
		return nil, errorsmod.Wrapf(types.ErrOnboardingState, "accreditation %d is %s", msg.Id, a.OnboardingState)
	}
	cs, err := ms.schema(ctx, a.SchemaId)
	if err != nil {
		return nil, err
	}

	// [MOD-AC-MSG-6-3]
	if err := ms.refund(ctx, &a, &cs); err != nil {
		return nil, err
	}
	fees, deposit, funder := a.OnboardingFees, a.OnboardingDeposit, a.OnboardingFundingAccount
	outcome := types.OutcomeDeleted
	if a.EffectiveFrom == 0 {
		err = ms.DeleteAccreditation(ctx, msg.Id)
	} else {
		a.OnboardingState = types.OnboardingState_VALIDATED
		a.OnboardingLastStateChange = now.Unix()
		a.OnboardingFees = 0
		a.OnboardingDeposit = 0
		a.OnboardingFundingAccount = nil
		if a.EffectiveUntil != 0 && a.EffectiveUntil <= now.Unix() {
			if err = ms.SetAccreditation(ctx, msg.Id, a); err == nil {
				err = ms.DeleteAccreditation(ctx, msg.Id)
			}
		} else {
			outcome = types.OutcomeValidated
			err = ms.SetAccreditation(ctx, msg.Id, a)
		}
	}
	if err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeWithdrawOnboardingRequest).
		Uint(events.AttrAccreditationID, msg.Id).
		Str(types.AttributeKeyOutcome, outcome).
		Coins(types.AttributeKeyRefundedFees, sdk.NewCoins(sdk.NewCoin(feeDenom(&cs), math.NewIntFromUint64(fees)))).
		Int(types.AttributeKeyRefundedDeposit, positive(math.NewIntFromUint64(deposit))).
		Addr(types.AttributeKeyOnboardingFundingAccount, funder).
		Time(events.AttrNow, now)
	if err := emit(ctx, ms.cdc, ev, group, msg); err != nil {
		return nil, err
	}
	return &types.MsgWithdrawOnboardingRequestResponse{}, nil
}
