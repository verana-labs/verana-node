package types

import (
	"time"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

func validateAddress(field, addr string, optional bool) error {
	if addr == "" && optional {
		return nil
	}
	if _, err := sdk.AccAddressFromBech32(addr); err != nil {
		return errorsmod.Wrapf(ErrInvalidRequest, "invalid %s: %s", field, err)
	}
	return nil
}

// ValidateBasic runs the stateless checks of [MOD-VS-MSG-1-2-1].
func (m *MsgRegisterVerifiableService) ValidateBasic() error {
	if err := validateAddress("corporation", m.Corporation, false); err != nil {
		return err
	}
	if err := validateAddress("signer", m.Signer, false); err != nil {
		return err
	}
	if err := validateAddress("vs_account", m.VsAccount, true); err != nil {
		return err
	}
	return ValidateVid(m.Vid)
}

// ValidateBasic runs the stateless checks of [MOD-VS-MSG-2-2-1].
func (m *MsgUpdateVerifiableService) ValidateBasic() error {
	if err := validateAddress("corporation", m.Corporation, false); err != nil {
		return err
	}
	if err := validateAddress("signer", m.Signer, false); err != nil {
		return err
	}
	if m.VsId == 0 {
		return errorsmod.Wrap(ErrInvalidRequest, "vs_id is required")
	}
	return validateAddress("vs_account", m.VsAccount, true)
}

// ValidateBasic runs the stateless checks of [MOD-VS-MSG-3-2-1].
func (m *MsgRotateVerifiableIdentifier) ValidateBasic() error {
	if err := validateAddress("signer", m.Signer, false); err != nil {
		return err
	}
	if m.VsId == 0 {
		return errorsmod.Wrap(ErrInvalidRequest, "vs_id is required")
	}
	if m.Transition != nil && (*m.Transition < 0 || *m.Transition%time.Second != 0) {
		return errorsmod.Wrap(ErrInvalidTransition, "transition must be a non-negative whole number of seconds")
	}
	return ValidateVid(m.Vid)
}
