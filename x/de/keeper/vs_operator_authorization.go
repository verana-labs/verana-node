package keeper

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/de/types"
)

// GrantVSOperatorAuthorization implements v4 MOD-DE-MSG-5. It is a module-call
// only method: the caller (PP lifecycle handlers) resolves co.id via
// AUTHZ-CHECK-5 and passes the full ParticipantAuthorizationRecord. No
// Participant state is read here; the recompute reads the participant view.
func (k Keeper) GrantVSOperatorAuthorization(
	ctx context.Context,
	corporationID uint64,
	vsOperator string,
	record types.ParticipantAuthorizationRecord,
) error {
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	// v4 MOD-DE-MSG-5-2 basic checks.
	if corporationID == 0 {
		return fmt.Errorf("corporation_id cannot be 0")
	}
	if vsOperator == "" {
		return fmt.Errorf("vs_operator cannot be empty")
	}
	vsOperatorAddr, err := sdk.AccAddressFromBech32(vsOperator)
	if err != nil {
		return fmt.Errorf("invalid vs_operator address: %w", err)
	}
	// Stored and indexed in its canonical spelling.
	vsOperator = vsOperatorAddr.String()
	// vs_operator MUST NOT be the corporation's own policy_address.
	co, err := k.corporationKeeper().ResolveCorporationByID(ctx, corporationID)
	if err != nil {
		return fmt.Errorf("resolve corporation %d: %w", corporationID, err)
	}
	if types.IsOwnPolicyAddress(co.PolicyAddress, vsOperator) {
		return types.ErrOwnPolicyAddress
	}
	if err := k.checkNotSponsored(ctx, corporationID, vsOperator); err != nil {
		return err
	}
	if len(record.SpendLimit) > 0 && !record.SpendLimit.IsValid() {
		return fmt.Errorf("invalid spend_limit")
	}
	if record.WithFeegrant {
		if len(record.FeeSpendLimit) == 0 || !record.FeeSpendLimit.IsValid() || !record.FeeSpendLimit.IsAllPositive() {
			return types.ErrInvalidFeeSpendLimit
		}
	} else if len(record.FeeSpendLimit) > 0 {
		return types.ErrInvalidFeeSpendLimit
	}
	if record.Period != nil {
		if *record.Period <= 0 {
			return fmt.Errorf("period must be a positive duration")
		}
		if len(record.SpendLimit) == 0 {
			return fmt.Errorf("period requires spend_limit")
		}
	}
	if record.Expiration != nil && record.Period == nil {
		return fmt.Errorf("expiration requires period")
	}

	// record.participant_id MUST NOT already exist anywhere (global uniqueness).
	if record.ParticipantId == 0 {
		return fmt.Errorf("record participant_id cannot be 0")
	}
	has, err := k.VSOAByParticipant.Has(ctx, record.ParticipantId)
	if err != nil {
		return fmt.Errorf("failed to check participant index: %w", err)
	}
	if has {
		return types.ErrParticipantRecordExists
	}

	// record.msg_types non-empty and only VS account values.
	if err := types.ValidateMsgTypes(record.MsgTypes, types.VerifiableServiceMsgTypes); err != nil {
		return err
	}

	// Mutual exclusivity: no DelegateAuthorization may exist for
	// (corporation_id, vs_operator).
	hasDA, err := k.DelegateAuthorizations.Has(ctx, collections.Join(corporationID, vsOperatorAddr))
	if err != nil {
		return fmt.Errorf("failed to check DelegateAuthorization: %w", err)
	}
	if hasDA {
		return types.ErrDelegateAuthzExistsMutex
	}
	// The VS account of a service entry holds the same fee slot.
	if owner, found, err := k.vsRef.K.VsAccountCorporation(ctx, vsOperatorAddr); err != nil || (found && owner == corporationID) {
		return orErr(err, types.ErrVSOperatorAuthzExists)
	}

	// Single-corp constraint: no other VSOperatorAuthorization may exist where
	// vs_operator == vsOperator AND corporation_id != corporationID.
	ownerCorp, err := k.VSOACorpByOperator.Get(ctx, vsOperator)
	if err != nil && !errors.Is(err, collections.ErrNotFound) {
		return fmt.Errorf("failed to read vs_operator index: %w", err)
	}
	if err == nil && ownerCorp != corporationID {
		return types.ErrVSOAOtherCorporation
	}

	// v4 MOD-DE-MSG-5-4 execution: load or create the VSOperatorAuthorization for
	// (corporation_id, vs_operator); a new entry gets a fresh vsoa.id, an
	// existing one preserves it.
	vsoa, found, err := k.getVSOAByCorpOp(ctx, corporationID, vsOperator)
	if err != nil {
		return err
	}
	if !found {
		id, err := k.nextVSOAID(ctx)
		if err != nil {
			return err
		}
		vsoa = types.VSOperatorAuthorization{
			Id:            id,
			CorporationId: corporationID,
			VsOperator:    vsOperator,
		}
	}

	if len(record.SpendLimit) > 0 {
		record.RemainingSpend = record.SpendLimit
	}

	vsoa.Records = append(vsoa.Records, record)

	if err := k.VSOperatorAuthorizations.Set(ctx, vsoa.Id, vsoa); err != nil {
		return fmt.Errorf("failed to set VSOperatorAuthorization: %w", err)
	}
	if err := k.VSOAByCorpOp.Set(ctx, collections.Join(corporationID, vsOperator), vsoa.Id); err != nil {
		return fmt.Errorf("failed to set VSOA index: %w", err)
	}
	if err := k.VSOACorpByOperator.Set(ctx, vsOperator, corporationID); err != nil {
		return fmt.Errorf("failed to set vs_operator index: %w", err)
	}
	if err := k.VSOAByParticipant.Set(ctx, record.ParticipantId, vsoa.Id); err != nil {
		return fmt.Errorf("failed to set participant index: %w", err)
	}

	// v4 MOD-DE-MSG-5-5: recompute the chain-level fee allowance.
	if err := k.recomputeFeeAllowance(ctx, vsoa); err != nil {
		return err
	}

	sdkCtx.EventManager().EmitEvent(
		sdk.NewEvent(
			types.EventTypeGrantVSOperatorAuthorization,
			sdk.NewAttribute(types.AttributeKeyVsoaID, strconv.FormatUint(vsoa.Id, 10)),
			sdk.NewAttribute(types.AttributeKeyCorporationID, strconv.FormatUint(corporationID, 10)),
			sdk.NewAttribute(types.AttributeKeyVsOperator, vsOperator),
			sdk.NewAttribute(types.AttributeKeyParticipantID, strconv.FormatUint(record.ParticipantId, 10)),
			sdk.NewAttribute(types.AttributeKeyTimestamp, sdkCtx.BlockTime().String()),
		),
	)
	return nil
}

// RevokeVSOperatorAuthorization implements v4 MOD-DE-MSG-6. Locates the unique
// ParticipantAuthorizationRecord by participant_id and removes it; a no-op when
// no record exists. The VSOperatorAuthorization is deleted when its last record
// is removed (a later grant for the same (corp_id, vs_operator) mints a fresh
// vsoa.id).
func (k Keeper) RevokeVSOperatorAuthorization(ctx context.Context, participantID uint64) error {
	sdkCtx := sdk.UnwrapSDKContext(ctx)

	vsoaID, err := k.VSOAByParticipant.Get(ctx, participantID)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			// No record for this participant — no-op.
			return nil
		}
		return fmt.Errorf("failed to read participant index %d: %w", participantID, err)
	}
	vsoa, err := k.VSOperatorAuthorizations.Get(ctx, vsoaID)
	if err != nil {
		return fmt.Errorf("failed to load VSOperatorAuthorization %d: %w", vsoaID, err)
	}

	newRecords := make([]types.ParticipantAuthorizationRecord, 0, len(vsoa.Records))
	for _, r := range vsoa.Records {
		if r.ParticipantId != participantID {
			newRecords = append(newRecords, r)
		}
	}
	vsoa.Records = newRecords

	if err := k.VSOAByParticipant.Remove(ctx, participantID); err != nil {
		return fmt.Errorf("failed to remove participant index: %w", err)
	}

	if len(vsoa.Records) == 0 {
		if err := k.VSOperatorAuthorizations.Remove(ctx, vsoaID); err != nil {
			return fmt.Errorf("failed to remove VSOperatorAuthorization: %w", err)
		}
		if err := k.VSOAByCorpOp.Remove(ctx, collections.Join(vsoa.CorporationId, vsoa.VsOperator)); err != nil {
			return fmt.Errorf("failed to remove VSOA index: %w", err)
		}
		if err := k.VSOACorpByOperator.Remove(ctx, vsoa.VsOperator); err != nil {
			return fmt.Errorf("failed to remove vs_operator index: %w", err)
		}
	} else {
		if err := k.VSOperatorAuthorizations.Set(ctx, vsoaID, vsoa); err != nil {
			return fmt.Errorf("failed to update VSOperatorAuthorization: %w", err)
		}
	}

	// v4 MOD-DE-MSG-5-5: recompute the chain-level fee allowance (revokes it when
	// no with_feegrant record remains).
	if err := k.recomputeFeeAllowance(ctx, vsoa); err != nil {
		return err
	}

	sdkCtx.EventManager().EmitEvent(
		sdk.NewEvent(
			types.EventTypeRevokeVSOperatorAuthorization,
			sdk.NewAttribute(types.AttributeKeyVsoaID, strconv.FormatUint(vsoaID, 10)),
			sdk.NewAttribute(types.AttributeKeyCorporationID, strconv.FormatUint(vsoa.CorporationId, 10)),
			sdk.NewAttribute(types.AttributeKeyVsOperator, vsoa.VsOperator),
			sdk.NewAttribute(types.AttributeKeyParticipantID, strconv.FormatUint(participantID, 10)),
			sdk.NewAttribute(types.AttributeKeyTimestamp, sdkCtx.BlockTime().String()),
		),
	)
	return nil
}

// SyncVSOperatorAuthorization implements [MOD-DE-MSG-9]. Starts the
// operation-budget cycle of the record on first activation and recomputes the
// aggregate fee allowance of its VSOA; a no-op when no record exists.
func (k Keeper) SyncVSOperatorAuthorization(ctx context.Context, participantID uint64) error {
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	now := sdkCtx.BlockTime()

	vsoaID, err := k.VSOAByParticipant.Get(ctx, participantID)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			// No record for this participant — no-op.
			return nil
		}
		return fmt.Errorf("failed to read participant index %d: %w", participantID, err)
	}
	vsoa, err := k.VSOperatorAuthorizations.Get(ctx, vsoaID)
	if err != nil {
		return fmt.Errorf("failed to load VSOperatorAuthorization %d: %w", vsoaID, err)
	}

	for i := range vsoa.Records {
		rec := &vsoa.Records[i]
		if rec.ParticipantId != participantID {
			continue
		}
		if rec.Period != nil && rec.Expiration == nil {
			exp := now.Add(*rec.Period)
			rec.Expiration = &exp
			if err := k.VSOperatorAuthorizations.Set(ctx, vsoaID, vsoa); err != nil {
				return fmt.Errorf("failed to update VSOperatorAuthorization: %w", err)
			}
		}
		break
	}

	if err := k.recomputeFeeAllowance(ctx, vsoa); err != nil {
		return err
	}

	sdkCtx.EventManager().EmitEvent(
		sdk.NewEvent(
			types.EventTypeUpdateVSOperatorAuthorization,
			sdk.NewAttribute(types.AttributeKeyVsoaID, strconv.FormatUint(vsoaID, 10)),
			sdk.NewAttribute(types.AttributeKeyCorporationID, strconv.FormatUint(vsoa.CorporationId, 10)),
			sdk.NewAttribute(types.AttributeKeyVsOperator, vsoa.VsOperator),
			sdk.NewAttribute(types.AttributeKeyParticipantID, strconv.FormatUint(participantID, 10)),
			sdk.NewAttribute(types.AttributeKeyTimestamp, now.String()),
		),
	)
	return nil
}

// recomputeFeeAllowance implements v4 MOD-DE-MSG-5-5: one PeriodicAllowance over
// the live feegrant records (union of msg_types, sum of fee_spend_limit), their
// window ends queued. None left: revoke. Unchanged with an allowance in the
// slot: kept.
func (k Keeper) recomputeFeeAllowance(ctx context.Context, vsoa types.VSOperatorAuthorization) error {
	period, err := k.vsRef.K.VsAccountFeePeriod(ctx)
	if err != nil {
		return fmt.Errorf("failed to read vs_account_fee_period: %w", err)
	}

	total := sdk.NewCoins()
	seen := make(map[types.MsgType]bool)
	feegrantMsgTypes := make([]types.MsgType, 0)
	for _, r := range vsoa.Records {
		if !r.WithFeegrant {
			continue
		}
		pv, found := k.participantKeeper().ViewParticipant(ctx, r.ParticipantId)
		if !found || (!pv.Active && !pv.Future) {
			continue
		}
		if pv.EffectiveUntil != nil {
			if err := k.WindowEndQueue.Set(ctx, collections.Join(*pv.EffectiveUntil, r.ParticipantId)); err != nil {
				return fmt.Errorf("failed to schedule window end: %w", err)
			}
		}
		for _, mt := range r.MsgTypes {
			if !seen[mt] {
				seen[mt] = true
				feegrantMsgTypes = append(feegrantMsgTypes, mt)
			}
		}
		total = total.Add(r.FeeSpendLimit...)
	}

	if len(feegrantMsgTypes) == 0 {
		return k.RevokeFeeAllowance(ctx, vsoa.CorporationId, vsoa.VsOperator)
	}
	fg, err := k.getFeeGrant(ctx, collections.Join(vsoa.CorporationId, vsoa.VsOperator))
	if err != nil {
		return err
	}
	if fg != nil && fg.SpendLimit.Equal(total) && sameMsgTypes(fg.MsgTypes, feegrantMsgTypes) {
		held, err := k.slotHeld(ctx, vsoa.CorporationId, vsoa.VsOperator)
		if err != nil || held {
			return err
		}
	}
	reset := sdk.UnwrapSDKContext(ctx).BlockTime().Add(period)
	return k.GrantFeeAllowance(ctx, vsoa.CorporationId, vsoa.VsOperator, feegrantMsgTypes, &reset, total, &period)
}

// sameMsgTypes reports whether a and b hold the same values; neither repeats one.
func sameMsgTypes(a, b []types.MsgType) bool {
	if len(a) != len(b) {
		return false
	}
	for _, mt := range b {
		if !slices.Contains(a, mt) {
			return false
		}
	}
	return true
}
