package keeper_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/ec/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// withEcosystem creates ecosystem 1 of corporation 1 on service entry 1 and gives corporation 1 entry 3.
func withEcosystem(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.vs.owners[3] = 1
	_, err := f.ms.CreateEcosystem(f.ctx, validCreateMsg())
	require.NoError(t, err)
	return f
}

func updateMsg(vsID uint64, transition *time.Duration) *types.MsgUpdateEcosystem {
	return &types.MsgUpdateEcosystem{Corporation: tkCorp, Signer: tkOp, Id: 1, VsId: vsID, Transition: transition}
}

func TestUpdateEcosystem_Happy(t *testing.T) {
	f := withEcosystem(t)

	_, err := f.ms.UpdateEcosystem(f.ctx, updateMsg(3, nil))
	require.NoError(t, err)
	ec, err := f.k.GetEcosystem(f.ctx, 1)
	require.NoError(t, err)
	require.Equal(t, uint64(3), ec.VsId)
	require.Equal(t, map[string]string{
		"module": types.ModuleName, "ecosystem_id": "1", "former_vs_id": "1", "vs_id": "3",
		"transition_until": blockTime.Add(f.vs.maxTransition).Format(time.RFC3339), "now": "2026-06-01T12:00:00Z",
	}, eventAttrs(f.ctx, types.EventTypeUpdateEcosystem))
}

func TestUpdateEcosystem_Transition(t *testing.T) {
	for _, d := range []time.Duration{0, time.Hour, 180 * 24 * time.Hour} {
		f := withEcosystem(t)
		_, err := f.ms.UpdateEcosystem(f.ctx, updateMsg(3, &d))
		require.NoError(t, err)
		require.Equal(t, blockTime.Add(d).Format(time.RFC3339), eventAttrs(f.ctx, types.EventTypeUpdateEcosystem)["transition_until"])
	}
}

func TestUpdateEcosystem_SameIdentifierStillChecksTransition(t *testing.T) {
	f := withEcosystem(t)
	over := f.vs.maxTransition + time.Second
	_, err := f.ms.UpdateEcosystem(f.ctx, updateMsg(1, &over))
	require.ErrorIs(t, err, types.ErrInvalidTransition)
}

func TestUpdateEcosystem_SameIdentifierIsNoOp(t *testing.T) {
	f := withEcosystem(t)
	_, err := f.ms.UpdateEcosystem(f.ctx, updateMsg(1, nil))
	require.NoError(t, err)
	require.Nil(t, eventAttrs(f.ctx, types.EventTypeUpdateEcosystem))
}

func TestUpdateEcosystem_GroupPath(t *testing.T) {
	f := withEcosystem(t)
	calls := f.del.calls
	msg := updateMsg(3, nil)
	msg.Signer = tkCorp
	_, err := f.ms.UpdateEcosystem(f.ctx, msg)
	require.NoError(t, err)
	require.Equal(t, calls, f.del.calls)
	require.Contains(t, eventAttrs(f.ctx, types.EventTypeUpdateEcosystem)["msg"], `"vs_id":"3"`)
}

func TestUpdateEcosystem_Refused(t *testing.T) {
	over := 181 * 24 * time.Hour
	negative := -time.Second
	tests := []struct {
		name    string
		mutate  func(*fixture, *types.MsgUpdateEcosystem)
		wantErr error
	}{
		{"missing vs_id", func(_ *fixture, m *types.MsgUpdateEcosystem) { m.VsId = 0 }, types.ErrInvalidSubject},
		{"negative transition", func(_ *fixture, m *types.MsgUpdateEcosystem) { m.Transition = &negative }, types.ErrInvalidTransition},
		{"transition above the maximum", func(_ *fixture, m *types.MsgUpdateEcosystem) { m.Transition = &over }, types.ErrInvalidTransition},
		{"delegate not authorized", func(f *fixture, _ *types.MsgUpdateEcosystem) { f.del.err = detypes.ErrAuthzNotFound }, detypes.ErrAuthzNotFound},
		{"ecosystem not found", func(_ *fixture, m *types.MsgUpdateEcosystem) { m.Id = 9 }, types.ErrEcosystemNotFound},
		{"ecosystem of another corporation", func(_ *fixture, m *types.MsgUpdateEcosystem) { m.Corporation = tkCorpB }, types.ErrUnauthorizedDelegate},
		{"service entry not found", func(_ *fixture, m *types.MsgUpdateEcosystem) { m.VsId = 9 }, vstypes.ErrVerifiableServiceNotFound},
		{"service entry of another corporation", func(_ *fixture, m *types.MsgUpdateEcosystem) { m.VsId = 2 }, types.ErrVerifiableServiceNotOwned},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := withEcosystem(t)
			msg := updateMsg(3, nil)
			tc.mutate(f, msg)
			_, err := f.ms.UpdateEcosystem(f.ctx, msg)
			requireRegisteredError(t, err, tc.wantErr)
			ec, err := f.k.GetEcosystem(f.ctx, 1)
			require.NoError(t, err)
			require.Equal(t, uint64(1), ec.VsId)
			require.Nil(t, eventAttrs(f.ctx, types.EventTypeUpdateEcosystem))
		})
	}
}
