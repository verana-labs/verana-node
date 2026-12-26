package keeper

import (
	"context"
	"fmt"
	"slices"
	"time"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/de/types"
)

// CheckDelegateAuthorization implements [AUTHZ-CHECK-1] for delegate acting for
// the corporation that AUTHZ-CHECK-5 resolved to corporationID: existence,
// expiration/period renewal, msg_type membership and GF-CHECK-2. The spend
// debit (step 3) is applied by ConsumeDelegateSpend once the handler knows the
// amount.
func (k Keeper) CheckDelegateAuthorization(
	ctx context.Context,
	corporationID uint64,
	delegate string,
	msgType types.MsgType,
	now time.Time,
) error {
	_, err := k.checkDelegateAuthorizationCore(ctx, corporationID, delegate, msgType, now)
	return err
}

// ConsumeDelegateSpend implements [AUTHZ-CHECK-1] step 3: it verifies the
// delegate authorization's remaining_spend covers the consumed amount and
// debits it (debitSpend). Callers pass what the method debits for the
// corporation, in every denom. It is a no-op when no spend_limit is configured. It reuses checkDelegateAuthorizationCore so the period-reset /
// expiry / msg_type invariant holds at debit time. The debit is reverted with
// the transaction if any later step in the handler fails.
func (k Keeper) ConsumeDelegateSpend(
	ctx context.Context,
	corporationID uint64,
	delegate string,
	msgType types.MsgType,
	now time.Time,
	amount sdk.Coins,
) error {
	if amount.IsZero() {
		return nil
	}
	da, err := k.checkDelegateAuthorizationCore(ctx, corporationID, delegate, msgType, now)
	if err != nil {
		return err
	}
	if len(da.SpendLimit) == 0 {
		return nil
	}
	if da.RemainingSpend, err = debitSpend(da.RemainingSpend, amount); err != nil {
		return err
	}
	if err := k.setDelegateAuthorization(ctx, da); err != nil {
		return fmt.Errorf("failed to debit delegate spend: %w", err)
	}
	return nil
}

// debitSpend returns remaining less amount. Every denom of amount must be
// covered: a denom the spend limit does not list is not.
func debitSpend(remaining, amount sdk.Coins) (sdk.Coins, error) {
	if !remaining.IsAllGTE(amount) {
		return nil, errorsmod.Wrapf(types.ErrAuthzSpendLimitExceeded, "spend %s exceeds remaining %s", amount, remaining)
	}
	return remaining.Sub(amount...), nil
}

// resetDelegateCycle starts a new cycle when the current one has ended [AUTHZ-CHECK-1].
func resetDelegateCycle(da *types.DelegateAuthorization, now time.Time) bool {
	if da.Expiration == nil || da.Period == nil || *da.Period <= 0 || da.Expiration.After(now) {
		return false
	}
	if len(da.SpendLimit) > 0 {
		da.RemainingSpend = da.SpendLimit
	}
	next := now.Add(*da.Period)
	da.Expiration = &next
	return true
}

// checkDelegateAuthorizationCore performs the period-renewal / expiration +
// msg_type checks and GF-CHECK-2, and returns the loaded DelegateAuthorization.
func (k Keeper) checkDelegateAuthorizationCore(
	ctx context.Context,
	corporationID uint64,
	delegate string,
	msgType types.MsgType,
	now time.Time,
) (types.DelegateAuthorization, error) {
	// 1. Load DelegateAuthorization by its (corporation_id, delegate) key.
	addr, err := sdk.AccAddressFromBech32(delegate)
	if err != nil {
		return types.DelegateAuthorization{}, types.ErrAuthzNotFound
	}
	da, found, err := k.getDelegateAuthorization(ctx, corporationID, addr)
	if err != nil {
		return types.DelegateAuthorization{}, err
	}
	if !found {
		return types.DelegateAuthorization{}, types.ErrAuthzNotFound
	}

	// 2. Expiration / period auto-renewal (AUTHZ-CHECK-1 step 2).
	if resetDelegateCycle(&da, now) {
		if err := k.setDelegateAuthorization(ctx, da); err != nil {
			return types.DelegateAuthorization{}, errorsmod.Wrap(err, "failed to persist authz renewal")
		}
	} else if da.Expiration != nil && !da.Expiration.After(now) {
		return types.DelegateAuthorization{}, types.ErrAuthzExpired
	}

	// 3. Check that the requested msg type is authorized.
	if !slices.Contains(da.MsgTypes, msgType) {
		return types.DelegateAuthorization{}, errorsmod.Wrapf(types.ErrAuthzMsgTypeNotFound, "%s", msgType)
	}

	// 4. GF-CHECK-2.
	if err := k.gfRef.K.CheckDelegateCGFAcceptance(ctx, corporationID, &da, now); err != nil {
		return types.DelegateAuthorization{}, err
	}

	return da, nil
}
