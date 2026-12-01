package keeper_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/co/types"
)

// Additional bech32 fixture for the "second corporation" scenarios.
const tkCorpB = "cosmos1lyfknrsmxhlr7rflvuz6x7jjjpnx4s5uywj78f" // corp-test-2

func TestUpdateCorporation_Happy(t *testing.T) {
	grp := &mockGroup{policy: tkPolicy}
	gf := &mockGF{}
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, grp, gf)
	ms := keeper.NewMsgServerImpl(k)

	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err)

	_, err = ms.UpdateCorporation(ctx, &types.MsgUpdateCorporation{
		Corporation: tkPolicy,
		Signer:      tkOp,
		Did:         "did:example:rotated",
	})
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, ctx, types.EventTypeUpdateCorporation, nil)

	co, err := k.Corporation.Get(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, "did:example:rotated", co.Did)

	// Index swap: old gone, new bound.
	_, err = k.CorporationByDID.Get(ctx, "did:example:1")
	require.Error(t, err)
	id, err := k.CorporationByDID.Get(ctx, "did:example:rotated")
	require.NoError(t, err)
	require.Equal(t, uint64(1), id)
}

func TestUpdateCorporation_UnregisteredAccount(t *testing.T) {
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{}, &mockGF{})
	ms := keeper.NewMsgServerImpl(k)
	_, err := ms.UpdateCorporation(ctx, &types.MsgUpdateCorporation{
		Corporation: tkCorp, // valid bech32 but not registered
		Signer:      tkOp,
		Did:         "did:example:rotated",
	})
	require.ErrorIs(t, err, types.ErrCorporationNotRegistered)
	require.ErrorContains(t, err, "corporation account "+tkCorp+" has not been registered as the policy_address of a Corporation")
}

func TestUpdateCorporation_DEDenies(t *testing.T) {
	del := &mockDelegation{err: errAuthDenied}
	grp := &mockGroup{policy: tkPolicy}
	k, ctx := keepertest.CoKeeper(t, del, grp, &mockGF{})
	ms := keeper.NewMsgServerImpl(k)

	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err) // create doesn't go through DE

	_, err = ms.UpdateCorporation(ctx, &types.MsgUpdateCorporation{
		Corporation: tkPolicy,
		Signer:      tkOp,
		Did:         "did:example:rotated",
	})
	require.ErrorIs(t, err, errAuthDenied)
}

// On the group-proposal path the corporation acts alone: no AUTHZ-CHECK-1.
func TestUpdateCorporation_GroupPath(t *testing.T) {
	del := &mockDelegation{err: errAuthDenied}
	k, ctx := keepertest.CoKeeper(t, del, &mockGroup{policy: tkPolicy}, &mockGF{})
	ms := keeper.NewMsgServerImpl(k)
	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err)

	msg := &types.MsgUpdateCorporation{
		Corporation: tkPolicy,
		Signer:      tkPolicy,
		Did:         "did:example:rotated",
	}
	_, err = ms.UpdateCorporation(ctx, msg)
	require.NoError(t, err)
	require.Zero(t, del.calls)
	keepertest.RequireEventMsg(t, ctx, types.EventTypeUpdateCorporation, msg)
}

func TestUpdateCorporation_GFCheck1BeforeAuthzCheck1(t *testing.T) {
	del := &mockDelegation{}
	gf := &mockGF{}
	k, ctx := keepertest.CoKeeper(t, del, &mockGroup{policy: tkPolicy}, gf)
	ms := keeper.NewMsgServerImpl(k)
	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err)
	gf.ngfErr = errAuthDenied

	_, err = ms.UpdateCorporation(ctx, &types.MsgUpdateCorporation{
		Corporation: tkPolicy,
		Signer:      tkOp,
		Did:         "did:example:rotated",
	})
	require.ErrorIs(t, err, errAuthDenied)
	require.Zero(t, del.calls)
}

func TestUpdateCorporation_AuthzCheck1GetsResolvedID(t *testing.T) {
	del := &mockDelegation{}
	k, ctx := keepertest.CoKeeper(t, del, &mockGroup{policy: tkPolicy}, &mockGF{})
	ms := keeper.NewMsgServerImpl(k)
	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err)

	_, err = ms.UpdateCorporation(ctx, &types.MsgUpdateCorporation{
		Corporation: tkPolicy,
		Signer:      tkOp,
		Did:         "did:example:rotated",
	})
	require.NoError(t, err)
	require.Equal(t, 1, del.calls)
	require.Equal(t, uint64(1), del.gotCorpID)
}

func TestUpdateCorporation_NoopOnSameDID(t *testing.T) {
	grp := &mockGroup{policy: tkPolicy}
	del := &mockDelegation{}
	k, ctx := keepertest.CoKeeper(t, del, grp, &mockGF{})
	ms := keeper.NewMsgServerImpl(k)

	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err)

	_, err = ms.UpdateCorporation(ctx, &types.MsgUpdateCorporation{
		Corporation: tkPolicy,
		Signer:      tkOp,
		Did:         "did:example:1", // unchanged
	})
	require.NoError(t, err)
	// AUTHZ-CHECK-1 runs even on no-op: an unauthorized delegate must not be
	// able to even attempt a write, regardless of whether the body mutates.
	require.Equal(t, 1, del.calls)
	// Modified must NOT advance and no update event emitted.
	co, err := k.Corporation.Get(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, "did:example:1", co.Did)
	for _, e := range ctx.EventManager().Events() {
		require.NotEqual(t, types.EventTypeUpdateCorporation, e.Type, "no-op must not emit update event")
	}
}

func TestUpdateCorporation_RejectsDIDAlreadyBoundElsewhere(t *testing.T) {
	gf := &mockGF{}
	grp := &mockGroup{policy: tkPolicy}
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, grp, gf)
	ms := keeper.NewMsgServerImpl(k)

	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err)

	grp.policy = tkCorpB
	msg2 := validCreateMsg(t)
	msg2.Did = "did:example:2"
	_, err = ms.CreateCorporation(ctx, msg2)
	require.NoError(t, err)

	// Try to rotate corp_a → corp_b's DID.
	_, err = ms.UpdateCorporation(ctx, &types.MsgUpdateCorporation{
		Corporation: tkPolicy,
		Signer:      tkOp,
		Did:         "did:example:2",
	})
	require.ErrorIs(t, err, types.ErrDIDAlreadyExists)
}
