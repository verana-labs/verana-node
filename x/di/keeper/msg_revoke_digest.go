package keeper

import (
	"context"
	"errors"
	"time"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/di/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// authorityEntry is an entry of the authority set with the corporation owning it.
type authorityEntry struct {
	vsID          uint64
	corporationID uint64
}

// authoritySet is the authority_set of [MOD-DI-MSG-2-2-1]: the issuer's current
// entries with effective_from set, and every ancestor reached from them through
// validator_accreditation_id, keeping only active accreditations.
func (k Keeper) authoritySet(ctx sdk.Context, d *types.DigestRecord, now time.Time) (map[uint64]authorityEntry, error) {
	set := map[uint64]authorityEntry{}
	if d.SchemaId == 0 {
		return set, nil
	}
	p, err := k.td.GetParticipation(ctx, tdtypes.Participation{VsId: d.VsId, SchemaId: d.SchemaId, Role: tdtypes.AccreditationRole_ISSUER})
	if errors.Is(err, tdtypes.ErrParticipationTrustDepositNotFound) {
		return set, nil
	}
	if err != nil {
		return nil, err
	}
	seen := map[uint64]bool{}
	for _, id := range p.AccreditationIds {
		a, found, err := k.ac.K.AccreditationContext(ctx, id, now)
		if err != nil {
			return nil, err
		}
		if !found || !a.EffectiveFromSet {
			continue
		}
		for found && !seen[id] {
			seen[id] = true
			if a.Active {
				vs, err := k.vs.GetVerifiableService(ctx, a.VsId)
				if err != nil {
					return nil, err
				}
				set[id] = authorityEntry{vsID: a.VsId, corporationID: vs.CorporationId}
			}
			if id = a.ValidatorAccreditationId; id == 0 {
				break
			}
			if a, found, err = k.ac.K.AccreditationContext(ctx, id, now); err != nil {
				return nil, err
			}
		}
	}
	return set, nil
}

// mayRevoke is the condition on co.id of the delegate and group-proposal paths:
// the owner, the corporation of an entry of the authority set, or the
// corporation controlling the ecosystem of the schema.
func (k Keeper) mayRevoke(ctx sdk.Context, coID, ownerID uint64, d *types.DigestRecord, set map[uint64]authorityEntry) (bool, error) {
	if coID == ownerID {
		return true, nil
	}
	for _, e := range set {
		if e.corporationID == coID {
			return true, nil
		}
	}
	if d.SchemaId == 0 {
		return false, nil
	}
	cs, err := k.cs.GetCredentialSchemaById(ctx, d.SchemaId)
	if err != nil {
		return false, err
	}
	ecoCorp, err := k.ec.EcosystemCorporationID(ctx, cs.EcosystemId)
	return ecoCorp == coID, err
}

// RevokeDigest implements [MOD-DI-MSG-2] Revoke Digest.
func (ms msgServer) RevokeDigest(goCtx context.Context, msg *types.MsgRevokeDigest) (*types.MsgRevokeDigestResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	// [MOD-DI-MSG-2-2-1]
	d, err := ms.getDigest(ctx, msg.Digest)
	if err != nil {
		return nil, err
	}
	if d.Expires != 0 && d.Expires <= now.Unix() {
		return nil, errorsmod.Wrapf(types.ErrDigestExpired, "expired at %s", time.Unix(d.Expires, 0).UTC())
	}
	co, group, err := ms.co.ResolveSigner(ctx, msg.Corporation, msg.Signer)
	if err != nil {
		return nil, err
	}
	signer, err := sdk.AccAddressFromBech32(msg.Signer)
	if err != nil {
		return nil, err
	}
	set, err := ms.authoritySet(ctx, &d, now)
	if err != nil {
		return nil, err
	}
	owner, err := ms.vs.GetVerifiableService(ctx, d.VsId)
	if err != nil {
		return nil, err
	}

	switch {
	case msg.AccreditationId != 0:
		// VS account of an entry of the authority set.
		if group {
			return nil, errorsmod.Wrap(types.ErrRevokeNotAuthorized, "accreditation_id is only given by a VS account")
		}
		e, ok := set[msg.AccreditationId]
		if !ok {
			return nil, errorsmod.Wrapf(types.ErrNotInAuthoritySet, "accreditation %d", msg.AccreditationId)
		}
		if e.corporationID != co.Id {
			return nil, errorsmod.Wrapf(types.ErrRevokeNotAuthorized, "accreditation %d is not of corporation %d", msg.AccreditationId, co.Id)
		}
		vs, err := ms.vs.GetVerifiableService(ctx, e.vsID)
		if err != nil {
			return nil, err
		}
		perm := &detypes.AccreditationView{Id: msg.AccreditationId, Active: true}
		if err := ms.authorizeVSAccount(ctx, co, signer, perm, &vs, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST); err != nil {
			return nil, err
		}
	case !group && isVSAccount(&owner, signer):
		// VS account of the anchoring entry.
		if owner.CorporationId != co.Id {
			return nil, errorsmod.Wrapf(types.ErrRevokeNotAuthorized, "entry %d is not of corporation %d", owner.Id, co.Id)
		}
		if err := ms.authorizeVSAccount(ctx, co, signer, nil, &owner, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST); err != nil {
			return nil, err
		}
	default:
		// A delegate, or the corporation's group.
		ok, err := ms.mayRevoke(ctx, co.Id, owner.CorporationId, &d, set)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errorsmod.Wrapf(types.ErrRevokeNotAuthorized, "corporation %d", co.Id)
		}
		if !group {
			if err := ms.de.CheckDelegateAuthorization(ctx, co.Id, msg.Signer, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST, now); err != nil {
				return nil, err
			}
		}
	}

	// [MOD-DI-MSG-2-3] Revocation is irreversible; a second one is a no-op.
	if d.Revoked != 0 {
		return &types.MsgRevokeDigestResponse{}, nil
	}
	d.Revoked = now.Unix()
	if err := ms.Digests.Set(ctx, msg.Digest, d); err != nil {
		return nil, err
	}
	ev := events.New(types.ModuleName, types.EventTypeRevokeDigest).
		Bytes(types.AttributeKeyDigest, msg.Digest).
		Uint(events.AttrVsID, d.VsId).
		OptUint(events.AttrSchemaID, optID(d.SchemaId)).
		OptUint(events.AttrAccreditationID, optID(msg.AccreditationId)).
		Time(events.AttrNow, now)
	if group {
		if err := ev.Msg(ms.cdc, msg); err != nil {
			return nil, err
		}
	}
	ev.Emit(ctx)
	return &types.MsgRevokeDigestResponse{}, nil
}
