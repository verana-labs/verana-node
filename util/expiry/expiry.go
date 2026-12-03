// Package expiry runs the end-of-block sweeps of time-bucketed expiry queues.
package expiry

import (
	"fmt"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

// Sweep takes, in key order, the keys of queue whose time part (Unix seconds) is
// not later than the block time, at most limit (> 0) of them. The rest wait for
// the next blocks, so every read must treat an entry whose expiry is not later
// than now as absent, whether or not it is still stored.
//
// For each key, del deletes its entry and emits its event in a cache context
// written only on success; a panic in del is returned as an error. del gets the
// whole key, so it can leave alone an entry that no longer expires at the key's
// time (a re-created or moved entry). Every key taken leaves the queue in the
// outer context, so a key that keeps failing cannot hold back the later ones.
// After a failure nothing of del is kept, the entry stays, and skip reports the
// error, typically with a skip event; skip runs in the outer context and must not
// panic.
func Sweep[K any](ctx sdk.Context, queue collections.KeySet[collections.Pair[uint64, K]], limit int,
	del func(sdk.Context, collections.Pair[uint64, K]) error, skip func(sdk.Context, collections.Pair[uint64, K], error),
) error {
	if limit <= 0 {
		return fmt.Errorf("expiry sweep limit must be positive, got %d", limit)
	}
	var due []collections.Pair[uint64, K]
	rng := collections.NewPrefixUntilPairRange[uint64, K](uint64(ctx.BlockTime().Unix()))
	if err := queue.Walk(ctx, rng, func(key collections.Pair[uint64, K]) (bool, error) {
		due = append(due, key)
		return len(due) == limit, nil
	}); err != nil {
		return err
	}
	for _, key := range due {
		delErr := isolated(ctx, func(ctx sdk.Context) error { return del(ctx, key) })
		if err := queue.Remove(ctx, key); err != nil {
			return err
		}
		if delErr != nil {
			skip(ctx, key, delErr)
		}
	}
	return nil
}

// isolated runs fn in a cache context written only on success; a panic is returned as an error.
func isolated(ctx sdk.Context, fn func(sdk.Context) error) error {
	cacheCtx, write := ctx.CacheContext()
	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("expiry panicked: %s", r)
			}
		}()
		return fn(cacheCtx)
	}()
	if err != nil {
		return err
	}
	write()
	return nil
}
