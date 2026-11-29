package keeper

import (
	"context"
	"strings"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/de/types"
)

// SetVSAccountAuthorization implements [MOD-DE-MSG-5] for entry vs of
// corporationID, as currently configured: it adjusts the fee allowance and the
// operation budget by what cfg changes. The caller writes cfg on the entry.
func (k Keeper) SetVSAccountAuthorization(ctx context.Context, corporationID uint64, vs *types.VerifiableServiceView, cfg types.VSAccountConfig) error {
	account, err := sdk.AccAddressFromBech32(cfg.VsAccount)
	if err != nil {
		return errorsmod.Wrapf(types.ErrInvalidVSAccountConfig, "vs_account: %s", err)
	}
	if err := k.checkVSAccountConfig(ctx, corporationID, account, cfg); err != nil {
		return err
	}

	// [MOD-DE-MSG-5-4] Fee allowance, on the former account when the account changes.
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	current := vs.FeeSpendLimit
	var total sdk.Coins
	adjusted := false
	if vs.VsAccount != "" && vs.VsAccount != account.String() {
		if !current.Empty() {
			if _, err := k.adjustVSAccountFeeAllowance(ctx, corporationID, vs.VsAccount, nil, current); err != nil {
				return err
			}
		}
		if !cfg.FeeSpendLimit.Empty() {
			if total, err = k.adjustVSAccountFeeAllowance(ctx, corporationID, account.String(), cfg.FeeSpendLimit, nil); err != nil {
				return err
			}
		}
		adjusted = !current.Empty() || !cfg.FeeSpendLimit.Empty()
	} else if !cfg.FeeSpendLimit.Equal(current) {
		add, sub := coinsDelta(cfg.FeeSpendLimit, current)
		if total, err = k.adjustVSAccountFeeAllowance(ctx, corporationID, account.String(), add, sub); err != nil {
			return err
		}
		adjusted = true
	}

	// Operation budget: kept while the spend limit is unchanged.
	budget, found, err := k.vsRef.K.GetVsAccountBudget(ctx, vs.Id)
	if err != nil {
		return err
	}
	expiration := cycleEnd(sdkCtx.BlockTime(), cfg.Period)
	deleted, written := false, false
	switch {
	case cfg.SpendLimit.Empty():
		if found {
			if err := k.vsRef.K.RemoveVsAccountBudget(ctx, vs.Id); err != nil {
				return err
			}
			deleted = true
		}
	case !found || !budget.SpendLimit.Equal(cfg.SpendLimit):
		budget = types.VsAccountBudget{SpendLimit: cfg.SpendLimit, RemainingSpend: cfg.SpendLimit, Expiration: expiration}
		written = true
	case !sameDuration(cfg.Period, vs.Period):
		budget.Expiration = expiration
		written = true
	}
	if written {
		if err := k.vsRef.K.SetVsAccountBudget(ctx, vs.Id, budget); err != nil {
			return err
		}
	}

	if adjusted || deleted || written {
		ev := events.New(types.ModuleName, types.EventTypeSetVSAccountAuthorization).Uint(events.AttrVsID, vs.Id)
		emitVSAccountChange(sdkCtx, ev, written, budget.Expiration, deleted, adjusted, total)
	}
	return nil
}

// RevokeVSAccountAuthorization implements [MOD-DE-MSG-6] for entry vs: it
// subtracts the entry's contribution from the fee allowance of its VS account
// and deletes its budget. The caller clears the configuration on the entry.
func (k Keeper) RevokeVSAccountAuthorization(ctx context.Context, vs *types.VerifiableServiceView) error {
	if len(vs.MsgTypes) == 0 {
		return nil
	}
	var total sdk.Coins
	adjusted := !vs.FeeSpendLimit.Empty()
	if adjusted {
		var err error
		if total, err = k.adjustVSAccountFeeAllowance(ctx, vs.CorporationId, vs.VsAccount, nil, vs.FeeSpendLimit); err != nil {
			return err
		}
	}
	_, found, err := k.vsRef.K.GetVsAccountBudget(ctx, vs.Id)
	if err != nil {
		return err
	}
	if found {
		if err := k.vsRef.K.RemoveVsAccountBudget(ctx, vs.Id); err != nil {
			return err
		}
	}
	ev := events.New(types.ModuleName, types.EventTypeRevokeVSAccountAuthorization).Uint(events.AttrVsID, vs.Id)
	emitVSAccountChange(sdk.UnwrapSDKContext(ctx), ev, false, nil, found, adjusted, total)
	return nil
}

// checkVSAccountConfig runs the basic checks of [MOD-DE-MSG-5-2].
func (k Keeper) checkVSAccountConfig(ctx context.Context, corporationID uint64, account sdk.AccAddress, cfg types.VSAccountConfig) error {
	co, err := k.corporationKeeper().ResolveCorporationByID(ctx, corporationID)
	if err != nil {
		return err
	}
	if types.IsOwnPolicyAddress(co.PolicyAddress, account.String()) {
		return types.ErrOwnPolicyAddress
	}
	sponsored, found, err := k.corporationKeeper().GetCorporationByPolicyAddress(ctx, account.String())
	if err != nil {
		return err
	}
	if found {
		if has, err := k.Sponsorships.Has(ctx, collections.Join(corporationID, sponsored.Id)); err != nil || has {
			return slotErr(err, "is the policy_address of a corporation it sponsors")
		}
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if has, err := k.HasDelegateAuthorization(ctx, corporationID, account); err != nil || has {
		return orErr(err, types.ErrDelegateAuthzExistsMutex)
	}
	owner, found, err := k.vsRef.K.VsAccountCorporation(ctx, account)
	if err != nil {
		return err
	}
	if found && owner != corporationID {
		return errorsmod.Wrapf(types.ErrInvalidVSAccountConfig, "%s is the VS account of corporation %d", account, owner)
	}
	// The interim participant module keeps VS operator records on the same fee slot.
	for _, spelling := range []string{account.String(), strings.ToUpper(account.String())} {
		if has, err := k.VSOAByCorpOp.Has(ctx, collections.Join(corporationID, spelling)); err != nil || has {
			return orErr(err, types.ErrVSOperatorAuthzExists)
		}
	}
	return nil
}

// adjustVSAccountFeeAllowance implements [MOD-DE-MSG-5-5] with the signed delta
// split per denom into add and sub; it returns the new total.
func (k Keeper) adjustVSAccountFeeAllowance(ctx context.Context, corporationID uint64, account string, add, sub sdk.Coins) (sdk.Coins, error) {
	fg, err := k.getFeeGrant(ctx, collections.Join(corporationID, account))
	if err != nil {
		return nil, err
	}
	total := sdk.NewCoins()
	if fg != nil {
		total = fg.SpendLimit
	}
	total, negative := total.Add(add...).SafeSub(sub...)
	if negative {
		return nil, errorsmod.Wrapf(types.ErrInvalidVSAccountConfig, "fee allowance of %s would become negative", account)
	}
	if total.Empty() {
		return nil, k.RevokeFeeAllowance(ctx, corporationID, account)
	}
	period, err := k.vsRef.K.VsAccountFeePeriod(ctx)
	if err != nil {
		return nil, err
	}
	reset := sdk.UnwrapSDKContext(ctx).BlockTime().Add(period)
	return total, k.GrantFeeAllowance(ctx, corporationID, account, types.FeeAllowanceMsgTypes(), &reset, total, &period)
}

// emitVSAccountChange emits the DE-5 or DE-6 event: the budget expiration or
// its deletion, and the fee allowance total when the allowance changed.
func emitVSAccountChange(ctx sdk.Context, ev *events.Event, written bool, expiration *time.Time, deleted, adjusted bool, total sdk.Coins) {
	if written {
		ev.OptTime(types.AttributeKeyExpiration, expiration)
	}
	if deleted {
		ev.Bool(types.AttributeKeyBudgetDeleted, true)
	}
	if adjusted {
		if total.Empty() {
			ev.Str(types.AttributeKeyFeeAllowanceTotal, "0")
		} else {
			ev.Coins(types.AttributeKeyFeeAllowanceTotal, total)
		}
	}
	ev.Emit(ctx)
}

// coinsDelta splits next − prev per denom into its positive and negative parts.
func coinsDelta(next, prev sdk.Coins) (add, sub sdk.Coins) {
	add, sub = sdk.NewCoins(), sdk.NewCoins()
	for _, c := range next {
		if d := c.Amount.Sub(prev.AmountOf(c.Denom)); d.IsPositive() {
			add = add.Add(sdk.NewCoin(c.Denom, d))
		}
	}
	for _, c := range prev {
		if d := c.Amount.Sub(next.AmountOf(c.Denom)); d.IsPositive() {
			sub = sub.Add(sdk.NewCoin(c.Denom, d))
		}
	}
	return add, sub
}

func cycleEnd(now time.Time, period *time.Duration) *time.Time {
	if period == nil {
		return nil
	}
	t := now.Add(*period)
	return &t
}

func orErr(err, otherwise error) error {
	if err != nil {
		return err
	}
	return otherwise
}
