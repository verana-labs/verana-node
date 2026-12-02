package keeper_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/ec/types"
)

func archiveMsg(archive bool) *types.MsgArchiveEcosystem {
	return &types.MsgArchiveEcosystem{Corporation: tkCorp, Signer: tkOp, Id: 1, Archive: archive}
}

func TestArchiveEcosystem_ArchiveAndUnarchive(t *testing.T) {
	f := withEcosystem(t)
	for _, archive := range []bool{true, false} {
		_, err := f.ms.ArchiveEcosystem(f.ctx, archiveMsg(archive))
		require.NoError(t, err)
		ec, err := f.k.GetEcosystem(f.ctx, 1)
		require.NoError(t, err)
		require.Equal(t, archive, ec.Archived)
		require.Equal(t, map[string]string{"module": types.ModuleName, "ecosystem_id": "1"}, eventAttrs(f.ctx, types.EventTypeArchiveEcosystem))
	}
}

func TestArchiveEcosystem_GroupPath(t *testing.T) {
	f := withEcosystem(t)
	msg := archiveMsg(true)
	msg.Signer = tkCorp
	_, err := f.ms.ArchiveEcosystem(f.ctx, msg)
	require.NoError(t, err)
	require.Contains(t, eventAttrs(f.ctx, types.EventTypeArchiveEcosystem)["msg"], `"archive":true`)
}

func TestArchiveEcosystem_Refused(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*fixture, *types.MsgArchiveEcosystem)
		wantErr error
	}{
		{"already not archived", func(_ *fixture, m *types.MsgArchiveEcosystem) { m.Archive = false }, types.ErrAlreadyInTargetArchiveState},
		{"delegate not authorized", func(f *fixture, _ *types.MsgArchiveEcosystem) { f.del.err = detypes.ErrAuthzNotFound }, detypes.ErrAuthzNotFound},
		{"ecosystem not found", func(_ *fixture, m *types.MsgArchiveEcosystem) { m.Id = 9 }, types.ErrEcosystemNotFound},
		{"ecosystem of another corporation", func(_ *fixture, m *types.MsgArchiveEcosystem) { m.Corporation = tkCorpB }, types.ErrUnauthorizedDelegate},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := withEcosystem(t)
			msg := archiveMsg(true)
			tc.mutate(f, msg)
			_, err := f.ms.ArchiveEcosystem(f.ctx, msg)
			requireRegisteredError(t, err, tc.wantErr)
			require.Nil(t, eventAttrs(f.ctx, types.EventTypeArchiveEcosystem))
		})
	}
}

func TestArchiveEcosystem_AlreadyArchived(t *testing.T) {
	f := withEcosystem(t)
	_, err := f.ms.ArchiveEcosystem(f.ctx, archiveMsg(true))
	require.NoError(t, err)
	_, err = f.ms.ArchiveEcosystem(f.ctx, archiveMsg(true))
	require.ErrorIs(t, err, types.ErrAlreadyInTargetArchiveState)
}

func TestArchiveEcosystem_DelegateOfAnotherCorporation(t *testing.T) {
	f := withEcosystem(t)
	msg := archiveMsg(true)
	msg.Corporation = tkCorpB
	_, err := f.ms.ArchiveEcosystem(f.ctx, msg)
	require.ErrorContains(t, err, "ecosystem 1 is controlled by corporation 1, not 2")
}
