package keeper_test

import (
	"encoding/base64"
	"encoding/binary"
	"testing"
	"time"

	"cosmossdk.io/collections"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/x/di/keeper"
	"github.com/verana-labs/verana-node/x/di/types"
)

func queueLen(t *testing.T, f *fixture) int {
	t.Helper()
	n := 0
	require.NoError(t, f.keeper.ExpiryQueue.Walk(f.ctx, nil, func(collections.Pair[uint64, []byte]) (bool, error) {
		n++
		return false, nil
	}))
	return n
}

func TestSweepExpired(t *testing.T) {
	f := initFixture(t)
	soon, later := f.now.Add(time.Minute), f.now.Add(time.Hour)
	_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(1), 10, &soon))
	require.NoError(t, err)
	_, err = f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(2), 10, &later))
	require.NoError(t, err)
	_, err = f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(3), 10, nil))
	require.NoError(t, err)
	require.NoError(t, f.keeper.StoreCredentialDigest(f.ctx, digest(4), 10, 7, soon))
	require.Equal(t, 3, queueLen(t, f))

	// A second before expiry nothing is swept.
	f.ctx = f.ctx.WithBlockTime(soon.Add(-time.Second))
	require.NoError(t, f.keeper.SweepExpired(f.ctx))
	require.Nil(t, lastEvent(f.ctx, types.EventTypeExpireDigest))

	// At expiry both entries due go, a revoked one included; the others stay.
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpA, corpA, digest(4), 0))
	require.NoError(t, err)
	f.ctx = f.ctx.WithBlockTime(soon)
	require.NoError(t, f.keeper.SweepExpired(f.ctx))
	for d, kept := range map[byte]bool{1: false, 2: true, 3: true, 4: false} {
		has, err := f.keeper.Digests.Has(f.ctx, digest(d))
		require.NoError(t, err)
		require.Equal(t, kept, has, "digest %d", d)
	}
	require.Equal(t, 1, queueLen(t, f))
	ev := lastEvent(f.ctx, types.EventTypeExpireDigest)
	require.Equal(t, "7", ev["schema_id"])
	require.Equal(t, "10", ev["vs_id"])
	require.Equal(t, soon.Format(time.RFC3339), ev[types.AttributeKeyExpires])
}

func TestSweepExpiredSkipsADanglingKey(t *testing.T) {
	f := initFixture(t)
	exp := f.now.Add(time.Minute)
	for _, d := range []byte{1, 3} {
		_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(d), 10, &exp))
		require.NoError(t, err)
	}
	require.NoError(t, f.keeper.ExpiryQueue.Set(f.ctx, collections.Join(uint64(exp.Unix()), digest(2))))

	// The key without an entry is dropped with a skip event; the entries around it go.
	f.ctx = f.ctx.WithBlockTime(exp).WithEventManager(sdk.NewEventManager())
	require.NoError(t, f.keeper.SweepExpired(f.ctx))
	require.Equal(t, 0, queueLen(t, f))
	require.Len(t, eventsOf(f.ctx, types.EventTypeExpireDigest), 2)
	skipped := eventsOf(f.ctx, types.EventTypeExpireDigestSkipped)
	require.Len(t, skipped, 1)
	require.Equal(t, base64.StdEncoding.EncodeToString(digest(2)), skipped[0][types.AttributeKeyDigest])
	require.Equal(t, types.ErrDigestNotFound.Error(), skipped[0][types.AttributeKeyError])

	// It is not retried.
	f.ctx = f.ctx.WithBlockTime(exp.Add(time.Second)).WithEventManager(sdk.NewEventManager())
	require.NoError(t, f.keeper.SweepExpired(f.ctx))
	require.Empty(t, eventsOf(f.ctx, types.EventTypeExpireDigestSkipped))
}

func TestSweepExpiredLeavesAReCreatedDigest(t *testing.T) {
	f := initFixture(t)
	stale, exp := f.now.Add(time.Minute), f.now.Add(time.Hour)
	_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(1), 10, &exp))
	require.NoError(t, err)
	require.NoError(t, f.keeper.ExpiryQueue.Set(f.ctx, collections.Join(uint64(stale.Unix()), digest(1))))

	// A key at a time the entry no longer expires at is dropped; the entry stays.
	f.ctx = f.ctx.WithBlockTime(stale).WithEventManager(sdk.NewEventManager())
	require.NoError(t, f.keeper.SweepExpired(f.ctx))
	has, err := f.keeper.Digests.Has(f.ctx, digest(1))
	require.NoError(t, err)
	require.True(t, has)
	require.Empty(t, eventsOf(f.ctx, types.EventTypeExpireDigest))
	require.Empty(t, eventsOf(f.ctx, types.EventTypeExpireDigestSkipped))
	has, err = f.keeper.ExpiryQueue.Has(f.ctx, collections.Join(uint64(exp.Unix()), digest(1)))
	require.NoError(t, err)
	require.True(t, has)
	require.Equal(t, 1, queueLen(t, f))
}

func TestSweepExpiredCarriesOverBeyondTheCap(t *testing.T) {
	f := initFixture(t)
	exp := f.now.Add(time.Minute)
	for i := range keeper.MaxExpiriesPerBlock + 1 {
		d := binary.BigEndian.AppendUint64(make([]byte, 40), uint64(i))
		require.NoError(t, f.keeper.StoreCredentialDigest(f.ctx, d, 10, 7, exp))
	}

	f.ctx = f.ctx.WithBlockTime(exp)
	require.NoError(t, f.keeper.SweepExpired(f.ctx))
	require.Equal(t, 1, queueLen(t, f), "the rest waits for the next block")
	require.NoError(t, f.keeper.SweepExpired(f.ctx))
	require.Equal(t, 0, queueLen(t, f))
}

// An entry whose expires has passed is absent to every read while it awaits the sweep.
func TestDueEntryIsAbsent(t *testing.T) {
	f := initFixture(t)
	q := keeper.NewQueryServerImpl(f.keeper)
	exp := f.now.Add(time.Minute)
	require.NoError(t, f.keeper.StoreCredentialDigest(f.ctx, digest(1), 10, 7, exp))
	_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(2), 10, &exp))
	require.NoError(t, err)
	f.ctx = f.ctx.WithBlockTime(exp)

	_, err = q.GetDigest(f.ctx, &types.QueryGetDigestRequest{Digest: digest(1)})
	require.Equal(t, codes.NotFound, status.Code(err))
	_, _, found, err := f.keeper.DigestAnchor(f.ctx, digest(1))
	require.NoError(t, err)
	require.False(t, found)
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpA, corpA, digest(1), 0))
	require.ErrorIs(t, err, types.ErrDigestExpired)

	// A store replaces it: the old entry is reported expired and its queue key goes.
	later := exp.Add(time.Hour)
	_, err = f.ms.StoreDigest(f.ctx, &types.MsgStoreDigest{Corporation: corpC, Signer: corpC, Digest: digest(1), VsId: 30, Expires: &later})
	require.NoError(t, err)
	got, err := f.keeper.Digests.Get(f.ctx, digest(1))
	require.NoError(t, err)
	require.Equal(t, types.DigestRecord{VsId: 30, Created: exp.Unix(), Expires: later.Unix()}, got)
	expired := lastEvent(f.ctx, types.EventTypeExpireDigest)
	require.Equal(t, base64.StdEncoding.EncodeToString(digest(1)), expired[types.AttributeKeyDigest])
	require.Equal(t, "7", expired["schema_id"])
	require.Equal(t, "30", lastEvent(f.ctx, types.EventTypeStoreDigest)["vs_id"])
	require.NoError(t, f.keeper.StoreCredentialDigest(f.ctx, digest(2), 10, 8, later))
	for _, d := range [][]byte{digest(1), digest(2)} {
		has, err := f.keeper.ExpiryQueue.Has(f.ctx, collections.Join(uint64(exp.Unix()), d))
		require.NoError(t, err)
		require.False(t, has, "the replaced entry's key leaves the queue")
	}

	// The sweep of that block leaves both new entries.
	require.NoError(t, f.keeper.SweepExpired(f.ctx))
	for _, d := range [][]byte{digest(1), digest(2)} {
		r, err := f.keeper.Digests.Get(f.ctx, d)
		require.NoError(t, err)
		require.Equal(t, later.Unix(), r.Expires)
	}
	require.Equal(t, 2, queueLen(t, f))
}

func TestInitGenesisRefusesInvalidState(t *testing.T) {
	created := time.Unix(1_700_000_000, 0).UTC()
	exp, pre1970 := created.Add(time.Hour), time.Date(1969, 1, 1, 0, 0, 0, 0, time.UTC)
	entry := func(expires *time.Time) types.Digest {
		return types.Digest{Digest: digest(1), VsId: 10, Created: created, Expires: expires}
	}
	tests := []struct {
		name    string
		digests []types.Digest
		err     string
	}{
		{"duplicate digest", []types.Digest{entry(&exp), entry(nil)}, "digest 1: duplicate"},
		{"expires before 1970", []types.Digest{entry(&pre1970)}, "digest 0: expires must be a whole second after the epoch"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			require.EqualError(t, f.keeper.InitGenesis(f.ctx, types.GenesisState{Digests: tc.digests}), tc.err)
			has, err := f.keeper.Digests.Has(f.ctx, digest(1))
			require.NoError(t, err)
			require.False(t, has)
			require.Equal(t, 0, queueLen(t, f))
		})
	}
}

func TestGetDigest(t *testing.T) {
	f := initFixture(t)
	q := keeper.NewQueryServerImpl(f.keeper)
	_, err := q.GetDigest(f.ctx, &types.QueryGetDigestRequest{})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = q.GetDigest(f.ctx, &types.QueryGetDigestRequest{Digest: digest(1)})
	require.Equal(t, codes.NotFound, status.Code(err))

	exp := f.now.Add(time.Hour)
	require.NoError(t, f.keeper.StoreCredentialDigest(f.ctx, digest(1), 10, 7, exp))
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpA, corpA, digest(1), 0))
	require.NoError(t, err)
	resp, err := q.GetDigest(f.ctx, &types.QueryGetDigestRequest{Digest: digest(1)})
	require.NoError(t, err)
	now := f.now
	require.Equal(t, &types.Digest{Digest: digest(1), VsId: 10, SchemaId: 7, Created: now, Revoked: &now, Expires: &exp}, resp.Digest)
}

func TestGenesis(t *testing.T) {
	f := initFixture(t)
	exp := f.now.Add(time.Hour)
	_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(1), 10, &exp))
	require.NoError(t, err)
	require.NoError(t, f.keeper.StoreCredentialDigest(f.ctx, digest(2), 10, 7, exp))
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpA, corpA, digest(2), 0))
	require.NoError(t, err)
	_, err = f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(3), 10, nil))
	require.NoError(t, err)
	gs, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.NoError(t, gs.Validate())
	require.Len(t, gs.Digests, 3)

	// Import into a fresh keeper rebuilds the entries and the expiry queue.
	g := initFixture(t)
	require.NoError(t, g.keeper.InitGenesis(g.ctx, *gs))
	again, err := g.keeper.ExportGenesis(g.ctx)
	require.NoError(t, err)
	require.Equal(t, gs, again)
	require.Equal(t, 2, queueLen(t, g))
	g.ctx = g.ctx.WithBlockTime(exp)
	require.NoError(t, g.keeper.SweepExpired(g.ctx))
	require.Equal(t, 0, queueLen(t, g))
}

func TestExpiryQueueKeyIsBigEndian(t *testing.T) {
	f := initFixture(t)
	exp := f.now.Add(time.Hour)
	_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(1), 10, &exp))
	require.NoError(t, err)

	want := binary.BigEndian.AppendUint64(append([]byte{}, types.ExpiryQueueKey.Bytes()...), uint64(exp.Unix()))
	want = append(want, digest(1)...)
	it := storetypes.KVStorePrefixIterator(f.ctx.KVStore(f.storeKey), types.ExpiryQueueKey.Bytes())
	defer it.Close()
	require.True(t, it.Valid())
	require.Equal(t, want, it.Key())
	it.Next()
	require.False(t, it.Valid())
}
