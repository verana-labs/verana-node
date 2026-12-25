package journeys

import (
	"context"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func init() {
	Register(Journey{ID: 745, Area: "ex", Name: "Participation exclusion: deposit created and deleted, bar list maintenance, barred parties paid nothing",
		Run: RunExParticipationExclusionJourney})
}

// RunExParticipationExclusionJourney covers Set Participation Exclusion ([MOD-AC-MSG-13]) and BAR-CHECK-2: the deposit an
// exclusion creates and its lifting deletes, the bar listing every barred participation of a corporation, the group
// path, and the barred filter of Find Beneficiaries and of the VUA reward ([MOD-AC-QRY-4-3], [MOD-AC-MSG-17-4] step 2).
func RunExParticipationExclusionJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "x745_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	}, &actypes.MsgCreateRootAccreditation{IssuanceFees: 1000, VerificationFees: 600}, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING,
		detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION)
	if err != nil {
		return err
	}
	g, err := lib.NewParticipant(client, ctx, "x745_g", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "x745_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION)
	if err != nil {
		return err
	}
	v, err := lib.NewParticipant(client, ctx, "x745_v", e.ID)
	if err != nil {
		return err
	}
	w, err := lib.NewParticipant(client, ctx, "x745_w", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING)
	if err != nil {
		return err
	}
	budget := lib.Uvna(math.NewInt(10_000_000))
	aVS, aAcct, aAddr, err := a.NewVSAccount(client, ctx, "x745_avs", budget, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE)
	if err != nil {
		return err
	}
	vVS, vAcct, vAddr, err := v.NewVSAccount(client, ctx, "x745_vvs", budget, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION)
	if err != nil {
		return err
	}
	igID, err := lib.ExOnboard(client, ctx, g, e.Corporation, tdtypes.AccreditationRole_ISSUER_GRANTOR, e.RootID, g.VsID, nil,
		&actypes.MsgValidateOnboarding{IssuanceFees: 400, VerificationFees: 300})
	if err != nil {
		return err
	}
	iID, err := lib.ExOnboard(client, ctx, a, g, tdtypes.AccreditationRole_ISSUER, igID, aVS, nil, &actypes.MsgValidateOnboarding{VerificationFees: 200})
	if err != nil {
		return err
	}
	wID, err := lib.ExOnboard(client, ctx, w, g, tdtypes.AccreditationRole_ISSUER, igID, w.VsID, nil, nil)
	if err != nil {
		return err
	}
	params, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	price, err := lib.ExPrice(client, ctx)
	if err != nil {
		return err
	}
	rate := params.TrustDepositRate
	rec := &lib.ExRecorder{C: &c, Client: client, Ctx: ctx, Price: price}
	part := func(vsID uint64, role tdtypes.AccreditationRole) tdtypes.Participation {
		return tdtypes.Participation{VsId: vsID, SchemaId: e.SchemaID, Role: role}
	}
	vIssuer, vVerifier := part(v.VsID, tdtypes.AccreditationRole_ISSUER), part(vVS, tdtypes.AccreditationRole_VERIFIER)
	gGrantor, aIssuer, wIssuer := part(g.VsID, tdtypes.AccreditationRole_ISSUER_GRANTOR), part(aVS, tdtypes.AccreditationRole_ISSUER), part(w.VsID, tdtypes.AccreditationRole_ISSUER)
	setExclusion := func(by *lib.Corporation, p tdtypes.Participation, excluded bool) (lib.Events, error) {
		return by.Send(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: by.Policy, Signer: by.DelegateAddr, VsId: p.VsId, SchemaId: p.SchemaId,
			Role: p.Role, Excluded: excluded})
	}
	deposit := func(p tdtypes.Participation) *tdtypes.ParticipationTrustDeposit {
		d, _, err := lib.ExParticipation(client, ctx, p)
		if err != nil {
			c.Check("query deposit "+p.String(), false, err)
		}
		return d
	}
	bar := func(corp uint64) *tdtypes.EcosystemBar {
		r, err := lib.ExEcosystemBar(client, ctx, e.ID, corp)
		if err != nil {
			c.Check("query the ecosystem bar", false, err)
		}
		return r
	}
	excluded := func(name string, evs lib.Events, err error, p tdtypes.Participation, corp uint64, value bool, change string) {
		ev := evs.First(actypes.EventTypeSetParticipationExclusion)
		c.Check(name, err == nil && ev.Uint("vs_id") == p.VsId && ev.Uint("schema_id") == p.SchemaId && ev["role"] == p.Role.String() &&
			ev["excluded"] == map[bool]string{true: "true", false: "false"}[value] && ev["now"] != "" && ev.Uint("corporation_id") == corp &&
			ev.Uint("ecosystem_id") == e.ID && ev[tdtypes.AttributeKeyBarChange] == change, err, ev)
	}

	// An exclusion creates the deposit of a participation that has none; lifting it deletes the deposit, then empty.
	_, err = setExclusion(e.Corporation, vIssuer, false)
	c.Check("lifting an exclusion from a participation without deposit refused", lib.ErrIs(err, tdtypes.ErrNoChange), err)
	_, err = setExclusion(a, vIssuer, true)
	c.Check("a corporation that is not the controller refused", lib.ErrIs(err, actypes.ErrNotEcosystemController), err)
	evs, err := setExclusion(e.Corporation, vIssuer, true)
	excluded("the controller excludes a participation without deposit", evs, err, vIssuer, v.ID, true, tdtypes.BarChangeAdded)
	d := deposit(vIssuer)
	c.Check("the exclusion created the deposit with an empty ledger", d != nil && d.Excluded && d.Tu.IsZero() && d.FiatCost.IsZero() && d.UnrepaidSlash.IsZero() &&
		d.SlashCount == 0 && len(d.AccreditationIds) == 0, d)
	c.Check("the bar lists it", lib.ExBarLists(bar(v.ID), vIssuer), bar(v.ID))
	_, err = setExclusion(e.Corporation, vIssuer, true)
	c.Check("excluding it again refused", lib.ErrIs(err, tdtypes.ErrNoChange, "already has excluded true"), err)
	evs, err = setExclusion(e.Corporation, vVerifier, true)
	excluded("a second participation of the corporation excluded", evs, err, vVerifier, v.ID, true, tdtypes.BarChangeAdded)
	c.Check("the bar lists both", lib.ExBarLists(bar(v.ID), vIssuer, vVerifier), bar(v.ID))
	evs, err = setExclusion(e.Corporation, vIssuer, false)
	excluded("lifting one", evs, err, vIssuer, v.ID, false, tdtypes.BarChangeRemoved)
	c.Check("the now empty deposit is deleted", deposit(vIssuer) == nil)
	c.Check("the bar keeps the other", lib.ExBarLists(bar(v.ID), vVerifier), bar(v.ID))
	evs, err = e.Propose(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: e.Policy, Signer: e.Policy, VsId: vVS, SchemaId: e.SchemaID,
		Role: tdtypes.AccreditationRole_VERIFIER, Excluded: false})
	excluded("the controller's group lifts the other", evs, err, vVerifier, v.ID, false, tdtypes.BarChangeRemoved)
	c.Check("the group-path event carries the message", evs.First(actypes.EventTypeSetParticipationExclusion)["msg"] != "")
	c.Check("the bar is deleted with its last participation", bar(v.ID) == nil && deposit(vVerifier) == nil)
	_, err = tdtypes.NewQueryClient(client.Context()).GetParticipationTrustDeposit(ctx, &tdtypes.QueryGetParticipationTrustDepositRequest{VsId: v.VsID, SchemaId: e.SchemaID})
	c.Check("Get Participation Trust Deposit refuses an unspecified role", status.Code(err) == codes.InvalidArgument, err)

	// Barred entries are paid nothing; the walk goes on past them to the root.
	rootB := func(fee uint64) lib.ExBeneficiary {
		return lib.ExBeneficiary{ID: e.RootID, Fee: fee, Part: part(e.VsID, tdtypes.AccreditationRole_ECOSYSTEM), Account: e.Policy}
	}
	igB := func(fee uint64) lib.ExBeneficiary {
		return lib.ExBeneficiary{ID: igID, Fee: fee, Part: gGrantor, Account: g.Policy}
	}
	issuerB := lib.ExBeneficiary{ID: iID, Fee: 200, Part: aIssuer, Account: a.Policy}
	issuance := func() *actypes.MsgRecordCredentialIssuance {
		return &actypes.MsgRecordCredentialIssuance{Corporation: a.Policy, Signer: aAddr, ExchangeId: lib.ExchangeID(), SchemaId: e.SchemaID,
			IssuerAccreditationId: iID, CredentialDigest: lib.Digest(lib.Unique("x745"))}
	}
	presentation := func(vua uint64) *actypes.MsgRecordCredentialPresentation {
		return &actypes.MsgRecordCredentialPresentation{Corporation: v.Policy, Signer: vAddr, ExchangeId: lib.ExchangeID(), SchemaId: e.SchemaID,
			VerifierVsId: vVS, IssuerAccreditationId: iID, VuaIssuerAccreditationId: vua}
	}
	zero := math.LegacyZeroDec()
	s, err := lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootB(1000), igB(400))
	if err != nil {
		return err
	}
	rec.Record("issuance paying the root and the grantor", aAcct, issuance(), s, a.Policy, aVS, aIssuer, nil)
	if _, err := setExclusion(e.Corporation, gGrantor, true); err != nil {
		return err
	}
	acc, err := lib.ExAccreditation(client, ctx, igID)
	c.Check("an excluded participation keeps its entries in state", err == nil && acc != nil, err)
	got, err := lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID, IssuerAccreditationId: iID})
	c.Check("Find Beneficiaries skips the barred grantor and goes on to the root", err == nil && lib.ExSameIDs(got, e.RootID), err, got)
	s, err = lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootB(1000))
	if err != nil {
		return err
	}
	rec.Record("issuance under a barred grantor pays the root only", aAcct, issuance(), s, a.Policy, aVS, aIssuer, nil)
	s, err = lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootB(600), issuerB)
	if err != nil {
		return err
	}
	rec.Record("presentation under a barred grantor pays the root and the issuer", vAcct, presentation(0), s, v.Policy, vVS, vVerifier, nil)

	if _, err := setExclusion(e.Corporation, aIssuer, true); err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, aAcct, issuance())
	c.Check("the entry of an excluded participation issues nothing", lib.ErrIs(err, actypes.ErrAccreditationNotActive), err)
	got, err = lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID, Verification: true, IssuerAccreditationId: iID, VerifierVsId: vVS})
	c.Check("Find Beneficiaries leaves out a barred issuer", err == nil && lib.ExSameIDs(got, e.RootID), err, got)
	s, err = lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootB(600))
	if err != nil {
		return err
	}
	rec.Record("a credential of a barred issuer is still presented, the issuer paid nothing", vAcct, presentation(0), s, v.Policy, vVS, vVerifier, nil)
	for _, p := range []tdtypes.Participation{aIssuer, gGrantor} {
		if _, err := setExclusion(e.Corporation, p, false); err != nil {
			return err
		}
	}
	c.Check("lifting keeps the deposits that list entries", deposit(aIssuer) != nil && deposit(gGrantor) != nil && bar(a.ID) == nil && bar(g.ID) == nil)
	s, err = lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootB(1000), igB(400))
	if err != nil {
		return err
	}
	rec.Record("the lifted entries resume", aAcct, issuance(), s, a.Policy, aVS, aIssuer, nil)

	// A barred VUA issuer is paid no reward, and the exchange goes through.
	wB := lib.ExBeneficiary{ID: wID, Part: wIssuer, Account: w.Policy}
	s, err = lib.ExSettle(client, ctx, lib.ExNative, zero, rate, &params.VuaRewardRate, rootB(600), igB(300), issuerB)
	if err != nil {
		return err
	}
	rec.Record("presentation paying a VUA reward", vAcct, presentation(wID), s, v.Policy, vVS, vVerifier, &wB)
	if _, err := setExclusion(e.Corporation, wIssuer, true); err != nil {
		return err
	}
	s, err = lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootB(600), igB(300), issuerB)
	if err != nil {
		return err
	}
	evs = rec.Record("presentation naming a barred VUA issuer: no reward", vAcct, presentation(wID), s, v.Policy, vVS, vVerifier, &wB)
	c.Check("the event still names the VUA issuer entry", evs.First(actypes.EventTypeCredentialPresentation).Uint("vua_issuer_accreditation_id") == wID)
	if _, err := setExclusion(e.Corporation, wIssuer, false); err != nil {
		return err
	}
	return c.Err()
}
