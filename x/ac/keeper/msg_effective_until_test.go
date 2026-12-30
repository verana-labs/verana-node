package keeper_test

import (
	"errors"
	"testing"
	"time"

	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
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

	r, err := f.k.GetStoredAccreditation(f.ctx, id)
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
	_, err = f.k.GetStoredAccreditation(f.ctx, id)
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

	// the owner of an onboarded entry does not adjust it
	err = f.setUntil(other, id, at(time.Hour))
	require.ErrorIs(t, err, types.ErrNotAuthorized)
	require.ErrorContains(t, err, "corporation 30 is not the corporation of validator accreditation 1")
	require.ErrorIs(t, f.setUntil(member, id, at(49*time.Hour)), types.ErrInvalidWindow)
	require.NoError(t, f.setUntil(member, id, at(48*time.Hour)))

	// the validator's corporation is subject to GF-CHECK-3 and BAR-CHECK-1
	delete(f.gf, [2]uint64{ecoID, member})
	require.ErrorIs(t, f.setUntil(member, id, at(47*time.Hour)), gftypes.ErrGFNotAccepted)
	f.gf[[2]uint64{ecoID, member}] = true
	f.td.ecosystemBars[[2]uint64{ecoID, member}] = true
	require.ErrorIs(t, f.setUntil(member, id, at(47*time.Hour)), tdtypes.ErrEcosystemBarred)
	delete(f.td.ecosystemBars, [2]uint64{ecoID, member})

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
	require.ErrorIs(t, f.setUntil(other, root, at(time.Hour)), gftypes.ErrGFNotAccepted)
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

// A due root is absent before any other check, so it cannot be revived next to
// a root created while it no longer counted.
func TestSetAccreditationEffectiveUntil_DueRootStaysExpired(t *testing.T) {
	f := initMsgFixture(t)
	first := f.root(t, nil, at(10*time.Hour))
	second := f.root(t, at(15*time.Hour), at(20*time.Hour))
	f.ctx = f.ctx.WithBlockTime(testNow.Add(10 * time.Hour))
	third := f.root(t, at(20*time.Hour), at(30*time.Hour))

	require.ErrorIs(t, f.setUntil(controller, first, at(15*time.Hour)), types.ErrAccreditationNotFound)
	require.ErrorIs(t, f.setUntil(controller, first, at(-time.Hour)), types.ErrAccreditationNotFound)
	require.NoError(t, f.k.SweepExpired(f.ctx))
	require.Equal(t, []uint64{second, third}, f.cs.roots[schemaID])
}

func TestSetAccreditationEffectiveUntil_OnboardedUnderADueValidator(t *testing.T) {
	f := initMsgFixture(t)
	f.cs.full[schemaID] = withIssuerMode(f.cs.full[schemaID], cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	grantor, err := f.k.AddAccreditation(f.ctx, validated(2, schemaID, tdtypes.AccreditationRole_ISSUER_GRANTOR, at(time.Hour).Unix()))
	require.NoError(t, err)
	issuer := validated(3, schemaID, tdtypes.AccreditationRole_ISSUER, 0)
	issuer.ValidatorAccreditationId = grantor
	id, err := f.k.AddAccreditation(f.ctx, issuer)
	require.NoError(t, err)

	f.ctx = f.ctx.WithBlockTime(testNow.Add(time.Hour))
	require.ErrorIs(t, f.setUntil(member, id, at(2*time.Hour)), types.ErrAccreditationNotFound)
}

// A sibling awaiting the expiry sweep is skipped by its window, not refused as absent.
func TestSetAccreditationEffectiveUntil_SiblingAwaitingTheSweep(t *testing.T) {
	f := initMsgFixture(t)
	root := f.root(t, nil, nil)
	_, err := f.selfCreate(tdtypes.AccreditationRole_ISSUER, root, 2, nil, at(time.Hour))
	require.NoError(t, err)
	next, err := f.selfCreate(tdtypes.AccreditationRole_ISSUER, root, 2, at(time.Hour), at(2*time.Hour))
	require.NoError(t, err)

	f.ctx = f.ctx.WithBlockTime(testNow.Add(time.Hour))
	require.NoError(t, f.setUntil(member, next, at(3*time.Hour)))
}

func TestSetAccreditationEffectiveUntil_DelegatePath(t *testing.T) {
	f := initMsgFixture(t)
	id := f.root(t, nil, nil)
	msg := &types.MsgSetAccreditationEffectiveUntil{Corporation: corpAddr(controller), Signer: delegateFor, Id: id, EffectiveUntil: at(time.Hour)}
	_, err := f.ms.SetAccreditationEffectiveUntil(f.ctx, msg)
	require.ErrorIs(t, err, detypes.ErrAuthzNotFound)
	require.Equal(t, detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL, f.de.last)

	f.allow(controller, detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL)
	_, err = f.ms.SetAccreditationEffectiveUntil(f.ctx, msg)
	require.NoError(t, err)
	require.NotContains(t, lastEvent(f.ctx, types.EventTypeSetAccreditationEffectiveUntil), "msg")
}

// An end already past closes the window before acts made under it; the window of
// a pending renewal that has ended is not reopened, the applicant withdraws it.
func TestSetAccreditationEffectiveUntil_NotInThePast(t *testing.T) {
	f := initMsgFixture(t)
	root := f.root(t, nil, nil)
	f.ctx = f.ctx.WithBlockTime(testNow.Add(3 * time.Hour))

	err := f.setUntil(controller, root, at(2*time.Hour))
	require.ErrorIs(t, err, types.ErrInvalidWindow)
	require.ErrorContains(t, err, "later than now")
	require.NoError(t, f.setUntil(controller, root, at(4*time.Hour)))
}

func TestSetAccreditationEffectiveUntil_PendingRenewalWhoseWindowEnded(t *testing.T) {
	f := initMsgFixture(t)
	f.cs.full[schemaID] = withIssuerMode(f.cs.full[schemaID], cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	grantor, err := f.k.AddAccreditation(f.ctx, validated(2, schemaID, tdtypes.AccreditationRole_ISSUER_GRANTOR, 0))
	require.NoError(t, err)
	renewal := validated(3, schemaID, tdtypes.AccreditationRole_ISSUER, at(time.Hour).Unix())
	renewal.ValidatorAccreditationId, renewal.OnboardingState = grantor, types.OnboardingState_PENDING
	id, err := f.k.AddAccreditation(f.ctx, renewal)
	require.NoError(t, err)

	// while its window is open it can still be adjusted
	require.NoError(t, f.setUntil(member, id, at(2*time.Hour)))
	f.ctx = f.ctx.WithBlockTime(testNow.Add(3 * time.Hour))
	err = f.setUntil(member, id, at(4*time.Hour))
	require.ErrorIs(t, err, types.ErrInvalidWindow)
	require.ErrorContains(t, err, "not reopened")
}

func TestHandlersRunValidateBasic(t *testing.T) {
	f := initMsgFixture(t)
	id := f.root(t, nil, nil)
	co := corpAddr(controller)
	for name, call := range map[string]func() error{
		"set effective until": func() error {
			_, err := f.ms.SetAccreditationEffectiveUntil(f.ctx, &types.MsgSetAccreditationEffectiveUntil{Corporation: co, Signer: co, Id: id})
			return err
		},
		"create root": func() error {
			_, err := f.ms.CreateRootAccreditation(f.ctx, &types.MsgCreateRootAccreditation{Corporation: co, Signer: co})
			return err
		},
		"self create": func() error {
			_, err := f.ms.SelfCreateAccreditation(f.ctx, &types.MsgSelfCreateAccreditation{Corporation: co, Signer: co, Role: tdtypes.AccreditationRole_ISSUER})
			return err
		},
		"revoke": func() error {
			_, err := f.ms.RevokeAccreditation(f.ctx, &types.MsgRevokeAccreditation{Corporation: co, Signer: co})
			return err
		},
		"set exclusion": func() error {
			_, err := f.ms.SetParticipationExclusion(f.ctx, &types.MsgSetParticipationExclusion{Corporation: co, Signer: co})
			return err
		},
		"slash": func() error {
			_, err := f.ms.SlashParticipationTrustDeposit(f.ctx, &types.MsgSlashParticipationTrustDeposit{Corporation: co, Signer: co, VsId: 1, SchemaId: 5, Role: tdtypes.AccreditationRole_ISSUER})
			return err
		},
		"trigger resolver": func() error {
			_, err := f.ms.TriggerResolver(f.ctx, &types.MsgTriggerResolver{Corporation: co, Signer: co})
			return err
		},
	} {
		var err error
		require.NotPanics(t, func() { err = call() }, name)
		require.True(t, errors.Is(err, sdkerrors.ErrInvalidRequest) || errors.Is(err, sdkerrors.ErrInvalidAddress) || errors.Is(err, types.ErrInvalidSlash), "%s: %v", name, err)
	}
}
