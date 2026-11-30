package types

import (
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"

	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func validateCorporationSigner(corporation, signer string) error {
	if _, err := sdk.AccAddressFromBech32(corporation); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "invalid corporation address (%s)", err)
	}
	if _, err := sdk.AccAddressFromBech32(signer); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "invalid signer address (%s)", err)
	}
	return nil
}

func validateParticipation(p tdtypes.Participation) error {
	if err := p.Validate(); err != nil {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, err.Error())
	}
	return nil
}

// Participation returns the participation the message names.
func (msg *MsgSlashParticipationTrustDeposit) Participation() tdtypes.Participation {
	return tdtypes.Participation{VsId: msg.VsId, SchemaId: msg.SchemaId, Role: msg.Role}
}

// ValidateBasic implements sdk.Msg [MOD-AC-MSG-12-2-1].
func (msg *MsgSlashParticipationTrustDeposit) ValidateBasic() error {
	if err := validateCorporationSigner(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	if err := validateParticipation(msg.Participation()); err != nil {
		return err
	}
	if msg.Percent.IsNil() || !msg.Percent.IsPositive() || msg.Percent.GT(math.LegacyOneDec()) {
		return errorsmod.Wrapf(ErrInvalidSlash, "percent %s must be greater than 0 and at most 1", msg.Percent)
	}
	return nil
}

// Participation returns the participation the message names.
func (msg *MsgSetParticipationExclusion) Participation() tdtypes.Participation {
	return tdtypes.Participation{VsId: msg.VsId, SchemaId: msg.SchemaId, Role: msg.Role}
}

// ValidateBasic implements sdk.Msg [MOD-AC-MSG-13-2-1].
func (msg *MsgSetParticipationExclusion) ValidateBasic() error {
	if err := validateCorporationSigner(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	return validateParticipation(msg.Participation())
}

// ValidateBasic implements sdk.Msg [MOD-AC-MSG-15-2-1].
func (msg *MsgTriggerResolver) ValidateBasic() error {
	if err := validateCorporationSigner(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	if (msg.VsId == 0) == (msg.Id == 0) {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "exactly one of vs_id and id must be set")
	}
	return nil
}

func validateID(field string, id uint64) error {
	if id == 0 {
		return errorsmod.Wrapf(ErrInvalidOnboarding, "%s is required", field)
	}
	return nil
}

// ValidateBasic runs the stateless checks of [MOD-AC-MSG-1-2-1].
func (msg *MsgStartOnboarding) ValidateBasic() error {
	if err := validateCorporationSigner(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	switch msg.Role {
	case tdtypes.AccreditationRole_ISSUER_GRANTOR, tdtypes.AccreditationRole_VERIFIER_GRANTOR,
		tdtypes.AccreditationRole_ISSUER, tdtypes.AccreditationRole_VERIFIER, tdtypes.AccreditationRole_HOLDER:
	default:
		return errorsmod.Wrapf(ErrInvalidOnboarding, "role %s cannot be onboarded", msg.Role)
	}
	if err := validateID("validator_accreditation_id", msg.ValidatorAccreditationId); err != nil {
		return err
	}
	if err := validateID("vs_id", msg.VsId); err != nil {
		return err
	}
	if msg.VuaRewardRate != nil {
		if msg.Role != tdtypes.AccreditationRole_ISSUER {
			return errorsmod.Wrap(ErrInvalidOnboarding, "vua_reward_rate is for ISSUER entries only")
		}
		if msg.VuaRewardRate.IsNil() || msg.VuaRewardRate.IsNegative() {
			return errorsmod.Wrap(ErrInvalidOnboarding, "vua_reward_rate must not be negative")
		}
	}
	return nil
}

// ValidateBasic runs the stateless checks of [MOD-AC-MSG-2-2-1].
func (msg *MsgRenewOnboarding) ValidateBasic() error {
	if err := validateCorporationSigner(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	return validateID("id", msg.Id)
}

// ValidateBasic runs the stateless checks of [MOD-AC-MSG-3-2-1].
func (msg *MsgValidateOnboarding) ValidateBasic() error {
	if err := validateCorporationSigner(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	if err := validateID("id", msg.Id); err != nil {
		return err
	}
	for name, d := range map[string]math.LegacyDec{
		"issuance_fee_discount":     msg.IssuanceFeeDiscount,
		"verification_fee_discount": msg.VerificationFeeDiscount,
	} {
		if d.IsNil() || d.IsNegative() || d.GT(math.LegacyOneDec()) {
			return errorsmod.Wrapf(ErrInvalidOnboarding, "%s must be between 0 and 1", name)
		}
	}
	return nil
}

// ValidateBasic runs the stateless checks of [MOD-AC-MSG-6-2-1].
func (msg *MsgWithdrawOnboardingRequest) ValidateBasic() error {
	if err := validateCorporationSigner(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	return validateID("id", msg.Id)
}
