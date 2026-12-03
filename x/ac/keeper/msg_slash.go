package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// SlashParticipationTrustDeposit implements [MOD-AC-MSG-12].
func (k msgServer) SlashParticipationTrustDeposit(goCtx context.Context, msg *types.MsgSlashParticipationTrustDeposit) (*types.MsgSlashParticipationTrustDepositResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	// [MOD-AC-MSG-12-2-1] Basic checks.
	co, group, err := k.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT)
	if err != nil {
		return nil, err
	}
	p := msg.Participation()
	owner, err := k.vs.GetVerifiableServiceCorporationID(ctx, p.VsId)
	if err != nil {
		return nil, err
	}
	cs, err := k.cs.GetCredentialSchemaById(ctx, p.SchemaId)
	if err != nil {
		return nil, err
	}
	d, err := k.td.GetParticipation(ctx, p)
	if err != nil {
		return nil, err
	}
	if !d.Tu.IsPositive() {
		return nil, errorsmod.Wrapf(types.ErrInvalidSlash, "participation %s holds no trust units", p.String())
	}
	if debt, err := k.td.OpenNetworkDebt(ctx, owner); err != nil {
		return nil, err
	} else if debt {
		return nil, errorsmod.Wrapf(tdtypes.ErrOpenNetworkDebt, "corporation %d repays its network debt first", owner)
	}

	// [MOD-AC-MSG-12-2-2] Authority checks.
	controller, err := k.ec.EcosystemCorporationID(ctx, cs.EcosystemId)
	if err != nil {
		return nil, err
	}
	if co.Id != controller {
		if msg.Exclude {
			return nil, errorsmod.Wrapf(types.ErrNotEcosystemController, "only the controller of ecosystem %d excludes", cs.EcosystemId)
		}
		ok, err := k.validatorAncestorOf(ctx, &d, cs.EcosystemId, co.Id)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errorsmod.Wrapf(types.ErrNotAuthorized,
				"corporation %d is neither an active validator ancestor of participation %s nor the controller of ecosystem %d", co.Id, p.String(), cs.EcosystemId)
		}
	}

	// [MOD-AC-MSG-12-3] Execution.
	tuAmount := d.Tu.MulTruncate(msg.Percent)
	if !tuAmount.IsPositive() {
		return nil, errorsmod.Wrapf(types.ErrInvalidSlash, "%s of %s trust units rounds to 0", msg.Percent, d.Tu)
	}
	slashedFiat := tdtypes.SlashedFiat(d.FiatCost, tuAmount, d.Tu)
	change, err := k.td.RecordEcosystemSlash(ctx, p, tuAmount, slashedFiat, msg.Exclude)
	if err != nil {
		return nil, err
	}
	ev := events.New(types.ModuleName, types.EventTypeSlashParticipationTrustDeposit).
		Uint(events.AttrVsID, p.VsId).
		Uint(events.AttrSchemaID, p.SchemaId).
		Enum(events.AttrRole, p.Role).
		Uint(events.AttrCorporationID, owner).
		Dec(types.AttributeKeyTuAmount, tuAmount).
		Dec(types.AttributeKeySlashedFiat, slashedFiat).
		Bool(types.AttributeKeyExclude, msg.Exclude).
		Time(events.AttrNow, now)
	change.Attributes(ev)
	if err := ev.Msg(ctx, group, k.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)

	for _, id := range d.AccreditationIds {
		r, err := k.GetStoredAccreditation(ctx, id)
		if err != nil {
			return nil, err
		}
		if r.EffectiveFrom == 0 || r.Due(now) {
			continue
		}
		ev, err := k.revokeAccreditation(ctx, id, now)
		if err != nil {
			return nil, err
		}
		ev.Emit(ctx)
	}
	return &types.MsgSlashParticipationTrustDepositResponse{}, nil
}

// validatorAncestorOf is Option #1 of [MOD-AC-MSG-12-2-2]: corporationID, not
// barred in the ecosystem, holds an active validator ancestor of a validated
// entry of the participation. A barred ancestor gets the bar error.
func (k Keeper) validatorAncestorOf(ctx sdk.Context, d *tdtypes.ParticipationTrustDeposit, ecosystemID, corporationID uint64) (bool, error) {
	now := ctx.BlockTime()
	for _, id := range d.AccreditationIds {
		r, err := k.GetStoredAccreditation(ctx, id)
		if err != nil {
			return false, err
		}
		if r.EffectiveFrom == 0 || r.ValidatorAccreditationId == 0 || r.Due(now) {
			continue
		}
		ok, err := k.activeAncestor(ctx, id, &r, now, func(_ uint64, _ *types.AccreditationRecord, owner uint64) (bool, error) {
			return owner == corporationID, nil
		})
		if err != nil {
			return false, err
		}
		if ok {
			err := k.td.CheckEcosystemBar(ctx, ecosystemID, corporationID)
			if errorsmod.IsOf(err, tdtypes.ErrEcosystemBarred) {
				err = errorsmod.Wrap(err, "a barred validator ancestor does not slash")
			}
			return err == nil, err
		}
	}
	return false, nil
}
