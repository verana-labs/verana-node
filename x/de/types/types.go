package types

import (
	"context"
	"time"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
)

// IsOwnPolicyAddress reports whether account is the corporation's
// policy_address.
func IsOwnPolicyAddress(policyAddress, account string) bool {
	return SameAccount(policyAddress, account)
}

// EndedByExpiry reports whether the entry has no period and its expiration is not later than now.
func (fg *FeeGrant) EndedByExpiry(now time.Time) bool {
	return fg.Period == nil && fg.Expiration != nil && !fg.Expiration.After(now)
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

	if len(msg.AuthzSpendLimit) > 0 && !msg.AuthzSpendLimit.IsValid() {
		return errorsmod.Wrap(ErrInvalidSpendLimit, "authz_spend_limit")
	}
	if len(msg.FeegrantSpendLimit) > 0 && !msg.FeegrantSpendLimit.IsValid() {
		return errorsmod.Wrap(ErrInvalidSpendLimit, "feegrant_spend_limit")
	}
	if p := msg.AuthzSpendLimitPeriod; p != nil && (*p <= 0 || *p%time.Second != 0) {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "authz_spend_limit_period must be a positive whole number of seconds")
	}
	if p := msg.FeegrantSpendLimitPeriod; p != nil && (*p <= 0 || *p%time.Second != 0) {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "feegrant_spend_limit_period must be a positive whole number of seconds")
	}
	if (msg.AuthzSpendLimitPeriod != nil || msg.FeegrantSpendLimitPeriod != nil) && msg.Expiration == nil {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "expiration must be set with a spend limit period")
	}
	// A fee allowance never cycles under an authorization that expires.
	if msg.FeegrantSpendLimitPeriod != nil && (len(msg.AuthzSpendLimit) == 0 || msg.AuthzSpendLimitPeriod == nil) {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "feegrant_spend_limit_period requires authz_spend_limit and authz_spend_limit_period")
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
		if *msg.Period <= 0 || *msg.Period%time.Second != 0 {
			return errorsmod.Wrap(ErrInvalidSponsorship, "period must be a positive whole number of seconds")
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
