package keeper

import (
	"context"

	"cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/co/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// CreateCorporation implements [MOD-CO-MSG-1]: the group and its policy, the
// Corporation, its first governance framework version and its own
// VerifiableService entry, in one transaction.
func (ms msgServer) CreateCorporation(goCtx context.Context, msg *types.MsgCreateCorporation) (*types.MsgCreateCorporationResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	// [MOD-CO-MSG-1-2-1] the identifier's checks, before the group exists.
	if err := ms.vsKeeper.CheckCorporationRegistration(ctx, msg.Vid, msg.VsAccount); err != nil {
		return nil, err
	}
	// [MOD-CO-MSG-1-2-1] the corporation accepts the network framework in force.
	ngfVersion, err := ms.gfKeeper.NetworkGFVersionInForce(ctx)
	if err != nil {
		return nil, err
	}
	if msg.NgfVersion != ngfVersion {
		return nil, errors.Wrapf(types.ErrNgfVersionNotInForce, "ngf_version %d, version in force %d", msg.NgfVersion, ngfVersion)
	}
	// [MOD-CO-MSG-1-2-2] the signer can pay the deposit.
	signer := sdk.MustAccAddressFromBech32(msg.Signer)
	deposit, err := ms.vsKeeper.CheckCorporationRegistrationDeposit(ctx, signer)
	if err != nil {
		return nil, err
	}

	groupMembers := make([]group.MemberRequest, len(msg.Members))
	for i, m := range msg.Members {
		groupMembers[i] = group.MemberRequest{
			Address:  m.Address,
			Weight:   m.Weight,
			Metadata: m.Metadata,
		}
	}
	groupResp, err := ms.groupKeeper.CreateGroupWithPolicy(ctx, &group.MsgCreateGroupWithPolicy{
		Admin:               msg.Signer,
		Members:             groupMembers,
		GroupMetadata:       msg.GroupMetadata,
		GroupPolicyMetadata: msg.GroupPolicyMetadata,
		GroupPolicyAsAdmin:  true,
		DecisionPolicy:      msg.DecisionPolicy,
	})
	if err != nil {
		return nil, errors.Wrap(err, "create group with policy")
	}
	policy := groupResp.GroupPolicyAddress
	policyAddr, err := sdk.AccAddressFromBech32(policy)
	if err != nil {
		return nil, err
	}
	if has, err := ms.CorporationByPolicyAddr.Has(ctx, policyAddr); err != nil {
		return nil, errors.Wrap(err, "check policy_address uniqueness")
	} else if has {
		return nil, errors.Wrap(types.ErrPolicyAddressAlreadyBound, policy)
	}

	coID, err := ms.GetNextID(ctx, "co")
	if err != nil {
		return nil, err
	}
	// [MOD-CO-MSG-1-3] the signer pays the deposit; the new policy account cannot be the VS account.
	vsID, err := ms.vsKeeper.RegisterForCorporation(ctx, vstypes.CorporationView{Id: coID, PolicyAddress: policy}, signer, msg.Vid, msg.VsAccount, deposit)
	if err != nil {
		return nil, err
	}
	co := types.Corporation{
		Id:                 coID,
		PolicyAddress:      policy,
		VsId:               vsID,
		Created:            now,
		Language:           msg.Language,
		ActiveVersion:      1,
		AcceptedNgfVersion: ngfVersion,
	}
	if err := ms.SetCorporation(ctx, co); err != nil {
		return nil, errors.Wrap(err, "persist corporation")
	}
	if err := ms.CorporationByPolicyAddr.Set(ctx, policyAddr, coID); err != nil {
		return nil, errors.Wrap(err, "persist policy_address index")
	}
	gfvID, gfdID, err := ms.gfKeeper.CreateInitialGFVersionForCorporation(ctx, coID, msg.Language, msg.DocUrl, msg.DocDigestSri)
	if err != nil {
		return nil, errors.Wrap(err, "seed initial GF version")
	}
	// [MOD-DE-MSG-5] the entry's VS account configuration, once the corporation exists.
	if len(msg.VsAccountMsgTypes) > 0 {
		if err := ms.vsKeeper.ConfigureForCorporation(ctx, coID, vsID, msg.VsAccountConfig()); err != nil {
			return nil, err
		}
	}

	var vsAccount sdk.AccAddress
	if msg.VsAccount != "" {
		vsAccount = sdk.MustAccAddressFromBech32(msg.VsAccount)
	}
	ev := events.New(types.ModuleName, types.EventTypeCreateCorporation).
		Uint(events.AttrCorporationID, coID).
		Addr(types.AttributeKeyPolicyAddress, policyAddr).
		Uint(types.AttributeKeyAcceptedNgfVersion, uint64(ngfVersion)).
		Uint(events.AttrVsID, vsID).
		Str(types.AttributeKeyVid, msg.Vid).
		Addr(types.AttributeKeyVsAccount, vsAccount).
		Uint(types.AttributeKeyGFVersionID, gfvID).
		Uint(types.AttributeKeyGFDocID, gfdID).
		Int(types.AttributeKeyDeposit, deposit).
		Time(events.AttrNow, now)
	if err := ev.Msg(ctx, false, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)

	return &types.MsgCreateCorporationResponse{CorporationId: coID, PolicyAddress: policy, VsId: vsID}, nil
}
