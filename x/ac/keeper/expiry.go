package keeper

import (
	"context"
	"time"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/util/expiry"
	"github.com/verana-labs/verana-node/x/ac/types"
)

// maxExpiriesPerBlock bounds the sweep's work; the rest carries over.
const maxExpiriesPerBlock = 1000

// SweepExpired deletes, at the end of the block, the VALIDATED entries whose
// effective_until is not later than the block time, at most maxExpiriesPerBlock,
// and emits an event for each ([Accreditation] Expiry). A PENDING renewal is not
// in the queue. A deletion that fails keeps the entry, leaves the queue and
// emits expire_accreditation_skipped.
func (k Keeper) SweepExpired(ctx context.Context) error {
	return expiry.Sweep(sdk.UnwrapSDKContext(ctx), k.ExpiryQueue, maxExpiriesPerBlock,
		func(ctx sdk.Context, key collections.Pair[uint64, uint64]) error {
			r, err := k.DeleteAccreditation(ctx, key.K2())
			if err != nil {
				return err
			}
			events.New(types.ModuleName, types.EventTypeExpireAccreditation).
				Uint(events.AttrAccreditationID, key.K2()).
				Uint(events.AttrVsID, r.VsId).
				Uint(events.AttrSchemaID, r.SchemaId).
				Enum(events.AttrRole, r.Role).
				Time(types.AttributeKeyEffectiveUntil, time.Unix(r.EffectiveUntil, 0).UTC()).
				Emit(ctx)
			return nil
		},
		func(ctx sdk.Context, key collections.Pair[uint64, uint64], err error) {
			ctx.Logger().Error("accreditation expiry skipped", "accreditation_id", key.K2(), "error", err)
			events.New(types.ModuleName, types.EventTypeExpireAccreditationSkipped).
				Uint(events.AttrAccreditationID, key.K2()).
				Str(types.AttributeKeyError, err.Error()).
				Emit(ctx)
		})
}
