package journeys

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 713, Area: "ac", Name: "Validate Onboarding: signers, summary digest, renewal terms and bars", Run: RunAcValidateChecksJourney})
}

// RunAcValidateChecksJourney covers who may validate an onboarding, the summary digest, the terms a renewal
// keeps, an inactive validator and a barred applicant.
func RunAcValidateChecksJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "acu_e", acIssuerEcosystem, nil, detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE,
		detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION)
	if err != nil {
		return err
	}
	budget := lib.Uvna(math.NewInt(1_000_000))
	vsV, validatorAcct, validatorAddr, err := e.NewVSAccount(client, ctx, "acu_vsv", budget, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	if err != nil {
		return err
	}
	vsN, otherAcct, otherAddr, err := e.NewVSAccount(client, ctx, "acu_vsn", budget, detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER)
	if err != nil {
		return err
	}
	root, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: e.SchemaID, VsId: vsV, ValidationFees: 100})
	if err != nil {
		return err
	}
	second, err := e.CreateSchema(client, ctx, e.ID, acIssuerEcosystem)
	if err != nil {
		return err
	}
	rootN, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: second, VsId: vsN})
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "acu_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING)
	if err != nil {
		return err
	}
	x, err := lib.NewParticipant(client, ctx, "acu_x", e.ID, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	if err != nil {
		return err
	}
	get := func(id uint64) *actypes.Accreditation {
		r, err := lib.AcGet(client, ctx, id)
		if err != nil {
			c.Check("query accreditation", false, err)
		}
		return r
	}
	start := func(validator, vsID uint64) uint64 {
		evs, err := a.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Role: acIssuer, ValidatorAccreditationId: validator, VsId: vsID})
		if err != nil {
			c.Check("start onboarding", false, err)
		}
		return evs.First(actypes.EventTypeStartOnboarding).Uint("accreditation_id")
	}
	msg := func(corporation, signer string, id uint64, digest string) *actypes.MsgValidateOnboarding {
		return &actypes.MsgValidateOnboarding{Corporation: corporation, Signer: signer, Id: id, OnboardingSummaryDigest: digest,
			IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()}
	}
	byDelegate := func(id uint64, digest string) error {
		_, err := e.Send(client, ctx, msg(e.Policy, e.DelegateAddr, id, digest))
		return err
	}
	exclude := func(vsID, schema uint64, role tdtypes.AccreditationRole, excluded bool) error {
		_, err := e.Send(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: vsID, SchemaId: schema,
			Role: role, Excluded: excluded})
		return err
	}
	service := func() uint64 {
		id, err := a.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
		if err != nil {
			c.Check("register a service", false, err)
		}
		return id
	}
	remaining := func(vsID uint64) math.Int {
		r, err := lib.QueryVerifiableService(client, ctx, vsID)
		if err != nil || r.Budget == nil {
			return math.NewInt(-1)
		}
		return r.Budget.RemainingSpend.AmountOf("uvna")
	}
	sum384 := sha512.Sum384([]byte(lib.Unique("summary")))
	digest := "sha384-" + base64.StdEncoding.EncodeToString(sum384[:])
	sum512 := sha512.Sum512([]byte("summary"))
	sum256 := sha256.Sum256([]byte("summary"))

	// Who may validate.
	p1 := start(root, a.VsID)
	_, err = x.Send(client, ctx, msg(x.Policy, x.DelegateAddr, p1, ""))
	c.Check("another corporation may not validate", lib.ErrIs(err, actypes.ErrNotAuthorized, "not an entry of corporation"), err)
	_, err = x.Send(client, ctx, msg(e.Policy, x.DelegateAddr, p1, ""))
	c.Check("an account that is no delegate of the validator's corporation refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	_, err = lib.Send(client, ctx, otherAcct, msg(e.Policy, otherAddr, p1, ""))
	c.Check("the VS account of another entry of the corporation refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	_, err = e.Send(client, ctx, msg(e.Policy, e.DelegateAddr, 0, ""))
	c.Check("validate without an id refused", lib.ErrHas(err, "id is mandatory"), err)
	c.Check("validate of an unknown entry refused", lib.ErrIs(byDelegate(1<<40, ""), actypes.ErrAccreditationNotFound))
	for _, bad := range []string{"1.5", "-0.1"} {
		m := msg(e.Policy, e.DelegateAddr, p1, "")
		m.IssuanceFeeDiscount = math.LegacyMustNewDecFromStr(bad)
		_, err = e.Send(client, ctx, m)
		c.Check("an issuance discount of "+bad+" refused", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "between 0 and 1"), err)
	}

	// The summary digest is given in SRI form, in the schema's algorithm.
	for name, bad := range map[string]string{
		"another algorithm":     "sha512-" + base64.StdEncoding.EncodeToString(sum512[:]),
		"a short digest":        "sha384-" + base64.StdEncoding.EncodeToString(sum256[:]),
		"invalid base64":        "sha384-" + base64.URLEncoding.EncodeToString(sum384[:]) + "!",
		"a digest without form": base64.StdEncoding.EncodeToString(sum384[:]),
	} {
		c.Check("a summary digest in "+name+" refused", lib.ErrIs(byDelegate(p1, bad), actypes.ErrInvalidOnboarding))
	}

	wide, err := e.CreateSchema(client, ctx, e.ID, func(m *cstypes.MsgCreateCredentialSchema) {
		acIssuerEcosystem(m)
		m.DigestAlgorithm = "sha512"
	})
	if err != nil {
		return err
	}
	wideRoot, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: wide})
	if err != nil {
		return err
	}
	p5 := start(wideRoot, a.VsID)
	c.Check("a sha384 digest refused under a sha512 schema", lib.ErrIs(byDelegate(p5, digest), actypes.ErrInvalidOnboarding))
	digest512 := "sha512-" + base64.StdEncoding.EncodeToString(sum512[:])
	c.Check("a sha512 digest stored under a sha512 schema", byDelegate(p5, digest512) == nil && get(p5) != nil && get(p5).OnboardingSummaryDigest == digest512)

	// The VS account of the validator's entry validates; its budget is not consumed.
	before := remaining(vsV)
	_, err = lib.Send(client, ctx, validatorAcct, msg(e.Policy, validatorAddr, p1, digest))
	acc := get(p1)
	c.Check("the validator's VS account validates, the summary digest stored", err == nil && acc != nil && acc.OnboardingState == actypes.OnboardingState_VALIDATED &&
		acc.OnboardingSummaryDigest == digest, err, acc)
	c.Check("validation consumes nothing of the VS account's budget", remaining(vsV).Equal(before), remaining(vsV), " ", before)

	// A renewal keeps the fees, the discounts and, unless replaced, the summary digest.
	renew := func(id uint64) error {
		_, err := a.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Id: id})
		return err
	}
	c.Check("the applicant renews", renew(p1) == nil)
	m := msg(e.Policy, e.Policy, p1, "")
	m.VerificationFeeDiscount = math.LegacyMustNewDecFromStr("0.1")
	_, err = e.Propose(client, ctx, m)
	c.Check("a renewal with other discounts refused", lib.ErrHas(err, "keeps the discounts"), err)
	evs, err := e.Propose(client, ctx, msg(e.Policy, e.Policy, p1, ""))
	acc = get(p1)
	c.Check("the corporation validates the renewal through a proposal, the digest kept", err == nil && evs.First(actypes.EventTypeValidateOnboarding)["msg"] != "" &&
		acc != nil && acc.OnboardingState == actypes.OnboardingState_VALIDATED && acc.OnboardingSummaryDigest == digest, err, acc)
	sum2 := sha512.Sum384([]byte(lib.Unique("summary2")))
	digest2 := "sha384-" + base64.StdEncoding.EncodeToString(sum2[:])
	c.Check("the applicant renews again", renew(p1) == nil)
	c.Check("a renewal with a new digest replaces it", byDelegate(p1, digest2) == nil && get(p1).OnboardingSummaryDigest == digest2)

	// An inactive validator validates nothing; a VS account lacking the message type neither.
	p2 := start(root, service())
	c.Check("the controller excludes the root's participation", exclude(vsV, e.SchemaID, acEcosystem, true) == nil)
	c.Check("the delegate refused while the validator is barred", lib.ErrIs(byDelegate(p2, ""), actypes.ErrInvalidValidator, "not active"))
	_, err = lib.Send(client, ctx, validatorAcct, msg(e.Policy, validatorAddr, p2, ""))
	c.Check("the VS account refused while its entry is barred", lib.ErrIs(err, detypes.ErrAccreditationNotActive), err)
	c.Check("the exclusion lifted", exclude(vsV, e.SchemaID, acEcosystem, false) == nil)
	p4 := start(rootN, a.VsID)
	_, err = lib.Send(client, ctx, otherAcct, msg(e.Policy, otherAddr, p4, ""))
	c.Check("a VS account not authorized for Validate Onboarding refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)

	// A barred applicant is not validated.
	c.Check("the controller excludes the applicant's participation", exclude(a.VsID, second, acIssuer, true) == nil)
	c.Check("validation of a barred participation refused", lib.ErrIs(byDelegate(p4, ""), actypes.ErrBarred, "participation"))
	c.Check("the exclusion lifted", exclude(a.VsID, second, acIssuer, false) == nil)
	barredVs := service()
	c.Check("the controller excludes another participation of the applicant", exclude(barredVs, e.SchemaID, acIssuer, true) == nil)
	c.Check("validation of an applicant barred in the ecosystem refused", lib.ErrIs(byDelegate(p2, ""), tdtypes.ErrEcosystemBarred))
	c.Check("the exclusion lifted", exclude(barredVs, e.SchemaID, acIssuer, false) == nil)
	c.Check("validated once the bars are lifted", byDelegate(p2, "") == nil && byDelegate(p4, "") == nil)
	return c.Err()
}
