package keeper_test

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ac/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func TestAddAccreditation(t *testing.T) {
	f := initFixture(t)
	until := unixAt(time.Hour)

	root := validated(1, 5, tdtypes.AccreditationRole_ECOSYSTEM, until)
	issuer := validated(1, 5, tdtypes.AccreditationRole_ISSUER, 0)
	pending := validated(2, 5, tdtypes.AccreditationRole_ISSUER, until)
	pending.OnboardingState = types.OnboardingState_PENDING

	require.Equal(t, uint64(1), f.add(t, root))
	require.Equal(t, uint64(2), f.add(t, issuer))
	require.Equal(t, uint64(3), f.add(t, pending))

	got, err := f.keeper.GetStoredAccreditation(f.ctx, 1)
	require.NoError(t, err)
	require.Equal(t, root, got)
	require.Equal(t, []uint64{1}, f.td.ids[root.Participation()])
	require.Equal(t, []uint64{2}, f.td.ids[issuer.Participation()])
	require.Equal(t, []uint64{1}, f.cs.roots[5], "only the root entry joins the schema's roots")
	require.Equal(t, [][2]uint64{{uint64(until), 1}}, f.queue(t), "only a VALIDATED entry with an effective_until is queued")

	_, err = f.keeper.GetStoredAccreditation(f.ctx, 4)
	require.ErrorIs(t, err, types.ErrAccreditationNotFound)
}

func TestAddAccreditationRefusesAnExhaustedCounter(t *testing.T) {
	f := initFixture(t)
	gs := types.GenesisState{Params: types.DefaultParams(), NextAccreditationId: math.MaxUint64}
	require.NoError(t, f.keeper.InitGenesis(f.ctx, gs))

	_, err := f.keeper.AddAccreditation(f.ctx, validated(1, 5, tdtypes.AccreditationRole_ISSUER, 0))
	require.ErrorIs(t, err, types.ErrInvalidAccreditation)
	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, &gs, got)
	require.NoError(t, got.Validate(), "the export stays importable")
}

func TestCurrentAndStoredAccreditation(t *testing.T) {
	f := initFixture(t)
	due := f.add(t, validated(1, 5, tdtypes.AccreditationRole_ISSUER, unixAt(0)))
	current := f.add(t, validated(1, 5, tdtypes.AccreditationRole_VERIFIER, unixAt(time.Second)))

	_, err := f.keeper.GetCurrentAccreditation(f.ctx, due)
	require.ErrorIs(t, err, types.ErrAccreditationNotFound, "the sweep may not have reached it yet")
	r, err := f.keeper.GetStoredAccreditation(f.ctx, due)
	require.NoError(t, err)
	require.Equal(t, unixAt(0), r.EffectiveUntil)
	_, err = f.keeper.GetCurrentAccreditation(f.ctx, current)
	require.NoError(t, err)

	r.EffectiveUntil = unixAt(time.Hour)
	require.ErrorIs(t, f.keeper.SetAccreditation(f.ctx, due, r), types.ErrAccreditationNotFound, "a due entry is not revived")
	_, err = f.keeper.DeleteAccreditation(f.ctx, due)
	require.NoError(t, err, "the sweep deletes a due entry")
}

func TestSetAccreditationKeepsTheExpiryQueue(t *testing.T) {
	f := initFixture(t)
	first, later := unixAt(time.Hour), unixAt(2*time.Hour)
	r := validated(1, 5, tdtypes.AccreditationRole_ISSUER, first)
	id := f.add(t, r)

	steps := []struct {
		name  string
		edit  func(*types.AccreditationRecord)
		queue [][2]uint64
	}{
		{"effective_until moves", func(r *types.AccreditationRecord) { r.EffectiveUntil = later }, [][2]uint64{{uint64(later), id}}},
		{"renewal pending", func(r *types.AccreditationRecord) { r.OnboardingState = types.OnboardingState_PENDING }, nil},
		{"validated again", func(r *types.AccreditationRecord) { r.OnboardingState = types.OnboardingState_VALIDATED }, [][2]uint64{{uint64(later), id}}},
		{"effective_until cleared", func(r *types.AccreditationRecord) { r.EffectiveUntil = 0 }, nil},
		{"effective_until set", func(r *types.AccreditationRecord) { r.EffectiveUntil = first }, [][2]uint64{{uint64(first), id}}},
		{"fees only", func(r *types.AccreditationRecord) { r.IssuanceFees = 7 }, [][2]uint64{{uint64(first), id}}},
	}
	for _, s := range steps {
		s.edit(&r)
		require.NoError(t, f.keeper.SetAccreditation(f.ctx, id, r), s.name)
		require.Equal(t, s.queue, f.queue(t), s.name)
		got, err := f.keeper.GetStoredAccreditation(f.ctx, id)
		require.NoError(t, err)
		require.Equal(t, r, got, s.name)
	}

	require.ErrorIs(t, f.keeper.SetAccreditation(f.ctx, 9, r), types.ErrAccreditationNotFound)
}

func TestSetAccreditationKeepsTheParticipation(t *testing.T) {
	f := initFixture(t)
	until := unixAt(time.Hour)
	r := validated(1, 5, tdtypes.AccreditationRole_ISSUER, until)
	id := f.add(t, r)

	for name, edit := range map[string]func(*types.AccreditationRecord){
		"vs_id":     func(r *types.AccreditationRecord) { r.VsId = 2 },
		"schema_id": func(r *types.AccreditationRecord) { r.SchemaId = 6 },
		"role":      func(r *types.AccreditationRecord) { r.Role = tdtypes.AccreditationRole_VERIFIER },
	} {
		moved := r
		edit(&moved)
		require.ErrorIs(t, f.keeper.SetAccreditation(f.ctx, id, moved), types.ErrInvalidAccreditation, name)
		got, err := f.keeper.GetStoredAccreditation(f.ctx, id)
		require.NoError(t, err)
		require.Equal(t, r, got, name)
		require.Equal(t, [][2]uint64{{uint64(until), id}}, f.queue(t), name)
	}
}

func TestDeleteAccreditation(t *testing.T) {
	f := initFixture(t)
	until := unixAt(time.Hour)
	root := validated(1, 5, tdtypes.AccreditationRole_ECOSYSTEM, until)
	rootID := f.add(t, root)
	otherRoot := f.add(t, validated(2, 5, tdtypes.AccreditationRole_ECOSYSTEM, 0))
	issuer := validated(1, 5, tdtypes.AccreditationRole_ISSUER, until)
	issuerID := f.add(t, issuer)

	deleted, err := f.keeper.DeleteAccreditation(f.ctx, rootID)
	require.NoError(t, err)
	require.Equal(t, root, deleted, "the deleted entry is returned for the caller's event")
	_, err = f.keeper.GetStoredAccreditation(f.ctx, rootID)
	require.ErrorIs(t, err, types.ErrAccreditationNotFound)
	require.NotContains(t, f.td.ids, root.Participation())
	require.Equal(t, []uint64{otherRoot}, f.cs.roots[5])
	require.Equal(t, [][2]uint64{{uint64(until), issuerID}}, f.queue(t))

	_, err = f.keeper.DeleteAccreditation(f.ctx, issuerID)
	require.NoError(t, err)
	require.NotContains(t, f.td.ids, issuer.Participation())
	require.Equal(t, []uint64{otherRoot}, f.cs.roots[5], "a non-root entry leaves the roots alone")
	require.Empty(t, f.queue(t))

	_, err = f.keeper.DeleteAccreditation(f.ctx, issuerID)
	require.ErrorIs(t, err, types.ErrAccreditationNotFound)
}

func TestPredicates(t *testing.T) {
	f := initFixture(t)
	p := tdtypes.Participation{VsId: 1, SchemaId: 5, Role: tdtypes.AccreditationRole_ISSUER}
	at := func(from, until int64) *types.AccreditationRecord {
		r := validated(p.VsId, p.SchemaId, p.Role, until)
		r.EffectiveFrom = from
		return &r
	}
	now, past, future := unixAt(0), unixAt(-time.Hour), unixAt(time.Hour)

	testCases := []struct {
		name           string
		r              *types.AccreditationRecord
		barP, barCo    bool
		active, future bool
	}{
		{name: "never validated", r: at(0, 0)},
		{name: "effective from now", r: at(now, 0), active: true},
		{name: "effective, ends later", r: at(past, future), active: true},
		{name: "ends now", r: at(past, now)},
		{name: "starts later, open ended", r: at(future, 0), future: true},
		{name: "starts later, ends after", r: at(future, future+1), future: true},
		{name: "starts later, ends at start", r: at(future, future)},
		{name: "participation barred", r: at(past, 0), barP: true},
		{name: "corporation barred", r: at(past, 0), barCo: true},
		{name: "future, participation barred", r: at(future, 0), barP: true},
		{name: "future, corporation barred", r: at(future, 0), barCo: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f.td.barredP[p] = tc.barP
			f.td.barredCo[10] = tc.barCo
			active, err := f.keeper.IsActive(f.ctx, tc.r, testNow)
			require.NoError(t, err)
			require.Equal(t, tc.active, active)
			future, err := f.keeper.IsFuture(f.ctx, tc.r, testNow)
			require.NoError(t, err)
			require.Equal(t, tc.future, future)
		})
	}
}
