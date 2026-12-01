package keeper

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/collections"
	cerrors "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/gf/types"
)

// IncreaseActiveGovernanceFrameworkVersion implements MOD-GF-MSG-2.
func (ms msgServer) IncreaseActiveGovernanceFrameworkVersion(goCtx context.Context, msg *types.MsgIncreaseActiveGovernanceFrameworkVersion) (*types.MsgIncreaseActiveGovernanceFrameworkVersionResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	if msg.Network {
		return nil, ms.checkNetworkPath(msg.Signer)
	}
	ctx := sdk.UnwrapSDKContext(goCtx)

	coView, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION)
	if err != nil {
		return nil, err
	}

	sub, err := ms.resolveSubject(ctx, coView, msg.EcosystemId)
	if err != nil {
		return nil, err
	}

	nextVersion := sub.activeVersion + 1
	// Lookup next GFV via secondary index.
	var gfvID uint64
	switch sub.kind {
	case subjectEcosystem:
		gfvID, err = ms.GFVersionByEcosystem.Get(ctx, collections.Join(sub.ecosystemID, nextVersion))
	case subjectCorporation:
		gfvID, err = ms.GFVersionByCorporation.Get(ctx, collections.Join(sub.corporationID, nextVersion))
	}
	if err != nil {
		return nil, cerrors.Wrapf(types.ErrNoActivatableVersion, "no GFV for next version %d", nextVersion)
	}
	gfv, err := ms.GFVersion.Get(ctx, gfvID)
	if err != nil {
		return nil, fmt.Errorf("fetch gfv %d: %w", gfvID, err)
	}

	// Spec MOD-GF-MSG-2-2-1: a document for subject.language MUST exist on this version.
	hasDefaultLang, err := ms.GFDocumentByGFVLang.Has(ctx, collections.Join(gfv.Id, sub.language))
	if err != nil {
		return nil, fmt.Errorf("lookup gfd: %w", err)
	}
	if !hasDefaultLang {
		return nil, types.ErrMissingDefaultLang
	}

	// Execute MOD-GF-MSG-2-3.
	now := ctx.BlockTime()
	gfv.ActiveSince = &now
	if err := ms.GFVersion.Set(ctx, gfv.Id, gfv); err != nil {
		return nil, fmt.Errorf("persist gfv: %w", err)
	}

	switch sub.kind {
	case subjectEcosystem:
		if err := ms.ecosystemKeeper().SetEcosystemActiveVersion(ctx, sub.ecosystemID, nextVersion); err != nil {
			return nil, fmt.Errorf("update ecosystem active version: %w", err)
		}
	case subjectCorporation:
		if err := ms.corporationKeeper().SetActiveVersion(ctx, sub.corporationID, nextVersion); err != nil {
			return nil, fmt.Errorf("update corporation active version: %w", err)
		}
	}

	if err := events.EmitWithMsg(ctx, sdk.NewEvent(
		types.EventTypeIncreaseGFActive,
		sdk.NewAttribute(types.AttributeKeyCorporation, msg.Corporation),
		sdk.NewAttribute(types.AttributeKeySigner, msg.Signer),
		sdk.NewAttribute(types.AttributeKeyEcosystemID, fmt.Sprintf("%d", msg.EcosystemId)),
		sdk.NewAttribute(types.AttributeKeyGFVersionID, fmt.Sprintf("%d", gfv.Id)),
		sdk.NewAttribute(types.AttributeKeyVersion, fmt.Sprintf("%d", nextVersion)),
		sdk.NewAttribute(types.AttributeKeyActiveSince, now.Format(time.RFC3339)),
	), group, ms.cdc, msg); err != nil {
		return nil, err
	}

	return &types.MsgIncreaseActiveGovernanceFrameworkVersionResponse{}, nil
}
