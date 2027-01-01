package journeys

import (
	"bytes"
	"context"
	"encoding/base64"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 747, Area: "ex", Name: "Exchange edges: sha512 digests, an entry in renewal, fee-granted VS account without fee limit, holder slashed by its issuer",
		Run: RunExExchangeEdgesJourney})
}

// RunExExchangeEdgesJourney covers sha512 credential and presentation digests ([MOD-AC-MSG-10-2], [MOD-AC-MSG-16-2]),
// an exchange by an entry whose renewal is pending (AUTHZ-CHECK-3 note), AUTHZ-CHECK-4 on an exchange, a HOLDER
// participation slashed by its issuer ([MOD-AC-MSG-12-2-2] Option #1) and the errors of Find Beneficiaries.
func RunExExchangeEdgesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	hour := time.Hour
	e, err := lib.NewEcosystem(client, ctx, "x747_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
		m.HolderOnboardingMode = uint32(cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS)
		m.CredentialAnchoring = uint32(cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST)
		m.DigestAlgorithm, m.PresentationValidityPeriod = "sha512", &hour
		m.IssuerAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 365}
	}, &actypes.MsgCreateRootAccreditation{IssuanceFees: 100, VerificationFees: 50, ValidationFees: 1000}, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "x747_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING,
		detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, detypes.MsgType_MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT)
	if err != nil {
		return err
	}
	h, err := lib.NewParticipant(client, ctx, "x747_h", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING)
	if err != nil {
		return err
	}
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	acct, addr, err := lib.Account(client, ctx, lib.Unique("x747_vs"))
	if err != nil {
		return err
	}
	issuanceMsg := func(entry uint64, digest []byte) *actypes.MsgRecordCredentialIssuance {
		until := lib.ChainNow(client, ctx).Add(24 * time.Hour).Truncate(time.Second)
		return &actypes.MsgRecordCredentialIssuance{Corporation: a.Policy, Signer: addr, ExchangeId: lib.ExchangeID(), SchemaId: e.SchemaID,
			IssuerAccreditationId: entry, CredentialDigest: digest, CredentialValidUntil: &until}
	}
	limit := lib.GasCap(gp, issuanceMsg(1, nil))
	fee := lib.RequiredFee(gp.NetworkGasPriceNative, limit)
	budget := lib.Uvna(math.NewInt(10_000_000))
	vs1, err := a.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{VsAccount: addr, VsAccountPeriod: &hour, VsAccountSpendLimit: budget,
		VsAccountMsgTypes:      []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION},
		VsAccountFeeSpendLimit: lib.Uvna(fee.MulRaw(10))})
	if err != nil {
		return err
	}
	vs2, err := a.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{VsAccount: addr, VsAccountPeriod: &hour, VsAccountSpendLimit: budget,
		VsAccountMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE}})
	if err != nil {
		return err
	}
	i1, err := lib.ExOnboard(client, ctx, a, e.Corporation, tdtypes.AccreditationRole_ISSUER, e.RootID, vs1, nil, &actypes.MsgValidateOnboarding{ValidationFees: 200, VerificationFees: 30})
	if err != nil {
		return err
	}
	i2, err := lib.ExOnboard(client, ctx, a, e.Corporation, tdtypes.AccreditationRole_ISSUER, e.RootID, vs2, nil, nil)
	if err != nil {
		return err
	}
	holder, err := lib.ExOnboard(client, ctx, h, a, tdtypes.AccreditationRole_HOLDER, i1, h.VsID, nil, nil)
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
	digest := func(seed string) []byte {
		d := append(lib.Digest(lib.Unique(seed)), lib.Digest(seed)[:16]...)
		return d
	}

	// sha512: 64-byte credential and presentation digests only.
	d64 := digest("x747-1")
	s, err := lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootB(100))
	if err != nil {
		return err
	}
	rec.Record("issuance with a 64-byte digest under sha512", acct, issuanceMsg(i1, d64), s, a.Policy, vs1, part(vs1, tdtypes.AccreditationRole_ISSUER), nil)
	r, err := ditypes.NewQueryClient(client.Context()).GetDigest(ctx, &ditypes.QueryGetDigestRequest{Digest: d64})
	c.Check("the 64-byte digest is anchored", err == nil && bytes.Equal(r.Digest.Digest, d64) && r.Digest.VsId == vs1, err)
	_, err = lib.Send(client, ctx, acct, issuanceMsg(i1, lib.Digest(lib.Unique("x747-48"))))
	c.Check("a 48-byte digest refused under sha512", lib.ErrIs(err, actypes.ErrInvalidExchange, "credential_digest"), err)
	presentation := func(pd []byte) *actypes.MsgRecordCredentialPresentation {
		return &actypes.MsgRecordCredentialPresentation{Corporation: a.Policy, Signer: addr, ExchangeId: lib.ExchangeID(), SchemaId: e.SchemaID,
			VerifierVsId: vs1, IssuerAccreditationId: i1, PresentationDigest: pd}
	}
	_, err = lib.Send(client, ctx, acct, presentation(nil))
	c.Check("a presentation without digest refused under a presentation validity period", lib.ErrIs(err, actypes.ErrInvalidExchange, "presentation_digest"), err)
	_, err = lib.Send(client, ctx, acct, presentation(lib.Digest(lib.Unique("x747-p48"))))
	c.Check("a 48-byte presentation digest refused under sha512", lib.ErrIs(err, actypes.ErrInvalidExchange, "presentation_digest"), err)
	s, err = lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootB(50), lib.ExBeneficiary{ID: i1, Fee: 30, Part: part(vs1, tdtypes.AccreditationRole_ISSUER), Account: a.Policy})
	if err != nil {
		return err
	}
	pd := digest("x747-p")
	evs := rec.Record("presentation with a 64-byte digest, the verifier paying its own issuer entry", acct, presentation(pd), s, a.Policy, vs1,
		part(vs1, tdtypes.AccreditationRole_VERIFIER), nil)
	c.Check("the presentation event carries the digest", evs.First(actypes.EventTypeCredentialPresentation)["presentation_digest"] == base64.StdEncoding.EncodeToString(pd))

	// AUTHZ-CHECK-4: the corporation pays the fee of an entry's VS account only when the entry has a fee_spend_limit.
	before := c.Balance(client, ctx, a.Policy)
	resp, err := lib.BroadcastWithFee(client, ctx, acct, lib.TxFee{Gas: limit, Fee: lib.Uvna(fee), Granter: a.Policy}, issuanceMsg(i1, digest("x747-g1")))
	s, _ = lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootB(100))
	c.Check("a fee-granted issuance by the entry with a fee_spend_limit", err == nil && resp != nil && resp.Code == 0 &&
		before.Sub(c.Balance(client, ctx, a.Policy)).Equal(fee.Add(s.Totals.AmountOf("uvna"))), err, resp)
	before = c.Balance(client, ctx, a.Policy)
	resp, err = lib.BroadcastWithFee(client, ctx, acct, lib.TxFee{Gas: limit, Fee: lib.Uvna(fee), Granter: a.Policy}, issuanceMsg(i2, digest("x747-g2")))
	c.Check("a fee-granted issuance by the entry without one refused, the fee drawn", err == nil && lib.CodeIs(resp, detypes.ErrVSAccountFeeGrantNotEnabled) &&
		before.Sub(c.Balance(client, ctx, a.Policy)).Equal(fee), err, resp)

	// An entry whose renewal is pending stays active and keeps issuing.
	if _, err := a.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Id: i1}); err != nil {
		return err
	}
	acc, err := lib.ExAccreditation(client, ctx, i1)
	c.Check("the entry is renewing", err == nil && acc != nil && acc.OnboardingState == actypes.OnboardingState_PENDING, err, acc)
	s, err = lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootB(100))
	if err != nil {
		return err
	}
	rec.Record("issuance by an entry whose renewal is pending", acct, issuanceMsg(i1, digest("x747-r")), s, a.Policy, vs1, part(vs1, tdtypes.AccreditationRole_ISSUER), nil)
	_, err = e.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: e.Policy, Signer: e.DelegateAddr, Id: i1, ValidationFees: 200, VerificationFees: 30,
		IssuanceFeeDiscount: zero, VerificationFeeDiscount: zero})
	c.Check("the renewal validated", err == nil, err)

	// Find Beneficiaries errors.
	fb := func(req *actypes.QueryFindBeneficiariesRequest) codes.Code {
		_, err := lib.ExBeneficiaries(client, ctx, req)
		return status.Code(err)
	}
	c.Check("Find Beneficiaries: unknown schema not found", fb(&actypes.QueryFindBeneficiariesRequest{SchemaId: 1 << 40, IssuerVsId: vs1}) == codes.NotFound)
	c.Check("Find Beneficiaries: unknown issuer entry not found", fb(&actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID, IssuerAccreditationId: 1 << 40}) == codes.NotFound)
	c.Check("Find Beneficiaries: unknown service entry not found", fb(&actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID, IssuerVsId: 1 << 40}) == codes.NotFound)
	c.Check("Find Beneficiaries: an entry of another role refused", fb(&actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID, IssuerAccreditationId: holder}) == codes.InvalidArgument)
	c.Check("Find Beneficiaries: no issuer reference refused", fb(&actypes.QueryFindBeneficiariesRequest{SchemaId: e.SchemaID}) == codes.InvalidArgument)

	// The issuer that validated a holder slashes the holder's participation.
	hp := part(h.VsID, tdtypes.AccreditationRole_HOLDER)
	d, _, err := lib.ExParticipation(client, ctx, hp)
	if err != nil || d == nil {
		return err
	}
	half := math.LegacyMustNewDecFromStr("0.5")
	evs, err = a.Send(client, ctx, &actypes.MsgSlashParticipationTrustDeposit{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: h.VsID, SchemaId: e.SchemaID,
		Role: tdtypes.AccreditationRole_HOLDER, Percent: half})
	ev := evs.First(actypes.EventTypeSlashParticipationTrustDeposit)
	c.Check("the issuer slashes the holder it validated", err == nil && ev.Uint("corporation_id") == h.ID && lib.ExDec(ev["tu_amount"]).Equal(d.Tu.MulTruncate(half)), err, ev)
	acc, err = lib.ExAccreditation(client, ctx, holder)
	bar, berr := lib.ExEcosystemBar(client, ctx, e.ID, h.ID)
	c.Check("the holder entry revoked and the holder barred", err == nil && acc == nil && berr == nil && lib.ExBarLists(bar, hp), err, acc, berr, bar)
	return c.Err()
}
