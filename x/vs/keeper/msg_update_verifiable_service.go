package keeper

import (
	"bytes"
	"context"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/vs/types"
)

// UpdateVerifiableService implements [MOD-VS-MSG-2] Update Verifiable Service: it
// sets, replaces or clears the VS account of an entry together with its
// configuration, and the identifier the entry reserves.
func (ms msgServer) UpdateVerifiableService(goCtx context.Context, msg *types.MsgUpdateVerifiableService) (*types.MsgUpdateVerifiableServiceResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)

	co, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE)
	if err != nil {
		return nil, err
	}
	r, err := ms.ownedRecord(ctx, msg.VsId, co.Id)
	if err != nil {
		return nil, err
	}
	account, err := ms.optionalAccount(msg.VsAccount)
	if err != nil {
		return nil, err
	}
	if len(account) > 0 {
		if err := ms.checkVsAccount(ctx, co, account); err != nil {
			return nil, err
		}
	}

	// [MOD-VS-MSG-2-3] a message that names nothing of the VS account leaves it as it is.
	cfg := msg.VsAccountConfig()
	accountChanged, configChanged := false, false
	if msg.ClearVsAccount || len(account) > 0 {
		accountChanged = !bytes.Equal(r.VsAccount, account)
		unchanged, err := ms.sameConfig(ctx, msg.VsId, &r, &cfg)
		if err != nil {
			return nil, err
		}
		configChanged = !unchanged
	}

	// [MOD-VS-MSG-2-2-1] a reserved identifier new to the entry is checked and
	// paid for, a release needs nothing.
	former := r.ReservedVid
	reserve := msg.ReservedVid != "" && msg.ReservedVid != former
	reservationChanged := reserve || msg.ReleaseReservedVid
	var fee math.Int
	var payer sdk.AccAddress
	if reserve {
		if msg.ReservedVid == r.Vid {
			return nil, errorsmod.Wrap(types.ErrInvalidVid, "reserved_vid must differ from the vid of the entry")
		}
		if err := ms.checkVidFree(ctx, msg.ReservedVid); err != nil {
			return nil, err
		}
		// [MOD-VS-MSG-2-2-2] FUND-CHECK-1 for the native value of vs_creation_fee.
		if fee, payer, err = ms.resolveCreationFee(ctx, co.Id, msg.Signer, group, detypes.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE); err != nil {
			return nil, err
		}
	}

	if !accountChanged && !configChanged && !reservationChanged {
		return &types.MsgUpdateVerifiableServiceResponse{}, nil
	}
	if accountChanged || configChanged {
		if err := ms.updateAccount(ctx, co.Id, msg.VsId, &r, account, &cfg, accountChanged); err != nil {
			return nil, err
		}
	}
	if reserve {
		if err := ms.payFee(ctx, payer, fee); err != nil {
			return nil, err
		}
		if err := ms.setReservedVid(ctx, msg.VsId, &r, msg.ReservedVid); err != nil {
			return nil, err
		}
	} else if msg.ReleaseReservedVid {
		if err := ms.setReservedVid(ctx, msg.VsId, &r, ""); err != nil {
			return nil, err
		}
	}
	if err := ms.VerifiableServices.Set(ctx, msg.VsId, r); err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeUpdateVerifiableService).
		Uint(types.AttributeKeyVsID, msg.VsId).
		Addr(types.AttributeKeyVsAccount, r.VsAccount)
	if reservationChanged {
		ev.Str(types.AttributeKeyFormerReservedVid, former).Str(types.AttributeKeyReservedVid, r.ReservedVid)
	}
	if reserve {
		ev.Int(types.AttributeKeyCreationFee, fee).Addr(types.AttributeKeyFundingAccount, payer)
	}
	ev.Time(types.AttributeKeyNow, ctx.BlockTime())
	if err := ev.Msg(ctx, group, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)

	return &types.MsgUpdateVerifiableServiceResponse{}, nil
}

// updateAccount applies the VS account and its configuration to r [MOD-VS-MSG-2-3]:
// Revoke VS Account Authorization when the account or the configuration is
// cleared, else Set VS Account Authorization.
func (ms msgServer) updateAccount(ctx sdk.Context, coID, id uint64, r *types.VerifiableServiceRecord, account sdk.AccAddress, cfg *detypes.VSAccountConfig, accountChanged bool) error {
	if len(account) == 0 || len(cfg.MsgTypes) == 0 {
		view, err := r.View(ms.addressCodec, id)
		if err != nil {
			return err
		}
		if err := ms.deKeeper.RevokeVSAccountAuthorization(ctx, &view); err != nil {
			return err
		}
		r.SetConfig(&detypes.VSAccountConfig{})
	} else if err := ms.configure(ctx, coID, id, r, account, cfg); err != nil {
		return err
	}
	if accountChanged {
		if len(r.VsAccount) > 0 {
			if err := ms.ByVsAccount.Remove(ctx, collections.Join(sdk.AccAddress(r.VsAccount), id)); err != nil {
				return err
			}
		}
		if len(account) > 0 {
			if err := ms.ByVsAccount.Set(ctx, collections.Join(account, id)); err != nil {
				return err
			}
		}
	}
	r.VsAccount = account
	return nil
}

// setReservedVid replaces the reserved identifier of r by vid, empty for none,
// and moves the lookup of the strings with it.
func (k Keeper) setReservedVid(ctx context.Context, id uint64, r *types.VerifiableServiceRecord, vid string) error {
	if r.ReservedVid != "" {
		if err := k.ByVid.Remove(ctx, vidKey(r.ReservedVid)); err != nil {
			return err
		}
	}
	if vid != "" {
		if err := k.ByVid.Set(ctx, vidKey(vid), id); err != nil {
			return err
		}
	}
	r.ReservedVid = vid
	return nil
}
