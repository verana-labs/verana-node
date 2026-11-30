package types

import (
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func validateSigners(corporation, signer string) error {
	if _, err := sdk.AccAddressFromBech32(corporation); err != nil {
		return errorsmod.Wrapf(ErrInvalidOnboarding, "corporation: %s", err)
	}
	if _, err := sdk.AccAddressFromBech32(signer); err != nil {
		return errorsmod.Wrapf(ErrInvalidOnboarding, "signer: %s", err)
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
	if err := validateSigners(msg.Corporation, msg.Signer); err != nil {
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
	if err := validateSigners(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	return validateID("id", msg.Id)
}

// ValidateBasic runs the stateless checks of [MOD-AC-MSG-3-2-1].
func (msg *MsgValidateOnboarding) ValidateBasic() error {
	if err := validateSigners(msg.Corporation, msg.Signer); err != nil {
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
	if err := validateSigners(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	return validateID("id", msg.Id)
}
