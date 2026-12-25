package journeys

import (
	"context"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func init() {
	Register(Journey{ID: 746, Area: "ex", Name: "Network debt and exclusion of a corporation: exchanges, beneficiaries, VUA reward and participation slash",
		Run: RunExNetworkBarJourney, Needs: []string{"council"}})
}

// RunExNetworkBarJourney covers a corporation barred by the network ([MOD-TD-MSG-5], [MOD-TD-MSG-8]) in the methods of
// this area: its entries are not active, it records no exchange, it is paid no fee and no VUA reward, an ecosystem
// cannot slash it until its network debt is repaid ([MOD-AC-MSG-12-2-1]), and it acts again once repaid or lifted.
func RunExNetworkBarJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "x746_e", nil, &actypes.MsgCreateRootAccreditation{IssuanceFees: 1000, VerificationFees: 500},
		detypes.MsgType_MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "x746_a", e.ID, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION, detypes.MsgType_MSG_TYPE_REPAY_SLASH)
	if err != nil {
		return err
	}
	v, err := lib.NewParticipant(client, ctx, "x746_v", e.ID)
	if err != nil {
		return err
	}
	budget := lib.Uvna(math.NewInt(10_000_000))
	aVS, aAcct, aAddr, err := a.NewVSAccount(client, ctx, "x746_avs", budget, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE)
	if err != nil {
		return err
	}
	vVS, vAcct, vAddr, err := v.NewVSAccount(client, ctx, "x746_vvs", budget, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION)
	if err != nil {
		return err
	}
	evs, err := a.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: a.Policy, Signer: a.DelegateAddr, Role: tdtypes.AccreditationRole_ISSUER,
		ValidatorAccreditationId: e.RootID, VsId: aVS, VerificationFees: 300})
	if err != nil {
		return err
	}
	iID, err := evs.First(actypes.EventTypeSelfCreateAccreditation).ID("accreditation_id")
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
	rate, zero := params.TrustDepositRate, math.LegacyZeroDec()
	rec := &lib.ExRecorder{C: &c, Client: client, Ctx: ctx, Price: price}
	part := func(vsID uint64, role tdtypes.AccreditationRole) tdtypes.Participation {
		return tdtypes.Participation{VsId: vsID, SchemaId: e.SchemaID, Role: role}
	}
	rootB := func(fee uint64) lib.ExBeneficiary {
		return lib.ExBeneficiary{ID: e.RootID, Fee: fee, Part: part(e.VsID, tdtypes.AccreditationRole_ECOSYSTEM), Account: e.Policy}
	}
	aIssuer, vVerifier := part(aVS, tdtypes.AccreditationRole_ISSUER), part(vVS, tdtypes.AccreditationRole_VERIFIER)
	issuerB := lib.ExBeneficiary{ID: iID, Fee: 300, Part: aIssuer, Account: a.Policy}
	vuaB := lib.ExBeneficiary{ID: iID, Part: aIssuer, Account: a.Policy}
	issuance := func(byEntry bool) *actypes.MsgRecordCredentialIssuance {
		m := &actypes.MsgRecordCredentialIssuance{Corporation: a.Policy, Signer: aAddr, ExchangeId: lib.ExchangeID(), SchemaId: e.SchemaID,
			CredentialDigest: lib.Digest(lib.Unique("x746"))}
		if byEntry {
			m.IssuerAccreditationId = iID
		} else {
			m.IssuerVsId = aVS
		}
		return m
	}
	presentation := func() *actypes.MsgRecordCredentialPresentation {
		return &actypes.MsgRecordCredentialPresentation{Corporation: v.Policy, Signer: vAddr, ExchangeId: lib.ExchangeID(), SchemaId: e.SchemaID,
			VerifierVsId: vVS, IssuerAccreditationId: iID, VuaIssuerAccreditationId: iID}
	}
	trustDeposit := func() *tdtypes.TrustDeposit {
		td, err := lib.ExTrustDeposit(client, ctx, a.ID)
		if err != nil {
			c.Check("query the trust deposit", false, err)
		}
		return td
	}

	s, err := lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootB(1000))
	if err != nil {
		return err
	}
	rec.Record("issuance before any sanction", aAcct, issuance(true), s, a.Policy, aVS, aIssuer, nil)
	d0, _, err := lib.ExParticipation(client, ctx, aIssuer)
	if err != nil || d0 == nil {
		return err
	}
	td0 := trustDeposit()

	// A network slash bars the corporation: no exchange, no fee, no reward, no ecosystem slash.
	if err := lib.CouncilAct(client, ctx, "slash a corporation", &tdtypes.MsgSlashTrustDeposit{Signer: lib.CouncilAuthority(), CorporationId: a.ID,
		Percent: math.LegacyMustNewDecFromStr("0.5")}); err != nil {
		return err
	}
	td1 := trustDeposit()
	d1, _, _ := lib.ExParticipation(client, ctx, aIssuer)
	c.Check("the network debt is on the trust deposit, the participation untouched", td0 != nil && td1 != nil && td1.UnrepaidSlash.IsPositive() &&
		td1.Tu.Add(td1.UnrepaidSlash).Equal(td0.Tu) && td1.SlashCount == 1 && d1 != nil && d1.Tu.Equal(d0.Tu) && d1.UnrepaidSlash.IsZero(), td1, d1)
	_, err = lib.Send(client, ctx, aAcct, issuance(true))
	c.Check("the entry of a corporation with a network debt is not active", lib.ErrIs(err, actypes.ErrAccreditationNotActive), err)
	_, err = lib.Send(client, ctx, aAcct, issuance(false))
	c.Check("nor does its service entry record an issuance", lib.ErrIs(err, actypes.ErrBarred, "corporation"), err)
	got, err := lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID, Verification: true, IssuerAccreditationId: iID, VerifierVsId: vVS})
	c.Check("Find Beneficiaries leaves out the entry of a barred corporation", err == nil && lib.ExSameIDs(got, e.RootID), err, got)
	if s, err = lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootB(500)); err != nil {
		return err
	}
	rec.Record("presentation of its credential: no issuer fee, no VUA reward", vAcct, presentation(), s, v.Policy, vVS, vVerifier, &vuaB)
	_, err = e.Send(client, ctx, &actypes.MsgSlashParticipationTrustDeposit{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: aVS, SchemaId: e.SchemaID,
		Role: tdtypes.AccreditationRole_ISSUER, Percent: math.LegacyMustNewDecFromStr("0.5")})
	c.Check("the ecosystem cannot slash while the network debt is open", lib.ErrIs(err, tdtypes.ErrOpenNetworkDebt), err)

	// Repaying the network debt lifts the bar.
	repay := exRepayAmount(td1.UnrepaidFiat, price)
	before := c.Balance(client, ctx, a.Policy)
	evs, err = a.Send(client, ctx, &tdtypes.MsgRepaySlash{Corporation: a.Policy, Signer: a.DelegateAddr})
	ev := evs.First(tdtypes.EventTypeRepaySlash)
	td2 := trustDeposit()
	c.Check("the corporation repays its network debt", err == nil && ev.Uint("corporation_id") == a.ID && ev["vs_id"] == "" && ev["repay_amount"] == repay.String() &&
		before.Sub(c.Balance(client, ctx, a.Policy)).Equal(repay) && td2 != nil && td2.UnrepaidSlash.IsZero() && td2.Tu.Equal(td0.Tu) && td2.SlashCount == 1, err, ev, td2)
	if s, err = lib.ExSettle(client, ctx, lib.ExNative, zero, rate, &params.VuaRewardRate, rootB(500), issuerB); err != nil {
		return err
	}
	rec.Record("once repaid, its entry is paid again with the VUA reward", vAcct, presentation(), s, v.Policy, vVS, vVerifier, &vuaB)

	// A network exclusion bars it the same way until lifted.
	if err := lib.CouncilAct(client, ctx, "exclude a corporation", &tdtypes.MsgSetCorporationExclusion{Signer: lib.CouncilAuthority(), CorporationId: a.ID, Excluded: true}); err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, aAcct, issuance(true))
	c.Check("the entry of an excluded corporation is not active", lib.ErrIs(err, actypes.ErrAccreditationNotActive), err)
	_, err = e.Send(client, ctx, &actypes.MsgSlashParticipationTrustDeposit{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: aVS, SchemaId: e.SchemaID,
		Role: tdtypes.AccreditationRole_ISSUER, Percent: math.LegacyMustNewDecFromStr("0.5")})
	c.Check("an excluded corporation without network debt can still be slashed by the ecosystem", err == nil, err)
	acc, err := lib.ExAccreditation(client, ctx, iID)
	c.Check("the slash revoked its entry", err == nil && acc == nil, err, acc)
	if err := lib.CouncilAct(client, ctx, "lift the exclusion", &tdtypes.MsgSetCorporationExclusion{Signer: lib.CouncilAuthority(), CorporationId: a.ID, Excluded: false}); err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, aAcct, issuance(false))
	c.Check("once the network exclusion is lifted, the slashed participation stays barred", lib.ErrIs(err, actypes.ErrBarred, "participation"), err)
	return c.Err()
}
