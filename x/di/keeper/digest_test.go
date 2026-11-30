package keeper_test

import (
	"encoding/binary"
	"testing"
	"time"

	"cosmossdk.io/collections"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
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
