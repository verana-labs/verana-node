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

func TestSelfCreateAccreditation(t *testing.T) {
	f := initMsgFixture(t)
	root := f.root(t, nil, at(24*time.Hour))
	res, err := f.ms.SelfCreateAccreditation(f.ctx, &types.MsgSelfCreateAccreditation{
		Corporation: corpAddr(member), Signer: corpAddr(member), Role: tdtypes.AccreditationRole_ISSUER,
		ValidatorAccreditationId: root, VsId: 2, EffectiveUntil: at(12 * time.Hour), VerificationFees: 7, ValidationFees: 8,
	})
	require.NoError(t, err)

	r, err := f.k.GetStoredAccreditation(f.ctx, res.Id)
	require.NoError(t, err)
	require.Equal(t, types.AccreditationRecord{
		SchemaId: schemaID, Role: tdtypes.AccreditationRole_ISSUER, VsId: 2, ValidatorAccreditationId: root,
		Created: testNow.Unix(), EffectiveFrom: testNow.Unix(), EffectiveUntil: at(12 * time.Hour).Unix(),
		VerificationFees: 7, ValidationFees: 8,
		OnboardingState: types.OnboardingState_VALIDATED, OnboardingLastStateChange: testNow.Unix(),
	}, r)
	require.Equal(t, []uint64{root}, f.cs.roots[schemaID])
	ev := lastEvent(f.ctx, types.EventTypeSelfCreateAccreditation)
	require.Equal(t, "1", ev[types.AttributeKeyValidatorAccreditationID])
	require.Equal(t, "ISSUER", ev["role"])
	require.Contains(t, ev, "effective_from")

	// a VERIFIER under a CREDENTIAL schema, on the delegate path
	f.allow(member, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION)
	_, err = f.ms.SelfCreateAccreditation(f.ctx, &types.MsgSelfCreateAccreditation{
		Corporation: corpAddr(member), Signer: delegateFor, Role: tdtypes.AccreditationRole_VERIFIER,
		ValidatorAccreditationId: root, VsId: 2, EffectiveUntil: at(time.Hour),
	})
	require.NoError(t, err)
	require.NotContains(t, lastEvent(f.ctx, types.EventTypeSelfCreateAccreditation), "msg")
}

func TestSelfCreateAccreditation_UnderFutureRoot(t *testing.T) {
	f := initMsgFixture(t)
	future := f.root(t, at(24*time.Hour), nil)
	_, err := f.selfCreate(tdtypes.AccreditationRole_ISSUER, future, 2, nil, nil)
	require.ErrorIs(t, err, types.ErrInvalidWindow)
	_, err = f.selfCreate(tdtypes.AccreditationRole_ISSUER, future, 2, at(24*time.Hour), nil)
	require.NoError(t, err)
}

func TestSelfCreateAccreditation_Refused(t *testing.T) {
	tests := []struct {
		name      string
		setup     func(f *msgFixture, root uint64)
		role      tdtypes.AccreditationRole
		validator func(root uint64) uint64
		vsID      uint64
		from      *time.Time
		until     *time.Time
		err       error
	}{
		{name: "unknown validator", validator: func(uint64) uint64 { return 99 }, err: types.ErrAccreditationNotFound},
		{name: "governance framework not accepted", setup: func(f *msgFixture, _ uint64) { delete(f.gf, [2]uint64{ecoID, member}) }, err: gftypes.ErrGFNotAccepted},
		{name: "ecosystem bar", setup: func(f *msgFixture, _ uint64) { f.td.ecosystemBars[[2]uint64{ecoID, member}] = true }, err: tdtypes.ErrEcosystemBarred},
		// a validator whose window has ended no longer exists, even before the sweep deletes it
		{name: "validator awaiting the expiry sweep", setup: func(f *msgFixture, _ uint64) { f.ctx = f.ctx.WithBlockTime(testNow.Add(25 * time.Hour)) }, err: types.ErrAccreditationNotFound},
		{name: "validator neither active nor future", setup: func(f *msgFixture, _ uint64) {
			f.td.barredP[tdtypes.Participation{VsId: 1, SchemaId: schemaID, Role: tdtypes.AccreditationRole_ECOSYSTEM}] = true
		}, err: types.ErrInvalidValidator},
		{name: "service of another corporation", vsID: 3, err: types.ErrServiceNotOwned},
		{name: "starts before the validator", from: at(-time.Hour), err: types.ErrInvalidWindow},
		{name: "no end under an expiring root", until: nil, err: types.ErrInvalidWindow},
		{name: "ends after the root", until: at(25 * time.Hour), err: types.ErrInvalidWindow},
		{name: "issuance not open", setup: func(f *msgFixture, _ uint64) {
			f.cs.full[schemaID] = withIssuerMode(f.cs.full[schemaID], cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
		}, err: types.ErrSelfCreationNotAllowed},
		// a barred participation also bars its corporation in the ecosystem (BAR-CHECK-2)
		{name: "barred participation", setup: func(f *msgFixture, _ uint64) {
			f.td.barredP[tdtypes.Participation{VsId: 2, SchemaId: schemaID, Role: tdtypes.AccreditationRole_ISSUER}] = true
			f.td.ecosystemBars[[2]uint64{ecoID, member}] = true
		}, err: tdtypes.ErrEcosystemBarred},
		{name: "barred corporation", setup: func(f *msgFixture, _ uint64) { f.td.barredCo[member] = true }, err: types.ErrBarred},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := initMsgFixture(t)
			root := f.root(t, nil, at(24*time.Hour))
			if tc.setup != nil {
				tc.setup(f, root)
			}
			role := tc.role
			if role == tdtypes.AccreditationRole_UNSPECIFIED {
				role = tdtypes.AccreditationRole_ISSUER
			}
			validator := root
			if tc.validator != nil {
				validator = tc.validator(root)
			}
			vsID := tc.vsID
			if vsID == 0 {
				vsID = 2
			}
			until := tc.until
			if tc.name != "no end under an expiring root" && until == nil {
				until = at(time.Hour)
			}
			_, err := f.selfCreate(role, validator, vsID, tc.from, until)
			require.Error(t, err)
			require.ErrorIs(t, err, tc.err)
		})
	}
}

func TestSelfCreateAccreditation_StartsAtValidatorEnd(t *testing.T) {
	f := initMsgFixture(t)
	root := f.root(t, nil, at(24*time.Hour))
	_, err := f.selfCreate(tdtypes.AccreditationRole_ISSUER, root, 2, at(24*time.Hour), at(25*time.Hour))
	require.ErrorIs(t, err, types.ErrInvalidWindow)
	require.ErrorContains(t, err, "effective_from must fall in the validator's window")
}

func TestSelfCreateAccreditation_ValidatorNotRoot(t *testing.T) {
	f := initMsgFixture(t)
	root := f.root(t, nil, nil)
	issuer, err := f.selfCreate(tdtypes.AccreditationRole_ISSUER, root, 2, nil, nil)
	require.NoError(t, err)
	_, err = f.selfCreate(tdtypes.AccreditationRole_VERIFIER, issuer, 4, nil, nil)
	require.ErrorIs(t, err, types.ErrInvalidValidator)
}

func TestSelfCreateAccreditation_Bounds(t *testing.T) {
	f := initMsgFixture(t)
	root := f.root(t, nil, nil)
	_, err := f.selfCreate(tdtypes.AccreditationRole_ISSUER, root, 2, nil, at(time.Hour))
	require.NoError(t, err)

	_, err = f.selfCreate(tdtypes.AccreditationRole_ISSUER, root, 2, at(30*time.Minute), at(2*time.Hour))
	require.ErrorIs(t, err, types.ErrOverlap)
	_, err = f.selfCreate(tdtypes.AccreditationRole_ISSUER, root, 2, at(time.Hour), at(2*time.Hour))
	require.NoError(t, err)
	// a current entry and one successor under one validator
	_, err = f.selfCreate(tdtypes.AccreditationRole_ISSUER, root, 2, at(2*time.Hour), at(3*time.Hour))
	require.ErrorIs(t, err, types.ErrTooManyEntries)

	// an expired entry awaiting the sweep does not count
	f.ctx = f.ctx.WithBlockTime(testNow.Add(time.Hour))
	_, err = f.selfCreate(tdtypes.AccreditationRole_ISSUER, root, 2, at(2*time.Hour), at(3*time.Hour))
	require.NoError(t, err)
}

func TestSelfCreateAccreditation_BoundIsPerValidator(t *testing.T) {
	f := initMsgFixture(t)
	a := f.root(t, nil, at(time.Hour))
	b := f.root(t, at(time.Hour), nil)
	_, err := f.selfCreate(tdtypes.AccreditationRole_ISSUER, a, 2, nil, at(time.Hour))
	require.NoError(t, err)
	_, err = f.selfCreate(tdtypes.AccreditationRole_ISSUER, b, 2, at(time.Hour), at(2*time.Hour))
	require.NoError(t, err)
	// the entry under a does not count against b
	_, err = f.selfCreate(tdtypes.AccreditationRole_ISSUER, b, 2, at(2*time.Hour), at(3*time.Hour))
	require.NoError(t, err)
}

func TestSelfCreateAccreditation_MaxEntriesPerParticipation(t *testing.T) {
	f := initMsgFixture(t)
	params := types.DefaultParams()
	params.AccreditationMaxEntriesPerParticipation = 2
	require.NoError(t, f.k.Params.Set(f.ctx, params))
	a := f.root(t, nil, at(time.Hour))
	b := f.root(t, at(time.Hour), nil)
	_, err := f.selfCreate(tdtypes.AccreditationRole_ISSUER, a, 2, nil, at(time.Hour))
	require.NoError(t, err)
	_, err = f.selfCreate(tdtypes.AccreditationRole_ISSUER, b, 2, at(time.Hour), at(2*time.Hour))
	require.NoError(t, err)
	_, err = f.selfCreate(tdtypes.AccreditationRole_ISSUER, b, 2, at(2*time.Hour), at(3*time.Hour))
	require.ErrorIs(t, err, types.ErrTooManyEntries)
}

// The controller is exempt from BAR-CHECK-1, so its barred participation is
// refused by the mode checks.
func TestSelfCreateAccreditation_ControllerBarredParticipation(t *testing.T) {
	f := initMsgFixture(t)
	root := f.root(t, nil, nil)
	f.td.barredP[tdtypes.Participation{VsId: 1, SchemaId: schemaID, Role: tdtypes.AccreditationRole_ISSUER}] = true
	f.td.ecosystemBars[[2]uint64{ecoID, controller}] = true
	_, err := f.ms.SelfCreateAccreditation(f.ctx, &types.MsgSelfCreateAccreditation{
		Corporation: corpAddr(controller), Signer: corpAddr(controller), Role: tdtypes.AccreditationRole_ISSUER,
		ValidatorAccreditationId: root, VsId: 1,
	})
	require.ErrorIs(t, err, types.ErrBarred)
}
