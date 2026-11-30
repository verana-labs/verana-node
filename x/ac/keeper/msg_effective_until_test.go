package keeper_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func (f *msgFixture) setUntil(coID, id uint64, until *time.Time) error {
	_, err := f.ms.SetAccreditationEffectiveUntil(f.ctx, &types.MsgSetAccreditationEffectiveUntil{
		Corporation: corpAddr(coID), Signer: corpAddr(coID), Id: id, EffectiveUntil: until,
	})
	return err
}

func TestSetAccreditationEffectiveUntil_Root(t *testing.T) {
	f := initMsgFixture(t)
	id := f.root(t, nil, nil)

	require.ErrorIs(t, f.setUntil(member, id, at(time.Hour)), types.ErrNotAuthorized)
	require.ErrorIs(t, f.setUntil(controller, id, at(-time.Hour)), types.ErrInvalidWindow)
	require.ErrorIs(t, f.setUntil(controller, id, at(0)), types.ErrInvalidWindow)
	require.NoError(t, f.setUntil(controller, id, at(time.Hour)))

	r, err := f.k.GetAccreditation(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, at(time.Hour).Unix(), r.EffectiveUntil)
	ev := lastEvent(f.ctx, types.EventTypeSetAccreditationEffectiveUntil)
	require.Equal(t, at(time.Hour).Format(time.RFC3339), ev["effective_until"])
	require.Contains(t, ev, "msg")

	// a successor root bounds how far the first can be extended
	f.root(t, at(2*time.Hour), nil)
	require.ErrorIs(t, f.setUntil(controller, id, at(3*time.Hour)), types.ErrOverlap)
	require.NoError(t, f.setUntil(controller, id, at(2*time.Hour)))

	// the end written is the one the sweep acts on
	f.ctx = f.ctx.WithBlockTime(testNow.Add(2 * time.Hour))
	require.NoError(t, f.k.SweepExpired(f.ctx))
	_, err = f.k.GetAccreditation(f.ctx, id)
	require.ErrorIs(t, err, types.ErrAccreditationNotFound)
}

func TestSetAccreditationEffectiveUntil_SelfCreated(t *testing.T) {
	f := initMsgFixture(t)
	current := f.root(t, nil, at(24*time.Hour))
	future := f.root(t, at(24*time.Hour), at(72*time.Hour))
	now, err := f.selfCreate(tdtypes.AccreditationRole_ISSUER, current, 2, nil, at(time.Hour))
	require.NoError(t, err)
	later, err := f.selfCreate(tdtypes.AccreditationRole_ISSUER, future, 2, at(30*time.Hour), at(40*time.Hour))
	require.NoError(t, err)

	f.gf[[2]uint64{ecoID, other}] = true
	require.ErrorIs(t, f.setUntil(other, now, at(2*time.Hour)), types.ErrNotAuthorized)
	// bounded by the root whose window contains it
	require.ErrorIs(t, f.setUntil(member, now, at(25*time.Hour)), types.ErrInvalidWindow)
	require.NoError(t, f.setUntil(member, now, at(24*time.Hour)))
	// an entry starting later is bounded by the future root, not the current one
	require.NoError(t, f.setUntil(member, later, at(72*time.Hour)))
	require.ErrorIs(t, f.setUntil(member, later, at(73*time.Hour)), types.ErrInvalidWindow)
}

func TestSetAccreditationEffectiveUntil_GapBetweenRoots(t *testing.T) {
	f := initMsgFixture(t)
	first := f.root(t, nil, nil)
	id, err := f.selfCreate(tdtypes.AccreditationRole_ISSUER, first, 2, nil, nil)
	require.NoError(t, err)
	require.NoError(t, f.setUntil(controller, first, at(10*time.Hour)))
	f.root(t, at(20*time.Hour), at(30*time.Hour))

	// between the roots the entry is governed by the root that starts next, not a later one
	f.ctx = f.ctx.WithBlockTime(testNow.Add(15 * time.Hour))
	f.root(t, at(30*time.Hour), at(40*time.Hour))
	require.ErrorIs(t, f.setUntil(member, id, at(31*time.Hour)), types.ErrInvalidWindow)
	require.NoError(t, f.setUntil(member, id, at(30*time.Hour)))
}

func TestSetAccreditationEffectiveUntil_Onboarded(t *testing.T) {
	f := initMsgFixture(t)
	// an ECOSYSTEM-mode issuer entry validated by a grantor of corporation member
	f.cs.full[schemaID] = withIssuerMode(f.cs.full[schemaID], cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	grantor, err := f.k.AddAccreditation(f.ctx, validated(2, schemaID, tdtypes.AccreditationRole_ISSUER_GRANTOR, 0))
	require.NoError(t, err)
	issuer := validated(3, schemaID, tdtypes.AccreditationRole_ISSUER, 0)
	issuer.ValidatorAccreditationId = grantor
	issuer.OnboardingExp = at(48 * time.Hour).Unix()
	id, err := f.k.AddAccreditation(f.ctx, issuer)
	require.NoError(t, err)
	f.gf[[2]uint64{ecoID, other}] = true

	require.ErrorIs(t, f.setUntil(other, id, at(time.Hour)), types.ErrNotAuthorized)
	require.ErrorIs(t, f.setUntil(member, id, at(49*time.Hour)), types.ErrInvalidWindow)
	require.NoError(t, f.setUntil(member, id, at(48*time.Hour)))

	// the validator must be active
	f.td.barredCo[member] = true
	require.ErrorIs(t, f.setUntil(member, id, at(47*time.Hour)), types.ErrInvalidValidator)
}

func TestSetAccreditationEffectiveUntil_Refused(t *testing.T) {
	f := initMsgFixture(t)
	root := f.root(t, nil, nil)
	pending := validated(2, schemaID, tdtypes.AccreditationRole_ISSUER, 0)
	pending.EffectiveFrom, pending.OnboardingState, pending.ValidatorAccreditationId = 0, types.OnboardingState_PENDING, root
	id, err := f.k.AddAccreditation(f.ctx, pending)
	require.NoError(t, err)

	require.ErrorIs(t, f.setUntil(member, id, at(time.Hour)), types.ErrNotValidated)
	require.ErrorIs(t, f.setUntil(member, 99, at(time.Hour)), types.ErrAccreditationNotFound)
	// GF-CHECK-3 and BAR-CHECK-1 apply to a party other than the controller
	require.Error(t, f.setUntil(other, root, at(time.Hour)))
	f.td.ecosystemBars[[2]uint64{ecoID, member}] = true
	require.ErrorIs(t, f.setUntil(member, id, at(time.Hour)), tdtypes.ErrEcosystemBarred)
}

func TestSetAccreditationEffectiveUntil_SiblingOverlap(t *testing.T) {
	f := initMsgFixture(t)
	root := f.root(t, nil, nil)
	first, err := f.selfCreate(tdtypes.AccreditationRole_ISSUER, root, 2, nil, at(time.Hour))
	require.NoError(t, err)
	_, err = f.selfCreate(tdtypes.AccreditationRole_ISSUER, root, 2, at(2*time.Hour), nil)
	require.NoError(t, err)

	require.ErrorIs(t, f.setUntil(member, first, at(3*time.Hour)), types.ErrOverlap)
	require.NoError(t, f.setUntil(member, first, at(2*time.Hour)))
}

func TestSetAccreditationEffectiveUntil_SiblingFilters(t *testing.T) {
	f := initMsgFixture(t)
	f.cs.full[schemaID] = withIssuerMode(f.cs.full[schemaID], cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	g1, err := f.k.AddAccreditation(f.ctx, validated(2, schemaID, tdtypes.AccreditationRole_ISSUER_GRANTOR, 0))
	require.NoError(t, err)
	g2, err := f.k.AddAccreditation(f.ctx, validated(4, schemaID, tdtypes.AccreditationRole_ISSUER_GRANTOR, 0))
	require.NoError(t, err)
	issuer := validated(3, schemaID, tdtypes.AccreditationRole_ISSUER, at(time.Hour).Unix())
	issuer.ValidatorAccreditationId = g1
	id, err := f.k.AddAccreditation(f.ctx, issuer)
	require.NoError(t, err)
	// a validated sibling under another validator
	sibling := validated(3, schemaID, tdtypes.AccreditationRole_ISSUER, 0)
	sibling.ValidatorAccreditationId, sibling.EffectiveFrom = g2, at(2*time.Hour).Unix()
	_, err = f.k.AddAccreditation(f.ctx, sibling)
	require.NoError(t, err)
	// a never-validated sibling under the same validator
	pending := validated(3, schemaID, tdtypes.AccreditationRole_ISSUER, 0)
	pending.ValidatorAccreditationId, pending.EffectiveFrom, pending.OnboardingState = g1, 0, types.OnboardingState_PENDING
	_, err = f.k.AddAccreditation(f.ctx, pending)
	require.NoError(t, err)

	require.NoError(t, f.setUntil(member, id, at(3*time.Hour)))
}

func withIssuerMode(cs cstypes.CredentialSchema, m cstypes.IssuerOnboardingMode) cstypes.CredentialSchema {
	cs.IssuerOnboardingMode = m
	return cs
}
