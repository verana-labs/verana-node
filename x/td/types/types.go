package types

import (
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
)

// ValidateBasic implements sdk.Msg; the handler checks the signer before the values.
func (msg *MsgSlashTrustDeposit) ValidateBasic() error {
	if _, err := sdk.AccAddressFromBech32(msg.Signer); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "invalid signer address (%s)", err)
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
		return p.Validate()
	}
	return nil
}

// Participation returns the participation whose debt is repaid, false for the
// network debt (vs_id, schema_id and role all absent).
func (msg *MsgRepaySlash) Participation() (Participation, bool) {
	p := Participation{VsId: msg.VsId, SchemaId: msg.SchemaId, Role: msg.Role}
	return p, p != Participation{}
}

// ValidateBasic implements sdk.Msg; the handler checks the signer before the values.
func (msg *MsgSetCorporationExclusion) ValidateBasic() error {
	if _, err := sdk.AccAddressFromBech32(msg.Signer); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "invalid signer address (%s)", err)
	}
	return nil
}
