package expiry_test

import (
	"errors"
	"testing"
	"time"

	"cosmossdk.io/collections"
	"github.com/cosmos/cosmos-sdk/runtime"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/testutil"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/expiry"
)

type key = collections.Pair[uint64, []byte]

// env is a digest-shaped module: entries keyed by bytes, holding their expiry.
type env struct {
	ctx     sdk.Context
	queue   collections.KeySet[key]
	entries collections.Map[[]byte, uint64]
	skipped []string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	storeKey := storetypes.NewKVStoreKey("expiry")
	sb := collections.NewSchemaBuilder(runtime.NewKVStoreService(storeKey))
	e := &env{
		ctx: testutil.DefaultContextWithDB(t, storeKey, storetypes.NewTransientStoreKey("transient_test")).Ctx.
			WithBlockTime(time.Unix(100, 0)),
		queue:   collections.NewKeySet(sb, collections.NewPrefix(0), "queue", collections.PairKeyCodec(collections.Uint64Key, collections.BytesKey)),
		entries: collections.NewMap(sb, collections.NewPrefix(1), "entries", collections.BytesKey, collections.Uint64Value),
	}
	_, err := sb.Build()
	require.NoError(t, err)
	return e
}

func (e *env) put(t *testing.T, id string, expires uint64) {
	t.Helper()
	require.NoError(t, e.entries.Set(e.ctx, []byte(id), expires))
	require.NoError(t, e.queue.Set(e.ctx, collections.Join(expires, []byte(id))))
}

// del deletes the entry of k unless it no longer expires at k's time; "fail" errors, "boom" panics.
func (e *env) del(ctx sdk.Context, k key) error {
	expires, err := e.entries.Get(ctx, k.K2())
	if err != nil || expires != k.K1() {
		return err
	}
	ctx.EventManager().EmitEvent(sdk.NewEvent("deleted", sdk.NewAttribute("id", string(k.K2()))))
	switch string(k.K2()) {
	case "fail":
		return errors.New("refused")
	case "boom":
		panic(errors.New("boom"))
	}
	return e.entries.Remove(ctx, k.K2())
}

func (e *env) skip(_ sdk.Context, k key, err error) {
	e.skipped = append(e.skipped, string(k.K2())+": "+err.Error())
}

func (e *env) has(t *testing.T, id string) bool {
	t.Helper()
	has, err := e.entries.Has(e.ctx, []byte(id))
	require.NoError(t, err)
	return has
}

func (e *env) keys(t *testing.T) []string {
	t.Helper()
	var out []string
	require.NoError(t, e.queue.Walk(e.ctx, nil, func(k key) (bool, error) {
		out = append(out, string(k.K2()))
		return false, nil
	}))
	return out
}

func TestSweep(t *testing.T) {
	e := newEnv(t)
	e.put(t, "a", 90)
	e.put(t, "due", 100)
	e.put(t, "later", 101)
	e.put(t, "fail", 95)
	e.put(t, "boom", 96)
	e.put(t, "recreated", 200)
	require.NoError(t, e.queue.Set(e.ctx, collections.Join(uint64(80), []byte("recreated"))))

	require.NoError(t, expiry.Sweep(e.ctx, e.queue, 10, e.del, e.skip))

	require.False(t, e.has(t, "a"))
	require.False(t, e.has(t, "due"), "a key at the block time is due")
	require.True(t, e.has(t, "later"))
	require.True(t, e.has(t, "fail"), "a failed deletion writes nothing")
	require.True(t, e.has(t, "boom"))
	require.True(t, e.has(t, "recreated"), "del sees the time of the key")
	require.Equal(t, []string{"later", "recreated"}, e.keys(t), "every key taken leaves the queue")
	require.Equal(t, []string{"fail: refused", "boom: expiry panicked: boom"}, e.skipped)
	var deleted []string
	for _, ev := range e.ctx.EventManager().Events() {
		deleted = append(deleted, ev.Attributes[0].Value)
	}
	require.Equal(t, []string{"a", "due"}, deleted, "only the events of a written deletion")
}

func TestSweep_Limit(t *testing.T) {
	e := newEnv(t)
	e.put(t, "a", 90)
	e.put(t, "b", 91)
	e.put(t, "c", 92)

	require.NoError(t, expiry.Sweep(e.ctx, e.queue, 2, e.del, e.skip))
	require.Equal(t, []string{"c"}, e.keys(t), "the rest waits for the next block")
	require.ErrorContains(t, expiry.Sweep(e.ctx, e.queue, 0, e.del, e.skip), "limit must be positive")
	require.Equal(t, []string{"c"}, e.keys(t))
}

// A failed write of a successful deletion halts: it is not turned into a skip.
func TestSweep_WriteFailureHalts(t *testing.T) {
	e := newEnv(t)
	e.put(t, "a", 90)
	e.ctx = e.ctx.WithMultiStore(failingWrite{e.ctx.MultiStore()})

	require.Panics(t, func() { _ = expiry.Sweep(e.ctx, e.queue, 10, e.del, e.skip) })
	require.Empty(t, e.skipped)
}

type failingWrite struct{ storetypes.MultiStore }

func (s failingWrite) CacheMultiStore() storetypes.CacheMultiStore {
	return failingCache{s.MultiStore.CacheMultiStore()}
}

// cacheStore names the embedded store so that its CacheMultiStore method is promoted.
type cacheStore = storetypes.CacheMultiStore

type failingCache struct{ cacheStore }

func (failingCache) Write() { panic("write failed") }
