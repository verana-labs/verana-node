package types

import (
	"context"
	"fmt"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
)

// IsOwnPolicyAddress reports whether account is the corporation's
// policy_address.
func IsOwnPolicyAddress(policyAddress, account string) bool {
	return SameAccount(policyAddress, account)
}

// SameAccount reports whether a and b are the same account. Decoded addresses
// are compared: bech32 accepts both cases.
func SameAccount(a, b string) bool {
	x, err := sdk.AccAddressFromBech32(a)
	if err != nil {
		return false
	}
	y, err := sdk.AccAddressFromBech32(b)
	return err == nil && y.Equals(x)
}

// ValidateBasic performs stateless validation on MsgGrantDelegateAuthorization.
func (msg *MsgGrantDelegateAuthorization) ValidateBasic() error {
	// corporation is mandatory
	if _, err := sdk.AccAddressFromBech32(msg.Corporation); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "corporation: %s", err)
	}

	// signer is mandatory
	if _, err := sdk.AccAddressFromBech32(msg.Signer); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "signer: %s", err)
	}

	// grantee is mandatory
	if _, err := sdk.AccAddressFromBech32(msg.Grantee); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "grantee: %s", err)
	}

	if err := ValidateMsgTypes(msg.MsgTypes, DelegateAuthorizationMsgTypes); err != nil {
		return err
	}

	// authz_spend_limit if specified must be valid and all-positive
	if len(msg.AuthzSpendLimit) > 0 && !msg.AuthzSpendLimit.IsValid() {
		return fmt.Errorf("invalid authz_spend_limit")
	}
	if len(msg.AuthzSpendLimit) > 0 && !msg.AuthzSpendLimit.IsAllPositive() {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "authz_spend_limit amounts must be positive")
	}

	// authz_spend_limit_period if specified must be a valid (positive) period;
	// ignored if authz_spend_limit is not set [MOD-DE-MSG-3-2]
	if len(msg.AuthzSpendLimit) > 0 && msg.AuthzSpendLimitPeriod != nil && *msg.AuthzSpendLimitPeriod <= 0 {
		return fmt.Errorf("authz_spend_limit_period must be a positive duration")
	}

	// [MOD-DE-MSG-3-2] a spend period requires an expiration window
	// (DelegateAuthorization invariant: period set => expiration set).
	if len(msg.AuthzSpendLimit) > 0 && msg.AuthzSpendLimitPeriod != nil && msg.Expiration == nil {
		return fmt.Errorf("expiration must be set when authz_spend_limit_period is set")
	}

	// feegrant_spend_limit is ignored when with_feegrant is false (spec MOD-DE-MSG-3-2).

	// feegrant_spend_limit if specified must be valid and all-positive (only relevant if with_feegrant)
	if msg.WithFeegrant && len(msg.FeegrantSpendLimit) > 0 && !msg.FeegrantSpendLimit.IsValid() {
		return fmt.Errorf("invalid feegrant_spend_limit")
	}
	if len(msg.FeegrantSpendLimit) > 0 && !msg.FeegrantSpendLimit.IsAllPositive() {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "feegrant_spend_limit amounts must be positive")
	}

	// feegrant_spend_limit_period if specified must be a valid (positive) period;
	// ignored if feegrant_spend_limit is not set or with_feegrant is false [MOD-DE-MSG-3-2]
	if msg.WithFeegrant && len(msg.FeegrantSpendLimit) > 0 && msg.FeegrantSpendLimitPeriod != nil && *msg.FeegrantSpendLimitPeriod <= 0 {
		return fmt.Errorf("feegrant_spend_limit_period must be a positive duration")
	}

	return nil
}

// ValidateBasic performs stateless validation on MsgRevokeDelegateAuthorization.
func (msg *MsgRevokeDelegateAuthorization) ValidateBasic() error {
	// corporation is mandatory
	if _, err := sdk.AccAddressFromBech32(msg.Corporation); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "corporation: %s", err)
	}

	// signer is mandatory
	if _, err := sdk.AccAddressFromBech32(msg.Signer); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "signer: %s", err)
	}

	// grantee is mandatory
	if _, err := sdk.AccAddressFromBech32(msg.Grantee); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "grantee: %s", err)
	}

	return nil
}

// ValidateBasic performs the stateless checks of MOD-DE-MSG-10-2.
func (msg *MsgGrantSponsorship) ValidateBasic() error {
	if _, err := sdk.AccAddressFromBech32(msg.Signer); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "signer: %s", err)
	}
	if msg.SponsoredCorporationId == 0 {
		return errorsmod.Wrap(ErrInvalidSponsorship, "sponsored_corporation_id must be set")
	}
	if len(msg.MsgTypes) > 0 {
		if err := ValidatePermittedMsgTypes(msg.MsgTypes, SponsorshipMsgTypes); err != nil {
			return err
		}
	}
	if len(msg.SpendLimit) > 0 && !msg.SpendLimit.IsValid() {
		return errorsmod.Wrap(ErrInvalidSpendLimit, "spend_limit")
	}
	if msg.Period != nil {
		if *msg.Period <= 0 {
			return errorsmod.Wrap(ErrInvalidSponsorship, "period must be a positive duration")
		}
		if len(msg.SpendLimit) == 0 || msg.Expiration == nil {
			return errorsmod.Wrap(ErrInvalidSponsorship, "period requires spend_limit and expiration")
		}
	}
	if len(msg.FeeSpendLimit) > 0 && !msg.FeeSpendLimit.IsValid() {
		return errorsmod.Wrap(ErrInvalidSpendLimit, "fee_spend_limit")
	}
	return nil
}

// ValidateBasic performs the stateless checks of MOD-DE-MSG-11-2.
func (msg *MsgRevokeSponsorship) ValidateBasic() error {
	if _, err := sdk.AccAddressFromBech32(msg.Corporation); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "corporation: %s", err)
	}
	if _, err := sdk.AccAddressFromBech32(msg.Signer); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "signer: %s", err)
	}
	if msg.SponsoredCorporationId == 0 {
		return errorsmod.Wrap(ErrInvalidSponsorship, "sponsored_corporation_id must be set")
	}
	return nil
}

// CanSpend reports whether addr can spend amt, reading only the denoms of amt.
func CanSpend(ctx context.Context, bk BankKeeper, addr sdk.AccAddress, amt sdk.Coins) bool {
	for _, c := range amt {
		if bk.SpendableCoin(ctx, addr, c.Denom).Amount.LT(c.Amount) {
			return false
		}
	}
	return true
}
