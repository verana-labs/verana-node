package keeper_test

import (
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"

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

	_, err := ms.RotateVerifiableIdentifier(f.ctx, &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: vid2})
	require.NoError(t, err)
	vs, err := f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, vid2, vs.Vid)
	attrs, ok := f.event(types.EventTypeRotateVerifiableIdentifier)
	require.True(t, ok)
	require.Equal(t, "1", attrs["vs_id"])
	require.Equal(t, vid1, attrs["former"])
	require.Equal(t, vid2, attrs["vid"])
	require.Equal(t, "2026-11-29T10:00:00Z", attrs["now"])
	require.Equal(t, f.ctx.BlockTime().Add(types.DefaultVidRotationMaxTransition).Format(time.RFC3339), attrs["transition_until"])
	require.Contains(t, attrs, "msg")

	// The former string is free at once, for any entry.
	f.register(t, 8, vid1, "")

	zero := time.Duration(0)
	f.resetEvents()
	_, err = ms.RotateVerifiableIdentifier(f.ctx, &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: "did:web:third.example", Transition: &zero})
	require.NoError(t, err)
	attrs, _ = f.event(types.EventTypeRotateVerifiableIdentifier)
	require.Equal(t, "2026-11-29T10:00:00Z", attrs["transition_until"])
}

func TestRotateVerifiableIdentifier_Refused(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	f.ctx = events.WithProposalPolicy(f.ctx, sdk.MustAccAddressFromBech32(corp))
	id := f.register(t, 7, vid1, "")
	theirs := f.register(t, 8, "did:web:other.example", "")
	tooLong := types.DefaultVidRotationMaxTransition + time.Second
	negative := -time.Second
	subSecond := 1500 * time.Millisecond

	testCases := []struct {
		name string
		msg  *types.MsgRotateVerifiableIdentifier
		err  error
		text string
	}{
		{"delegate signer", &types.MsgRotateVerifiableIdentifier{Signer: addr(6, false).String(), VsId: id, Vid: "did:web:x.example"}, sdkerrors.ErrUnauthorized, ""},
		{"not owner", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: theirs, Vid: "did:web:x.example"}, types.ErrNotOwner, ""},
		{"not found", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: 99, Vid: "did:web:x.example"}, types.ErrVerifiableServiceNotFound, ""},
		{"same vid", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: vid1}, types.ErrInvalidVid, ""},
		{"vid taken", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: "did:web:other.example"}, types.ErrVidTaken, ""},
		{"invalid vid", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: "has space:x y"}, types.ErrInvalidVid, ""},
		{"transition above max", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: "did:web:x.example", Transition: &tooLong}, types.ErrInvalidTransition, ""},
		{"negative transition", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: "did:web:x.example", Transition: &negative}, types.ErrInvalidTransition, ""},
		{"sub-second transition", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: "did:web:x.example", Transition: &subSecond}, types.ErrInvalidTransition, ""},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ms.RotateVerifiableIdentifier(f.ctx, tc.msg)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
			} else {
				require.ErrorContains(t, err, tc.text)
			}
			vs, err := f.keeper.GetVerifiableService(f.ctx, id)
			require.NoError(t, err)
			require.Equal(t, vid1, vs.Vid)
		})
	}
}

func TestRotateVerifiableIdentifier_OnlyThroughOwnProposal(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	other := f.corporation(8, 2)
	id := f.register(t, 7, vid1, "")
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
