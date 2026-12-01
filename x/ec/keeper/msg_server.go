package keeper

import (
	"context"
	"fmt"

	"cosmossdk.io/collections"
	"cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/ec/types"
)

type msgServer struct{ Keeper }

func NewMsgServerImpl(keeper Keeper) types.MsgServer { return &msgServer{Keeper: keeper} }

var _ types.MsgServer = msgServer{}

// authorize runs AUTHZ-CHECK-5 (with GF-CHECK-1), then AUTHZ-CHECK-1 for a
// delegate signer, and returns the resolved corporation and whether the signer
// is on the group-proposal path.
func (ms msgServer) authorize(ctx sdk.Context, corporation, signer string, msgType detypes.MsgType) (types.CorporationView, bool, error) {
	co, group, err := ms.coKeeper.ResolveSigner(ctx, corporation, signer)
	if err != nil || group {
		return co, group, err
	}
	if err := ms.delegationKeeper.CheckDelegateAuthorization(ctx, co.Id, signer, msgType, ctx.BlockTime()); err != nil {
		return types.CorporationView{}, false, fmt.Errorf("authorization check failed: %w", err)
	}
	return co, false, nil
}

// CreateEcosystem implements MOD-ES-MSG-1.
//
// Order of operations (atomic — any error rolls back the whole tx):
//  1. ValidateBasic.
//  2. AUTHZ-CHECK: delegationKeeper.CheckDelegateAuthorization for the
//     (corporation, signer, msgTypeURL) tuple, skipped on the group-proposal path.
//  3. AUTHZ-CHECK-5: resolve msg.Corporation policy_address → co.id; reject
//     if no Corporation is registered for the corporation account.
//  4. DID consistency precondition (MOD-ES-MSG-1-2-1): for every existing
//     Ecosystem entry with the same did, its corporation_id MUST equal
//     co.Id; else abort. (NOT a DID-uniqueness check — same did may be
//     shared across ecosystems controlled by the same Corporation.)
//  5. Allocate ec.id, persist Ecosystem + (did, corp_id) consistency index.
//  6. Call gfKeeper.CreateInitialGFVersionForEcosystem (seeds v1 GFV + GFD).
//  7. Emit create_ecosystem event.
func (ms msgServer) CreateEcosystem(goCtx context.Context, msg *types.MsgCreateEcosystem) (*types.MsgCreateEcosystemResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	co, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM)
	if err != nil {
		return nil, err
	}

	if err := ms.assertDIDConsistent(ctx, msg.Did, co.Id, 0); err != nil {
		return nil, err
	}
	// [MOD-ES-MSG-1-2-1] DID ownership invariant: cross-check Participant + Corporation.did.
	if err := ms.assertNoForeignDIDOwnerES(ctx, msg.Did, co.Id); err != nil {
		return nil, err
	}

	ecID, err := ms.GetNextID(ctx, "ec")
	if err != nil {
		return nil, err
	}
	ec := types.Ecosystem{
		Id:            ecID,
		Did:           msg.Did,
		CorporationId: co.Id,
		Created:       now,
		Modified:      now,
		Archived:      false,
		Language:      msg.Language,
		ActiveVersion: 1,
	}
	if has, err := ms.Ecosystem.Has(ctx, ec.Id); err != nil {
		return nil, fmt.Errorf("check ecosystem id %d: %w", ec.Id, err)
	} else if has {
		return nil, fmt.Errorf("ecosystem id %d already exists (counter desync)", ec.Id)
	}
	if err := ms.Ecosystem.Set(ctx, ec.Id, ec); err != nil {
		return nil, fmt.Errorf("persist ecosystem: %w", err)
	}
	if err := ms.EcosystemByDIDCorp.Set(ctx, collections.Join(msg.Did, ec.Id), co.Id); err != nil {
		return nil, fmt.Errorf("persist (did,id) index: %w", err)
	}

	if err := ms.gfKeeper.CreateInitialGFVersionForEcosystem(ctx, ec.Id, msg.Language, msg.DocUrl, msg.DocDigestSri); err != nil {
		return nil, fmt.Errorf("seed initial GF version: %w", err)
	}

	if err := events.EmitWithMsg(ctx, sdk.NewEvent(
		types.EventTypeCreateEcosystem,
		sdk.NewAttribute(types.AttributeKeyEcosystemID, fmt.Sprintf("%d", ec.Id)),
		sdk.NewAttribute(types.AttributeKeyCorporationID, fmt.Sprintf("%d", co.Id)),
		sdk.NewAttribute(types.AttributeKeySigner, msg.Signer),
		sdk.NewAttribute(types.AttributeKeyDID, msg.Did),
		sdk.NewAttribute(types.AttributeKeyLanguage, msg.Language),
	), group, ms.cdc, msg); err != nil {
		return nil, err
	}

	return &types.MsgCreateEcosystemResponse{EcosystemId: ec.Id}, nil
}

// UpdateEcosystem implements MOD-ES-MSG-2.
//
// Spec MSG-2-3 literally reads "set ecosystem.did = did; ecosystem.modified =
// now". This implementation short-circuits on a no-op did rotation — same as
// MOD-CO's UpdateCorporation: AUTHZ-CHECK still runs so unauthorized
// delegates can't even attempt a no-op write, but persist + event are
// skipped and `modified` is NOT bumped. Deliberate deviation from spec
// literal for ergonomics; matches MOD-CO precedent.
func (ms msgServer) UpdateEcosystem(goCtx context.Context, msg *types.MsgUpdateEcosystem) (*types.MsgUpdateEcosystemResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	co, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_UPDATE_ECOSYSTEM)
	if err != nil {
		return nil, err
	}

	ec, err := ms.Ecosystem.Get(ctx, msg.Id)
	if err != nil {
		if errors.IsOf(err, collections.ErrNotFound) {
			return nil, errors.Wrapf(types.ErrEcosystemNotFound, "id %d", msg.Id)
		}
		return nil, fmt.Errorf("get ecosystem: %w", err)
	}
	if ec.CorporationId != co.Id {
		return nil, errors.Wrapf(types.ErrUnauthorizedDelegate, "ecosystem %d controlled by corporation %d, signer is corporation %d", ec.Id, ec.CorporationId, co.Id)
	}

	if ec.Did == msg.Did {
		return &types.MsgUpdateEcosystemResponse{}, nil
	}

	if err := ms.assertDIDConsistent(ctx, msg.Did, co.Id, ec.Id); err != nil {
		return nil, err
	}
	// [MOD-ES-MSG-2-2-1] DID ownership invariant: cross-check Participant + Corporation.did.
	if err := ms.assertNoForeignDIDOwnerES(ctx, msg.Did, co.Id); err != nil {
		return nil, err
	}

	// Keyed by ec.Id so a sibling still holding ec.Did keeps its own row.
	if err := ms.EcosystemByDIDCorp.Remove(ctx, collections.Join(ec.Did, ec.Id)); err != nil {
		return nil, fmt.Errorf("remove old (did,id) index: %w", err)
	}
	if err := ms.EcosystemByDIDCorp.Set(ctx, collections.Join(msg.Did, ec.Id), co.Id); err != nil {
		return nil, fmt.Errorf("set new (did,id) index: %w", err)
	}

	ec.Did = msg.Did
	ec.Modified = now
	if err := ms.Ecosystem.Set(ctx, ec.Id, ec); err != nil {
		return nil, fmt.Errorf("persist ecosystem: %w", err)
	}

	if err := events.EmitWithMsg(ctx, sdk.NewEvent(
		types.EventTypeUpdateEcosystem,
		sdk.NewAttribute(types.AttributeKeyEcosystemID, fmt.Sprintf("%d", ec.Id)),
		sdk.NewAttribute(types.AttributeKeyCorporationID, fmt.Sprintf("%d", co.Id)),
		sdk.NewAttribute(types.AttributeKeySigner, msg.Signer),
		sdk.NewAttribute(types.AttributeKeyDID, ec.Did),
	), group, ms.cdc, msg); err != nil {
		return nil, err
	}

	return &types.MsgUpdateEcosystemResponse{}, nil
}

// ArchiveEcosystem implements MOD-ES-MSG-3.
func (ms msgServer) ArchiveEcosystem(goCtx context.Context, msg *types.MsgArchiveEcosystem) (*types.MsgArchiveEcosystemResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	co, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_ARCHIVE_ECOSYSTEM)
	if err != nil {
		return nil, err
	}

	ec, err := ms.Ecosystem.Get(ctx, msg.Id)
	if err != nil {
		if errors.IsOf(err, collections.ErrNotFound) {
			return nil, errors.Wrapf(types.ErrEcosystemNotFound, "id %d", msg.Id)
		}
		return nil, fmt.Errorf("get ecosystem: %w", err)
	}
	if ec.CorporationId != co.Id {
		return nil, errors.Wrapf(types.ErrUnauthorizedDelegate, "ecosystem %d controlled by corporation %d, signer is corporation %d", ec.Id, ec.CorporationId, co.Id)
	}

	if ec.Archived == msg.Archive {
		return nil, errors.Wrapf(types.ErrAlreadyInTargetArchiveState, "ecosystem %d archived=%t", ec.Id, ec.Archived)
	}

	ec.Archived = msg.Archive
	ec.Modified = now
	if err := ms.Ecosystem.Set(ctx, ec.Id, ec); err != nil {
		return nil, fmt.Errorf("persist ecosystem: %w", err)
	}

	status := "archived"
	if !msg.Archive {
		status = "unarchived"
	}
	if err := events.EmitWithMsg(ctx, sdk.NewEvent(
		types.EventTypeArchiveEcosystem,
		sdk.NewAttribute(types.AttributeKeyEcosystemID, fmt.Sprintf("%d", ec.Id)),
		sdk.NewAttribute(types.AttributeKeyCorporationID, fmt.Sprintf("%d", co.Id)),
		sdk.NewAttribute(types.AttributeKeySigner, msg.Signer),
		sdk.NewAttribute(types.AttributeKeyDID, ec.Did),
		sdk.NewAttribute(types.AttributeKeyArchiveStatus, status),
	), group, ms.cdc, msg); err != nil {
		return nil, err
	}

	return &types.MsgArchiveEcosystemResponse{}, nil
}

// assertDIDConsistent rejects a did already controlled by a different
// corporation. selfID, if non-zero, excludes the ecosystem being updated.
func (k Keeper) assertDIDConsistent(ctx context.Context, did string, ownerCorpID uint64, selfID uint64) error {
	rng := collections.NewPrefixedPairRange[string, uint64](did)
	iter, err := k.EcosystemByDIDCorp.Iterate(ctx, rng)
	if err != nil {
		return fmt.Errorf("iterate (did,id) index: %w", err)
	}
	defer iter.Close()
	for ; iter.Valid(); iter.Next() {
		key, err := iter.Key()
		if err != nil {
			return fmt.Errorf("iter key: %w", err)
		}
		corpID, err := iter.Value()
		if err != nil {
			return fmt.Errorf("iter value: %w", err)
		}
		if selfID != 0 && key.K2() == selfID {
			continue
		}
		if corpID != ownerCorpID {
			return errors.Wrapf(types.ErrDIDOwnershipConflict, "did %q controlled by corporation %d", did, corpID)
		}
	}
	return nil
}
