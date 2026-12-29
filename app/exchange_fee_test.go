package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	cdctypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	ibctransfertypes "github.com/cosmos/ibc-go/v11/modules/apps/transfer/types"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/cosmos-group"

	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	dekeeper "github.com/verana-labs/verana-node/x/de/keeper"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	eckeeper "github.com/verana-labs/verana-node/x/ec/keeper"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gfkeeper "github.com/verana-labs/verana-node/x/gf/keeper"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vskeeper "github.com/verana-labs/verana-node/x/vs/keeper"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

const capPeriod = 30 * 24 * time.Hour

// newServiceCorporation registers corporation id with one verifiable service entry and returns its policy address and entry.
func newServiceCorporation(t *testing.T, e *feeGranterEnv, ctx sdk.Context, id uint64, name string) (sdk.AccAddress, uint64) {
	t.Helper()
	a := e.app
	addr := sdk.AccAddress(bytes.Repeat([]byte{byte(id)}, 32))
	require.NoError(t, a.CoKeeper.SetCorporation(ctx, cotypes.Corporation{Id: id, PolicyAddress: addr.String(), AcceptedNgfVersion: 1}))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, addr, id))
	vs, err := a.VsKeeper.RegisterForCorporation(ctx, vstypes.CorporationView{Id: id, PolicyAddress: addr.String()}, addr, "did:web:"+name+".example", "", math.ZeroInt())
	require.NoError(t, err)
	return addr, vs
}

// sponsorFees makes a new corporation, funded in uvna and uusdc, the sponsor of sponsored for fees and the
// operations of s, with the MOD-DE-MSG-10 allowance of a sponsorship with a fee limit and a period.
func sponsorFees(t *testing.T, e *feeGranterEnv, ctx sdk.Context, id uint64, sponsored sdk.AccAddress, s detypes.Sponsorship) sdk.AccAddress {
	t.Helper()
	a := e.app
	sp := sdk.AccAddress(bytes.Repeat([]byte{byte(id)}, 32))
	require.NoError(t, a.BankKeeper.SendCoins(ctx, e.corp, sp, uvnaCoins(1e10)))
	usdc := sdk.NewCoins(sdk.NewInt64Coin("uusdc", 1e10))
	require.NoError(t, a.BankKeeper.MintCoins(ctx, ibctransfertypes.ModuleName, usdc))
	require.NoError(t, a.BankKeeper.SendCoinsFromModuleToAccount(ctx, ibctransfertypes.ModuleName, sp, usdc))
	require.NoError(t, a.CoKeeper.SetCorporation(ctx, cotypes.Corporation{Id: id, PolicyAddress: sp.String(), AcceptedNgfVersion: 1}))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, sp, id))
	c, err := a.CoKeeper.GetCorporationByPolicyAddress(ctx, sponsored.String())
	require.NoError(t, err)
	c.SponsorCorporationId = id
	require.NoError(t, a.CoKeeper.SetCorporation(ctx, c))
	period, exp := capPeriod, e.now.Add(capPeriod)
	s.SponsorCorporationId, s.SponsoredCorporationId, s.CoversFees = id, c.Id, true
	s.Period, s.Expiration, s.FeeSpendLimit = &period, &exp, uvnaCoins(1e10)
	require.NoError(t, a.DeKeeper.Sponsorships.Set(ctx, collections.Join(id, c.Id), s))
	urls, err := a.TrustdepositKeeper.MaxGasMsgTypeURLs(ctx)
	require.NoError(t, err)
	al, err := feegrant.NewAllowedMsgAllowance(&feegrant.PeriodicAllowance{
		Period: period, PeriodSpendLimit: s.FeeSpendLimit, PeriodCanSpend: s.FeeSpendLimit, PeriodReset: exp,
	}, urls)
	require.NoError(t, err)
	require.NoError(t, a.FeeGrantKeeper.GrantAllowance(ctx, sp, sponsored, al))
	return sp
}

// sponsorOperations sponsors the fees and every sponsorable operation of sponsored.
func sponsorOperations(t *testing.T, e *feeGranterEnv, ctx sdk.Context, id uint64, sponsored sdk.AccAddress) sdk.AccAddress {
	t.Helper()
	var mts []detypes.MsgType
	for mt := range detypes.SponsorshipMsgTypes {
		mts = append(mts, mt)
	}
	sort.Slice(mts, func(i, j int) bool { return mts[i] < mts[j] })
	spend := sdk.NewCoins(sdk.NewInt64Coin("uusdc", 1e10), sdk.NewInt64Coin("uvna", 1e10))
	return sponsorFees(t, e, ctx, id, sponsored, detypes.Sponsorship{MsgTypes: mts, SpendLimit: spend, RemainingSpend: spend})
}

// capWorld is ecosystem 5 of corporation 19 with schema 11 (grantor onboarding, uusdc pricing, revocable digest)
// and schema 12 (open onboarding), grantor corporations 20+i each holding an IG and a VG entry, and applicant
// corporation 9 with one entry. The gas caps are the default map.
type capWorld struct {
	t        *testing.T
	e        *feeGranterEnv
	a        *App
	past     int64
	rootCorp sdk.AccAddress
	rootVS   uint64
	root     uint64
	root12   uint64
	grantors []sdk.AccAddress
	gVS      []uint64
	igs      []uint64
	vgs      []uint64
	app      sdk.AccAddress
	appVS    uint64
}

func newCapWorld(t *testing.T, grantors int) (*capWorld, sdk.Context) {
	t.Helper()
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	p := a.TrustdepositKeeper.GetParams(ctx)
	p.MaxGasPerMsgType = tdtypes.DefaultMaxGasPerMsgType()
	require.NoError(t, a.TrustdepositKeeper.SetParams(ctx, p))
	w := &capWorld{t: t, e: e, a: a, past: e.now.Add(-time.Hour).Unix(), app: e.other}
	require.NoError(t, a.CoKeeper.SetCorporation(ctx, cotypes.Corporation{Id: 9, PolicyAddress: e.other.String(), AcceptedNgfVersion: 1}))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, e.other, 9))
	var err error
	w.appVS, err = a.VsKeeper.RegisterForCorporation(ctx, vstypes.CorporationView{Id: 9, PolicyAddress: e.other.String()}, e.other, "did:web:app.example", "", math.ZeroInt())
	require.NoError(t, err)
	w.rootCorp, w.rootVS = newServiceCorporation(t, e, ctx, 19, "root")
	require.NoError(t, a.BankKeeper.SendCoins(ctx, e.corp, w.rootCorp, uvnaCoins(1e10)))
	require.NoError(t, a.EcosystemKeeper.Ecosystem.Set(ctx, 5, ectypes.EcosystemRecord{VsId: w.rootVS, Created: w.past, Language: "en", ActiveVersion: 1}))
	for id, open := range map[uint64]bool{11: false, 12: true} {
		cs := cstypes.CredentialSchemaRecord{
			EcosystemId: 5, IssuerOnboardingMode: cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			VerifierOnboardingMode: cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			PricingAssetType:       cstypes.PricingAssetType_COIN, PricingAsset: "uusdc",
			IssuerAccreditationValidityPeriod: 365, VerifierAccreditationValidityPeriod: 365,
			IssuerGrantorAccreditationValidityPeriod: 365, VerifierGrantorAccreditationValidityPeriod: 365,
			CredentialAnchoring: cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST,
			DigestAlgorithm:     cstypes.DigestAlgorithm_DIGEST_ALGORITHM_SHA512,
		}
		if open {
			cs.IssuerOnboardingMode, cs.VerifierOnboardingMode = cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN, cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN
		}
		require.NoError(t, a.CredentialschemaKeeper.CredentialSchema.Set(ctx, id, cs))
	}
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 2, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_COIN, BaseAsset: "uusdc", QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	accept := func(co uint64) {
		require.NoError(t, a.GfKeeper.EcosystemAcceptances.Set(ctx, collections.Join(uint64(5), co),
			gftypes.EcosystemAcceptance{EcosystemId: 5, CorporationId: co, Version: 1, Accepted: e.now}))
	}
	accept(9)
	accept(19)
	w.root = w.add(ctx, actypes.AccreditationRecord{SchemaId: 11, Role: tdtypes.AccreditationRole_ECOSYSTEM, VsId: w.rootVS, ValidationFees: 100_000})
	w.root12 = w.add(ctx, actypes.AccreditationRecord{SchemaId: 12, Role: tdtypes.AccreditationRole_ECOSYSTEM, VsId: w.rootVS})
	for i := 0; i < grantors; i++ {
		addr, vs := newServiceCorporation(t, e, ctx, uint64(20+i), fmt.Sprintf("g%d", i))
		require.NoError(t, a.BankKeeper.SendCoins(ctx, e.corp, addr, uvnaCoins(1e10)))
		accept(uint64(20 + i))
		w.grantors, w.gVS = append(w.grantors, addr), append(w.gVS, vs)
		w.igs = append(w.igs, w.add(ctx, actypes.AccreditationRecord{SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER_GRANTOR, VsId: vs, ValidatorAccreditationId: w.root, ValidationFees: 100_000}))
		w.vgs = append(w.vgs, w.add(ctx, actypes.AccreditationRecord{SchemaId: 11, Role: tdtypes.AccreditationRole_VERIFIER_GRANTOR, VsId: vs, ValidatorAccreditationId: w.root, ValidationFees: 100_000}))
	}
	escrow := sdk.NewCoins(sdk.NewInt64Coin("uusdc", 1e10))
	require.NoError(t, a.BankKeeper.MintCoins(ctx, ibctransfertypes.ModuleName, escrow))
	require.NoError(t, a.BankKeeper.SendCoinsFromModuleToModule(ctx, ibctransfertypes.ModuleName, actypes.ModuleName, escrow))
	require.NoError(t, a.BankKeeper.SendCoins(ctx, e.corp, authtypes.NewModuleAddress(actypes.ModuleName), uvnaCoins(1e10)))
	setCreationFees(t, a, ctx, 1)
	return w, ctx
}

// setCreationFees gives every creation fee the value fee, so that the messages that create an entry run their
// costliest path: the rate priced, the funding account resolved and the fee transferred to the pool.
func setCreationFees(t *testing.T, a *App, ctx sdk.Context, fee uint64) {
	t.Helper()
	co := a.CoKeeper.GetParams(ctx)
	co.CorporationCreationFee = fee
	require.NoError(t, a.CoKeeper.SetParams(ctx, co))
	ec := a.EcosystemKeeper.GetParams(ctx)
	ec.EcosystemCreationFee = fee
	require.NoError(t, a.EcosystemKeeper.SetParams(ctx, ec))
	cs := a.CredentialschemaKeeper.GetParams(ctx)
	cs.CredentialSchemaCreationFee = fee
	require.NoError(t, a.CredentialschemaKeeper.SetParams(ctx, cs))
	gf := a.GfKeeper.GetParams(ctx)
	gf.GfDocumentCreationFee = fee
	require.NoError(t, a.GfKeeper.SetParams(ctx, gf))
	require.NoError(t, a.DiKeeper.SetParams(ctx, ditypes.Params{DigestCreationFee: fee}))
	vs, err := a.VsKeeper.Params.Get(ctx)
	require.NoError(t, err)
	vs.VsCreationFee = fee
	require.NoError(t, a.VsKeeper.Params.Set(ctx, vs))
}

// add stores r, validated and effective unless r says otherwise.
func (w *capWorld) add(ctx sdk.Context, r actypes.AccreditationRecord) uint64 {
	r.Created, r.OnboardingLastStateChange = w.past, w.past
	if r.OnboardingState == actypes.OnboardingState_UNSPECIFIED {
		r.OnboardingState = actypes.OnboardingState_VALIDATED
		if r.EffectiveFrom == 0 {
			r.EffectiveFrom = w.past
		}
	}
	id, err := w.a.AcKeeper.AddAccreditation(ctx, r)
	require.NoError(w.t, err)
	return id
}

// entries adds n entries of role in the participation of vs, entry i under validators[i].
func (w *capWorld) entries(ctx sdk.Context, schema uint64, vs uint64, validators []uint64, r actypes.AccreditationRecord) []uint64 {
	var ids []uint64
	for i, v := range validators {
		r.SchemaId, r.VsId, r.ValidatorAccreditationId = schema, vs, v
		r.EffectiveUntil = w.e.now.Add(time.Duration(100+i) * 24 * time.Hour).Unix()
		ids = append(ids, w.add(ctx, r))
	}
	return ids
}

// delegate grants a new key every delegable type of corp, with periodic fee and spend limits.
func (w *capWorld) delegate(ctx sdk.Context, corp sdk.AccAddress) cryptotypes.PrivKey {
	k := secp256k1.GenPrivKey()
	var mts []detypes.MsgType
	for n := int32(1); n < 64; n++ {
		if detypes.DelegateAuthorizationMsgTypes[detypes.MsgType(n)] {
			mts = append(mts, detypes.MsgType(n))
		}
	}
	period, exp := capPeriod, w.e.now.Add(365*24*time.Hour)
	_, err := dekeeper.NewMsgServerImpl(w.a.DeKeeper).GrantDelegateAuthorization(ctx, &detypes.MsgGrantDelegateAuthorization{
		Corporation: corp.String(), Signer: corp.String(), Grantee: keyAddr(k), MsgTypes: mts, Expiration: &exp,
		AuthzSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uusdc", 1e10), sdk.NewInt64Coin("uvna", 1e10)), AuthzSpendLimitPeriod: &period,
		FeegrantSpendLimit: uvnaCoins(1e10), FeegrantSpendLimitPeriod: &period,
	})
	require.NoError(w.t, err)
	return k
}

// vsAccount makes a new key the VS account of entry vs of corp, for every VS account type.
func (w *capWorld) vsAccount(ctx sdk.Context, corp sdk.AccAddress, vs uint64) cryptotypes.PrivKey {
	k := secp256k1.GenPrivKey()
	var mts []detypes.MsgType
	for mt := range detypes.VerifiableServiceMsgTypes {
		mts = append(mts, mt)
	}
	sort.Slice(mts, func(i, j int) bool { return mts[i] < mts[j] })
	period := capPeriod
	_, err := vskeeper.NewMsgServerImpl(w.a.VsKeeper).UpdateVerifiableService(ctx, &vstypes.MsgUpdateVerifiableService{
		Corporation: corp.String(), Signer: corp.String(), VsId: vs, VsAccount: keyAddr(k), VsAccountMsgTypes: mts,
		VsAccountSpendLimit:    sdk.NewCoins(sdk.NewInt64Coin("uusdc", 1e11), sdk.NewInt64Coin("uvna", 1e11)),
		VsAccountFeeSpendLimit: uvnaCoins(1e11), VsAccountPeriod: &period,
	})
	require.NoError(w.t, err)
	return k
}

// atCap commits the pending state, then delivers m, the first tx of key, at its default cap with granter paying,
// and requires success with at most half the cap used.
func (w *capWorld) atCap(key cryptotypes.PrivKey, granter sdk.AccAddress, m sdk.Msg) *abci.ExecTxResult {
	w.t.Helper()
	w.e.finalize(w.t)
	limit := w.a.TrustdepositKeeper.GasCap(w.e.app.NewContext(true), []sdk.Msg{m})
	res := w.e.finalize(w.t, w.e.signedTxWith(w.t, key, granter, limit, uvnaCoins(int64((limit+3)/4)), m))[0]
	require.Zero(w.t, res.Code, res.Log)
	require.LessOrEqual(w.t, 2*uint64(res.GasUsed), limit, "%s: %d gas used of its %d cap", sdk.MsgTypeURL(m), res.GasUsed, limit)
	w.t.Logf("%s: %d gas used of its %d cap", sdk.MsgTypeURL(m), res.GasUsed, limit)
	return res
}

func keyAddr(k cryptotypes.PrivKey) string { return sdk.AccAddress(k.PubKey().Address()).String() }

// The exchanges with the most beneficiaries the parameters allow run at their default caps: both onboarding
// branches under a grantor, every beneficiary its own corporation charging fees, a VUA reward, a revocable
// digest, uusdc pricing, the payer's VS account drawing its corporation's allowance and the corporation
// sponsored for fees and operations, each exchange the first of its VS account.
func TestNetworkFee_WorstCaseExchangesFitDefaultCaps(t *testing.T) {
	w, ctx := newCapWorld(t, 2)
	a, e := w.a, w.e
	payer, other := w.app, w.app.String()
	payerIssVS, payerVerVS := w.appVS, w.vsOf(ctx, 9, "verifier")
	issAcct, verAcct := w.vsAccount(ctx, payer, payerIssVS), w.vsAccount(ctx, payer, payerVerVS)
	_, issVS := newServiceCorporation(t, e, ctx, 14, "iss")
	_, vuaVS := newServiceCorporation(t, e, ctx, 15, "vua")
	ig, vg := w.igs[0], w.vgs[1]
	fees := actypes.AccreditationRecord{Role: tdtypes.AccreditationRole_ISSUER, IssuanceFees: 100_000, VerificationFees: 100_000}
	issuer := w.entries(ctx, 11, issVS, []uint64{ig}, fees)[0]
	vua := w.entries(ctx, 11, vuaVS, []uint64{ig}, fees)[0]
	payerIssuer := w.entries(ctx, 11, payerIssVS, []uint64{ig}, fees)[0]
	fees.Role = tdtypes.AccreditationRole_VERIFIER
	payerVerifier := w.entries(ctx, 11, payerVerVS, []uint64{vg}, fees)[0]
	for _, id := range []uint64{w.root, ig, vg} {
		r, err := a.AcKeeper.GetStoredAccreditation(ctx, id)
		require.NoError(t, err)
		r.IssuanceFees, r.VerificationFees = 100_000, 100_000
		require.NoError(t, a.AcKeeper.SetAccreditation(ctx, id, r))
	}
	sponsor := sponsorOperations(t, e, ctx, 109, payer)

	uusdc := func(addr sdk.AccAddress) int64 {
		return a.BankKeeper.GetBalance(e.app.NewContext(true), addr, "uusdc").Amount.Int64()
	}
	// the sponsor pays the required fee, the deposit-bound amounts in uvna and the trust fees in uusdc
	atCap := func(key cryptotypes.PrivKey, m sdk.Msg, deposits, fees int64) {
		e.finalize(t)
		limit := a.TrustdepositKeeper.GasCap(e.app.NewContext(true), []sdk.Msg{m})
		sponsor0, sponsorUsdc0, payer0, payerUsdc0 := e.uvna(sponsor), uusdc(sponsor), e.uvna(payer), uusdc(payer)
		w.atCap(key, payer, m)
		require.Equal(t, sponsor0-int64((limit+3)/4)-deposits, e.uvna(sponsor))
		require.Equal(t, sponsorUsdc0-fees, uusdc(sponsor))
		require.Equal(t, payer0, e.uvna(payer))
		require.Equal(t, payerUsdc0, uusdc(payer))
	}
	vu := e.now.Add(24 * time.Hour)
	atCap(issAcct, &actypes.MsgRecordCredentialIssuance{Corporation: other, Signer: keyAddr(issAcct), ExchangeId: fmt.Sprintf("6f1c2d3e-4b5a-4c6d-8e7f-%012d", 1),
		SchemaId: 11, IssuerAccreditationId: payerIssuer, VuaIssuerAccreditationId: vua,
		CredentialDigest: bytes.Repeat([]byte{1}, 64), CredentialValidUntil: &vu}, 90_000, 190_000)
	atCap(verAcct, &actypes.MsgRecordCredentialPresentation{Corporation: other, Signer: keyAddr(verAcct), ExchangeId: fmt.Sprintf("7a1c2d3e-4b5a-4c6d-8e7f-%012d", 2),
		SchemaId: 11, VerifierAccreditationId: payerVerifier, IssuerAccreditationId: issuer, VuaIssuerAccreditationId: vua,
		PresentationDigest: bytes.Repeat([]byte{7}, 64)}, 180_000, 380_000)
}

// barSize is the length of a corporation's ecosystem bar the caps assume; no parameter bounds it.
const barSize = 10

// bar lists barSize other barred participations of corporation co in ecosystem 5, as earlier exclusions or
// unrepaid slashes leave them.
func (w *capWorld) bar(ctx sdk.Context, co, vs uint64) {
	roles := []tdtypes.AccreditationRole{tdtypes.AccreditationRole_ISSUER, tdtypes.AccreditationRole_VERIFIER, tdtypes.AccreditationRole_ISSUER_GRANTOR,
		tdtypes.AccreditationRole_VERIFIER_GRANTOR, tdtypes.AccreditationRole_HOLDER}
	b := tdtypes.EcosystemBar{EcosystemId: 5, CorporationId: co}
	for i := 0; i < barSize; i++ {
		b.Participations = append(b.Participations, tdtypes.Participation{VsId: vs + 1000 + uint64(i/10), SchemaId: 11 + uint64(i/5%2), Role: roles[i%5]})
	}
	require.NoError(w.t, w.a.TrustdepositKeeper.EcosystemBar.Set(ctx, collections.Join(uint64(5), co), b))
}

// vsOf registers one more verifiable service entry of corporation id.
func (w *capWorld) vsOf(ctx sdk.Context, id uint64, name string) uint64 {
	c, err := w.a.CoKeeper.GetCorporation(ctx, id)
	require.NoError(w.t, err)
	vs, err := w.a.VsKeeper.RegisterForCorporation(ctx, vstypes.CorporationView{Id: id, PolicyAddress: c.PolicyAddress}, sdk.MustAccAddressFromBech32(c.PolicyAddress), "did:web:"+name+".example", "", math.ZeroInt())
	require.NoError(w.t, err)
	return vs
}

// The participation slash with the most entries the parameters allow runs at its default cap: 8 effective entries
// under 8 grantors, each with a pending renewal escrow, slashed through a sponsored delegate by the last grantor,
// which walks every entry and revokes its own, or by the ecosystem controller, which revokes all 8, the
// corporation already barred on barSize participations in the ecosystem.
func TestNetworkFee_WorstCaseSlashFitsDefaultCap(t *testing.T) {
	for _, tc := range []struct {
		name       string
		controller bool
	}{{"last grantor", false}, {"controller", true}} {
		t.Run(tc.name, func(t *testing.T) {
			w, ctx := newCapWorld(t, 8)
			a, e := w.a, w.e
			issAddr, issVS := newServiceCorporation(t, e, ctx, 30, "iss")
			require.NoError(t, a.GfKeeper.EcosystemAcceptances.Set(ctx, collections.Join(uint64(5), uint64(30)),
				gftypes.EcosystemAcceptance{EcosystemId: 5, CorporationId: 30, Version: 1, Accepted: e.now}))
			w.entries(ctx, 11, issVS, w.igs, actypes.AccreditationRecord{Role: tdtypes.AccreditationRole_ISSUER, EffectiveFrom: w.past,
				OnboardingState: actypes.OnboardingState_PENDING, OnboardingFees: 100_000, OnboardingDeposit: 50_000, OnboardingFundingAccount: issAddr,
				OnboardingExp: e.now.Add(24 * time.Hour).Unix()})
			_, _, err := a.TrustdepositKeeper.MintTrustUnits(ctx, tdtypes.Participation{VsId: issVS, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER}, e.corp, math.NewInt(1_000_000))
			require.NoError(t, err)
			w.bar(ctx, 30, issVS)
			slasher := w.grantors[7]
			if tc.controller {
				slasher = w.rootCorp
			}
			d := w.delegate(ctx, slasher)
			sponsor := sponsorFees(t, e, ctx, 77, slasher, detypes.Sponsorship{})
			e.finalize(t)

			sponsor0 := e.uvna(sponsor)
			w.atCap(d, slasher, &actypes.MsgSlashParticipationTrustDeposit{Corporation: slasher.String(), Signer: keyAddr(d),
				VsId: issVS, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER, Percent: math.LegacyMustNewDecFromStr("0.5")})
			require.Less(t, e.uvna(sponsor), sponsor0, "the sponsor pays the fee")
		})
	}
}

// The messages whose gas grows with the entries of a participation run at their default caps over the most entries
// the parameters allow, signed by a delegate (or VS account) of a sponsored corporation.
func TestNetworkFee_WorstCaseEntryWalksFitDefaultCaps(t *testing.T) {
	issuer := actypes.AccreditationRecord{Role: tdtypes.AccreditationRole_ISSUER, OnboardingExp: time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC).Unix()}
	pending := func(w *capWorld, funder sdk.AccAddress) actypes.AccreditationRecord {
		return actypes.AccreditationRecord{Role: tdtypes.AccreditationRole_ISSUER, OnboardingState: actypes.OnboardingState_PENDING,
			OnboardingFees: 300_000, OnboardingDeposit: 50_000, OnboardingFundingAccount: funder, OnboardingExp: w.e.now.Add(24 * time.Hour).Unix()}
	}
	t.Run("start onboarding beside 7 entries", func(t *testing.T) {
		w, ctx := newCapWorld(t, 8)
		w.entries(ctx, 11, w.appVS, w.igs[:7], issuer)
		d := w.delegate(ctx, w.app)
		sponsorOperations(t, w.e, ctx, 109, w.app)
		vua := math.LegacyMustNewDecFromStr("0.05")
		w.atCap(d, w.app, &actypes.MsgStartOnboarding{Corporation: w.app.String(), Signer: keyAddr(d), Role: tdtypes.AccreditationRole_ISSUER,
			ValidatorAccreditationId: w.igs[7], VsId: w.appVS, IssuanceFees: 100_000, VerificationFees: 100_000, VuaRewardRate: &vua})
	})
	t.Run("renew onboarding of 8 entries", func(t *testing.T) {
		w, ctx := newCapWorld(t, 8)
		ids := w.entries(ctx, 11, w.appVS, w.igs, issuer)
		d := w.delegate(ctx, w.app)
		sponsorOperations(t, w.e, ctx, 109, w.app)
		w.atCap(d, w.app, &actypes.MsgRenewOnboarding{Corporation: w.app.String(), Signer: keyAddr(d), Id: ids[7]})
	})
	t.Run("withdraw onboarding beside 7 entries", func(t *testing.T) {
		w, ctx := newCapWorld(t, 8)
		w.entries(ctx, 11, w.appVS, w.igs[:7], issuer)
		sp := sponsorOperations(t, w.e, ctx, 109, w.app)
		id := w.entries(ctx, 11, w.appVS, w.igs[7:], pending(w, sp))[0]
		d := w.delegate(ctx, w.app)
		w.atCap(d, w.app, &actypes.MsgWithdrawOnboardingRequest{Corporation: w.app.String(), Signer: keyAddr(d), Id: id})
	})
	t.Run("validate onboarding beside 7 entries", func(t *testing.T) {
		w, ctx := newCapWorld(t, 8)
		w.entries(ctx, 11, w.appVS, w.igs[:7], issuer)
		id := w.entries(ctx, 11, w.appVS, w.igs[7:], pending(w, w.app))[0]
		g := w.grantors[7]
		k := w.vsAccount(ctx, g, w.gVS[7])
		sponsorFees(t, w.e, ctx, 77, g, detypes.Sponsorship{})
		w.atCap(k, g, &actypes.MsgValidateOnboarding{Corporation: g.String(), Signer: keyAddr(k), Id: id, IssuanceFees: 100_000, VerificationFees: 100_000,
			OnboardingSummaryDigest: "sha512-" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 64)),
			IssuanceFeeDiscount:     math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()})
	})
	t.Run("self create beside 7 entries", func(t *testing.T) {
		w, ctx := newCapWorld(t, 7)
		var validators []uint64
		for i := range w.grantors {
			validators = append(validators, w.add(ctx, actypes.AccreditationRecord{SchemaId: 12, Role: tdtypes.AccreditationRole_ISSUER_GRANTOR, VsId: w.gVS[i], ValidatorAccreditationId: w.root12}))
		}
		w.entries(ctx, 12, w.appVS, validators, issuer)
		d := w.delegate(ctx, w.app)
		sponsorFees(t, w.e, ctx, 109, w.app, detypes.Sponsorship{})
		until := w.e.now.Add(200 * 24 * time.Hour)
		w.atCap(d, w.app, &actypes.MsgSelfCreateAccreditation{Corporation: w.app.String(), Signer: keyAddr(d), Role: tdtypes.AccreditationRole_ISSUER,
			ValidatorAccreditationId: w.root12, VsId: w.appVS, EffectiveUntil: &until, VerificationFees: 100_000, ValidationFees: 100_000})
	})
	t.Run("create root beside a root in force", func(t *testing.T) {
		w, ctx := newCapWorld(t, 0)
		r, err := w.a.AcKeeper.GetStoredAccreditation(ctx, w.root)
		require.NoError(t, err)
		r.EffectiveUntil = w.e.now.Add(capPeriod).Unix()
		require.NoError(t, w.a.AcKeeper.SetAccreditation(ctx, w.root, r))
		d := w.delegate(ctx, w.rootCorp)
		sponsorFees(t, w.e, ctx, 78, w.rootCorp, detypes.Sponsorship{})
		from, until := w.e.now.Add(capPeriod), w.e.now.Add(400*24*time.Hour)
		w.atCap(d, w.rootCorp, &actypes.MsgCreateRootAccreditation{Corporation: w.rootCorp.String(), Signer: keyAddr(d), SchemaId: 11, VsId: w.rootVS,
			EffectiveFrom: &from, EffectiveUntil: &until, ValidationFees: 100_000, IssuanceFees: 100_000, VerificationFees: 100_000})
	})
	t.Run("revoke accreditation of 8 by an ancestor, refunding a renewal", func(t *testing.T) {
		for _, grantors := range []int{4, 8} {
			w, ctx := newCapWorld(t, grantors)
			var validators []uint64
			for i := 0; i < 8; i++ {
				validators = append(validators, w.igs[i*grantors/8])
			}
			renewal := pending(w, w.app)
			renewal.EffectiveFrom = w.past
			ids := w.entries(ctx, 11, w.appVS, validators, renewal)
			g := w.grantors[grantors-1]
			d := w.delegate(ctx, g)
			sponsorFees(t, w.e, ctx, 77, g, detypes.Sponsorship{})
			w.atCap(d, g, &actypes.MsgRevokeAccreditation{Corporation: g.String(), Signer: keyAddr(d), Id: ids[7]})
		}
	})
	t.Run("set effective until of 8 entries", func(t *testing.T) {
		w, ctx := newCapWorld(t, 8)
		ids := w.entries(ctx, 11, w.appVS, w.igs, issuer)
		g := w.grantors[7]
		d := w.delegate(ctx, g)
		sponsorFees(t, w.e, ctx, 77, g, detypes.Sponsorship{})
		until := w.e.now.Add(50 * 24 * time.Hour)
		w.atCap(d, g, &actypes.MsgSetAccreditationEffectiveUntil{Corporation: g.String(), Signer: keyAddr(d), Id: ids[7], EffectiveUntil: &until})
	})
}

// Revoke Digest by an ancestor runs at its default cap over an issuer of 8 entries under 8 grantors, through a
// sponsored delegate and through a sponsored VS account naming its entry.
func TestNetworkFee_WorstCaseRevokeDigestFitsDefaultCap(t *testing.T) {
	for _, viaVS := range []bool{false, true} {
		w, ctx := newCapWorld(t, 8)
		_, issVS := newServiceCorporation(t, w.e, ctx, 60, "iss")
		w.entries(ctx, 11, issVS, w.igs, actypes.AccreditationRecord{Role: tdtypes.AccreditationRole_ISSUER})
		digest := bytes.Repeat([]byte{9}, 64)
		require.NoError(t, w.a.DiKeeper.Digests.Set(ctx, digest, ditypes.DigestRecord{VsId: issVS, SchemaId: 11, Created: w.past}))
		g := w.grantors[7]
		k, acc := w.delegate(ctx, g), uint64(0)
		if viaVS {
			k, acc = w.vsAccount(ctx, g, w.gVS[7]), w.igs[7]
		}
		sponsorFees(t, w.e, ctx, 77, g, detypes.Sponsorship{})
		w.atCap(k, g, &ditypes.MsgRevokeDigest{Corporation: g.String(), Signer: keyAddr(k), Digest: digest, AccreditationId: acc})
	}
}

func largestSchema(w *capWorld, ctx sdk.Context, corp, signer string, ecosystem uint64) *cstypes.MsgCreateCredentialSchema {
	prefix := `{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"`
	suffix := `","type":"object","properties":{"name":{"type":"string"}}}`
	n := int(w.a.CredentialschemaKeeper.GetParams(ctx).CredentialSchemaSchemaMaxSize)
	period := func() *cstypes.OptionalUInt32 { return &cstypes.OptionalUInt32{Value: 365} }
	return &cstypes.MsgCreateCredentialSchema{
		Corporation: corp, Signer: signer, EcosystemId: ecosystem, JsonSchema: prefix + strings.Repeat("d", n-len(prefix)-len(suffix)) + suffix,
		IssuerGrantorAccreditationValidityPeriod: period(), VerifierGrantorAccreditationValidityPeriod: period(),
		IssuerAccreditationValidityPeriod: period(), VerifierAccreditationValidityPeriod: period(), HolderAccreditationValidityPeriod: period(),
		IssuerOnboardingMode:   uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS),
		VerifierOnboardingMode: uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS),
		HolderOnboardingMode:   uint32(cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS),
		SubjectKind:            uint32(cstypes.SubjectKind_SUBJECT_KIND_SERVICE),
		PresentationMode:       uint32(cstypes.PresentationMode_PRESENTATION_MODE_ON_REQUEST),
		CredentialFormat:       uint32(cstypes.CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD),
		CredentialAnchoring:    uint32(cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_DIGEST),
		PricingAssetType:       uint32(cstypes.PricingAssetType_COIN), PricingAsset: "uvna", DigestAlgorithm: "sha384",
	}
}

// A Create Credential Schema of the largest json_schema runs at its default cap through a sponsored delegate, and
// inside a group proposal submitted, voted, executed or withdrawn by a member holding a plain allowance of the
// sponsored policy.
func TestNetworkFee_LargestSchemaFitsDefaultCaps(t *testing.T) {
	t.Run("delegate", func(t *testing.T) {
		w, ctx := newCapWorld(t, 0)
		d := w.delegate(ctx, w.rootCorp)
		sponsorFees(t, w.e, ctx, 78, w.rootCorp, detypes.Sponsorship{})
		w.atCap(d, w.rootCorp, largestSchema(w, ctx, w.rootCorp.String(), keyAddr(d), 5))
	})
	for _, step := range []string{"submit", "vote", "exec", "withdraw"} {
		t.Run(step, func(t *testing.T) {
			w, ctx := newCapWorld(t, 0)
			e, a := w.e, w.a
			policy := poatypes.GroupPolicyAddress(2)
			c, err := a.CoKeeper.GetCorporationByPolicyAddress(ctx, policy.String())
			require.NoError(t, err)
			vs := w.vsOf(ctx, c.Id, "group")
			require.NoError(t, a.EcosystemKeeper.Ecosystem.Set(ctx, 6, ectypes.EcosystemRecord{VsId: vs, Created: w.past, Language: "en", ActiveVersion: 1}))
			var urls []string
			for _, m := range []sdk.Msg{&group.MsgSubmitProposal{}, &group.MsgVote{}, &group.MsgExec{}, &group.MsgWithdrawProposal{}, &group.MsgLeaveGroup{}} {
				urls = append(urls, sdk.MsgTypeURL(m))
			}
			al, err := feegrant.NewAllowedMsgAllowance(&feegrant.PeriodicAllowance{Period: capPeriod, PeriodSpendLimit: uvnaCoins(1e10),
				PeriodCanSpend: uvnaCoins(1e10), PeriodReset: e.now.Add(capPeriod)}, urls)
			require.NoError(t, err)
			require.NoError(t, a.FeeGrantKeeper.GrantAllowance(ctx, policy, e.opAddr(), al))
			sponsorFees(t, e, ctx, 78, policy, detypes.Sponsorship{})
			op := e.opAddr().String()
			p := &group.MsgSubmitProposal{GroupPolicyAddress: policy.String(), Proposers: []string{op}, Title: "t", Summary: "s"}
			require.NoError(t, p.SetMsgs([]sdk.Msg{largestSchema(w, ctx, policy.String(), policy.String(), 6)}))
			var m sdk.Msg
			if step == "submit" {
				p.Exec = group.Exec_EXEC_TRY
				m = p
			} else {
				r, err := a.GroupKeeper.SubmitProposal(ctx, p)
				require.NoError(t, err)
				m = &group.MsgVote{ProposalId: r.ProposalId, Voter: op, Option: group.VOTE_OPTION_YES, Exec: group.Exec_EXEC_TRY}
				if step == "withdraw" {
					m = &group.MsgWithdrawProposal{ProposalId: r.ProposalId, Address: op}
				}
				if step == "exec" {
					_, err = a.GroupKeeper.Vote(ctx, &group.MsgVote{ProposalId: r.ProposalId, Voter: op, Option: group.VOTE_OPTION_YES})
					require.NoError(t, err)
					m = &group.MsgExec{ProposalId: r.ProposalId, Executor: op}
				}
			}
			res := w.atCap(e.op, policy, m)
			if step == "withdraw" {
				return
			}
			require.Contains(t, eventValue(res, "cosmos.group.v1.EventExec", "result"), "PROPOSAL_EXECUTOR_RESULT_SUCCESS")
		})
	}
}

// A member leaves its corporation's group at the default cap with the corporation paying, from its own balance or
// its sponsor's, while a council seat is not left that way.
func TestNetworkFee_LeaveGroupFitsDefaultCap(t *testing.T) {
	for _, sponsored := range []bool{false, true} {
		t.Run(fmt.Sprintf("sponsored %t", sponsored), func(t *testing.T) {
			w, ctx := newCapWorld(t, 0)
			e, a := w.e, w.a
			policy := poatypes.GroupPolicyAddress(2)
			info, err := a.GroupKeeper.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: policy.String()})
			require.NoError(t, err)
			op := e.opAddr().String()
			_, err = a.GroupKeeper.UpdateGroupMembers(ctx, &group.MsgUpdateGroupMembers{Admin: policy.String(), GroupId: info.Info.GroupId,
				MemberUpdates: []group.MemberRequest{{Address: keyAddr(secp256k1.GenPrivKey()), Weight: "1"}}})
			require.NoError(t, err)
			var urls []string
			for _, m := range []sdk.Msg{&group.MsgSubmitProposal{}, &group.MsgVote{}, &group.MsgExec{}, &group.MsgWithdrawProposal{}, &group.MsgLeaveGroup{}} {
				urls = append(urls, sdk.MsgTypeURL(m))
			}
			al, err := feegrant.NewAllowedMsgAllowance(&feegrant.PeriodicAllowance{Period: capPeriod, PeriodSpendLimit: uvnaCoins(1e10),
				PeriodCanSpend: uvnaCoins(1e10), PeriodReset: e.now.Add(capPeriod)}, urls)
			require.NoError(t, err)
			require.NoError(t, a.FeeGrantKeeper.GrantAllowance(ctx, policy, e.opAddr(), al))
			payer := policy
			if sponsored {
				payer = sponsorFees(t, e, ctx, 78, policy, detypes.Sponsorship{})
			} else {
				require.NoError(t, a.BankKeeper.SendCoins(ctx, e.corp, policy, uvnaCoins(1e10)))
			}
			e.finalize(t)

			council := &group.MsgSubmitProposal{GroupPolicyAddress: policy.String(), Proposers: []string{op}, Title: "t", Summary: "s", Exec: group.Exec_EXEC_TRY}
			require.NoError(t, council.SetMsgs([]sdk.Msg{&group.MsgLeaveGroup{Address: policy.String(), GroupId: 1}}))
			limit := a.TrustdepositKeeper.GasCap(e.app.NewContext(true), []sdk.Msg{council})
			refused := e.finalize(t, e.signedTxWith(t, e.op, policy, limit, uvnaCoins(int64((limit+3)/4)), council))[0]
			require.Equal(t, poatypes.ErrCouncilIntegrity.ABCICode(), refused.Code, refused.Log)
			require.Equal(t, poatypes.ModuleName, refused.Codespace)

			leave := &group.MsgLeaveGroup{Address: op, GroupId: info.Info.GroupId}
			limit = a.TrustdepositKeeper.GasCap(e.app.NewContext(true), []sdk.Msg{leave})
			balance := e.uvna(payer)
			check, err := a.CheckTx(&abci.RequestCheckTx{Tx: e.signedTxWith(t, e.op, policy, limit, uvnaCoins(int64((limit+3)/4)), leave), Type: abci.CheckTxType_New})
			require.NoError(t, err)
			require.Zero(t, check.Code, check.Log)
			w.atCap(e.op, policy, leave)
			require.Equal(t, balance-int64((limit+3)/4), e.uvna(payer))
			members, err := a.GroupKeeper.GroupMembers(e.app.NewContext(true), &group.QueryGroupMembersRequest{GroupId: info.Info.GroupId})
			require.NoError(t, err)
			require.Len(t, members.Members, 1)
			require.NotEqual(t, op, members.Members[0].Member.Address)
		})
	}
}

func eventValue(res *abci.ExecTxResult, typ, key string) string {
	for _, ev := range res.Events {
		if ev.Type != typ {
			continue
		}
		for _, at := range ev.Attributes {
			if at.Key == key {
				return at.Value
			}
		}
	}
	return ""
}

// issuer is corporation 60 with an entry under each grantor in the issuer participation of schema 11, holding trust
// units minted from funder.
func (w *capWorld) issuer(ctx sdk.Context, funder sdk.AccAddress) (sdk.AccAddress, uint64, []uint64) {
	addr, vs := newServiceCorporation(w.t, w.e, ctx, 60, "iss")
	require.NoError(w.t, w.a.BankKeeper.SendCoins(ctx, w.e.corp, addr, uvnaCoins(1e10)))
	require.NoError(w.t, w.a.GfKeeper.EcosystemAcceptances.Set(ctx, collections.Join(uint64(5), uint64(60)),
		gftypes.EcosystemAcceptance{EcosystemId: 5, CorporationId: 60, Version: 1, Accepted: w.e.now}))
	ids := w.entries(ctx, 11, vs, w.igs, actypes.AccreditationRecord{Role: tdtypes.AccreditationRole_ISSUER})
	if funder == nil {
		funder = addr
	}
	_, _, err := w.a.TrustdepositKeeper.MintTrustUnits(ctx, tdtypes.Participation{VsId: vs, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER}, funder, math.NewInt(1_000_000))
	require.NoError(w.t, err)
	return addr, vs, ids
}

// The other fee-grantable messages run at their default caps on their costliest path, each the first tx of its key.
func TestNetworkFee_WorstCaseShapesFitDefaultCaps(t *testing.T) {
	period := capPeriod
	vsTypes := func() []detypes.MsgType {
		var mts []detypes.MsgType
		for mt := range detypes.VerifiableServiceMsgTypes {
			mts = append(mts, mt)
		}
		sort.Slice(mts, func(i, j int) bool { return mts[i] < mts[j] })
		return mts
	}
	sri := "sha384-" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 48))
	docURL := "https://governance.example.com/" + strings.Repeat("e", 70) + ".pdf"
	rootVS2 := func(w *capWorld, ctx sdk.Context) uint64 { return w.vsOf(ctx, 19, "root2") }
	// byRoot runs build's message from a delegate of the sponsored ecosystem corporation 19.
	byRoot := func(build func(w *capWorld, ctx sdk.Context, signer string) sdk.Msg) func(t *testing.T) {
		return func(t *testing.T) {
			w, ctx := newCapWorld(t, 1)
			d := w.delegate(ctx, w.rootCorp)
			sponsorOperations(t, w.e, ctx, 78, w.rootCorp)
			w.atCap(d, w.rootCorp, build(w, ctx, keyAddr(d)))
		}
	}
	for name, run := range map[string]func(t *testing.T){
		"trigger resolver by the root's VS account over 8 entries": func(t *testing.T) {
			w, ctx := newCapWorld(t, 8)
			_, _, ids := w.issuer(ctx, w.e.corp)
			k := w.vsAccount(ctx, w.rootCorp, w.rootVS)
			sponsorFees(t, w.e, ctx, 78, w.rootCorp, detypes.Sponsorship{})
			w.atCap(k, w.rootCorp, &actypes.MsgTriggerResolver{Corporation: w.rootCorp.String(), Signer: keyAddr(k), Id: ids[7]})
		},
		"set participation exclusion beside a bar": func(t *testing.T) {
			w, ctx := newCapWorld(t, 8)
			_, vs, _ := w.issuer(ctx, w.e.corp)
			w.bar(ctx, 60, vs)
			d := w.delegate(ctx, w.rootCorp)
			sponsorFees(t, w.e, ctx, 78, w.rootCorp, detypes.Sponsorship{})
			w.atCap(d, w.rootCorp, &actypes.MsgSetParticipationExclusion{Corporation: w.rootCorp.String(), Signer: keyAddr(d),
				VsId: vs, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER, Excluded: true})
		},
		"repay slash beside a bar": func(t *testing.T) {
			w, ctx := newCapWorld(t, 8)
			addr, vs, _ := w.issuer(ctx, nil)
			w.bar(ctx, 60, vs)
			p := tdtypes.Participation{VsId: vs, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER}
			d0, err := w.a.TrustdepositKeeper.GetParticipation(ctx, p)
			require.NoError(t, err)
			_, err = w.a.TrustdepositKeeper.RecordEcosystemSlash(ctx, p, d0.Tu.QuoInt64(2), d0.FiatCost.QuoInt64(2), false)
			require.NoError(t, err)
			d := w.delegate(ctx, addr)
			sponsorOperations(t, w.e, ctx, 109, addr)
			w.atCap(d, addr, &tdtypes.MsgRepaySlash{Corporation: addr.String(), Signer: keyAddr(d), VsId: vs, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER})
		},
		"store digest by a VS account": func(t *testing.T) {
			w, ctx := newCapWorld(t, 0)
			k := w.vsAccount(ctx, w.rootCorp, w.rootVS)
			sponsorFees(t, w.e, ctx, 78, w.rootCorp, detypes.Sponsorship{})
			exp := w.e.now.Add(24 * time.Hour)
			w.atCap(k, w.rootCorp, &ditypes.MsgStoreDigest{Corporation: w.rootCorp.String(), Signer: keyAddr(k), Digest: bytes.Repeat([]byte{5}, 64), VsId: w.rootVS, Expires: &exp})
		},
		"store digest by a delegate": byRoot(func(w *capWorld, ctx sdk.Context, signer string) sdk.Msg {
			exp := w.e.now.Add(24 * time.Hour)
			return &ditypes.MsgStoreDigest{Corporation: w.rootCorp.String(), Signer: signer, Digest: bytes.Repeat([]byte{5}, 64), VsId: w.rootVS, Expires: &exp}
		}),
		"register verifiable service with a VS account": byRoot(func(w *capWorld, ctx sdk.Context, signer string) sdk.Msg {
			return &vstypes.MsgRegisterVerifiableService{Corporation: w.rootCorp.String(), Signer: signer, Vid: "did:web:" + strings.Repeat("n", 60) + ".example",
				VsAccount: keyAddr(secp256k1.GenPrivKey()), VsAccountMsgTypes: vsTypes(), VsAccountPeriod: &period,
				VsAccountSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uusdc", 1e11), sdk.NewInt64Coin("uvna", 1e11)), VsAccountFeeSpendLimit: uvnaCoins(1e11)}
		}),
		"update verifiable service to a VS account of 3 other entries, replacing a reserved identifier": byRoot(func(w *capWorld, ctx sdk.Context, signer string) sdk.Msg {
			acct := keyAddr(secp256k1.GenPrivKey())
			for i := 0; i < 3; i++ {
				_, err := vskeeper.NewMsgServerImpl(w.a.VsKeeper).UpdateVerifiableService(ctx, &vstypes.MsgUpdateVerifiableService{Corporation: w.rootCorp.String(), Signer: w.rootCorp.String(),
					VsId: w.vsOf(ctx, 19, fmt.Sprintf("r%d", i)), VsAccount: acct, VsAccountMsgTypes: vsTypes(), VsAccountSpendLimit: uvnaCoins(1e10), VsAccountFeeSpendLimit: uvnaCoins(1e10), VsAccountPeriod: &period})
				require.NoError(w.t, err)
			}
			// The entry already reserves a string, which the message replaces by one of 512 characters.
			_, err := vskeeper.NewMsgServerImpl(w.a.VsKeeper).UpdateVerifiableService(ctx, &vstypes.MsgUpdateVerifiableService{Corporation: w.rootCorp.String(), Signer: w.rootCorp.String(),
				VsId: w.rootVS, ReservedVid: "did:web:reserved.example"})
			require.NoError(w.t, err)
			return &vstypes.MsgUpdateVerifiableService{Corporation: w.rootCorp.String(), Signer: signer, VsId: w.rootVS, VsAccount: acct, VsAccountMsgTypes: vsTypes(), VsAccountPeriod: &period,
				VsAccountSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uusdc", 1e11), sdk.NewInt64Coin("uvna", 1e11)), VsAccountFeeSpendLimit: uvnaCoins(1e11),
				ReservedVid: "did:web:" + strings.Repeat("r", 504)}
		}),
		"update corporation": byRoot(func(w *capWorld, ctx sdk.Context, signer string) sdk.Msg {
			return &cotypes.MsgUpdateCorporation{Corporation: w.rootCorp.String(), Signer: signer, VsId: rootVS2(w, ctx)}
		}),
		"archive credential schema": byRoot(func(w *capWorld, ctx sdk.Context, signer string) sdk.Msg {
			return &cstypes.MsgArchiveCredentialSchema{Corporation: w.rootCorp.String(), Signer: signer, Id: 11, Archive: true}
		}),
		"update credential schema": byRoot(func(w *capWorld, ctx sdk.Context, signer string) sdk.Msg {
			v := func() *cstypes.OptionalUInt32 { return &cstypes.OptionalUInt32{Value: 300} }
			pvp := time.Hour
			return &cstypes.MsgUpdateCredentialSchema{Corporation: w.rootCorp.String(), Signer: signer, Id: 11, IssuerGrantorAccreditationValidityPeriod: v(),
				VerifierGrantorAccreditationValidityPeriod: v(), IssuerAccreditationValidityPeriod: v(), VerifierAccreditationValidityPeriod: v(),
				HolderAccreditationValidityPeriod: v(), PresentationValidityPeriod: &pvp}
		}),
		"grant delegate authorization of every type": byRoot(func(w *capWorld, ctx sdk.Context, signer string) sdk.Msg {
			var mts []detypes.MsgType
			for n := int32(1); n < 64; n++ {
				if detypes.DelegateAuthorizationMsgTypes[detypes.MsgType(n)] {
					mts = append(mts, detypes.MsgType(n))
				}
			}
			exp := w.e.now.Add(365 * 24 * time.Hour)
			return &detypes.MsgGrantDelegateAuthorization{Corporation: w.rootCorp.String(), Signer: signer, Grantee: keyAddr(secp256k1.GenPrivKey()), MsgTypes: mts, Expiration: &exp,
				AuthzSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uusdc", 1e10), sdk.NewInt64Coin("uvna", 1e10)), AuthzSpendLimitPeriod: &period,
				FeegrantSpendLimit: uvnaCoins(1e10), FeegrantSpendLimitPeriod: &period}
		}),
		"revoke delegate authorization of every type": byRoot(func(w *capWorld, ctx sdk.Context, signer string) sdk.Msg {
			return &detypes.MsgRevokeDelegateAuthorization{Corporation: w.rootCorp.String(), Signer: signer, Grantee: keyAddr(w.delegate(ctx, w.rootCorp))}
		}),
		"revoke sponsorship": func(t *testing.T) {
			w, ctx := newCapWorld(t, 1)
			sp := sponsorFees(t, w.e, ctx, 77, w.grantors[0], detypes.Sponsorship{})
			d := w.delegate(ctx, sp)
			sponsorFees(t, w.e, ctx, 78, sp, detypes.Sponsorship{})
			w.atCap(d, sp, &detypes.MsgRevokeSponsorship{Corporation: sp.String(), Signer: keyAddr(d), SponsoredCorporationId: 20})
		},
		"archive ecosystem": byRoot(func(w *capWorld, ctx sdk.Context, signer string) sdk.Msg {
			return &ectypes.MsgArchiveEcosystem{Corporation: w.rootCorp.String(), Signer: signer, Id: 5, Archive: true}
		}),
		"create ecosystem": byRoot(func(w *capWorld, ctx sdk.Context, signer string) sdk.Msg {
			return &ectypes.MsgCreateEcosystem{Corporation: w.rootCorp.String(), Signer: signer, VsId: rootVS2(w, ctx), Language: "en", DocUrl: docURL, DocDigestSri: sri}
		}),
		"update ecosystem": byRoot(func(w *capWorld, ctx sdk.Context, signer string) sdk.Msg {
			tr := 24 * time.Hour
			return &ectypes.MsgUpdateEcosystem{Corporation: w.rootCorp.String(), Signer: signer, Id: 5, VsId: rootVS2(w, ctx), Transition: &tr}
		}),
		"accept corporation governance framework": byRoot(func(w *capWorld, ctx sdk.Context, signer string) sdk.Msg {
			c, err := w.a.CoKeeper.GetCorporation(ctx, 19)
			require.NoError(w.t, err)
			c.ActiveVersion = 1
			require.NoError(w.t, w.a.CoKeeper.SetCorporation(ctx, c))
			return &gftypes.MsgAcceptCorporationGovernanceFramework{Signer: signer, CorporationId: 19, Version: 1}
		}),
		"update exchange rate by a feeder": func(t *testing.T) {
			w, ctx := newCapWorld(t, 0)
			feeder := secp256k1.GenPrivKey()
			granter := w.plainGranter(ctx)
			w.plainAllowance(ctx, granter, feeder, sdk.MsgTypeURL(&xrtypes.MsgUpdateExchangeRate{}))
			require.NoError(t, w.a.XrKeeper.ExchangeRateAuthorizations.Set(ctx, collections.Join(uint64(1), sdk.AccAddress(feeder.PubKey().Address())),
				xrtypes.ExchangeRateAuthorizationRecord{Expiration: w.e.now.Add(time.Hour).Unix(), MaxDeviationBps: 500}))
			w.atCap(feeder, granter, &xrtypes.MsgUpdateExchangeRate{Signer: keyAddr(feeder), Id: 1, Rate: 1_000_000, RateScale: 0, RateScaleSet: true})
		},
		"create corporation of 3 members by a key": func(t *testing.T) {
			w, ctx := newCapWorld(t, 0)
			founder := secp256k1.GenPrivKey()
			require.NoError(t, w.a.BankKeeper.SendCoins(ctx, w.e.corp, sdk.AccAddress(founder.PubKey().Address()), uvnaCoins(1e10)))
			granter := w.plainGranter(ctx)
			w.plainAllowance(ctx, granter, founder, sdk.MsgTypeURL(&cotypes.MsgCreateCorporation{}))
			require.NoError(t, w.a.CoKeeper.Counter.Set(ctx, "co", 200))
			ngf, err := w.a.GfKeeper.NetworkGFVersionInForce(ctx)
			require.NoError(t, err)
			policy, err := cdctypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{Threshold: "2", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Hour}})
			require.NoError(t, err)
			var members []cotypes.Member
			for i := 0; i < 3; i++ {
				members = append(members, cotypes.Member{Address: keyAddr(secp256k1.GenPrivKey()), Weight: "1"})
			}
			w.atCap(founder, granter, &cotypes.MsgCreateCorporation{Signer: keyAddr(founder), Members: members, DecisionPolicy: policy,
				Vid: "did:web:" + strings.Repeat("c", 60) + ".example", Language: "en", DocUrl: docURL, DocDigestSri: sri, NgfVersion: ngf,
				VsAccount: keyAddr(secp256k1.GenPrivKey()), VsAccountMsgTypes: vsTypes(), VsAccountPeriod: &period,
				VsAccountSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uusdc", 1e11), sdk.NewInt64Coin("uvna", 1e11)), VsAccountFeeSpendLimit: uvnaCoins(1e11)})
		},
	} {
		t.Run(name, run)
	}
	for _, step := range []string{"add", "increase", "accept"} {
		t.Run("governance framework "+step, func(t *testing.T) {
			w, ctx := newCapWorld(t, 1)
			eco, err := eckeeper.NewMsgServerImpl(w.a.EcosystemKeeper).CreateEcosystem(ctx, &ectypes.MsgCreateEcosystem{Corporation: w.rootCorp.String(), Signer: w.rootCorp.String(),
				VsId: w.vsOf(ctx, 19, "root2"), Language: "en", DocUrl: "https://governance.example.com/v1.pdf", DocDigestSri: sri})
			require.NoError(t, err)
			gms := gfkeeper.NewMsgServerImpl(w.a.GfKeeper)
			add := &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: w.rootCorp.String(), Signer: w.rootCorp.String(), EcosystemId: eco.EcosystemId,
				DocLanguage: "en", DocUrl: docURL, DocDigestSri: sri, Version: 2}
			grace := 31 * 24 * time.Hour
			corp := w.rootCorp
			if step != "add" {
				_, err = gms.AddGovernanceFrameworkDocument(ctx, add)
				require.NoError(t, err)
			}
			if step == "accept" {
				_, err = gms.IncreaseActiveGovernanceFrameworkVersion(ctx, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: corp.String(), Signer: corp.String(),
					EcosystemId: eco.EcosystemId, AcceptanceGrace: grace})
				require.NoError(t, err)
				corp = w.grantors[0]
			}
			d := w.delegate(ctx, corp)
			sponsorFees(t, w.e, ctx, 78, corp, detypes.Sponsorship{})
			var m sdk.Msg
			switch step {
			case "add":
				add.Signer = keyAddr(d)
				m = add
			case "increase":
				m = &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: corp.String(), Signer: keyAddr(d), EcosystemId: eco.EcosystemId, AcceptanceGrace: grace}
			case "accept":
				m = &gftypes.MsgAcceptGovernanceFrameworkVersion{Corporation: corp.String(), Signer: keyAddr(d), EcosystemId: eco.EcosystemId, Version: 2}
			}
			w.atCap(d, corp, m)
		})
	}
}

// plainAllowance grants key, from corp, a periodic allowance under the VS account filter plus extra.
// plainGranter is a funded account that is no corporation's policy_address: it may pay for any message.
func (w *capWorld) plainGranter(ctx sdk.Context) sdk.AccAddress {
	granter := sdk.AccAddress([]byte("plain_granter_______"))
	require.NoError(w.t, w.a.BankKeeper.SendCoins(ctx, w.e.corp, granter, uvnaCoins(1e10)))
	return granter
}

func (w *capWorld) plainAllowance(ctx sdk.Context, corp sdk.AccAddress, key cryptotypes.PrivKey, extra ...string) {
	urls, err := detypes.MsgTypeURLs(detypes.FeeAllowanceMsgTypes())
	require.NoError(w.t, err)
	al, err := feegrant.NewAllowedMsgAllowance(&feegrant.PeriodicAllowance{Period: capPeriod, PeriodSpendLimit: uvnaCoins(1e10),
		PeriodCanSpend: uvnaCoins(1e10), PeriodReset: w.e.now.Add(capPeriod)}, append(urls, extra...))
	require.NoError(w.t, err)
	require.NoError(w.t, w.a.FeeGrantKeeper.GrantAllowance(ctx, corp, sdk.AccAddress(key.PubKey().Address()), al))
}
