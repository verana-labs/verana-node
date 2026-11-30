package types

import (
	"time"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func validateCorporationSigner(corporation, signer string) error {
	if _, err := sdk.AccAddressFromBech32(corporation); err != nil {
		return errorsmod.Wrapf(ErrInvalidRequest, "invalid corporation address: %s", err)
	}
	if _, err := sdk.AccAddressFromBech32(signer); err != nil {
		return errorsmod.Wrapf(ErrInvalidRequest, "invalid signer address: %s", err)
	}
	return nil
}

// validateTime refuses a timestamp the stored seconds cannot hold exactly.
func validateTime(name string, t *time.Time) error {
	if t != nil && t.Nanosecond() != 0 {
		return errorsmod.Wrapf(ErrInvalidRequest, "%s must be a whole number of seconds", name)
	}
	return nil
}

func (m *MsgCreateRootAccreditation) ValidateBasic() error {
	if err := validateCorporationSigner(m.Corporation, m.Signer); err != nil {
		return err
	}
	if m.SchemaId == 0 || m.VsId == 0 {
		return errorsmod.Wrap(ErrInvalidRequest, "schema_id and vs_id are mandatory")
	}
	if err := validateTime("effective_from", m.EffectiveFrom); err != nil {
		return err
	}
	return validateTime("effective_until", m.EffectiveUntil)
}

func (m *MsgSetAccreditationEffectiveUntil) ValidateBasic() error {
	if err := validateCorporationSigner(m.Corporation, m.Signer); err != nil {
		return err
	}
	if m.Id == 0 || m.EffectiveUntil == nil {
		return errorsmod.Wrap(ErrInvalidRequest, "id and effective_until are mandatory")
	}
	return validateTime("effective_until", m.EffectiveUntil)
}

func (m *MsgRevokeAccreditation) ValidateBasic() error {
	if err := validateCorporationSigner(m.Corporation, m.Signer); err != nil {
		return err
	}
	if m.Id == 0 {
		return errorsmod.Wrap(ErrInvalidRequest, "id is mandatory")
	}
	return nil
}

func (m *MsgSelfCreateAccreditation) ValidateBasic() error {
	if err := validateCorporationSigner(m.Corporation, m.Signer); err != nil {
		return err
	}
	if m.Role != tdtypes.AccreditationRole_ISSUER && m.Role != tdtypes.AccreditationRole_VERIFIER {
		return errorsmod.Wrapf(ErrInvalidRequest, "role must be ISSUER or VERIFIER, got %s", m.Role)
	}
	if m.ValidatorAccreditationId == 0 || m.VsId == 0 {
		return errorsmod.Wrap(ErrInvalidRequest, "validator_accreditation_id and vs_id are mandatory")
	}
	if m.Role == tdtypes.AccreditationRole_VERIFIER && (m.VerificationFees != 0 || m.ValidationFees != 0) {
		return errorsmod.Wrap(ErrInvalidRequest, "a VERIFIER entry charges no verification or validation fees")
	}
	if err := validateTime("effective_from", m.EffectiveFrom); err != nil {
		return err
	}
	return validateTime("effective_until", m.EffectiveUntil)
}
