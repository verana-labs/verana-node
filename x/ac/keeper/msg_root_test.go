package keeper_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func TestCreateRootAccreditation(t *testing.T) {
	f := initMsgFixture(t)
	res, err := f.ms.CreateRootAccreditation(f.ctx, &types.MsgCreateRootAccreditation{
		Corporation: corpAddr(controller), Signer: corpAddr(controller), SchemaId: schemaID, VsId: 1,
		EffectiveUntil: at(24 * time.Hour), ValidationFees: 3, IssuanceFees: 4, VerificationFees: 5,
	})
	require.NoError(t, err)

	r, err := f.k.GetStoredAccreditation(f.ctx, res.Id)
	require.NoError(t, err)
	require.Equal(t, types.AccreditationRecord{
		SchemaId: schemaID, Role: tdtypes.AccreditationRole_ECOSYSTEM, VsId: 1,
		Created: testNow.Unix(), EffectiveFrom: testNow.Unix(), EffectiveUntil: at(24 * time.Hour).Unix(),
		ValidationFees: 3, IssuanceFees: 4, VerificationFees: 5,
		OnboardingState: types.OnboardingState_VALIDATED, OnboardingLastStateChange: testNow.Unix(),
	}, r)
	require.Equal(t, []uint64{res.Id}, f.cs.roots[schemaID])
	require.Equal(t, []uint64{res.Id}, f.td.ids[tdtypes.Participation{VsId: 1, SchemaId: schemaID, Role: tdtypes.AccreditationRole_ECOSYSTEM}])

	ev := lastEvent(f.ctx, types.EventTypeCreateRootAccreditation)
	require.Equal(t, "1", ev["accreditation_id"])
	require.Equal(t, "ECOSYSTEM", ev["role"])
	require.Equal(t, "1", ev["vs_id"])
	require.Equal(t, testNow.Format(time.RFC3339), ev["effective_from"])
	require.NotContains(t, ev, types.AttributeKeyValidatorAccreditationID)
	require.Contains(t, ev, "msg")
}

func TestCreateRootAccreditation_DelegatePath(t *testing.T) {
	f := initMsgFixture(t)
	msg := &types.MsgCreateRootAccreditation{Corporation: corpAddr(controller), Signer: delegateFor, SchemaId: schemaID, VsId: 1, EffectiveFrom: at(time.Hour)}
	_, err := f.ms.CreateRootAccreditation(f.ctx, msg)
	require.ErrorIs(t, err, detypes.ErrAuthzNotFound)
	require.Equal(t, detypes.MsgType_MSG_TYPE_CREATE_ROOT_ACCREDITATION, f.de.last)

	f.allow(controller, detypes.MsgType_MSG_TYPE_CREATE_ROOT_ACCREDITATION)
	_, err = f.ms.CreateRootAccreditation(f.ctx, msg)
	require.NoError(t, err)
	ev := lastEvent(f.ctx, types.EventTypeCreateRootAccreditation)
	require.NotContains(t, ev, "msg")
	require.NotContains(t, ev, "effective_from")
}

func TestCreateRootAccreditation_Refused(t *testing.T) {
	tests := []struct {
		name  string
		setup func(f *msgFixture)
		edit  func(m *types.MsgCreateRootAccreditation)
		err   error
	}{
		{"unknown schema", nil, func(m *types.MsgCreateRootAccreditation) { m.SchemaId = 99 }, cstypes.ErrCredentialSchemaNotFound},
		{"service of another corporation", nil, func(m *types.MsgCreateRootAccreditation) { m.VsId = 3 }, types.ErrServiceNotOwned},
		{"effective_from in the past", nil, func(m *types.MsgCreateRootAccreditation) { m.EffectiveFrom = at(-time.Second) }, types.ErrInvalidWindow},
		{"effective_until not after effective_from", nil, func(m *types.MsgCreateRootAccreditation) {
			m.EffectiveFrom, m.EffectiveUntil = at(time.Hour), at(time.Hour)
		}, types.ErrInvalidWindow},
		{"not the controller", nil, func(m *types.MsgCreateRootAccreditation) {
			m.Corporation, m.Signer, m.VsId = corpAddr(member), corpAddr(member), 2
		}, types.ErrNotEcosystemController},
		{"governance framework not accepted", nil, func(m *types.MsgCreateRootAccreditation) {
			m.Corporation, m.Signer, m.VsId = corpAddr(other), corpAddr(other), 3
		}, gftypes.ErrGFNotAccepted},
		{"barred in the ecosystem", func(f *msgFixture) {
			f.gf[[2]uint64{ecoID, other}] = true
			f.td.ecosystemBars[[2]uint64{ecoID, other}] = true
		}, func(m *types.MsgCreateRootAccreditation) {
			m.Corporation, m.Signer, m.VsId = corpAddr(other), corpAddr(other), 3
		}, tdtypes.ErrEcosystemBarred},
		{"barred corporation", func(f *msgFixture) { f.td.barredCo[controller] = true }, nil, types.ErrBarred},
		{"barred participation", func(f *msgFixture) {
			f.td.barredP[tdtypes.Participation{VsId: 1, SchemaId: schemaID, Role: tdtypes.AccreditationRole_ECOSYSTEM}] = true
		}, nil, types.ErrBarred},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := initMsgFixture(t)
			if tc.setup != nil {
				tc.setup(f)
			}
			msg := &types.MsgCreateRootAccreditation{Corporation: corpAddr(controller), Signer: corpAddr(controller), SchemaId: schemaID, VsId: 1}
			if tc.edit != nil {
				tc.edit(msg)
			}
			_, err := f.ms.CreateRootAccreditation(f.ctx, msg)
			require.Error(t, err)
			require.ErrorIs(t, err, tc.err)
			require.Empty(t, f.cs.roots[schemaID])
		})
	}
}

func TestCreateRootAccreditation_Overlap(t *testing.T) {
	f := initMsgFixture(t)
	f.root(t, nil, at(24*time.Hour))

	_, err := f.ms.CreateRootAccreditation(f.ctx, &types.MsgCreateRootAccreditation{
		Corporation: corpAddr(controller), Signer: corpAddr(controller), SchemaId: schemaID, VsId: 1, EffectiveFrom: at(23 * time.Hour),
	})
	require.ErrorIs(t, err, types.ErrOverlap)

	f.root(t, at(24*time.Hour), at(48*time.Hour))
	// a third root after the successor: the schema holds a current root and one successor
	_, err = f.ms.CreateRootAccreditation(f.ctx, &types.MsgCreateRootAccreditation{
		Corporation: corpAddr(controller), Signer: corpAddr(controller), SchemaId: schemaID, VsId: 1, EffectiveFrom: at(48 * time.Hour),
	})
	require.ErrorIs(t, err, types.ErrTooManyEntries)

	// once the first root has expired, awaiting the sweep, it no longer counts
	f.ctx = f.ctx.WithBlockTime(testNow.Add(24 * time.Hour))
	_, err = f.ms.CreateRootAccreditation(f.ctx, &types.MsgCreateRootAccreditation{
		Corporation: corpAddr(controller), Signer: corpAddr(controller), SchemaId: schemaID, VsId: 1, EffectiveFrom: at(48 * time.Hour),
	})
	require.NoError(t, err)
	require.Len(t, f.cs.roots[schemaID], 3)
}

// An explicit effective_from equal to the block's second is what the default
// stores, so a sub-second block time does not refuse it.
func TestCreateRootAccreditation_EffectiveFromAtTheBlockSecond(t *testing.T) {
	f := initMsgFixture(t)
	f.ctx = f.ctx.WithBlockTime(testNow.Add(300 * time.Millisecond))
	given := testNow
	res, err := f.ms.CreateRootAccreditation(f.ctx, &types.MsgCreateRootAccreditation{
		Corporation: corpAddr(controller), Signer: corpAddr(controller), SchemaId: schemaID, VsId: 1, EffectiveFrom: &given, EffectiveUntil: at(time.Hour),
	})
	require.NoError(t, err)
	r, err := f.k.GetStoredAccreditation(f.ctx, res.Id)
	require.NoError(t, err)
	require.Equal(t, testNow.Unix(), r.EffectiveFrom)

	early := testNow.Add(-time.Second)
	_, err = f.ms.CreateRootAccreditation(f.ctx, &types.MsgCreateRootAccreditation{
		Corporation: corpAddr(controller), Signer: corpAddr(controller), SchemaId: schemaID, VsId: 1, EffectiveFrom: &early,
	})
	require.ErrorIs(t, err, types.ErrInvalidWindow)
}
