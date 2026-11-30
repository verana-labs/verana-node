package keeper

import (
	"context"
	"math"
	"time"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
)

// SweepExpired deletes, at the end of the block, every VALIDATED entry whose
// effective_until is not later than the block time, and emits an event for each
// ([Accreditation] Expiry). A PENDING renewal is not in the queue.
func (k Keeper) SweepExpired(ctx context.Context) error {
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	rng := new(collections.Range[collections.Pair[int64, uint64]]).
		EndInclusive(collections.Join(sdkCtx.BlockTime().Unix(), uint64(math.MaxUint64)))
	due, err := k.ExpiryQueue.Iterate(ctx, rng)
	if err != nil {
		return err
	}
	keys, err := due.Keys()
	if err != nil {
		return err
	}
	for _, key := range keys {
		id := key.K2()
		r, err := k.GetAccreditation(ctx, id)
		if err != nil {
			return err
		}
		if err := k.DeleteAccreditation(ctx, id); err != nil {
			return err
		}
		events.New(types.ModuleName, types.EventTypeExpireAccreditation).
			Uint(events.AttrAccreditationID, id).
			Uint(events.AttrVsID, r.VsId).
			Uint(events.AttrSchemaID, r.SchemaId).
			Enum(events.AttrRole, r.Role).
			Time(types.AttributeKeyEffectiveUntil, time.Unix(r.EffectiveUntil, 0).UTC()).
			Emit(sdkCtx)
	}
	return nil
}
