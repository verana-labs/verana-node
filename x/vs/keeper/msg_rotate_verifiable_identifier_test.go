package keeper_test

import (
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/vs/keeper"
	"github.com/verana-labs/verana-node/x/vs/types"
)

func TestRotateVerifiableIdentifier(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	f.ctx = events.WithProposalPolicy(f.ctx, sdk.MustAccAddressFromBech32(corp))
	id := f.register(t, 7, vid1, "")
	const vid2 = "did:web:rotated.example"
	f.reserve(t, corp, id, vid2)
	sends := len(f.bank.sends)
	f.resetEvents()

	_, err := ms.RotateVerifiableIdentifier(f.ctx, &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: vid2})
	require.NoError(t, err)
	vs, err := f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, vid2, vs.Vid)
	require.Equal(t, vid1, vs.ReservedVid)
	require.Len(t, f.bank.sends, sends, "a rotation costs nothing")
	attrs, ok := f.event(types.EventTypeRotateVerifiableIdentifier)
	require.True(t, ok)
	require.Equal(t, "1", attrs["vs_id"])
	require.Equal(t, vid1, attrs["former"])
	require.Equal(t, vid2, attrs["vid"])
	require.Equal(t, "2026-11-29T10:00:00Z", attrs["now"])
	require.Equal(t, f.ctx.BlockTime().Add(types.DefaultVidRotationMaxTransition).Format(time.RFC3339), attrs["transition_until"])
	require.Contains(t, attrs, "msg")

	// The former string stays with the entry, as its reserved identifier.
	f.requireHeldBy(t, vid1, id)
	f.requireHeldBy(t, vid2, id)
	require.ErrorIs(t, f.registerErr(8, vid1), types.ErrVidTaken)
	qs := keeper.NewQueryServerImpl(f.keeper)
	got, err := qs.GetVerifiableService(f.ctx, &types.QueryGetVerifiableServiceRequest{Vid: vid2})
	require.NoError(t, err)
	require.Equal(t, id, got.VerifiableService.Id)
	_, err = qs.GetVerifiableService(f.ctx, &types.QueryGetVerifiableServiceRequest{Vid: vid1})
	require.Equal(t, codes.NotFound, status.Code(err), "a reserved identifier matches nothing")

	// Rotating back needs no new reservation and no fee.
	zero := time.Duration(0)
	f.resetEvents()
	_, err = ms.RotateVerifiableIdentifier(f.ctx, &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: vid1, Transition: &zero})
	require.NoError(t, err)
	vs, err = f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, vid1, vs.Vid)
	require.Equal(t, vid2, vs.ReservedVid)
	require.Len(t, f.bank.sends, sends)
	attrs, _ = f.event(types.EventTypeRotateVerifiableIdentifier)
	require.Equal(t, vid2, attrs["former"])
	require.Equal(t, "2026-11-29T10:00:00Z", attrs["transition_until"])

	// Once the corporation releases the string, another entry can register it.
	f.release(t, corp, id)
	f.register(t, 8, vid2, "")
}

func TestRotateVerifiableIdentifier_Refused(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	f.ctx = events.WithProposalPolicy(f.ctx, sdk.MustAccAddressFromBech32(corp))
	id := f.register(t, 7, vid1, "")
	theirs := f.register(t, 8, "did:web:other.example", "")
	unreserved := f.register(t, 7, "did:web:unreserved.example", "")
	const reserved = "did:web:x.example"
	f.reserve(t, corp, id, reserved)
	tooLong := types.DefaultVidRotationMaxTransition + time.Second
	negative := -time.Second
	subSecond := 1500 * time.Millisecond

	testCases := []struct {
		name string
		msg  *types.MsgRotateVerifiableIdentifier
		err  error
	}{
		{"delegate signer", &types.MsgRotateVerifiableIdentifier{Signer: addr(6, false).String(), VsId: id, Vid: reserved}, sdkerrors.ErrUnauthorized},
		{"not owner", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: theirs, Vid: reserved}, types.ErrNotOwner},
		{"not found", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: 99, Vid: reserved}, types.ErrVerifiableServiceNotFound},
		{"nothing reserved", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: unreserved, Vid: reserved}, types.ErrInvalidVid},
		{"not the reserved identifier", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: "did:web:another.example"}, types.ErrInvalidVid},
		{"the current vid", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: vid1}, types.ErrInvalidVid},
		{"a string of another entry", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: "did:web:other.example"}, types.ErrInvalidVid},
		{"invalid vid", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: "has space:x y"}, types.ErrInvalidVid},
		{"transition above max", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: reserved, Transition: &tooLong}, types.ErrInvalidTransition},
		{"negative transition", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: reserved, Transition: &negative}, types.ErrInvalidTransition},
		{"sub-second transition", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: reserved, Transition: &subSecond}, types.ErrInvalidTransition},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ms.RotateVerifiableIdentifier(f.ctx, tc.msg)
			require.ErrorIs(t, err, tc.err)
			vs, err := f.keeper.GetVerifiableService(f.ctx, id)
			require.NoError(t, err)
			require.Equal(t, vid1, vs.Vid)
			require.Equal(t, reserved, vs.ReservedVid)
		})
	}

	// A reserved identifier replaced after the vote makes the rotation fail.
	f.reserve(t, corp, id, "did:web:replaced.example")
	_, err := ms.RotateVerifiableIdentifier(f.ctx, &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: reserved})
	require.ErrorIs(t, err, types.ErrInvalidVid)
}

func TestRotateVerifiableIdentifier_OnlyThroughOwnProposal(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	other := f.corporation(8, 2)
	id := f.register(t, 7, vid1, "")
	f.reserve(t, corp, id, "did:web:rotated.example")
	msg := &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: "did:web:rotated.example"}

	for name, ctx := range map[string]sdk.Context{
		"outside a proposal":                f.ctx,
		"in a proposal with no policy":      events.WithProposal(f.ctx),
		"in another corporation's proposal": events.WithProposalPolicy(f.ctx, sdk.MustAccAddressFromBech32(other)),
	} {
		_, err := ms.RotateVerifiableIdentifier(ctx, msg)
		require.ErrorIs(t, err, sdkerrors.ErrUnauthorized, name)
		require.ErrorContains(t, err, "must be executed through a proposal of "+corp, name)
	}
	vs, err := f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, vid1, vs.Vid)

	_, err = ms.RotateVerifiableIdentifier(events.WithProposalPolicy(f.ctx, sdk.MustAccAddressFromBech32(corp)), msg)
	require.NoError(t, err)
}

// AUTHZ-CHECK-5: the signer runs its own proposal but is not a corporation.
func TestRotateVerifiableIdentifier_SignerNotACorporation(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	f.corporation(7, 1)
	id := f.register(t, 7, vid1, "")
	stranger := addr(6, false)

	_, err := ms.RotateVerifiableIdentifier(events.WithProposalPolicy(f.ctx, stranger),
		&types.MsgRotateVerifiableIdentifier{Signer: stranger.String(), VsId: id, Vid: "did:web:x.example"})
	require.ErrorContains(t, err, "corporation not registered")
}
