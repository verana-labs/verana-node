package app

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dikeeper "github.com/verana-labs/verana-node/x/di/keeper"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vskeeper "github.com/verana-labs/verana-node/x/vs/keeper"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// Store and Revoke Digest through the wired keepers: the delegate and VS account
// paths of x/de, the authority set read from x/ac and x/td, and the ecosystem
// controller read from x/cs and x/ec.
func TestDigest_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 1, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	corp := e.corp.String()
	resp, err := vskeeper.NewMsgServerImpl(a.VsKeeper).RegisterVerifiableService(ctx,
		&vstypes.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: "did:web:digest.example"})
	require.NoError(t, err)
	vsID := resp.Id
	ms := dikeeper.NewMsgServerImpl(a.DiKeeper)
	d1, d2 := bytes.Repeat([]byte{1}, 48), bytes.Repeat([]byte{2}, 48)
	d3, d4 := bytes.Repeat([]byte{3}, 64), bytes.Repeat([]byte{4}, 64)

	// Delegate path: AUTHZ-CHECK-1 refuses, then accepts.
	delegate := e.execAddr()
	store := &ditypes.MsgStoreDigest{Corporation: corp, Signer: delegate.String(), Digest: d1, VsId: vsID}
	_, err = ms.StoreDigest(ctx, store)
	require.ErrorIs(t, err, detypes.ErrAuthzNotFound)
	require.NoError(t, a.DeKeeper.DelegateAuthorizations.Set(ctx, collections.Join(uint64(4), delegate), detypes.DelegateAuthorization{
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST},
	}))
	_, err = ms.StoreDigest(ctx, store)
	require.NoError(t, err)

	// VS account path through AUTHZ-CHECK-3 on the entry's configuration, upper-case signer.
	rec, err := a.VsKeeper.VerifiableServices.Get(ctx, vsID)
	require.NoError(t, err)
	rec.VsAccount = e.opAddr()
	rec.MsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	require.NoError(t, a.VsKeeper.VerifiableServices.Set(ctx, vsID, rec))
	_, err = ms.StoreDigest(ctx, &ditypes.MsgStoreDigest{Corporation: corp, Signer: strings.ToUpper(e.opAddr().String()), Digest: d2, VsId: vsID})
	require.NoError(t, err)
	_, err = ms.RevokeDigest(ctx, &ditypes.MsgRevokeDigest{Corporation: corp, Signer: e.opAddr().String(), Digest: d2})
	require.ErrorIs(t, err, detypes.ErrAuthzMsgTypeNotFound)
	_, err = ms.RevokeDigest(ctx, &ditypes.MsgRevokeDigest{Corporation: corp, Signer: delegate.String(), Digest: d2})
	require.NoError(t, err)

	// A credential digest of schema 11, issued under an entry validated by corporation 9's grantor.
	other := e.other.String()
	require.NoError(t, a.CoKeeper.SetCorporation(ctx, cotypes.Corporation{Id: 9, PolicyAddress: other, AcceptedNgfVersion: 1}))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, sdk.MustAccAddressFromBech32(other), 9))
	otherVS, err := a.VsKeeper.RegisterForCorporation(ctx, vstypes.CorporationView{Id: 9, PolicyAddress: other}, e.other, "did:web:grantor.example", "", math.ZeroInt())
	require.NoError(t, err)
	from := e.now.Add(-time.Hour).Unix()
	grantor, err := a.AcKeeper.AddAccreditation(ctx, actypes.AccreditationRecord{
		SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER_GRANTOR, VsId: otherVS, EffectiveFrom: from,
		EffectiveUntil: e.now.Add(time.Minute).Unix(), OnboardingState: actypes.OnboardingState_VALIDATED,
	})
	require.NoError(t, err)
	_, err = a.AcKeeper.AddAccreditation(ctx, actypes.AccreditationRecord{
		SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER, VsId: vsID, EffectiveFrom: from,
		ValidatorAccreditationId: grantor, OnboardingState: actypes.OnboardingState_VALIDATED,
	})
	require.NoError(t, err)
	require.NoError(t, a.DiKeeper.StoreCredentialDigest(ctx, d3, vsID, 11, e.now.Add(time.Hour)))
	require.NoError(t, a.DiKeeper.StoreCredentialDigest(ctx, d4, vsID, 11, e.now.Add(time.Hour)))

	// Schema 11 belongs to ecosystem 5, whose identifier entry corporation 7 owns.
	eco := sdk.AccAddress([]byte("eco_controller______")).String()
	require.NoError(t, a.CoKeeper.SetCorporation(ctx, cotypes.Corporation{Id: 7, PolicyAddress: eco, AcceptedNgfVersion: 1}))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, sdk.MustAccAddressFromBech32(eco), 7))
	ecoVS, err := a.VsKeeper.RegisterForCorporation(ctx, vstypes.CorporationView{Id: 7, PolicyAddress: eco}, e.other, "did:web:eco.example", "", math.ZeroInt())
	require.NoError(t, err)
	require.NoError(t, a.EcosystemKeeper.Ecosystem.Set(ctx, 5, ectypes.EcosystemRecord{VsId: ecoVS, Created: e.now.Unix(), Language: "en", ActiveVersion: 1}))
	require.NoError(t, a.CredentialschemaKeeper.CredentialSchema.Set(ctx, 11, cstypes.CredentialSchemaRecord{EcosystemId: 5}))

	// Once the grantor's entry has ended it confers nothing, and the walk stops there even before the sweep;
	// while active, its corporation revokes.
	ended := e.now.Add(time.Minute)
	_, found, err := acAsDIAccreditationKeeper{k: a.AcKeeper}.AccreditationContext(ctx.WithBlockTime(ended), grantor, ended)
	require.NoError(t, err)
	require.False(t, found)
	revoke := &ditypes.MsgRevokeDigest{Corporation: other, Signer: other, Digest: d3}
	_, err = ms.RevokeDigest(ctx.WithBlockTime(e.now.Add(time.Minute)), revoke)
	require.ErrorIs(t, err, ditypes.ErrRevokeNotAuthorized)

	// A barred grantor confers nothing either.
	grantorP := tdtypes.Participation{VsId: otherVS, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER_GRANTOR}
	clean, err := a.TrustdepositKeeper.ParticipationTrustDeposit.Get(ctx, grantorP.Key())
	require.NoError(t, err)
	barred := clean
	barred.UnrepaidSlash, barred.UnrepaidFiat, barred.SlashCount = math.LegacyNewDec(1), math.LegacyNewDec(1), 1
	require.NoError(t, a.TrustdepositKeeper.ParticipationTrustDeposit.Set(ctx, grantorP.Key(), barred))
	_, err = ms.RevokeDigest(ctx, revoke)
	require.ErrorIs(t, err, ditypes.ErrRevokeNotAuthorized)
	require.NoError(t, a.TrustdepositKeeper.ParticipationTrustDeposit.Set(ctx, grantorP.Key(), clean))

	// An issuer entry with no effective_from does not lead to its active grantor.
	pending := sdk.AccAddress([]byte("pending_grantor_____")).String()
	require.NoError(t, a.CoKeeper.SetCorporation(ctx, cotypes.Corporation{Id: 8, PolicyAddress: pending, AcceptedNgfVersion: 1}))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, sdk.MustAccAddressFromBech32(pending), 8))
	pendingVS, err := a.VsKeeper.RegisterForCorporation(ctx, vstypes.CorporationView{Id: 8, PolicyAddress: pending}, e.other, "did:web:pending.example", "", math.ZeroInt())
	require.NoError(t, err)
	pendingGrantor, err := a.AcKeeper.AddAccreditation(ctx, actypes.AccreditationRecord{
		SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER_GRANTOR, VsId: pendingVS, EffectiveFrom: from,
		OnboardingState: actypes.OnboardingState_VALIDATED,
	})
	require.NoError(t, err)
	_, err = a.AcKeeper.AddAccreditation(ctx, actypes.AccreditationRecord{
		SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER, VsId: vsID,
		ValidatorAccreditationId: pendingGrantor, OnboardingState: actypes.OnboardingState_PENDING,
	})
	require.NoError(t, err)
	_, err = ms.RevokeDigest(ctx, &ditypes.MsgRevokeDigest{Corporation: pending, Signer: pending, Digest: d3})
	require.ErrorIs(t, err, ditypes.ErrRevokeNotAuthorized)

	_, err = ms.RevokeDigest(ctx, revoke)
	require.NoError(t, err)
	got, err := a.DiKeeper.Digests.Get(ctx, d3)
	require.NoError(t, err)
	require.Equal(t, e.now.Unix(), got.Revoked)

	// The ecosystem controller revokes whatever the state of the tree.
	_, err = ms.RevokeDigest(ctx.WithBlockTime(e.now.Add(time.Minute)), &ditypes.MsgRevokeDigest{Corporation: eco, Signer: eco, Digest: d4})
	require.NoError(t, err)
}

// Store Digest delivered in transactions: the VS account paid by the
// corporation's fee grant, and a ValidateBasic refusal with its code.
func TestDigest_Tx(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	rec := vstypes.VerifiableServiceRecord{
		CorporationId: 4, Vid: "did:web:tx.example", VsAccount: e.execAddr(),
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, Created: e.now.Unix(),
	}
	require.NoError(t, a.VsKeeper.VerifiableServices.Set(e.nextBlockCtx(), 50, rec))
	e.finalize(t)
	d := bytes.Repeat([]byte{5}, 48)
	storeWith := func(vsID uint64, d []byte, expires *time.Time) []byte {
		return e.signedTx(t, e.exec, e.corp, &ditypes.MsgStoreDigest{Corporation: e.corp.String(), Signer: e.execAddr().String(), VsId: vsID, Digest: d, Expires: expires})
	}
	store := func(vsID uint64) []byte { return storeWith(vsID, d, nil) }

	// AUTHZ-CHECK-4: the corporation pays for its VS account only under a fee_spend_limit.
	res := e.finalize(t, store(50))
	require.Equal(t, detypes.ErrVSAccountFeeGrantNotEnabled.Codespace(), res[0].Codespace, res[0].Log)
	require.Equal(t, detypes.ErrVSAccountFeeGrantNotEnabled.ABCICode(), res[0].Code)
	rec.FeeSpendLimit = sdk.NewCoins(sdk.NewInt64Coin("uvna", 1_000_000))
	require.NoError(t, a.VsKeeper.VerifiableServices.Set(e.nextBlockCtx(), 50, rec))
	e.finalize(t)
	before := e.uvna(e.corp)
	res = e.finalize(t, store(50))
	require.Zero(t, res[0].Code, res[0].Log)
	require.Equal(t, before-envFee, e.uvna(e.corp))
	got, err := a.DiKeeper.Digests.Get(a.NewContext(true), d)
	require.NoError(t, err)
	require.Equal(t, uint64(50), got.VsId)

	res = e.finalize(t, store(0))
	require.Equal(t, ditypes.ModuleName, res[0].Codespace, res[0].Log)
	require.Equal(t, ditypes.ErrInvalidRequest.ABCICode(), res[0].Code)

	// expires is a whole second that a Timestamp holds: the last second of 9999 is stored, queried and exported.
	last := time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
	lastFrac := last.Add(500 * time.Millisecond)
	far := bytes.Repeat([]byte{6}, 48)
	res = e.finalize(t, storeWith(50, far, &lastFrac))
	require.Equal(t, ditypes.ModuleName, res[0].Codespace, res[0].Log)
	require.Equal(t, ditypes.ErrInvalidExpires.ABCICode(), res[0].Code)
	res = e.finalize(t, storeWith(50, far, &last))
	require.Zero(t, res[0].Code, res[0].Log)
	resp, err := dikeeper.NewQueryServerImpl(a.DiKeeper).GetDigest(a.NewContext(true), &ditypes.QueryGetDigestRequest{Digest: far})
	require.NoError(t, err)
	require.Equal(t, last, *resp.Digest.Expires)
	_, err = a.ExportAppStateAndValidators(false, nil, nil)
	require.NoError(t, err)
}

// The end-of-block sweep deletes an entry once its expiry has passed.
func TestDigestExpirySweep_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	d := bytes.Repeat([]byte{4}, 48)
	require.NoError(t, e.app.DiKeeper.StoreCredentialDigest(e.nextBlockCtx(), d, 1, 11, e.now.Add(time.Second)))
	e.finalize(t)
	has := func() bool {
		ok, err := e.app.DiKeeper.Digests.Has(e.app.NewContext(true), d)
		require.NoError(t, err)
		return ok
	}
	require.True(t, has())
	e.now = e.now.Add(time.Second)
	e.finalize(t)
	require.False(t, has())
}
