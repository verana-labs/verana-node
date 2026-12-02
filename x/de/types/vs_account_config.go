package types

import (
	"math"
	"slices"
	"time"

	errorsmod "cosmossdk.io/errors"
)

// Validate runs the stateless checks of [MOD-DE-MSG-5-2] on c.
func (c *VSAccountConfig) Validate() error {
	if err := ValidateMsgTypes(c.MsgTypes, VerifiableServiceMsgTypes); err != nil {
		return err
	}
	if err := c.FeeSpendLimit.Validate(); err != nil {
		return errorsmod.Wrapf(ErrInvalidVSAccountConfig, "fee_spend_limit: %s", err)
	}
	if err := c.SpendLimit.Validate(); err != nil {
		return errorsmod.Wrapf(ErrInvalidSpendLimit, "spend_limit: %s", err)
	}
	if p := c.Period; p != nil && (*p <= 0 || *p%time.Second != 0 || *p/time.Second > math.MaxUint32 || c.SpendLimit.Empty()) {
		return errorsmod.Wrap(ErrInvalidVSAccountConfig, "a period requires a spend_limit and must be a positive whole number of seconds that fits uint32")
	}
	return nil
}

// Normalized returns c with copies of its limits sorted by denom: repeated CLI
// coin flags keep their order.
func (c VSAccountConfig) Normalized() VSAccountConfig {
	c.SpendLimit = slices.Clone(c.SpendLimit).Sort()
	c.FeeSpendLimit = slices.Clone(c.FeeSpendLimit).Sort()
	return c
}

// ResetCycle applies [AUTHZ-CHECK-3] step 5 at now to the budget of an entry
// whose period is period, and reports whether the cycle had ended.
func (b *VsAccountBudget) ResetCycle(now time.Time, period *time.Duration) bool {
	if period == nil || b.Expiration == nil || now.Before(*b.Expiration) {
		return false
	}
	b.RemainingSpend = b.SpendLimit
	next := now.Add(*period)
	b.Expiration = &next
	return true
}
