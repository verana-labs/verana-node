package journeys

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// RunExchangesJourney covers Record Credential Issuance and Presentation: who is paid, what the
// payer and the VS account budget are debited, the trust units minted, the digests anchored, and
// a sponsored payer.
func RunExchangesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "xc_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.CredentialAnchoring = uint32(cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST)
	}, &actypes.MsgCreateRootAccreditation{IssuanceFees: 1_000_000, VerificationFees: 500_000}, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST)
	if err != nil {
		return err
	}
	native, nativeRoot := e.SchemaID, e.RootID
	currency, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return err
	}
	hour := time.Hour
	fiat, err := e.CreateSchema(client, ctx, e.ID, func(m *cstypes.MsgCreateCredentialSchema) {
		m.PricingAssetType, m.PricingAsset, m.PresentationValidityPeriod = uint32(cstypes.PricingAssetType_FIAT), currency, &hour
	})
	if err != nil {
		return err
	}
	if _, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: fiat, IssuanceFees: 100, VerificationFees: 50}); err != nil {
		return err
	}
	i, err := lib.NewParticipant(client, ctx, "xc_i", e.ID, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION)
	if err != nil {
		return err
	}
	params, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	bound := func(v math.Int) math.Int {
		return math.LegacyNewDecFromInt(v).Mul(params.TrustDepositRate).TruncateInt()
	}
	fiatNative, err := lib.NativePrice(client, ctx, cstypes.PricingAssetType_FIAT, currency, math.NewInt(100))
	if err != nil {
		return err
	}
	fee := math.NewInt(1_000_000)
	debit := fee.Add(bound(fee))
	vsID, acct, acctAddr, err := i.NewVSAccount(client, ctx, "xc_vs", lib.Uvna(debit.MulRaw(10).Add(fiatNative)),
		detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION)
	if err != nil {
		return err
	}
	balance := func(addr string) math.Int { return c.Balance(client, ctx, addr) }
	budget := func() sdk.Coins {
		r, err := vstypes.NewQueryClient(client.Context()).GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: vsID})
		if err != nil || r.Budget == nil {
			return nil
		}
		return r.Budget.RemainingSpend
	}
	beneficiaries := func(req *actypes.QueryFindBeneficiariesRequest) string {
		r, err := actypes.NewQueryClient(client.Context()).FindBeneficiaries(ctx, req)
		if err != nil {
			return "error: " + err.Error()
		}
		var ids []string
		for _, a := range r.Accreditations {
			ids = append(ids, strconv.FormatUint(a.Id, 10))
		}
		return strings.Join(ids, ",")
	}
	record := func(msg sdk.Msg) (lib.Events, error) { return lib.Send(client, ctx, acct, msg) }
	issuance := func(schema, issuerEntry, issuerVS uint64, digest []byte, until *time.Time) *actypes.MsgRecordCredentialIssuance {
		return &actypes.MsgRecordCredentialIssuance{Corporation: i.Policy, Signer: acctAddr, ExchangeId: lib.ExchangeID(), SchemaId: schema,
			IssuerAccreditationId: issuerEntry, IssuerVsId: issuerVS, CredentialDigest: digest, CredentialValidUntil: until}
	}
	until := lib.ChainNow(client, ctx).Add(48 * time.Hour).Truncate(time.Second)

	// Native issuance by the service entry: the root is paid, the digest anchored.
	d1 := lib.Digest(lib.Unique("xc-1"))
	rootBefore, payerBefore, budgetBefore := balance(e.Policy), balance(i.Policy), budget()
	msg := issuance(native, 0, vsID, d1, &until)
	evs, err := record(msg)
	c.Check("native issuance by the service entry", err == nil, err)
	c.Check("root paid the fee net of its deposit", balance(e.Policy).Sub(rootBefore).Equal(fee.Sub(bound(fee))), balance(e.Policy).Sub(rootBefore))
	c.Check("payer debited the fee and its own deposit", payerBefore.Sub(balance(i.Policy)).Equal(debit), payerBefore.Sub(balance(i.Policy)))
	c.Check("VS account budget consumed", budgetBefore.Sub(budget()...).Equal(lib.Uvna(debit)), budgetBefore.Sub(budget()...))
	c.Check("both deposits minted", len(evs.Of("mint_trust_units")) == 2, len(evs.Of("mint_trust_units")))
	ev := evs.First(actypes.EventTypeCredentialIssuance)
	c.Check("issuance event", ev["exchange_id"] == msg.ExchangeId && ev.Uint("issuer_vs_id") == vsID && ev["credential_valid_until"] == until.Format(time.RFC3339), ev)
	dg, err := ditypes.NewQueryClient(client.Context()).GetDigest(ctx, &ditypes.QueryGetDigestRequest{Digest: d1})
	c.Check("revocable digest anchored under the service and schema", err == nil && dg.Digest != nil && dg.Digest.VsId == vsID && dg.Digest.SchemaId == native, err, dg)

	// Once the issuer holds an entry, issuance goes through the entry.
	evs, err = i.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: i.Policy, Signer: i.DelegateAddr, Role: tdtypes.AccreditationRole_ISSUER,
		ValidatorAccreditationId: nativeRoot, VsId: vsID, VerificationFees: 200_000})
	if err != nil {
		return err
	}
	issuer, err := evs.First(actypes.EventTypeSelfCreateAccreditation).ID("accreditation_id")
	if err != nil {
		return err
	}
	_, err = record(issuance(native, 0, vsID, lib.Digest(lib.Unique("xc-2")), &until))
	c.Check("issuance by the service refused while it holds an active entry", lib.ErrHas(err, "holds active accreditation"), err)
	evs, err = record(issuance(native, issuer, 0, lib.Digest(lib.Unique("xc-3")), &until))
	c.Check("issuance by the entry", err == nil && evs.First(actypes.EventTypeCredentialIssuance).Uint("issuer_accreditation_id") == issuer, err)

	// max_trust_fees caps the discounted trust fees before any charge: 0 is a real limit.
	limited := func(limit uint64, set bool) (lib.Events, error) {
		m := issuance(native, issuer, 0, lib.Digest(lib.Unique("xc-limit")), &until)
		m.MaxTrustFeesSet, m.MaxTrustFees = set, limit
		return record(m)
	}
	payerBefore = balance(i.Policy)
	_, err = limited(fee.Uint64()-1, true)
	c.Check("trust fees above max_trust_fees refused", lib.ErrHas(err, "exceed max_trust_fees"), err)
	_, err = limited(0, true)
	c.Check("a max_trust_fees of 0 is a limit", lib.ErrHas(err, "exceed max_trust_fees"), err)
	c.Check("nothing charged by a refused exchange", balance(i.Policy).Equal(payerBefore), balance(i.Policy), payerBefore)
	_, err = limited(fee.Uint64(), true)
	c.Check("trust fees equal to max_trust_fees accepted", err == nil, err)
	_, err = limited(fee.Uint64()+1, true)
	c.Check("trust fees below max_trust_fees accepted", err == nil, err)

	// The limit is part of the amino-json signed bytes.
	price, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	signed := func(limit uint64) (*sdk.TxResponse, error) {
		m := issuance(native, issuer, 0, lib.Digest(lib.Unique("xc-amino")), &until)
		m.MaxTrustFeesSet, m.MaxTrustFees = true, limit
		const gas = 1_200_000
		return lib.BroadcastWithFee(client, ctx, acct, lib.TxFee{Gas: gas, Fee: lib.Uvna(lib.RequiredFee(price.NetworkGasPriceNative, gas)), Amino: true}, m)
	}
	over, err := signed(fee.Uint64() - 1)
	c.Check("amino-json signed exchange above its max_trust_fees refused", err == nil && lib.CodeIs(over, actypes.ErrMaxTrustFees), err, over)
	at, err := signed(fee.Uint64())
	c.Check("amino-json signed exchange at its max_trust_fees accepted", err == nil && at.Code == 0, err, at)

	_, err = i.Send(client, ctx, &actypes.MsgRecordCredentialIssuance{Corporation: i.Policy, Signer: i.DelegateAddr, ExchangeId: lib.ExchangeID(), SchemaId: native,
		IssuerAccreditationId: issuer, CredentialDigest: lib.Digest(lib.Unique("xc-4")), CredentialValidUntil: &until})
	c.Check("a delegate cannot record an exchange", lib.ErrHas(err, "not an authorized VS account"), err)
	_, err = record(issuance(native, issuer, 0, bytes.Repeat([]byte{1}, 64), &until))
	c.Check("a digest of another size refused", lib.ErrHas(err, "48 bytes"), err)
	_, err = record(issuance(native, issuer, 0, lib.Digest(lib.Unique("xc-5")), nil))
	c.Check("a revocable digest without credential_valid_until refused", lib.ErrHas(err, "credential_valid_until"), err)
	bad := issuance(native, issuer, 0, lib.Digest(lib.Unique("xc-6")), &until)
	bad.ExchangeId = "NOT-A-UUID"
	_, err = record(bad)
	c.Check("an exchange id that is no UUID refused", lib.ErrHas(err, "UUID"), err)

	// Native presentation: the root and the issuer entry are paid.
	rootBefore, payerBefore, budgetBefore = balance(e.Policy), balance(i.Policy), budget()
	evs, err = record(&actypes.MsgRecordCredentialPresentation{Corporation: i.Policy, Signer: acctAddr, ExchangeId: lib.ExchangeID(), SchemaId: native,
		VerifierVsId: vsID, IssuerAccreditationId: issuer})
	rootFee, issuerFee := math.NewInt(500_000), math.NewInt(200_000)
	deposits := bound(rootFee).Add(bound(issuerFee))
	c.Check("native presentation", err == nil, err)
	c.Check("root paid the verification fee net of its deposit", balance(e.Policy).Sub(rootBefore).Equal(rootFee.Sub(bound(rootFee))), balance(e.Policy).Sub(rootBefore))
	c.Check("payer debited the root share and the deposits, paying itself the issuer share",
		payerBefore.Sub(balance(i.Policy)).Equal(rootFee.Sub(bound(rootFee)).Add(deposits.MulRaw(2))), payerBefore.Sub(balance(i.Policy)))
	c.Check("VS account budget consumed by both fees and deposits", budgetBefore.Sub(budget()...).Equal(lib.Uvna(rootFee.Add(issuerFee).Add(deposits))), budgetBefore.Sub(budget()...))
	ev = evs.First(actypes.EventTypeCredentialPresentation)
	c.Check("presentation event", ev.Uint("verifier_vs_id") == vsID && ev.Uint("issuer_accreditation_id") == issuer, ev)
	c.Check("beneficiaries of a presentation", beneficiaries(&actypes.QueryFindBeneficiariesRequest{SchemaId: native, Verification: true, IssuerAccreditationId: issuer, VerifierVsId: vsID}) == fmt.Sprintf("%d,%d", nativeRoot, issuer))
	c.Check("beneficiaries of an issuance", beneficiaries(&actypes.QueryFindBeneficiariesRequest{SchemaId: native, IssuerAccreditationId: issuer}) == fmt.Sprint(nativeRoot))
	c.Check("a verifier in an issuance query refused", strings.HasPrefix(beneficiaries(&actypes.QueryFindBeneficiariesRequest{SchemaId: native, IssuerAccreditationId: issuer, VerifierVsId: vsID}), "error"))

	// A VS account pays its transaction fee from the corporation's fee allowance, within the gas cap of the exchange.
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	granted, grantedAddr, err := lib.Account(client, ctx, lib.Unique("xc_granted"))
	if err != nil {
		return err
	}
	presentation := &actypes.MsgRecordCredentialPresentation{Corporation: i.Policy, Signer: grantedAddr, ExchangeId: lib.ExchangeID(), SchemaId: native,
		IssuerAccreditationId: issuer}
	limit := lib.GasCap(gp, presentation)
	capFee := lib.RequiredFee(gp.NetworkGasPriceNative, limit)
	presentation.VerifierVsId, err = i.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{VsAccount: grantedAddr,
		VsAccountMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION}, VsAccountPeriod: &hour,
		VsAccountSpendLimit: lib.Uvna(debit), VsAccountFeeSpendLimit: lib.Uvna(capFee)})
	if err != nil {
		return err
	}
	payerBefore, accountBefore := balance(i.Policy), balance(grantedAddr)
	resp, err := lib.BroadcastWithFee(client, ctx, granted, lib.TxFee{Gas: limit, Fee: lib.Uvna(capFee), Granter: i.Policy}, presentation)
	c.Check("fee-granted presentation by a VS account at the gas cap", limit > 0 && err == nil && resp.Code == 0, limit, err, resp)
	c.Check("corporation paid the exchange and the fee, the VS account nothing",
		payerBefore.Sub(balance(i.Policy)).Equal(rootFee.Sub(bound(rootFee)).Add(deposits.MulRaw(2)).Add(capFee)) && balance(grantedAddr).Equal(accountBefore),
		payerBefore.Sub(balance(i.Policy)), " ", balance(grantedAddr).Sub(accountBefore))

	// FIAT pricing: deposits only; the digest stays in the event; presentations carry a digest.
	payerBefore = balance(i.Policy)
	fd := lib.Digest(lib.Unique("xc-fiat"))
	evs, err = record(issuance(fiat, 0, vsID, fd, nil))
	mints := evs.Of("mint_trust_units")
	fiatDeposit := bound(fiatNative)
	c.Check("FIAT issuance mints the payer and root deposits, each the fee at Get Price times trust_deposit_rate", err == nil && len(mints) == 2 &&
		mints[0]["amount"] == fiatDeposit.String() && mints[1]["amount"] == fiatDeposit.String(), err, mints, " expected ", fiatDeposit)
	c.Check("FIAT issuance debits the two deposits only", payerBefore.Sub(balance(i.Policy)).Equal(fiatDeposit.MulRaw(2)), payerBefore.Sub(balance(i.Policy)))
	_, err = ditypes.NewQueryClient(client.Context()).GetDigest(ctx, &ditypes.QueryGetDigestRequest{Digest: fd})
	c.Check("a DIGEST schema stores no digest", c.Absent(err), err)
	_, err = record(&actypes.MsgRecordCredentialPresentation{Corporation: i.Policy, Signer: acctAddr, ExchangeId: lib.ExchangeID(), SchemaId: fiat, VerifierVsId: vsID, IssuerVsId: vsID})
	c.Check("presentation without its digest refused", lib.ErrHas(err, "presentation_digest"), err)
	evs, err = record(&actypes.MsgRecordCredentialPresentation{Corporation: i.Policy, Signer: acctAddr, ExchangeId: lib.ExchangeID(), SchemaId: fiat, VerifierVsId: vsID, IssuerVsId: vsID,
		PresentationDigest: lib.Digest(lib.Unique("xc-presentation"))})
	c.Check("presentation with its digest", err == nil && evs.First(actypes.EventTypeCredentialPresentation)["presentation_digest"] != "", err)

	// A Verifiable User Agent entry is rewarded vua_rate of the fees, net of its own deposit.
	w, err := lib.NewParticipant(client, ctx, "xc_w", e.ID, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION)
	if err != nil {
		return err
	}
	evs, err = w.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: w.Policy, Signer: w.DelegateAddr, Role: tdtypes.AccreditationRole_ISSUER,
		ValidatorAccreditationId: nativeRoot, VsId: w.VsID})
	if err != nil {
		return err
	}
	vua, err := evs.First(actypes.EventTypeSelfCreateAccreditation).ID("accreditation_id")
	if err != nil {
		return err
	}
	reward := math.LegacyNewDecFromInt(fee).Mul(params.VuaRewardRate).TruncateInt()
	rootBefore, payerBefore, vuaBefore := balance(e.Policy), balance(i.Policy), balance(w.Policy)
	vuaIssuance := issuance(native, issuer, 0, lib.Digest(lib.Unique("xc-vua")), &until)
	vuaIssuance.VuaIssuerAccreditationId = vua
	evs, err = record(vuaIssuance)
	c.Check("issuance naming a VUA issuer entry", err == nil && len(evs.Of("mint_trust_units")) == 3, err, len(evs.Of("mint_trust_units")))
	c.Check("VUA corporation credited the reward net of its deposit", balance(w.Policy).Sub(vuaBefore).Equal(reward.Sub(bound(reward))), balance(w.Policy).Sub(vuaBefore))
	c.Check("payer debited the fee, its deposit and the reward", payerBefore.Sub(balance(i.Policy)).Equal(debit.Add(reward)), payerBefore.Sub(balance(i.Policy)))
	c.Check("root paid as without a VUA", balance(e.Policy).Sub(rootBefore).Equal(fee.Sub(bound(fee))), balance(e.Policy).Sub(rootBefore))

	// A sponsor pays the exchanges of the corporation it sponsors.
	s, err := lib.NewCorporation(client, ctx, "xc_s")
	if err != nil {
		return err
	}
	if err := s.Sponsor(client, ctx, i, &detypes.MsgGrantSponsorship{SpendLimit: lib.Uvna(math.NewInt(50_000_000))}); err != nil {
		return err
	}
	remaining := func() sdk.Coins {
		r, err := detypes.NewQueryClient(client.Context()).GetSponsorship(ctx, &detypes.QueryGetSponsorshipRequest{SponsorCorporationId: s.ID, SponsoredCorporationId: i.ID})
		if err != nil {
			return nil
		}
		return r.Sponsorship.RemainingSpend
	}
	sponsorBefore, payerBefore, remainingBefore := balance(s.Policy), balance(i.Policy), remaining()
	_, err = record(issuance(native, issuer, 0, lib.Digest(lib.Unique("xc-sponsored")), &until))
	c.Check("sponsored issuance", err == nil, err)
	c.Check("sponsor paid the fee and the deposit", sponsorBefore.Sub(balance(s.Policy)).Equal(debit), sponsorBefore.Sub(balance(s.Policy)))
	used, neg := remainingBefore.SafeSub(remaining()...)
	c.Check("the sponsorship's remaining spend decremented once by what was paid", !neg && used.Equal(lib.Uvna(debit)), used)
	c.Check("sponsored corporation paid nothing", payerBefore.Equal(balance(i.Policy)), payerBefore.Sub(balance(i.Policy)))

	// A fee due to the sponsored corporation's entry is credited to its sponsor.
	v, err := lib.NewParticipant(client, ctx, "xc_v", e.ID)
	if err != nil {
		return err
	}
	verifierVS, verifier, verifierAddr, err := v.NewVSAccount(client, ctx, "xc_verifier", lib.Uvna(debit), detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION)
	if err != nil {
		return err
	}
	sponsorBefore, issuerBefore, rootBefore, verifierBefore := balance(s.Policy), balance(i.Policy), balance(e.Policy), balance(v.Policy)
	_, err = lib.Send(client, ctx, verifier, &actypes.MsgRecordCredentialPresentation{Corporation: v.Policy, Signer: verifierAddr, ExchangeId: lib.ExchangeID(), SchemaId: native,
		VerifierVsId: verifierVS, IssuerAccreditationId: issuer})
	c.Check("presentation of a credential of the sponsored issuer", err == nil, err)
	c.Check("issuer fee credited to the sponsor", balance(s.Policy).Sub(sponsorBefore).Equal(issuerFee.Sub(bound(issuerFee))), balance(s.Policy).Sub(sponsorBefore))
	c.Check("sponsored issuer credited nothing", balance(i.Policy).Equal(issuerBefore), balance(i.Policy).Sub(issuerBefore))
	c.Check("root credited as usual", balance(e.Policy).Sub(rootBefore).Equal(rootFee.Sub(bound(rootFee))), balance(e.Policy).Sub(rootBefore))
	c.Check("verifier debited both fees and its deposits", verifierBefore.Sub(balance(v.Policy)).Equal(rootFee.Add(issuerFee).Add(deposits)), verifierBefore.Sub(balance(v.Policy)))

	// The controller of the ecosystem revokes an issued digest.
	_, err = e.Send(client, ctx, &ditypes.MsgRevokeDigest{Corporation: e.Policy, Signer: e.DelegateAddr, Digest: d1})
	dg, _ = ditypes.NewQueryClient(client.Context()).GetDigest(ctx, &ditypes.QueryGetDigestRequest{Digest: d1})
	c.Check("controller revokes the issued digest", err == nil && dg != nil && dg.Digest.Revoked != nil, err)
	return c.Err()
}
