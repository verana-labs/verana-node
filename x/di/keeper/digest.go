package keeper

import (
	"context"
	"errors"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/di/types"
)

// getDigest returns the entry of digest, or ErrDigestNotFound.
func (k Keeper) getDigest(ctx context.Context, digest []byte) (types.DigestRecord, error) {
	r, err := k.Digests.Get(ctx, digest)
	if errors.Is(err, collections.ErrNotFound) {
		return r, types.ErrDigestNotFound
	}
	return r, err
}

// storeDigest creates the entry of digest unless one exists, and reports
// whether it did ([MOD-DI-MSG-1-3]).
func (k Keeper) storeDigest(ctx context.Context, digest []byte, r types.DigestRecord) (bool, error) {
	if has, err := k.Digests.Has(ctx, digest); err != nil || has {
		return false, err
	}
	if err := k.Digests.Set(ctx, digest, r); err != nil {
		return false, err
	}
	if r.Expires != 0 {
		if err := k.ExpiryQueue.Set(ctx, collections.Join(uint64(r.Expires), digest)); err != nil {
			return false, err
		}
	}
	return true, nil
}

// StoreCredentialDigest is [MOD-DI-MSG-1] as called by Record Credential Issuance:
// no authorization and no event, the issuance event being the anchor. A no-op
// when the digest exists.
func (k Keeper) StoreCredentialDigest(ctx context.Context, digest []byte, vsID, schemaID uint64, expires time.Time) error {
	if err := types.ValidateDigest(digest); err != nil {
		return err
	}
	if schemaID == 0 {
		return errorsmod.Wrap(types.ErrInvalidDigest, "a credential digest needs its schema")
	}
	now := sdk.UnwrapSDKContext(ctx).BlockTime()
	_, err := k.storeDigest(ctx, digest, types.NewDigestRecord(vsID, schemaID, now, &expires))
	return err
}

// DigestAnchor returns the vs_id and schema_id of the entry of digest, for the
// anchoring check of Record Credential Issuance.
func (k Keeper) DigestAnchor(ctx context.Context, digest []byte) (vsID, schemaID uint64, found bool, err error) {
	r, err := k.getDigest(ctx, digest)
	if errors.Is(err, types.ErrDigestNotFound) {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, err
	}
	return r.VsId, r.SchemaId, true, nil
}

// SweepExpired deletes, at the end of the block, every entry whose expires is
// not later than the block time ([Digests Module]).
func (k Keeper) SweepExpired(ctx context.Context) error {
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	due, err := k.ExpiryQueue.Iterate(ctx, collections.NewPrefixUntilPairRange[uint64, []byte](uint64(sdkCtx.BlockTime().Unix())))
	if err != nil {
		return err
	}
	keys, err := due.Keys()
	if err != nil {
		return err
	}
	for _, key := range keys {
		digest := key.K2()
		r, err := k.getDigest(ctx, digest)
		if err != nil {
			return errorsmod.Wrapf(err, "expiry queue entry %x", digest)
		}
		if err := k.Digests.Remove(ctx, digest); err != nil {
			return err
		}
		if err := k.ExpiryQueue.Remove(ctx, key); err != nil {
			return err
		}
		events.New(types.ModuleName, types.EventTypeExpireDigest).
			Bytes(types.AttributeKeyDigest, digest).
			Uint(events.AttrVsID, r.VsId).
			OptUint(events.AttrSchemaID, optID(r.SchemaId)).
			Time(types.AttributeKeyExpires, time.Unix(r.Expires, 0).UTC()).
			Emit(sdkCtx)
	}
	return nil
}

// optID is nil for an absent id (0).
func optID(id uint64) *uint64 {
	if id == 0 {
		return nil
	}
	return &id
}
