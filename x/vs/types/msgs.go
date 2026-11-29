package types

import (
	"math"
	"time"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	detypes "github.com/verana-labs/verana-node/x/de/types"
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
	if err := ValidateVid(m.Vid); err != nil {
		return err
	}
	return validateVsAccountGroup(m.VsAccount, m.VsAccountConfig())
}

// VsAccountConfig returns the VS account configuration group of m.
func (m *MsgRegisterVerifiableService) VsAccountConfig() detypes.VSAccountConfig {
	return detypes.VSAccountConfig{
		VsAccount: m.VsAccount, MsgTypes: m.VsAccountMsgTypes, SpendLimit: m.VsAccountSpendLimit,
		Period: m.VsAccountPeriod, FeeSpendLimit: m.VsAccountFeeSpendLimit,
	}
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
	if err := validateAddress("vs_account", m.VsAccount, true); err != nil {
		return err
	}
	return validateVsAccountGroup(m.VsAccount, m.VsAccountConfig())
}

// VsAccountConfig returns the VS account configuration group of m.
func (m *MsgUpdateVerifiableService) VsAccountConfig() detypes.VSAccountConfig {
	return detypes.VSAccountConfig{
		VsAccount: m.VsAccount, MsgTypes: m.VsAccountMsgTypes, SpendLimit: m.VsAccountSpendLimit,
		Period: m.VsAccountPeriod, FeeSpendLimit: m.VsAccountFeeSpendLimit,
	}
}

// validateVsAccountGroup runs the VS Account Authorization parameter checks of
// [MOD-VS-MSG-1-2-1]: vs_account_msg_types triggers the group and needs vs_account.
func validateVsAccountGroup(vsAccount string, cfg detypes.VSAccountConfig) error {
	if len(cfg.MsgTypes) == 0 {
		if !cfg.SpendLimit.Empty() || !cfg.FeeSpendLimit.Empty() || cfg.Period != nil {
			return errorsmod.Wrap(ErrInvalidRequest, "vs_account parameters require vs_account_msg_types")
		}
		return nil
	}
	if vsAccount == "" {
		return errorsmod.Wrap(ErrInvalidRequest, "vs_account_msg_types require vs_account")
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if p := cfg.Period; p != nil && (*p%time.Second != 0 || *p/time.Second > math.MaxUint32) {
		return errorsmod.Wrap(ErrInvalidRequest, "vs_account_period must be a whole number of seconds that fits uint32")
	}
	return nil
}

// ValidateBasic runs the stateless checks of [MOD-VS-MSG-3-2-1].
func (m *MsgRotateVerifiableIdentifier) ValidateBasic() error {
	if err := validateAddress("signer", m.Signer, false); err != nil {
		return err
	}
	if m.VsId == 0 {
		return errorsmod.Wrap(ErrInvalidRequest, "vs_id is required")
	}
	if m.Transition != nil && *m.Transition < 0 {
		return errorsmod.Wrap(ErrInvalidTransition, "transition must not be negative")
	}
	return ValidateVid(m.Vid)
}
