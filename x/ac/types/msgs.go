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
