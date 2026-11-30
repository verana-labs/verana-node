package keeper_test

import (
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func (f *msgFixture) revoke(coID, id uint64) error {
	_, err := f.ms.RevokeAccreditation(f.ctx, &types.MsgRevokeAccreditation{Corporation: corpAddr(coID), Signer: corpAddr(coID), Id: id})
	return err
}

func TestRevokeAccreditation_ByOwner(t *testing.T) {
	f := initMsgFixture(t)
	root := f.root(t, nil, nil)
	id, err := f.selfCreate(tdtypes.AccreditationRole_ISSUER, root, 2, nil, nil)
	require.NoError(t, err)

	// the owner leaves whatever its acceptance or bar
	delete(f.gf, [2]uint64{ecoID, member})
	f.td.ecosystemBars[[2]uint64{ecoID, member}] = true
	require.NoError(t, f.revoke(member, id))

	_, err = f.k.GetAccreditation(f.ctx, id)
	require.ErrorIs(t, err, types.ErrAccreditationNotFound)
	require.NotContains(t, f.td.ids, tdtypes.Participation{VsId: 2, SchemaId: schemaID, Role: tdtypes.AccreditationRole_ISSUER})
	ev := lastEvent(f.ctx, types.EventTypeRevokeAccreditation)
	require.Equal(t, "ISSUER", ev["role"])
	require.Equal(t, "2", ev["vs_id"])
	require.NotContains(t, ev, types.AttributeKeyOnboardingFees)
	require.Contains(t, ev, "msg")
}

func TestRevokeAccreditation_RootByController(t *testing.T) {
	f := initMsgFixture(t)
	root := f.root(t, nil, nil)
	require.NoError(t, f.revoke(controller, root))
	require.Empty(t, f.cs.roots[schemaID])
}

func TestRevokeAccreditation_ByAncestor(t *testing.T) {
	f := initMsgFixture(t)
	f.cs.full[schemaID] = withIssuerMode(f.cs.full[schemaID], cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	grantor, err := f.k.AddAccreditation(f.ctx, validated(2, schemaID, tdtypes.AccreditationRole_ISSUER_GRANTOR, 0))
	require.NoError(t, err)
	issuer := validated(3, schemaID, tdtypes.AccreditationRole_ISSUER, 0)
	issuer.ValidatorAccreditationId = grantor
	id, err := f.k.AddAccreditation(f.ctx, issuer)
	require.NoError(t, err)

	// an inactive validator is no ancestor
	f.td.barredCo[member] = true
	require.ErrorIs(t, f.revoke(member, id), types.ErrNotAuthorized)
	f.td.barredCo[member] = false
	require.NoError(t, f.revoke(member, id))
}

func TestRevokeAccreditation_DeletedValidatorEndsTheWalk(t *testing.T) {
	f := initMsgFixture(t)
	f.cs.full[schemaID] = withIssuerMode(f.cs.full[schemaID], cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	grantor, err := f.k.AddAccreditation(f.ctx, validated(2, schemaID, tdtypes.AccreditationRole_ISSUER_GRANTOR, 0))
	require.NoError(t, err)
	issuer := validated(3, schemaID, tdtypes.AccreditationRole_ISSUER, 0)
	issuer.ValidatorAccreditationId = grantor
	id, err := f.k.AddAccreditation(f.ctx, issuer)
	require.NoError(t, err)
	_, err = f.k.DeleteAccreditation(f.ctx, grantor)
	require.NoError(t, err)

	require.ErrorIs(t, f.revoke(member, id), types.ErrNotAuthorized)
	// the controller needs no ancestor
	require.NoError(t, f.revoke(controller, id))
}

func TestRevokeAccreditation_Refused(t *testing.T) {
	f := initMsgFixture(t)
	root := f.root(t, nil, nil)
	id, err := f.selfCreate(tdtypes.AccreditationRole_ISSUER, root, 2, nil, nil)
	require.NoError(t, err)

	// a stranger must first pass GF-CHECK-3
	require.Error(t, f.revoke(other, id))
	f.gf[[2]uint64{ecoID, other}] = true
	require.ErrorIs(t, f.revoke(other, id), types.ErrNotAuthorized)

	initial := validated(4, schemaID, tdtypes.AccreditationRole_ISSUER, 0)
	initial.EffectiveFrom, initial.OnboardingState, initial.ValidatorAccreditationId = 0, types.OnboardingState_PENDING, root
	pid, err := f.k.AddAccreditation(f.ctx, initial)
	require.NoError(t, err)
	require.ErrorIs(t, f.revoke(member, pid), types.ErrNotValidated)
}

func TestRevokeAccreditation_RefundsPendingRenewal(t *testing.T) {
	f := initMsgFixture(t)
	root := f.root(t, nil, nil)
	funder := sdk.AccAddress("funder______________")
	r := validated(2, schemaID, tdtypes.AccreditationRole_ISSUER, 0)
	r.ValidatorAccreditationId, r.OnboardingState = root, types.OnboardingState_PENDING
	r.OnboardingFees, r.OnboardingDeposit, r.OnboardingFundingAccount = 30, 40, funder
	id, err := f.k.AddAccreditation(f.ctx, r)
	require.NoError(t, err)

	require.NoError(t, f.revoke(member, id))
	require.Equal(t, []sendCall{{to: funder, amt: sdk.NewCoins(sdk.NewInt64Coin("uatom", 30), sdk.NewInt64Coin(tdtypes.BondDenom, 40))}}, f.bank.sent)
	ev := lastEvent(f.ctx, types.EventTypeRevokeAccreditation)
	require.Equal(t, "30uatom", ev[types.AttributeKeyOnboardingFees])
	require.Equal(t, sdk.NewInt64Coin(tdtypes.BondDenom, 40).String(), ev[types.AttributeKeyOnboardingDeposit])

	_, err = f.k.GetAccreditation(f.ctx, id)
	require.ErrorIs(t, err, types.ErrAccreditationNotFound)
}
