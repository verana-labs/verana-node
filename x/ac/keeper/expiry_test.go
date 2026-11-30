package keeper_test

import (
	"encoding/binary"
	"testing"
	"time"

	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ac/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func TestSweepExpired(t *testing.T) {
	f := initFixture(t)
	now, past, later := unixAt(0), unixAt(-time.Minute), unixAt(time.Second)

	dueNow := f.add(t, validated(1, 5, tdtypes.AccreditationRole_ISSUER, now))
	duePast := f.add(t, validated(1, 5, tdtypes.AccreditationRole_ECOSYSTEM, past))
	notYet := f.add(t, validated(1, 5, tdtypes.AccreditationRole_VERIFIER, later))
	renewal := validated(2, 5, tdtypes.AccreditationRole_ISSUER, past)
	renewal.OnboardingState = types.OnboardingState_PENDING
	pending := f.add(t, renewal)
	open := f.add(t, validated(3, 5, tdtypes.AccreditationRole_ISSUER, 0))

	require.NoError(t, f.keeper.SweepExpired(f.ctx))

	for _, id := range []uint64{dueNow, duePast} {
		_, err := f.keeper.GetAccreditation(f.ctx, id)
		require.ErrorIs(t, err, types.ErrAccreditationNotFound)
	}
	for _, id := range []uint64{notYet, pending, open} {
		_, err := f.keeper.GetAccreditation(f.ctx, id)
		require.NoError(t, err)
	}
	require.NotContains(t, f.td.ids, tdtypes.Participation{VsId: 1, SchemaId: 5, Role: tdtypes.AccreditationRole_ISSUER})
	require.Empty(t, f.cs.roots[5])
	require.Equal(t, [][2]uint64{{uint64(later), notYet}}, f.queue(t))

	var got []map[string]string
	for _, ev := range f.ctx.EventManager().Events() {
		if ev.Type != types.EventTypeExpireAccreditation {
			continue
		}
		attrs := map[string]string{}
		for _, a := range ev.Attributes {
			attrs[a.Key] = a.Value
		}
		got = append(got, attrs)
	}
	require.Equal(t, []map[string]string{
		{"module": types.ModuleName, "accreditation_id": "2", "vs_id": "1", "schema_id": "5", "role": "ECOSYSTEM", "effective_until": "2026-11-29T09:59:00Z"},
		{"module": types.ModuleName, "accreditation_id": "1", "vs_id": "1", "schema_id": "5", "role": "ISSUER", "effective_until": "2026-11-29T10:00:00Z"},
	}, got, "one event per entry, in queue order")

	f.ctx = f.ctx.WithBlockTime(testNow.Add(time.Second))
	require.NoError(t, f.keeper.SweepExpired(f.ctx))
	_, err := f.keeper.GetAccreditation(f.ctx, notYet)
	require.ErrorIs(t, err, types.ErrAccreditationNotFound)
	require.Empty(t, f.queue(t))
}

func TestExpiryQueueKeyIsBigEndian(t *testing.T) {
	f := initFixture(t)
	until := unixAt(time.Hour)
	id := f.add(t, validated(1, 5, tdtypes.AccreditationRole_ISSUER, until))

	want := binary.BigEndian.AppendUint64(binary.BigEndian.AppendUint64(append([]byte{}, types.ExpiryQueueKey.Bytes()...), uint64(until)), id)
	it := storetypes.KVStorePrefixIterator(f.ctx.KVStore(f.storeKey), types.ExpiryQueueKey.Bytes())
	defer it.Close()
	var keys [][]byte
	for ; it.Valid(); it.Next() {
		keys = append(keys, it.Key())
	}
	require.Equal(t, [][]byte{want}, keys, "effective_until (8 BE) then id (8 BE)")
}
