package app

import (
	"fmt"
	"testing"
	"time"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/types/query"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/cosmos-group"

	cdctypes "github.com/cosmos/cosmos-sdk/codec/types"

	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cskeeper "github.com/verana-labs/verana-node/x/cs/keeper"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dikeeper "github.com/verana-labs/verana-node/x/di/keeper"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	eckeeper "github.com/verana-labs/verana-node/x/ec/keeper"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gfkeeper "github.com/verana-labs/verana-node/x/gf/keeper"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vskeeper "github.com/verana-labs/verana-node/x/vs/keeper"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

const feeTestDigestSRI = "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb"

// creationFeeEnv has the genesis rate at 3 native units per minor fiat unit.
func creationFeeEnv(t *testing.T) (*feeGranterEnv, sdk.Context, xrtypes.ExchangeRateRecord) {
	t.Helper()
	e := newFeeGranterEnv(t)
	ctx := e.nextBlockCtx()
	rate := xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}
	require.NoError(t, e.app.XrKeeper.ExchangeRates.Set(ctx, 1, rate))
	return e, ctx, rate
}

func uvnaOf(ctx sdk.Context, a *App, addr sdk.AccAddress) int64 {
	return a.BankKeeper.GetBalance(ctx, addr, "uvna").Amount.Int64()
}

// Create Corporation: the signer pays corporation_creation_fee and
// gf_document_creation_fee to the pool, and vs_creation_fee for the identifier.
func TestCreateCorporation_CreationFees_App(t *testing.T) {
	e, ctx, rate := creationFeeEnv(t)
	a := e.app
	co := a.CoKeeper.GetParams(ctx)
	co.CorporationCreationFee = 5
	require.NoError(t, a.CoKeeper.SetParams(ctx, co))
	gf := a.GfKeeper.GetParams(ctx)
	gf.GfDocumentCreationFee = 2
	require.NoError(t, a.GfKeeper.SetParams(ctx, gf))
	vs, err := a.VsKeeper.Params.Get(ctx)
	require.NoError(t, err)
	vs.VsCreationFee = 10
	require.NoError(t, a.VsKeeper.Params.Set(ctx, vs))
	require.NoError(t, a.CoKeeper.Counter.Set(ctx, "co", 4))

	ngf, err := a.GfKeeper.NetworkGFVersionInForce(ctx)
	require.NoError(t, err)
	policy, err := cdctypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{Threshold: "1", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Hour}})
	require.NoError(t, err)
	create := &cotypes.MsgCreateCorporation{
		Signer: e.other.String(), Members: []cotypes.Member{{Address: e.opAddr().String(), Weight: "1"}}, DecisionPolicy: policy,
		Vid: "did:web:fees.example", Language: "en", DocUrl: "https://example.com/cgf.pdf", DocDigestSri: feeTestDigestSRI, NgfVersion: ngf,
	}
	ms := cokeeper.NewMsgServerImpl(a.CoKeeper)
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	groups := func() uint64 {
		res, err := a.GroupKeeper.Groups(ctx, &group.QueryGroupsRequest{Pagination: &query.PageRequest{CountTotal: true}})
		require.NoError(t, err)
		return res.Pagination.Total
	}

	// 15 + 6 + 30 native units: the sum is checked before the group exists.
	signer := sdk.MustAccAddressFromBech32(create.Signer)
	require.NoError(t, a.BankKeeper.SendCoins(ctx, e.other, sdk.AccAddress(make([]byte, 20)), uvnaCoins(uvnaOf(ctx, a, e.other)-50)))
	before := groups()
	_, err = ms.CreateCorporation(ctx, create)
	require.ErrorIs(t, err, sdkerrors.ErrInsufficientFunds)
	require.Equal(t, before, groups())

	require.NoError(t, a.BankKeeper.SendCoins(ctx, sdk.AccAddress(make([]byte, 20)), e.other, uvnaCoins(1)))
	signerBefore, poolBefore := uvnaOf(ctx, a, signer), uvnaOf(ctx, a, pool)
	resp, err := ms.CreateCorporation(ctx, create)
	require.NoError(t, err)
	require.Equal(t, signerBefore-51, uvnaOf(ctx, a, signer))
	require.Equal(t, poolBefore+51, uvnaOf(ctx, a, pool))
	attrs := coEventAttrs(ctx, cotypes.EventTypeCreateCorporation)
	require.Equal(t, "51", attrs["creation_fee"])
	require.Equal(t, create.Signer, attrs["funding_account"])
	entry, err := a.VsKeeper.GetVerifiableService(ctx, resp.VsId)
	require.NoError(t, err)
	require.Equal(t, create.Vid, entry.Vid)

	// A stale rate refuses any fee greater than 0, then none is left to pay.
	rate.Expires = ctx.BlockTime().Unix()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 1, rate))
	create.Vid = "did:web:fees-stale.example"
	_, err = ms.CreateCorporation(ctx, create)
	require.ErrorIs(t, err, xrtypes.ErrExchangeRateExpired)
	require.NoError(t, a.CoKeeper.SetParams(ctx, cotypes.DefaultParams()))
	require.NoError(t, a.GfKeeper.SetParams(ctx, gftypes.DefaultParams()))
	vs.VsCreationFee = 0
	require.NoError(t, a.VsKeeper.Params.Set(ctx, vs))
	signerBefore = uvnaOf(ctx, a, signer)
	_, err = ms.CreateCorporation(ctx, create)
	require.NoError(t, err)
	require.Equal(t, signerBefore, uvnaOf(ctx, a, signer))
}

// Create Corporation without a vid: no entry and no vs_creation_fee, even with
// the rate stale and the fee set; the entry is registered and named afterwards,
// and the state exports and imports with and without it.
func TestCreateCorporation_WithoutVid_App(t *testing.T) {
	e, ctx, _ := creationFeeEnv(t)
	a := e.app
	co := a.CoKeeper.GetParams(ctx)
	co.CorporationCreationFee = 5
	require.NoError(t, a.CoKeeper.SetParams(ctx, co))
	vs, err := a.VsKeeper.Params.Get(ctx)
	require.NoError(t, err)
	vs.VsCreationFee = 10
	require.NoError(t, a.VsKeeper.Params.Set(ctx, vs))
	e.completeCorporation(t, ctx)

	ngf, err := a.GfKeeper.NetworkGFVersionInForce(ctx)
	require.NoError(t, err)
	policy, err := cdctypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{Threshold: "1", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Hour}})
	require.NoError(t, err)
	create := &cotypes.MsgCreateCorporation{
		Signer: e.other.String(), Members: []cotypes.Member{{Address: e.opAddr().String(), Weight: "1"}}, DecisionPolicy: policy,
		Language: "en", DocUrl: "https://example.com/cgf.pdf", DocDigestSri: feeTestDigestSRI, NgfVersion: ngf,
	}
	ms := cokeeper.NewMsgServerImpl(a.CoKeeper)
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	signer := sdk.MustAccAddressFromBech32(create.Signer)

	// A vs account without a vid is refused before anything is charged.
	signerBefore, poolBefore := uvnaOf(ctx, a, signer), uvnaOf(ctx, a, pool)
	create.VsAccount = e.opAddr().String()
	_, err = ms.CreateCorporation(ctx, create)
	require.ErrorIs(t, err, vstypes.ErrInvalidRequest)
	create.VsAccount = ""
	require.Equal(t, signerBefore, uvnaOf(ctx, a, signer))

	// 5 x 3 native units: the identifier fee of 30 is not part of the sum.
	resp, err := ms.CreateCorporation(ctx, create)
	require.NoError(t, err)
	require.Zero(t, resp.VsId)
	require.Equal(t, signerBefore-15, uvnaOf(ctx, a, signer))
	require.Equal(t, poolBefore+15, uvnaOf(ctx, a, pool))
	attrs := coEventAttrs(ctx, cotypes.EventTypeCreateCorporation)
	require.Equal(t, "15", attrs["creation_fee"])
	for _, key := range []string{"vs_id", "vid", "vs_account"} {
		require.NotContains(t, attrs, key)
	}
	got, err := a.CoKeeper.GetCorporation(ctx, resp.CorporationId)
	require.NoError(t, err)
	require.Zero(t, got.VsId)

	// The state exports and imports with the corporation unnamed.
	gs := a.CoKeeper.ExportGenesis(ctx)
	bz := a.AppCodec().MustMarshalJSON(gs)
	var back cotypes.GenesisState
	require.NoError(t, a.AppCodec().UnmarshalJSON(bz, &back))
	require.NoError(t, back.Validate())
	cctx, _ := ctx.CacheContext()
	require.NoError(t, a.CoKeeper.InitGenesis(cctx, back))
	require.Equal(t, gs, a.CoKeeper.ExportGenesis(cctx))

	// Register Verifiable Service (the corporation pays 30), then Update Corporation names the entry.
	require.NoError(t, a.BankKeeper.SendCoins(ctx, e.other, sdk.MustAccAddressFromBech32(resp.PolicyAddress), uvnaCoins(30)))
	reg, err := vskeeper.NewMsgServerImpl(a.VsKeeper).RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{
		Corporation: resp.PolicyAddress, Signer: resp.PolicyAddress, Vid: "did:web:later.example",
	})
	require.NoError(t, err)
	ctx = ctx.WithEventManager(sdk.NewEventManager())
	_, err = ms.UpdateCorporation(ctx, &cotypes.MsgUpdateCorporation{Corporation: resp.PolicyAddress, Signer: resp.PolicyAddress, VsId: reg.Id})
	require.NoError(t, err)
	attrs = coEventAttrs(ctx, cotypes.EventTypeUpdateCorporation)
	require.Equal(t, fmt.Sprint(reg.Id), attrs["vs_id"])
	require.NotContains(t, attrs, "former_vs_id")
	got, err = a.CoKeeper.GetCorporation(ctx, resp.CorporationId)
	require.NoError(t, err)
	require.Equal(t, reg.Id, got.VsId)
}

// Create Credential Schema, Add Governance Framework Document and Store Digest
// through the wired keepers: who pays and where the fee goes.
func TestCreationFees_App(t *testing.T) {
	e, ctx, _ := creationFeeEnv(t)
	a := e.app
	corp := e.corp.String()
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	vsMs := vskeeper.NewMsgServerImpl(a.VsKeeper)

	// An ecosystem and a service entry with a VS account, before any fee exists.
	vsAccount := sdk.AccAddress([]byte("fee_vs_account______"))
	period := time.Hour
	entry, err := vsMs.RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{
		Corporation: corp, Signer: corp, Vid: "did:web:fees-eco.example", VsAccount: vsAccount.String(),
		VsAccountMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, VsAccountSpendLimit: uvnaCoins(100), VsAccountPeriod: &period,
	})
	require.NoError(t, err)
	eco, err := eckeeper.NewMsgServerImpl(a.EcosystemKeeper).CreateEcosystem(ctx, &ectypes.MsgCreateEcosystem{
		Corporation: corp, Signer: corp, VsId: entry.Id, Language: "en", DocUrl: "https://eco.example/gf.pdf", DocDigestSri: feeTestDigestSRI,
	})
	require.NoError(t, err)

	cs := a.CredentialschemaKeeper.GetParams(ctx)
	cs.CredentialSchemaCreationFee = 4
	require.NoError(t, a.CredentialschemaKeeper.SetParams(ctx, cs))
	gf := a.GfKeeper.GetParams(ctx)
	gf.GfDocumentCreationFee = 5
	require.NoError(t, a.GfKeeper.SetParams(ctx, gf))
	require.NoError(t, a.DiKeeper.SetParams(ctx, ditypes.Params{DigestCreationFee: 6}))

	// A delegate may do all three, with a spend limit of 100.
	delegate := e.execAddr()
	grant := func(limit int64) {
		require.NoError(t, a.DeKeeper.DelegateAuthorizations.Set(ctx, collections.Join(uint64(4), delegate), detypes.DelegateAuthorization{
			MsgTypes: []detypes.MsgType{
				detypes.MsgType_MSG_TYPE_CREATE_CREDENTIAL_SCHEMA, detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT, detypes.MsgType_MSG_TYPE_STORE_DIGEST,
			},
			SpendLimit: uvnaCoins(limit), RemainingSpend: uvnaCoins(limit),
		}))
	}
	remaining := func() int64 {
		da, err := a.DeKeeper.DelegateAuthorizations.Get(ctx, collections.Join(uint64(4), delegate))
		require.NoError(t, err)
		return da.RemainingSpend.AmountOf("uvna").Int64()
	}
	grant(100)

	// Create Credential Schema: 4 x 3 = 12.
	day := 24 * time.Hour
	schema := &cstypes.MsgCreateCredentialSchema{
		Corporation: corp, Signer: delegate.String(), EcosystemId: eco.EcosystemId,
		JsonSchema:                                 `{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"d","type":"object","properties":{"name":{"type":"string"}}}`,
		IssuerGrantorAccreditationValidityPeriod:   &cstypes.OptionalUInt32{Value: 365},
		VerifierGrantorAccreditationValidityPeriod: &cstypes.OptionalUInt32{Value: 365},
		IssuerAccreditationValidityPeriod:          &cstypes.OptionalUInt32{Value: 180},
		VerifierAccreditationValidityPeriod:        &cstypes.OptionalUInt32{Value: 180},
		HolderAccreditationValidityPeriod:          &cstypes.OptionalUInt32{Value: 90},
		IssuerOnboardingMode:                       uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS),
		VerifierOnboardingMode:                     uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS),
		HolderOnboardingMode:                       uint32(cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS),
		SubjectKind:                                uint32(cstypes.SubjectKind_SUBJECT_KIND_SERVICE),
		PresentationMode:                           uint32(cstypes.PresentationMode_PRESENTATION_MODE_ON_REQUEST),
		CredentialFormat:                           uint32(cstypes.CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD),
		CredentialAnchoring:                        uint32(cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_DIGEST),
		PresentationValidityPeriod:                 &day,
		PricingAssetType:                           uint32(cstypes.PricingAssetType_COIN),
		PricingAsset:                               "uvna",
		DigestAlgorithm:                            "sha384",
	}
	csMs := cskeeper.NewMsgServerImpl(a.CredentialschemaKeeper)
	corpBefore, poolBefore := uvnaOf(ctx, a, e.corp), uvnaOf(ctx, a, pool)
	_, err = csMs.CreateCredentialSchema(ctx, schema)
	require.NoError(t, err)
	require.Equal(t, corpBefore-12, uvnaOf(ctx, a, e.corp))
	require.Equal(t, poolBefore+12, uvnaOf(ctx, a, pool))
	require.Equal(t, int64(88), remaining())

	// Add Governance Framework Document: a new document pays 5 x 3 = 15, one that replaces pays nothing.
	gfMs := gfkeeper.NewMsgServerImpl(a.GfKeeper)
	doc := &gftypes.MsgAddGovernanceFrameworkDocument{
		Corporation: corp, Signer: delegate.String(), EcosystemId: eco.EcosystemId, DocLanguage: "fr",
		DocUrl: "https://eco.example/gf-fr.pdf", DocDigestSri: feeTestDigestSRI, Version: 2,
	}
	_, err = gfMs.AddGovernanceFrameworkDocument(ctx, doc)
	require.NoError(t, err)
	require.Equal(t, corpBefore-27, uvnaOf(ctx, a, e.corp))
	require.Equal(t, int64(73), remaining())
	doc.DocUrl = "https://eco.example/gf-fr-2.pdf"
	_, err = gfMs.AddGovernanceFrameworkDocument(ctx, doc)
	require.NoError(t, err)
	require.Equal(t, corpBefore-27, uvnaOf(ctx, a, e.corp))
	require.Equal(t, int64(73), remaining())

	// The network path is paid by the council account.
	council := sdk.MustAccAddressFromBech32(a.GfKeeper.GetAuthority())
	require.NoError(t, a.BankKeeper.SendCoins(ctx, e.corp, council, uvnaCoins(15)))
	councilBefore := uvnaOf(ctx, a, council)
	network := &gftypes.MsgAddGovernanceFrameworkDocument{
		Signer: council.String(), Network: true, DocLanguage: "fr", DocUrl: "https://example.org/ngf-fr.pdf", DocDigestSri: feeTestDigestSRI, Version: 2,
	}
	_, err = gfMs.AddGovernanceFrameworkDocument(ctx, network)
	require.NoError(t, err)
	require.Equal(t, councilBefore-15, uvnaOf(ctx, a, council))

	// Store Digest: 6 x 3 = 18 by a delegate, from its spend; an entry that exists pays nothing.
	diMs := dikeeper.NewMsgServerImpl(a.DiKeeper)
	store := func(signer sdk.AccAddress, seed byte) error {
		_, err := diMs.StoreDigest(ctx, &ditypes.MsgStoreDigest{Corporation: corp, Signer: signer.String(), VsId: entry.Id, Digest: digestOf(seed)})
		return err
	}
	corpBefore = uvnaOf(ctx, a, e.corp)
	require.NoError(t, store(delegate, 1))
	require.Equal(t, corpBefore-18, uvnaOf(ctx, a, e.corp))
	require.Equal(t, int64(55), remaining())
	require.NoError(t, store(delegate, 1))
	require.Equal(t, corpBefore-18, uvnaOf(ctx, a, e.corp))

	// By the VS account of the entry, from the budget of the entry.
	require.NoError(t, store(vsAccount, 2))
	require.Equal(t, corpBefore-36, uvnaOf(ctx, a, e.corp))
	budget, found, err := a.VsKeeper.GetVsAccountBudget(ctx, entry.Id)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, int64(82), budget.RemainingSpend.AmountOf("uvna").Int64())
	require.Equal(t, int64(55), remaining(), "the delegate's spend is not the VS account's")

	// A delegate whose limit is spent is refused, and nothing is paid.
	grant(17)
	require.ErrorIs(t, store(delegate, 3), detypes.ErrAuthzSpendLimitExceeded)
	require.Equal(t, corpBefore-36, uvnaOf(ctx, a, e.corp))

	// A sponsor that lists the type pays instead of the corporation.
	sponsor := sponsorOperations(t, e, ctx, 109, e.corp)
	sponsorBefore, corpBefore := uvnaOf(ctx, a, sponsor), uvnaOf(ctx, a, e.corp)
	require.NoError(t, store(e.corp, 4))
	require.Equal(t, sponsorBefore-18, uvnaOf(ctx, a, sponsor))
	require.Equal(t, corpBefore, uvnaOf(ctx, a, e.corp))
}

func digestOf(seed byte) []byte {
	d := make([]byte, 48)
	for i := range d {
		d[i] = seed
	}
	return d
}
