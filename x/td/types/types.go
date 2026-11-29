package types

import (
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
)

// ValidateBasic implements sdk.Msg [MOD-TD-MSG-5-2-1].
func (msg *MsgSlashTrustDeposit) ValidateBasic() error {
	if _, err := sdk.AccAddressFromBech32(msg.Signer); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "invalid signer address (%s)", err)
	}
	if msg.CorporationId == 0 {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "corporation_id must be greater than 0")
	}
	if msg.Percent.IsNil() || !msg.Percent.IsPositive() || msg.Percent.GT(math.LegacyOneDec()) {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "percent must be greater than 0 and at most 1")
	}
	return nil
}

// ValidateBasic implements sdk.Msg [MOD-TD-MSG-6-1].
func (msg *MsgRepaySlash) ValidateBasic() error {
	if _, err := sdk.AccAddressFromBech32(msg.Corporation); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "invalid corporation address (%s)", err)
	}
	if _, err := sdk.AccAddressFromBech32(msg.Signer); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "invalid signer address (%s)", err)
	}
	if p, ok := msg.Participation(); ok {
		if err := p.Validate(); err != nil {
			return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, err.Error())
		}
	}
	return nil
}

// Participation returns the participation whose debt is repaid, false for the
// network debt (vs_id, schema_id and role all absent).
func (msg *MsgRepaySlash) Participation() (Participation, bool) {
	p := Participation{VsId: msg.VsId, SchemaId: msg.SchemaId, Role: msg.Role}
	return p, p != Participation{}
}

// ValidateBasic implements sdk.Msg [MOD-TD-MSG-8-1].
func (msg *MsgSetCorporationExclusion) ValidateBasic() error {
	if _, err := sdk.AccAddressFromBech32(msg.Signer); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "invalid signer address (%s)", err)
	}
	if msg.CorporationId == 0 {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "corporation_id must be greater than 0")
	}
	return nil
}
