package keeper_test

import (
	"context"
	"errors"
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/di/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func revokeMsg(corp, signer string, d []byte, accID uint64) *types.MsgRevokeDigest {
	return &types.MsgRevokeDigest{Corporation: corp, Signer: signer, Digest: d, AccreditationId: accID}
}

// credentialFixture anchors digest(9) under entry 10 (corporation A) for schema
// 7, whose ecosystem 5 is controlled by corporation E. The issuer's
// participation lists entry 100 (current, validated by 200) and entry 101
// (pending, validated by 300 of corporation D). Entry 200 (corporation B,
// entry 20) is active and validated by 201 (corporation C, entry 30), which is not.
func credentialFixture(t *testing.T) *fixture {
	f := initFixture(t)
	require.NoError(t, f.keeper.StoreCredentialDigest(f.ctx, digest(9), 10, 7, f.now.Add(time.Hour)))
	f.td[tdtypes.Participation{VsId: 10, SchemaId: 7, Role: tdtypes.AccreditationRole_ISSUER}] = []uint64{100, 101}
	f.ac[100] = types.AccreditationContext{VsId: 10, CorporationId: 1, EffectiveFromSet: true, ValidatorAccreditationId: 200, Active: true}
	f.ac[101] = types.AccreditationContext{VsId: 10, CorporationId: 1, ValidatorAccreditationId: 300}
	f.ac[200] = types.AccreditationContext{VsId: 20, CorporationId: 2, EffectiveFromSet: true, ValidatorAccreditationId: 201, Active: true}
	f.ac[201] = types.AccreditationContext{VsId: 30, CorporationId: 3, EffectiveFromSet: true}
	f.ac[300] = types.AccreditationContext{VsId: 40, CorporationId: 5, EffectiveFromSet: true, Active: true}
	return f
}

func revoked(t *testing.T, f *fixture, d []byte) int64 {
	t.Helper()
	r, err := f.keeper.Digests.Get(f.ctx, d)
	require.NoError(t, err)
	return r.Revoked
}

func TestRevokeDigest_Owner(t *testing.T) {
	f := initFixture(t)
	_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(1), 10, nil))
	require.NoError(t, err)

	// Another corporation may not revoke a direct notarization, through its group or a delegate.
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpC, corpC, digest(1), 0))
	require.ErrorIs(t, err, types.ErrRevokeNotAuthorized)
	f.allow(3, delegate, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST)
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpC, delegate, digest(1), 0))
	require.ErrorIs(t, err, types.ErrRevokeNotAuthorized)

	// The owner's delegate needs RevokeDigest.
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpA, delegate, digest(1), 0))
	require.ErrorIs(t, err, detypes.ErrAuthzNotFound)
	f.allow(1, delegate, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST)
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpA, delegate, digest(1), 0))
	require.NoError(t, err)
	require.Equal(t, f.now.Unix(), revoked(t, f, digest(1)))
	ev := lastEvent(f.ctx, types.EventTypeRevokeDigest)
	require.Equal(t, "10", ev["vs_id"])
	require.NotContains(t, ev, "schema_id")
	require.NotContains(t, ev, "accreditation_id")
	require.NotContains(t, ev, "msg")

	// Revocation is irreversible: a second one is a no-op without an event.
	f.ctx = f.ctx.WithEventManager(sdk.NewEventManager()).WithBlockTime(f.now.Add(time.Minute))
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpA, corpA, digest(1), 0))
	require.NoError(t, err)
	require.Equal(t, f.now.Unix(), revoked(t, f, digest(1)))
	require.Nil(t, lastEvent(f.ctx, types.EventTypeRevokeDigest))
}

func TestRevokeDigest_OwnerGroupAndVSAccount(t *testing.T) {
	f := initFixture(t)
	for _, d := range [][]byte{digest(1), digest(2)} {
		_, err := f.ms.StoreDigest(f.ctx, storeMsg(corpA, d, 10, nil))
		require.NoError(t, err)
	}
	_, err := f.ms.RevokeDigest(f.ctx, revokeMsg(corpA, corpA, digest(1), 0))
	require.NoError(t, err)
	require.Contains(t, lastEvent(f.ctx, types.EventTypeRevokeDigest)["msg"], "digest")

	// The VS account of the anchoring entry, with no accreditation.
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpA, vsAccount, digest(2), 0))
	require.NoError(t, err)
	require.Equal(t, vsCall{1, vsAccount, nil, 10, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST}, f.de.vsCalls[len(f.de.vsCalls)-1])
	require.NotZero(t, revoked(t, f, digest(2)))
}

func TestRevokeDigest_AuthoritySet(t *testing.T) {
	tests := []struct {
		name string
		msg  *types.MsgRevokeDigest
		da   *daKey
		err  error
	}{
		{"the active validator's corporation", revokeMsg(corpB, corpB, digest(9), 0), nil, nil},
		{"the active validator's delegate", revokeMsg(corpB, delegate, digest(9), 0), &daKey{2, delegate, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST}, nil},
		{"the ecosystem controller", revokeMsg(corpE, corpE, digest(9), 0), nil, nil},
		{"an inactive ancestor's corporation", revokeMsg(corpC, corpC, digest(9), 0), nil, types.ErrRevokeNotAuthorized},
		{"the validator a pending entry chose", revokeMsg(corpD, corpD, digest(9), 0), nil, types.ErrRevokeNotAuthorized},
		{"the active validator's VS account", revokeMsg(corpB, vsAccount, digest(9), 200), nil, nil},
		{"the owner's VS account on its own entry", revokeMsg(corpA, vsAccount, digest(9), 100), nil, nil},
		{"an entry outside the set", revokeMsg(corpC, vsAccount, digest(9), 201), nil, types.ErrNotInAuthoritySet},
		{"an entry of another corporation", revokeMsg(corpA, vsAccount, digest(9), 200), nil, types.ErrRevokeNotAuthorized},
		{"an accreditation on the group path", revokeMsg(corpB, corpB, digest(9), 200), nil, types.ErrInvalidRequest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := credentialFixture(t)
			if tc.da != nil {
				f.allow(tc.da.corp, tc.da.delegate, tc.da.msgType)
			}
			_, err := f.ms.RevokeDigest(f.ctx, tc.msg)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
				require.Zero(t, revoked(t, f, digest(9)))
				return
			}
			require.NoError(t, err)
			require.Equal(t, f.now.Unix(), revoked(t, f, digest(9)))
			ev := lastEvent(f.ctx, types.EventTypeRevokeDigest)
			require.Equal(t, "7", ev["schema_id"])
			if tc.msg.AccreditationId != 0 {
				require.NotEmpty(t, ev["accreditation_id"])
				last := f.de.vsCalls[len(f.de.vsCalls)-1]
				require.Equal(t, tc.msg.AccreditationId, last.perm.Id)
				require.True(t, last.perm.Active)
			}
		})
	}
}

func TestRevokeDigest_AuthoritySetEdges(t *testing.T) {
	// No participation: only the owner and the ecosystem controller.
	f := initFixture(t)
	require.NoError(t, f.keeper.StoreCredentialDigest(f.ctx, digest(9), 10, 7, f.now.Add(time.Hour)))
	f.ac[200] = types.AccreditationContext{VsId: 20, CorporationId: 2, EffectiveFromSet: true, Active: true}
	_, err := f.ms.RevokeDigest(f.ctx, revokeMsg(corpB, corpB, digest(9), 0))
	require.ErrorIs(t, err, types.ErrRevokeNotAuthorized)
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpE, corpE, digest(9), 0))
	require.NoError(t, err)

	// The walk stops at a missing entry, and an inactive entry still leads to its ancestors.
	f = credentialFixture(t)
	f.ac[100] = types.AccreditationContext{VsId: 10, CorporationId: 1, EffectiveFromSet: true, ValidatorAccreditationId: 201, Active: true}
	f.ac[201] = types.AccreditationContext{VsId: 30, CorporationId: 3, EffectiveFromSet: true, ValidatorAccreditationId: 200}
	f.ac[200] = types.AccreditationContext{VsId: 20, CorporationId: 2, EffectiveFromSet: true, ValidatorAccreditationId: 999, Active: true}
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpB, corpB, digest(9), 0))
	require.NoError(t, err)
}

func TestRevokeDigest_Refused(t *testing.T) {
	f := initFixture(t)
	_, err := f.ms.RevokeDigest(f.ctx, revokeMsg(corpA, corpA, digest(1), 0))
	require.ErrorIs(t, err, types.ErrDigestNotFound)

	// AUTHZ-CHECK-5 comes before the digest.
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(addr("nobody"), addr("nobody"), digest(1), 0))
	require.ErrorIs(t, err, cotypes.ErrCorporationNotRegistered)

	// An expired entry awaiting the sweep cannot be revoked.
	exp := f.now.Add(time.Minute)
	_, err = f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(1), 10, &exp))
	require.NoError(t, err)
	f.ctx = f.ctx.WithBlockTime(exp)
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpA, corpA, digest(1), 0))
	require.ErrorIs(t, err, types.ErrDigestExpired)

	// A VS account whose entry does not allow RevokeDigest.
	f = initFixture(t)
	vs := f.vs[10]
	vs.MsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	f.vs[10] = vs
	_, err = f.ms.StoreDigest(f.ctx, storeMsg(corpA, digest(2), 10, nil))
	require.NoError(t, err)
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpA, vsAccount, digest(2), 0))
	require.ErrorIs(t, err, detypes.ErrVSAccountNotAuthorized)
}

func TestRevokeDigest_OwnerVSAccountForAnotherCorporation(t *testing.T) {
	// The owner's VS account signing for the ecosystem controller is its delegate.
	f := credentialFixture(t)
	f.allow(4, vsAccount, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST)
	_, err := f.ms.RevokeDigest(f.ctx, revokeMsg(corpE, vsAccount, digest(9), 0))
	require.NoError(t, err)
	require.NotZero(t, revoked(t, f, digest(9)))
}

var errACCalled = errors.New("accreditation keeper called")

type failingAC struct{}

func (failingAC) AccreditationContext(context.Context, uint64, time.Time) (types.AccreditationContext, bool, error) {
	return types.AccreditationContext{}, false, errACCalled
}

func TestRevokeDigest_OwnerAndEcosystemSkipAuthoritySet(t *testing.T) {
	f := credentialFixture(t)
	require.NoError(t, f.keeper.StoreCredentialDigest(f.ctx, digest(8), 10, 7, f.now.Add(time.Hour)))
	f.keeper.SetAccreditationKeeper(failingAC{})
	_, err := f.ms.RevokeDigest(f.ctx, revokeMsg(corpB, corpB, digest(9), 0))
	require.ErrorIs(t, err, errACCalled)
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpA, corpA, digest(9), 0))
	require.NoError(t, err)
	_, err = f.ms.RevokeDigest(f.ctx, revokeMsg(corpE, corpE, digest(8), 0))
	require.NoError(t, err)
}

type countingAC struct {
	mockAC
	reads map[uint64]int
}

func (c countingAC) AccreditationContext(ctx context.Context, id uint64, now time.Time) (types.AccreditationContext, bool, error) {
	c.reads[id]++
	return c.mockAC.AccreditationContext(ctx, id, now)
}

func TestRevokeDigest_ReadsEachAccreditationOnce(t *testing.T) {
	// Entries 100 and 102 share validator 200.
	f := credentialFixture(t)
	f.ac[102] = types.AccreditationContext{VsId: 10, CorporationId: 1, EffectiveFromSet: true, ValidatorAccreditationId: 200, Active: true}
	f.td[tdtypes.Participation{VsId: 10, SchemaId: 7, Role: tdtypes.AccreditationRole_ISSUER}] = []uint64{100, 102, 101}
	ac := countingAC{mockAC: f.ac, reads: map[uint64]int{}}
	f.keeper.SetAccreditationKeeper(ac)
	_, err := f.ms.RevokeDigest(f.ctx, revokeMsg(corpD, corpD, digest(9), 0))
	require.ErrorIs(t, err, types.ErrRevokeNotAuthorized)
	require.Equal(t, map[uint64]int{100: 1, 101: 1, 102: 1, 200: 1, 201: 1}, ac.reads)
}
