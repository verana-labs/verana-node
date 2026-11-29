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

// allowanceChange is the fee allowance total of account after an adjustment.
type allowanceChange struct {
	account string
	total   sdk.Coins
}

// SetVSAccountAuthorization implements [MOD-DE-MSG-5] for entry vs of
// corporationID, as currently configured: it adjusts the fee allowance and the
// operation budget by what cfg changes. The caller has run the checks it shares
// with [MOD-VS-MSG-1-2-1] and writes cfg on the entry.
func (k Keeper) SetVSAccountAuthorization(ctx context.Context, corporationID uint64, vs *types.VerifiableServiceView, cfg *types.VSAccountConfig) error {
	account, err := sdk.AccAddressFromBech32(cfg.VsAccount)
	if err != nil {
		return errorsmod.Wrapf(types.ErrInvalidVSAccountConfig, "vs_account: %s", err)
	}
	if err := k.checkVSAccountSlot(ctx, corporationID, account); err != nil {
		return err
	}

	// [MOD-DE-MSG-5-4] Fee allowance, on the former account when the account changes.
	current := vs.FeeSpendLimit
	var changed, former *allowanceChange
	if vs.VsAccount != "" && vs.VsAccount != account.String() {
		if !current.Empty() {
			if former, err = k.adjustVSAccountFeeAllowance(ctx, corporationID, vs.VsAccount, nil, current); err != nil {
				return err
			}
		}
		if !cfg.FeeSpendLimit.Empty() {
			if changed, err = k.adjustVSAccountFeeAllowance(ctx, corporationID, account.String(), cfg.FeeSpendLimit, nil); err != nil {
				return err
			}
		}
	} else if !cfg.FeeSpendLimit.Equal(current) {
		add, sub := coinsDelta(cfg.FeeSpendLimit, current)
		if changed, err = k.adjustVSAccountFeeAllowance(ctx, corporationID, account.String(), add, sub); err != nil {
			return err
		}
	}

	// Operation budget: kept while the spend limit is unchanged.
	budget, found, err := k.vsRef.K.GetVsAccountBudget(ctx, vs.Id)
	if err != nil {
		return err
	}
	expiration := cycleEnd(sdk.UnwrapSDKContext(ctx).BlockTime(), cfg.Period)
	deleted, written := false, false
	switch {
	case cfg.SpendLimit.Empty():
		if deleted, err = k.vsRef.K.RemoveVsAccountBudget(ctx, vs.Id); err != nil {
			return err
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

	if changed != nil || former != nil || deleted || written {
		ev := events.New(types.ModuleName, types.EventTypeSetVSAccountAuthorization).Uint(events.AttrVsID, vs.Id)
		if written {
			ev.OptTime(types.AttributeKeyExpiration, budget.Expiration)
		}
		emitVSAccountChange(sdk.UnwrapSDKContext(ctx), ev, deleted, changed, former)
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
	var changed *allowanceChange
	if !vs.FeeSpendLimit.Empty() {
		var err error
		if changed, err = k.adjustVSAccountFeeAllowance(ctx, vs.CorporationId, vs.VsAccount, nil, vs.FeeSpendLimit); err != nil {
			return err
		}
	}
	deleted, err := k.vsRef.K.RemoveVsAccountBudget(ctx, vs.Id)
	if err != nil {
		return err
	}
	if changed != nil || deleted {
		ev := events.New(types.ModuleName, types.EventTypeRevokeVSAccountAuthorization).Uint(events.AttrVsID, vs.Id)
		emitVSAccountChange(sdk.UnwrapSDKContext(ctx), ev, deleted, changed, nil)
	}
	return nil
}

// checkVSAccountSlot runs the checks of [MOD-DE-MSG-5-2] on the fee slot of
// corporationID to account that only MOD-DE can see.
func (k Keeper) checkVSAccountSlot(ctx context.Context, corporationID uint64, account sdk.AccAddress) error {
	sponsored, found, err := k.corporationKeeper().GetCorporationByPolicyAddress(ctx, account.String())
	if err != nil {
		return err
	}
	if found {
		if has, err := k.Sponsorships.Has(ctx, collections.Join(corporationID, sponsored.Id)); err != nil || has {
			return slotErr(err, "is the policy_address of a corporation it sponsors")
		}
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
// split per denom into add and sub.
func (k Keeper) adjustVSAccountFeeAllowance(ctx context.Context, corporationID uint64, account string, add, sub sdk.Coins) (*allowanceChange, error) {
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
	change := &allowanceChange{account: account, total: total}
	if total.Empty() {
		return change, k.RevokeFeeAllowance(ctx, corporationID, account)
	}
	period, err := k.vsRef.K.VsAccountFeePeriod(ctx)
	if err != nil {
		return nil, err
	}
	reset := sdk.UnwrapSDKContext(ctx).BlockTime().Add(period)
	return change, k.GrantFeeAllowance(ctx, corporationID, account, types.FeeAllowanceMsgTypes(), &reset, total, &period)
}

// emitVSAccountChange completes and emits the DE-5 or DE-6 event: the budget
// deletion, and the total of every fee allowance the call adjusted.
func emitVSAccountChange(ctx sdk.Context, ev *events.Event, deleted bool, changed, former *allowanceChange) {
	if deleted {
		ev.Bool(types.AttributeKeyBudgetDeleted, true)
	}
	if changed != nil {
		ev.Str(types.AttributeKeyFeeAllowanceTotal, coinsOrZero(changed.total))
	}
	if former != nil {
		ev.Str(types.AttributeKeyFormerVsAccount, former.account).
			Str(types.AttributeKeyFormerFeeAllowanceTotal, coinsOrZero(former.total))
	}
	ev.Emit(ctx)
}

func coinsOrZero(c sdk.Coins) string {
	if c.Empty() {
		return "0"
	}
	return c.String()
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

// VSAccountFeeAllowance returns the spend limit of the FeeGrant of
// corporationID to account, empty when there is none; it fails when the
// FeeGrant has no on-chain allowance.
func (k Keeper) VSAccountFeeAllowance(ctx context.Context, corporationID uint64, account string) (sdk.Coins, error) {
	fg, err := k.getFeeGrant(ctx, collections.Join(corporationID, account))
	if err != nil || fg == nil {
		return nil, err
	}
	if fk := k.feegrantKeeper(); fk != nil {
		granter, grantee, err := k.feeGrantAddrs(ctx, corporationID, account)
		if err != nil {
			return nil, err
		}
		if a, err := fk.GetAllowance(ctx, granter, grantee); err != nil || a == nil {
			return nil, errorsmod.Wrapf(types.ErrInvalidVSAccountConfig, "the fee grant of corporation %d to %s has no on-chain allowance", corporationID, account)
		}
	}
	return fg.SpendLimit, nil
}
