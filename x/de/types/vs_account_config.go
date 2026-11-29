package types

import errorsmod "cosmossdk.io/errors"

// Validate runs the stateless checks of [MOD-DE-MSG-5-2] on c.
func (c *VSAccountConfig) Validate() error {
	if err := ValidateMsgTypes(c.MsgTypes, VerifiableServiceMsgTypes); err != nil {
		return err
	}
	if !c.FeeSpendLimit.Empty() && !c.FeeSpendLimit.IsValid() {
		return errorsmod.Wrap(ErrInvalidVSAccountConfig, "fee_spend_limit amounts must be strictly positive")
	}
	if !c.SpendLimit.Empty() && !c.SpendLimit.IsValid() {
		return errorsmod.Wrap(ErrInvalidSpendLimit, "spend_limit")
	}
	if c.Period != nil && (*c.Period <= 0 || c.SpendLimit.Empty()) {
		return errorsmod.Wrap(ErrInvalidVSAccountConfig, "a period requires a spend_limit and must be positive")
	}
	return nil
}
