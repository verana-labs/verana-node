package app

import (
	"context"
	"fmt"
	"time"

	corestore "cosmossdk.io/core/store"
	"github.com/cosmos/cosmos-sdk/codec"
	"github.com/cosmos/cosmos-sdk/runtime"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/authz"
	authzkeeper "github.com/cosmos/cosmos-sdk/x/authz/keeper"
	authzmodule "github.com/cosmos/cosmos-sdk/x/authz/module"
)

// MaxExpiredGrantsPerBlock bounds the x/authz grants pruned per block; the queue entry that reaches
// it is pruned whole, and an entry whose grants were revoked counts as one.
const MaxExpiredGrantsPerBlock = 200

// cappedAuthzModule is the x/authz module whose BeginBlock stops pruning at MaxExpiredGrantsPerBlock
// grants; the rest wait for the next blocks. An expired grant is refused on use meanwhile.
type cappedAuthzModule struct {
	authzmodule.AppModule
	storeService corestore.KVStoreService
	cdc          codec.BinaryCodec
}

func (am cappedAuthzModule) BeginBlock(ctx context.Context) error {
	return pruneExpiredGrants(ctx, am.storeService, am.cdc, MaxExpiredGrantsPerBlock)
}

// capAuthzPruning replaces the x/authz module of the module manager with cappedAuthzModule.
func (app *App) capAuthzPruning() error {
	m, ok := app.ModuleManager.Modules[authz.ModuleName].(authzmodule.AppModule)
	if !ok {
		return fmt.Errorf("unexpected x/authz module %T", app.ModuleManager.Modules[authz.ModuleName])
	}
	key := app.GetKey(authzkeeper.StoreKey)
	if key == nil {
		return fmt.Errorf("no x/authz store key")
	}
	app.ModuleManager.Modules[authz.ModuleName] = cappedAuthzModule{
		AppModule:    m,
		storeService: runtime.NewKVStoreService(key),
		cdc:          app.appCodec,
	}
	return nil
}

var timeBytesLen = len(sdk.FormatTimeBytes(time.Time{}))

// pruneExpiredGrants is the x/authz keeper's DequeueAndDeleteExpiredGrants stopped once limit grants
// are deleted, on the same keys. A queue entry is never split: its key goes with its grants.
func pruneExpiredGrants(ctx context.Context, storeService corestore.KVStoreService, cdc codec.BinaryCodec, limit int) error {
	store := storeService.OpenKVStore(ctx)
	end := storetypes.InclusiveEndBytes(authzkeeper.GrantQueueTimePrefix(sdk.UnwrapSDKContext(ctx).BlockTime()))
	it, err := store.Iterator(authzkeeper.GrantQueuePrefix, end)
	if err != nil {
		return err
	}
	defer it.Close()

	for n := 0; it.Valid() && n < limit; it.Next() {
		var item authz.GrantQueueItem
		if err := cdc.Unmarshal(it.Value(), &item); err != nil {
			return err
		}
		// the queue key ends with the length-prefixed granter and grantee, as the grant key after its prefix
		pair := it.Key()[len(authzkeeper.GrantQueuePrefix)+timeBytesLen:]
		if err := store.Delete(it.Key()); err != nil {
			return err
		}
		for _, typeURL := range item.MsgTypeUrls {
			if err := store.Delete(sdk.AppendLengthPrefixedBytes(authzkeeper.GrantKey, pair, []byte(typeURL))); err != nil {
				return err
			}
		}
		n += max(len(item.MsgTypeUrls), 1)
	}
	return nil
}
