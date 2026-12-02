package keeper

import (
	"context"

	"cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/co/types"
)

// SetSponsor implements [MOD-CO-MSG-4]: the corporation's group elects a
// sponsor that granted it a live Sponsorship, or clears the election.
func (ms msgServer) SetSponsor(goCtx context.Context, msg *types.MsgSetSponsor) (*types.MsgSetSponsorResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	if err := council.CheckProposal(ctx, msg.Signer); err != nil {
		return nil, err
	}

	co, err := ms.ResolveCorporationByPolicyAddress(ctx, msg.Signer)
	if err != nil {
		return nil, err
	}
	if id := msg.SponsorCorporationId; id != 0 {
		if id == co.Id {
			return nil, errors.Wrap(types.ErrInvalidSponsor, "a corporation cannot sponsor itself")
		}
		if _, err := ms.GetCorporation(ctx, id); err != nil {
			return nil, errors.Wrapf(types.ErrInvalidSponsor, "corporation %d not found", id)
		}
		live, err := ms.delegationKeeper.SponsorshipLive(ctx, id, co.Id)
		if err != nil {
			return nil, err
		}
		if !live {
			return nil, errors.Wrapf(types.ErrInvalidSponsor, "corporation %d holds no active sponsorship for corporation %d", id, co.Id)
		}
	}

	co.SponsorCorporationId = msg.SponsorCorporationId
	if err := ms.SetCorporation(ctx, co); err != nil {
		return nil, errors.Wrap(err, "persist corporation")
	}

	ev := events.New(types.ModuleName, types.EventTypeSetSponsor).
		Uint(events.AttrCorporationID, co.Id)
	if err := ev.Msg(ctx, false, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)
	return &types.MsgSetSponsorResponse{}, nil
}
