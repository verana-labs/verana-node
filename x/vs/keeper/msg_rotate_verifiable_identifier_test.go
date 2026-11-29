package keeper_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/vs/keeper"
	"github.com/verana-labs/verana-node/x/vs/types"
)

func TestRotateVerifiableIdentifier(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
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
	id := f.register(t, 7, vid1, "")
	theirs := f.register(t, 8, "did:web:other.example", "")
	tooLong := types.DefaultVidRotationMaxTransition + time.Second
	negative := -time.Second

	testCases := []struct {
		name string
		msg  *types.MsgRotateVerifiableIdentifier
		err  error
		text string
	}{
		{"delegate signer", &types.MsgRotateVerifiableIdentifier{Signer: addr(6, false).String(), VsId: id, Vid: "did:web:x.example"}, nil, "corporation not registered"},
		{"not owner", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: theirs, Vid: "did:web:x.example"}, types.ErrNotOwner, ""},
		{"not found", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: 99, Vid: "did:web:x.example"}, types.ErrVerifiableServiceNotFound, ""},
		{"same vid", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: vid1}, types.ErrInvalidVid, ""},
		{"vid taken", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: "did:web:other.example"}, types.ErrVidTaken, ""},
		{"invalid vid", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: "has space:x y"}, types.ErrInvalidVid, ""},
		{"transition above max", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: "did:web:x.example", Transition: &tooLong}, types.ErrInvalidTransition, ""},
		{"negative transition", &types.MsgRotateVerifiableIdentifier{Signer: corp, VsId: id, Vid: "did:web:x.example", Transition: &negative}, types.ErrInvalidTransition, ""},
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
