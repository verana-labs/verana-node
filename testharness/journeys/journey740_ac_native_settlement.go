package journeys

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func init() {
	Register(Journey{ID: 740, Area: "ex", Name: "Exchange settlement in native denom: grantor branches, discounts, per-share rounding, VUA reward, budget and funding",
		Run: RunExNativeSettlementJourney})
}

// exGrantorModes puts issuers and verifiers of a schema under grantor onboarding.
func exGrantorModes(m *cstypes.MsgCreateCredentialSchema) {
	m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	m.VerifierOnboardingMode = uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
}

// RunExNativeSettlementJourney covers Record Credential Issuance and Presentation priced in the native denom along
// grantor branches ([MOD-AC-MSG-17]): the beneficiaries of each exchange, the discount of the payer's entry, fees,
// deposits and rewards rounded per share, the mints, the VS account budget and the funding check.
func RunExNativeSettlementJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	dec := math.LegacyMustNewDecFromStr
	e, err := lib.NewEcosystem(client, ctx, "x740_e", exGrantorModes, &actypes.MsgCreateRootAccreditation{IssuanceFees: 1001, VerificationFees: 701},
		detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION)
	if err != nil {
		return err
	}
	onboarding := []detypes.MsgType{detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING}
	ig, err := lib.NewParticipant(client, ctx, "x740_ig", e.ID, onboarding...)
	if err != nil {
		return err
	}
	vg, err := lib.NewParticipant(client, ctx, "x740_vg", e.ID, onboarding...)
	if err != nil {
		return err
	}
	is, err := lib.NewParticipant(client, ctx, "x740_i", e.ID, onboarding...)
	if err != nil {
		return err
	}
	ve, err := lib.NewParticipant(client, ctx, "x740_v", e.ID, onboarding...)
	if err != nil {
		return err
	}
	w, err := lib.NewParticipant(client, ctx, "x740_w", e.ID, onboarding...)
	if err != nil {
		return err
	}
	budget := lib.Uvna(math.NewInt(10_000_000))
	iVS, iAcct, iAddr, err := is.NewVSAccount(client, ctx, "x740_ivs", budget, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE)
	if err != nil {
		return err
	}
	vVS, vAcct, vAddr, err := ve.NewVSAccount(client, ctx, "x740_vvs", budget, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION)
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

	// The tree: root → issuer grantor → issuer, root → verifier grantor → verifier. An entry's own fee is never charged
	// to the exchange it pays for.
	igID, err := lib.ExOnboard(client, ctx, ig, e.Corporation, tdtypes.AccreditationRole_ISSUER_GRANTOR, e.RootID, ig.VsID, nil,
		&actypes.MsgValidateOnboarding{IssuanceFees: 401, VerificationFees: 301, IssuanceFeeDiscount: dec("0.5")})
	if err != nil {
		return err
	}
	iID, err := lib.ExStartOnboarding(client, ctx, is, tdtypes.AccreditationRole_ISSUER, igID, iVS, nil)
	if err != nil {
		return err
	}
	validateI := func(discount string) error {
		_, err := ig.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: ig.Policy, Signer: ig.DelegateAddr, Id: iID, IssuanceFees: 9999, VerificationFees: 251,
			IssuanceFeeDiscount: dec(discount), VerificationFeeDiscount: math.LegacyZeroDec()})
		return err
	}
	err = validateI("0.6")
	c.Check("an issuer's issuance_fee_discount above its grantor's refused", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "issuance_fee_discount"), err)
	if err := validateI("0.25"); err != nil {
		return err
	}
	vgID, err := lib.ExOnboard(client, ctx, vg, e.Corporation, tdtypes.AccreditationRole_VERIFIER_GRANTOR, e.RootID, vg.VsID, nil,
		&actypes.MsgValidateOnboarding{IssuanceFees: 50, VerificationFees: 161, VerificationFeeDiscount: dec("0.4")})
	if err != nil {
		return err
	}
	vID, err := lib.ExOnboard(client, ctx, ve, vg, tdtypes.AccreditationRole_VERIFIER, vgID, vVS, nil,
		&actypes.MsgValidateOnboarding{VerificationFees: 8888, VerificationFeeDiscount: dec("0.1")})
	if err != nil {
		return err
	}
	tooHigh := params.VuaRewardRate.Add(dec("0.01"))
	_, err = lib.ExStartOnboarding(client, ctx, w, tdtypes.AccreditationRole_ISSUER, igID, w.VsID, &tooHigh)
	c.Check("a vua_reward_rate above the global rate refused", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "vua_reward_rate"), err)
	wRate := dec("0.02")
	wID, err := lib.ExOnboard(client, ctx, w, ig, tdtypes.AccreditationRole_ISSUER, igID, w.VsID, &wRate, nil)
	if err != nil {
		return err
	}
	pending, err := lib.ExStartOnboarding(client, ctx, ve, tdtypes.AccreditationRole_ISSUER, igID, ve.VsID, nil)
	if err != nil {
		return err
	}
	acc, err := lib.ExAccreditation(client, ctx, wID)
	c.Check("the VUA vendor's entry carries its own rate", err == nil && acc != nil && acc.VuaRewardRate != nil && acc.VuaRewardRate.Equal(wRate), err, acc)

	root := func(fee uint64) lib.ExBeneficiary {
		return lib.ExBeneficiary{ID: e.RootID, Fee: fee, Part: part(e.VsID, tdtypes.AccreditationRole_ECOSYSTEM), Account: e.Policy}
	}
	igB := func(fee uint64) lib.ExBeneficiary {
		return lib.ExBeneficiary{ID: igID, Fee: fee, Part: part(ig.VsID, tdtypes.AccreditationRole_ISSUER_GRANTOR), Account: ig.Policy}
	}
	issuerB := lib.ExBeneficiary{ID: iID, Fee: 251, Part: part(iVS, tdtypes.AccreditationRole_ISSUER), Account: is.Policy}
	vgB := lib.ExBeneficiary{ID: vgID, Fee: 161, Part: part(vg.VsID, tdtypes.AccreditationRole_VERIFIER_GRANTOR), Account: vg.Policy}
	issuerPayer, verifierPayer := part(iVS, tdtypes.AccreditationRole_ISSUER), part(vVS, tdtypes.AccreditationRole_VERIFIER)

	// Find Beneficiaries: the ancestors of the issuer for an issuance, of both branches and the issuer for a presentation.
	got, err := lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID, IssuerAccreditationId: iID})
	c.Check("Find Beneficiaries of an issuance: the issuer's ancestors, not the issuer", err == nil && lib.ExSameIDs(got, e.RootID, igID), err, got)
	got, err = lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID, Verification: true, IssuerAccreditationId: iID, VerifierAccreditationId: vID})
	c.Check("Find Beneficiaries of a presentation: both branches and the issuer, not the verifier", err == nil && lib.ExSameIDs(got, e.RootID, igID, iID, vgID), err, got)
	got, err = lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID, Verification: true, IssuerAccreditationId: iID})
	c.Check("Find Beneficiaries of a presentation to a VUA: the issuer branch and the root", err == nil && lib.ExSameIDs(got, e.RootID, igID, iID), err, got)
	got, err = lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID, IssuerAccreditationId: pending})
	c.Check("Find Beneficiaries accepts an issuer entry still pending", err == nil && lib.ExSameIDs(got, e.RootID, igID), err, got)
	_, err = lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID, Verification: true, IssuerAccreditationId: iID, VerifierVsId: vVS})
	c.Check("Find Beneficiaries refuses the service entry of a verifier that holds an active entry", err != nil, got)
	_, err = lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID, Verification: true, IssuerAccreditationId: iID, VerifierAccreditationId: pending})
	c.Check("Find Beneficiaries refuses a verifier entry of another role", err != nil, err)
	_, err = lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID, IssuerAccreditationId: iID, IssuerVsId: iVS})
	c.Check("Find Beneficiaries refuses two issuer references", err != nil, err)

	// Issuance: root and issuer grantor paid, each share discounted by the issuer's 25% and rounded down.
	until := lib.ChainNow(client, ctx).Add(48 * time.Hour).Truncate(time.Second)
	issuance := func(digest []byte) *actypes.MsgRecordCredentialIssuance {
		return &actypes.MsgRecordCredentialIssuance{Corporation: is.Policy, Signer: iAddr, ExchangeId: lib.ExchangeID(), SchemaId: e.SchemaID,
			IssuerAccreditationId: iID, CredentialDigest: digest}
	}
	s, err := lib.ExSettle(client, ctx, lib.ExNative, dec("0.25"), rate, nil, root(1001), igB(401))
	if err != nil {
		return err
	}
	c.Check("issuance shares: 1001 and 401 discounted by 25% are 750 and 300, deposits 37 and 15",
		s.Shares[0].Priced.Int64() == 750 && s.Shares[1].Priced.Int64() == 300 && s.Shares[0].Deposit.Int64() == 37 && s.Shares[1].Deposit.Int64() == 15, s)
	d1 := lib.Digest(lib.Unique("x740-1"))
	msg := issuance(d1)
	evs := rec.Record("issuance by the issuer entry", iAcct, msg, s, is.Policy, iVS, issuerPayer, nil)
	ev := evs.First(actypes.EventTypeCredentialIssuance)
	c.Check("credential_issuance event carries the exchange, the entry and the digest, nothing else", ev["exchange_id"] == msg.ExchangeId &&
		ev.Uint("schema_id") == e.SchemaID && ev.Uint("issuer_accreditation_id") == iID && ev["credential_digest"] == base64.StdEncoding.EncodeToString(d1) &&
		ev["now"] != "" && ev["issuer_vs_id"] == "" && ev["credential_valid_until"] == "" && ev["vua_issuer_accreditation_id"] == "", ev)
	_, err = ditypes.NewQueryClient(client.Context()).GetDigest(ctx, &ditypes.QueryGetDigestRequest{Digest: d1})
	c.Check("a DIGEST schema keeps no Digest entry", c.Absent(err), err)

	// Presentation: four beneficiaries, each discounted by the verifier's 10%.
	presentation := func(issuer uint64) *actypes.MsgRecordCredentialPresentation {
		return &actypes.MsgRecordCredentialPresentation{Corporation: ve.Policy, Signer: vAddr, ExchangeId: lib.ExchangeID(), SchemaId: e.SchemaID,
			VerifierAccreditationId: vID, IssuerAccreditationId: issuer}
	}
	s, err = lib.ExSettle(client, ctx, lib.ExNative, dec("0.1"), rate, nil, root(701), igB(301), issuerB, vgB)
	if err != nil {
		return err
	}
	pmsg := presentation(iID)
	evs = rec.Record("presentation by the verifier entry", vAcct, pmsg, s, ve.Policy, vVS, verifierPayer, nil)
	ev = evs.First(actypes.EventTypeCredentialPresentation)
	c.Check("credential_presentation event carries the exchange and both entries", ev["exchange_id"] == pmsg.ExchangeId && ev.Uint("verifier_accreditation_id") == vID &&
		ev.Uint("issuer_accreditation_id") == iID && ev["verifier_vs_id"] == "" && ev["issuer_vs_id"] == "" && ev["presentation_digest"] == "" && ev["now"] != "", ev)

	// VUA reward at the vendor's own rate, accumulated per share: 12+5+4+2 = 23, not 2% of 1269.
	wB := lib.ExBeneficiary{ID: wID, Part: part(w.VsID, tdtypes.AccreditationRole_ISSUER), Account: w.Policy}
	s, err = lib.ExSettle(client, ctx, lib.ExNative, dec("0.1"), rate, &wRate, root(701), igB(301), issuerB, vgB)
	if err != nil {
		return err
	}
	c.Check("VUA reward accumulated per share", s.Reward.Int64() == 23 && s.RewardDeposit.Int64() == 1, s)
	pmsg = presentation(iID)
	pmsg.VuaIssuerAccreditationId = wID
	evs = rec.Record("presentation naming a VUA issuer entry with its own rate", vAcct, pmsg, s, ve.Policy, vVS, verifierPayer, &wB)
	c.Check("the presentation event names the VUA issuer entry", evs.First(actypes.EventTypeCredentialPresentation).Uint("vua_issuer_accreditation_id") == wID)

	// The issuer's own entry as VUA issuer entry: the global rate, paid to the payer itself.
	selfB := lib.ExBeneficiary{ID: iID, Part: issuerPayer, Account: is.Policy}
	s, err = lib.ExSettle(client, ctx, lib.ExNative, dec("0.25"), rate, &params.VuaRewardRate, root(1001), igB(401))
	if err != nil {
		return err
	}
	msg = issuance(lib.Digest(lib.Unique("x740-vua")))
	msg.VuaIssuerAccreditationId = iID
	rec.Record("issuance naming the issuer's own entry as VUA issuer entry, at the global rate", iAcct, msg, s, is.Policy, iVS, issuerPayer, &selfB)

	// Refusals.
	send := func(signer string, m sdk.Msg) error {
		a := iAcct
		if signer == vAddr {
			a = vAcct
		}
		_, err := lib.Send(client, ctx, a, m)
		return err
	}
	bad := issuance(lib.Digest(lib.Unique("x740-bad")))
	bad.VuaIssuerAccreditationId = igID
	c.Check("a VUA issuer entry of another role refused", lib.ErrIs(send(iAddr, bad), actypes.ErrInvalidAccreditation, "not an ISSUER entry"))
	bad = issuance(lib.Digest(lib.Unique("x740-bad")))
	bad.VuaIssuerAccreditationId = pending
	c.Check("a VUA issuer entry not yet effective refused", lib.ErrIs(send(iAddr, bad), actypes.ErrNotEffective))
	bad = issuance(lib.Digest(lib.Unique("x740-bad")))
	bad.VuaIssuerAccreditationId = 1 << 40
	c.Check("a VUA issuer entry that does not exist refused", lib.ErrIs(send(iAddr, bad), actypes.ErrAccreditationNotFound))
	bad = issuance(lib.Digest(lib.Unique("x740-bad")))
	bad.IssuerAccreditationId, bad.IssuerVsId = 0, iVS
	c.Check("the issuer's service entry refused under grantor onboarding", lib.ErrIs(send(iAddr, bad), actypes.ErrInvalidExchange, "GRANTOR_ONBOARDING_PROCESS"))
	bad = issuance(lib.Digest(lib.Unique("x740-bad")))
	bad.IssuerAccreditationId = igID
	c.Check("an issuer reference of another role refused", lib.ErrIs(send(iAddr, bad), actypes.ErrInvalidAccreditation, "is not a ISSUER entry"))
	bad = issuance(nil)
	c.Check("a DIGEST schema requires the credential digest", lib.ErrIs(send(iAddr, bad), actypes.ErrInvalidExchange, "credential_digest"))
	bad = issuance(lib.Digest(lib.Unique("x740-bad")))
	bad.CredentialValidUntil = &until
	c.Check("credential_valid_until refused outside REVOCABLE_DIGEST", lib.ErrIs(send(iAddr, bad), actypes.ErrInvalidExchange, "credential_valid_until"))
	bad = issuance(bytes.Repeat([]byte{7}, 64))
	c.Check("a 64-byte digest refused under sha384", lib.ErrIs(send(iAddr, bad), actypes.ErrInvalidExchange, "credential_digest"))
	bad = issuance(lib.Digest(lib.Unique("x740-bad")))
	bad.SchemaId = 1 << 40
	c.Check("an unknown schema refused", send(iAddr, bad) != nil)
	bad = issuance(lib.Digest(lib.Unique("x740-bad")))
	bad.IssuerVsId = iVS
	c.Check("two issuer references refused", lib.ErrHas(send(iAddr, bad), "exactly one of issuer_accreditation_id and issuer_vs_id"))
	bad = issuance(lib.Digest(lib.Unique("x740-bad")))
	bad.Signer = vAddr
	c.Check("the verifier's VS account cannot record the issuer's issuance", lib.ErrIs(send(vAddr, bad), detypes.ErrVSAccountNotAuthorized))
	bad = issuance(lib.Digest(lib.Unique("x740-bad")))
	bad.Corporation = ve.Policy
	c.Check("an issuance on behalf of another corporation refused", lib.ErrIs(send(iAddr, bad), detypes.ErrVSAccountNotAuthorized))
	pbad := presentation(pending)
	c.Check("a presentation of a credential of an entry not yet effective refused", lib.ErrIs(send(vAddr, pbad), actypes.ErrNotEffective))
	pbad = presentation(iID)
	pbad.VerifierAccreditationId, pbad.VerifierVsId = 0, vVS
	c.Check("the verifier's service entry refused under grantor onboarding", lib.ErrIs(send(vAddr, pbad), actypes.ErrInvalidExchange, "GRANTOR_ONBOARDING_PROCESS"))
	pbad = presentation(iID)
	pbad.VerifierVsId = vVS
	c.Check("two verifier references refused", lib.ErrHas(send(vAddr, pbad), "exactly one of verifier_accreditation_id and verifier_vs_id"))
	pbad = presentation(0)
	pbad.IssuerVsId = iVS
	c.Check("the issuer's service entry refused while it holds an active entry", lib.ErrIs(send(vAddr, pbad), actypes.ErrInvalidExchange, "holds active accreditation"))

	// The budget of an entry bounds what its VS account spends: exactly enough passes, then nothing does.
	exact, err := lib.ExSettle(client, ctx, lib.ExNative, math.LegacyZeroDec(), rate, nil, root(1001), igB(401))
	if err != nil {
		return err
	}
	bVS, bAcct, bAddr, err := is.NewVSAccount(client, ctx, "x740_bvs", exact.Totals, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE)
	if err != nil {
		return err
	}
	bID, err := lib.ExOnboard(client, ctx, is, ig, tdtypes.AccreditationRole_ISSUER, igID, bVS, nil, nil)
	if err != nil {
		return err
	}
	bmsg := func() *actypes.MsgRecordCredentialIssuance {
		return &actypes.MsgRecordCredentialIssuance{Corporation: is.Policy, Signer: bAddr, ExchangeId: lib.ExchangeID(), SchemaId: e.SchemaID,
			IssuerAccreditationId: bID, CredentialDigest: lib.Digest(lib.Unique("x740-b"))}
	}
	rec.Record("issuance using the whole budget of its entry", bAcct, bmsg(), exact, is.Policy, bVS, part(bVS, tdtypes.AccreditationRole_ISSUER), nil)
	left, err := lib.ExBudget(client, ctx, bVS)
	c.Check("the budget is spent", err == nil && left.IsZero(), err, left)
	before := c.Balance(client, ctx, is.Policy)
	_, err = lib.Send(client, ctx, bAcct, bmsg())
	c.Check("an issuance beyond the remaining budget refused, nothing moved", err != nil && c.Balance(client, ctx, is.Policy).Equal(before), err)

	// The funding account must cover the totals: one uvna short is refused, the exact amount passes.
	s, err = lib.ExSettle(client, ctx, lib.ExNative, dec("0.25"), rate, nil, root(1001), igB(401))
	if err != nil {
		return err
	}
	need := s.Totals.AmountOf("uvna")
	held := c.Balance(client, ctx, is.Policy)
	if _, err := is.Propose(client, ctx, &banktypes.MsgSend{FromAddress: is.Policy, ToAddress: lib.PlatformFaucetAddress(client), Amount: lib.Uvna(held.Sub(need).AddRaw(1))}); err != nil {
		return fmt.Errorf("drain the issuer corporation: %w", err)
	}
	_, err = lib.Send(client, ctx, iAcct, issuance(lib.Digest(lib.Unique("x740-short"))))
	c.Check("an issuance the funding account cannot cover refused", lib.ErrIs(err, detypes.ErrNoFundingAccount), err)
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, is.Policy, lib.Uvna(math.OneInt())); err != nil {
		return err
	}
	rec.Record("an issuance the funding account covers exactly", iAcct, issuance(lib.Digest(lib.Unique("x740-exact"))), s, is.Policy, iVS, issuerPayer, nil)
	c.Check("the payer corporation is left with nothing", c.Balance(client, ctx, is.Policy).IsZero(), c.Balance(client, ctx, is.Policy))
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, is.Policy, lib.Uvna(held)); err != nil {
		return err
	}

	// A walk that reaches a revoked validator stops there and adds the root; the issuer's entry stays active.
	if _, err := e.Send(client, ctx, &actypes.MsgRevokeAccreditation{Corporation: e.Policy, Signer: e.DelegateAddr, Id: igID}); err != nil {
		return err
	}
	got, err = lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID, IssuerAccreditationId: iID})
	c.Check("Find Beneficiaries stops at a revoked validator and adds the root", err == nil && lib.ExSameIDs(got, e.RootID), err, got)
	if s, err = lib.ExSettle(client, ctx, lib.ExNative, dec("0.25"), rate, nil, root(1001)); err != nil {
		return err
	}
	rec.Record("issuance under a revoked grantor pays the root only", iAcct, issuance(lib.Digest(lib.Unique("x740-orphan"))), s, is.Policy, iVS, issuerPayer, nil)
	if s, err = lib.ExSettle(client, ctx, lib.ExNative, dec("0.1"), rate, nil, root(701), issuerB, vgB); err != nil {
		return err
	}
	rec.Record("presentation under a revoked grantor pays the root, the issuer and the verifier grantor", vAcct, presentation(iID), s, ve.Policy, vVS, verifierPayer, nil)
	return c.Err()
}
