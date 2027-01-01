package journeys

import (
	"context"
	"fmt"
	"net/url"

	"cosmossdk.io/math"
	gogoproto "github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func init() {
	Register(Journey{ID: 1005, Area: "qry", Name: "Queries: List and Get Accreditations, Find Beneficiaries", Run: RunQryAccreditationsJourney})
}

// RunQryAccreditationsJourney covers List Accreditations [MOD-AC-QRY-1], Get Accreditation [MOD-AC-QRY-2] and
// Find Beneficiaries [MOD-AC-QRY-4] on a tree root → grantor → issuer, root → verifier, with pending entries and a bar.
func RunQryAccreditationsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	acQ := actypes.NewQueryClient(client.Context())
	t, err := lib.QryNewTree(client, ctx, lib.Unique("qac"))
	if err != nil {
		return err
	}
	tdp, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	get := func(id uint64) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/ac/v1/get", lib.QryParams("id", fmt.Sprint(id)))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	list := func(kv ...string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/ac/v1/list", lib.QryParams(kv...))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	ids := func(r *lib.QryResponse, path string) []uint64 {
		var out []uint64
		for _, a := range r.List(path) {
			out = append(out, lib.QryU64(lib.QryAt(a, "id")))
		}
		return out
	}
	kinds := func(prefix string) map[string]string {
		k := map[string]string{"id": "u64", "schema_id": "u64", "role": "enum", "vs_id": "u64", "created": "time", "effective_from": "time?",
			"effective_until": "time?", "validation_fees": "u64", "issuance_fees": "u64", "verification_fees": "u64", "validator_accreditation_id": "u64",
			"onboarding_state": "enum", "onboarding_exp": "time?", "onboarding_last_state_change": "time", "onboarding_fees": "u64",
			"onboarding_deposit": "u64", "onboarding_funding_account": "str", "onboarding_summary_digest": "str", "issuance_fee_discount": "dec",
			"verification_fee_discount": "dec", "vua_reward_rate": "dec?"}
		out := map[string]string{}
		for f, kind := range k {
			out[prefix+f] = kind
		}
		return out
	}

	// Get Accreditation [MOD-AC-QRY-2]: a validated entry.
	r := get(t.IssuerID)
	c.Check("Get: 200 JSON", r.OK(), r)
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return acQ.GetAccreditation(ctx, &actypes.QueryGetAccreditationRequest{Id: t.IssuerID})
	})
	c.Check("Get: REST equals gRPC", err == nil, err)
	c.Check("Get: field encodings", len(lib.QryKinds(r.JSON, kinds("accreditation."))) == 0, lib.QryKinds(r.JSON, kinds("accreditation.")))
	c.Check("Get: snake_case keys", len(lib.QryNonSnake(r.JSON)) == 0, lib.QryNonSnake(r.JSON))
	c.Check("Get validated issuer: key, schema, role, service, validator", r.U64("accreditation.id") == t.IssuerID && r.U64("accreditation.schema_id") == t.SchemaID &&
		r.Str("accreditation.role") == "ISSUER" && r.U64("accreditation.vs_id") == t.Issuer.VsID && r.U64("accreditation.validator_accreditation_id") == t.GrantorID, r)
	c.Check("Get validated issuer: VALIDATED, effective from validation, no end, no onboarding expiry", r.Str("accreditation.onboarding_state") == "VALIDATED" &&
		r.At("accreditation.effective_from") != nil && r.At("accreditation.effective_until") == nil && r.At("accreditation.onboarding_exp") == nil &&
		!lib.QryTime(r.At("accreditation.effective_from")).Before(lib.QryTime(r.At("accreditation.created"))), r)
	c.Check("Get validated issuer: the fees and discount its validator set [MOD-AC-MSG-3-3]", r.U64("accreditation.validation_fees") == 0 &&
		r.U64("accreditation.issuance_fees") == lib.QryIssuerIssuanceFees && r.U64("accreditation.verification_fees") == lib.QryIssuerVerificationFees &&
		r.Str("accreditation.issuance_fee_discount") == t.IssuerDiscount.String() && r.Str("accreditation.verification_fee_discount") == t.Discount.String(), r)
	c.Check("Get validated issuer: escrow settled, no funding account, no summary digest", r.U64("accreditation.onboarding_fees") == 0 &&
		r.U64("accreditation.onboarding_deposit") == 0 && r.Str("accreditation.onboarding_funding_account") == "" &&
		r.Str("accreditation.onboarding_summary_digest") == "" && r.At("accreditation.vua_reward_rate") == nil, r)
	r = get(t.RootID)
	c.Check("Get root: ECOSYSTEM entry without validator, its fees", r.OK() && r.Str("accreditation.role") == "ECOSYSTEM" && r.U64("accreditation.validator_accreditation_id") == 0 &&
		r.U64("accreditation.vs_id") == t.VsID && r.U64("accreditation.validation_fees") == lib.QryRootValidationFees &&
		r.U64("accreditation.issuance_fees") == lib.QryRootIssuanceFees && r.U64("accreditation.verification_fees") == lib.QryRootVerificationFees, r)
	r = get(t.GrantorID)
	c.Check("Get grantor: ISSUER_GRANTOR under the root, its fees and discount", r.OK() && r.Str("accreditation.role") == "ISSUER_GRANTOR" &&
		r.U64("accreditation.validator_accreditation_id") == t.RootID && r.U64("accreditation.validation_fees") == lib.QryGrantorValidationFees &&
		r.Str("accreditation.issuance_fee_discount") == t.GrantorDiscount.String(), r)
	// A pending entry escrows the validator's fees and their deposit [MOD-AC-MSG-1-3].
	r = get(t.PendingIssuerID)
	deposit := math.LegacyNewDec(lib.QryGrantorValidationFees).Mul(tdp.TrustDepositRate).TruncateInt().Uint64()
	c.Check("Get pending: PENDING, no effective_from", r.OK() && r.Str("accreditation.onboarding_state") == "PENDING" && r.At("accreditation.effective_from") == nil &&
		r.At("accreditation.effective_until") == nil, r)
	c.Check("Get pending: onboarding_fees, onboarding_deposit and the funding account escrowed", r.U64("accreditation.onboarding_fees") == lib.QryGrantorValidationFees &&
		r.U64("accreditation.onboarding_deposit") == deposit && r.Str("accreditation.onboarding_funding_account") == t.Outsider.Policy, r, " deposit ", deposit)
	c.Check("Get pending: field encodings", len(lib.QryKinds(r.JSON, kinds("accreditation."))) == 0, lib.QryKinds(r.JSON, kinds("accreditation.")))

	// Not found and invalid ids.
	r = get(1<<64 - 1)
	c.Check("Get unknown entry: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	_, err = acQ.GetAccreditation(ctx, &actypes.QueryGetAccreditationRequest{Id: 1<<64 - 1})
	c.Check("Get unknown entry: gRPC NotFound", qryCode(err) == codes.NotFound, err)
	r = get(0)
	c.Check("Get id 0: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	r, _ = lib.QryGet(ctx, "/ac/v1/get", lib.QryParams("id", "one"))
	c.Check("Get id not a number: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)

	// List Accreditations [MOD-AC-QRY-1].
	ovs, schema := fmt.Sprint(t.Outsider.VsID), fmt.Sprint(t.SchemaID)
	r = list("vs_id", ovs)
	c.Check("List: the entries of the service, by id", r.OK() && qryEqualIDs(ids(r, "accreditations"), []uint64{t.PendingIssuerID, t.PendingVerifierID}), r)
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return acQ.ListAccreditations(ctx, &actypes.QueryListAccreditationsRequest{VsId: t.Outsider.VsID})
	})
	c.Check("List: REST equals gRPC", err == nil, err)
	c.Check("List: field encodings", len(lib.QryKinds(r.JSON, kinds("accreditations.1."))) == 0, lib.QryKinds(r.JSON, kinds("accreditations.1.")))
	g := get(t.PendingVerifierID)
	c.Check("List: entries equal Get", g.OK() && lib.QryDiff(r.At("accreditations.1"), g.At("accreditation"), "") == "", lib.QryDiff(r.At("accreditations.1"), g.At("accreditation"), ""))
	filters := []struct {
		name string
		kv   []string
		want []uint64
	}{
		{"List role ISSUER", []string{"vs_id", ovs, "role", "ISSUER"}, []uint64{t.PendingIssuerID}},
		{"List role VERIFIER", []string{"vs_id", ovs, "role", "VERIFIER"}, []uint64{t.PendingVerifierID}},
		{"List role ECOSYSTEM of a service without one", []string{"vs_id", ovs, "role", "ECOSYSTEM"}, nil},
		{"List schema filter", []string{"vs_id", ovs, "schema_id", schema}, []uint64{t.PendingIssuerID, t.PendingVerifierID}},
		{"List another schema", []string{"vs_id", ovs, "schema_id", lib.QryMaxU64}, nil},
		{"List only_valid leaves out pending entries", []string{"vs_id", ovs, "only_valid", "true"}, nil},
		{"List response_max_size 1: the lowest id", []string{"vs_id", ovs, "response_max_size", "1"}, []uint64{t.PendingIssuerID}},
		{"List response_max_size 1024", []string{"vs_id", ovs, "response_max_size", "1024"}, []uint64{t.PendingIssuerID, t.PendingVerifierID}},
		{"List the controller's root", []string{"vs_id", fmt.Sprint(t.VsID), "role", "ECOSYSTEM", "only_valid", "true"}, []uint64{t.RootID}},
		{"List the issuer's active entry", []string{"vs_id", fmt.Sprint(t.Issuer.VsID), "only_valid", "true", "schema_id", schema, "role", "ISSUER"}, []uint64{t.IssuerID}},
		{"List a service without entries: empty list", []string{"vs_id", lib.QryMaxU64}, nil},
	}
	for _, f := range filters {
		r := list(f.kv...)
		c.Check(f.name, r.OK() && qryEqualIDs(ids(r, "accreditations"), f.want), r)
	}
	r = list("vs_id", ovs, "response_max_size", "1025")
	c.Check("List response_max_size 1025: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	_, err = acQ.ListAccreditations(ctx, &actypes.QueryListAccreditationsRequest{VsId: t.Outsider.VsID, ResponseMaxSize: 1025})
	c.Check("List response_max_size 1025: gRPC InvalidArgument", qryCode(err) == codes.InvalidArgument, err)
	r = list()
	c.Check("List without vs_id: 400 InvalidArgument [MOD-AC-QRY-1-2]", r.Refused(400, int(codes.InvalidArgument)), r)
	r = list("vs_id", ovs, "role", "PRESIDENT")
	c.Check("List an unknown role name: 400", r.Refused(400, int(codes.InvalidArgument)), r)
	_, err = acQ.ListAccreditations(ctx, &actypes.QueryListAccreditationsRequest{VsId: t.Outsider.VsID, Role: tdtypes.AccreditationRole(42)})
	c.Check("List an unknown role value: gRPC InvalidArgument", qryCode(err) == codes.InvalidArgument, err)

	// Find Beneficiaries [MOD-AC-QRY-4].
	find := func(kv ...string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/ac/v1/beneficiaries", lib.QryParams(append([]string{"schema_id", schema}, kv...)...))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	id := func(v uint64) string { return fmt.Sprint(v) }
	cases := []struct {
		name string
		kv   []string
		want []uint64
	}{
		{"issuance: the issuer's ancestors, not the issuer", []string{"verification", "false", "issuer_accreditation_id", id(t.IssuerID)}, []uint64{t.RootID, t.GrantorID}},
		{"presentation: the issuer, its ancestors and the verifier's, not the verifier", []string{"verification", "true", "issuer_accreditation_id", id(t.IssuerID),
			"verifier_accreditation_id", id(t.VerifierID)}, []uint64{t.RootID, t.GrantorID, t.IssuerID}},
		{"presentation without a verifier reference (a Verifiable User Agent)", []string{"verification", "true", "issuer_accreditation_id", id(t.IssuerID)},
			[]uint64{t.RootID, t.GrantorID, t.IssuerID}},
		{"presentation, verifier by its service entry", []string{"verification", "true", "issuer_accreditation_id", id(t.IssuerID),
			"verifier_vs_id", id(t.Outsider.VsID)}, []uint64{t.RootID, t.GrantorID, t.IssuerID}},
		{"issuance, issuer by a service entry without an active entry: the root", []string{"verification", "false", "issuer_vs_id", id(t.Outsider.VsID)},
			[]uint64{t.RootID}},
		{"presentation, issuer by its service entry: the root", []string{"verification", "true", "issuer_vs_id", id(t.Outsider.VsID),
			"verifier_accreditation_id", id(t.VerifierID)}, []uint64{t.RootID}},
		{"issuance, a pending issuer entry still names its branch", []string{"verification", "false", "issuer_accreditation_id", id(t.PendingIssuerID)},
			[]uint64{t.RootID, t.GrantorID}},
	}
	for _, f := range cases {
		r := find(f.kv...)
		c.Check("Find Beneficiaries "+f.name, r.OK() && qryEqualIDs(ids(r, "accreditations"), f.want), ids(r, "accreditations"), " != ", f.want, " ", r)
	}
	r = find("verification", "true", "issuer_accreditation_id", id(t.IssuerID), "verifier_accreditation_id", id(t.VerifierID))
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return acQ.FindBeneficiaries(ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: t.SchemaID, Verification: true, IssuerAccreditationId: t.IssuerID,
			VerifierAccreditationId: t.VerifierID})
	})
	c.Check("Find Beneficiaries: REST equals gRPC", err == nil, err)
	c.Check("Find Beneficiaries: entries in the Get form", len(lib.QryKinds(r.JSON, kinds("accreditations.0."))) == 0, lib.QryKinds(r.JSON, kinds("accreditations.0.")))
	refused := []struct {
		name   string
		kv     []string
		status int
		code   codes.Code
	}{
		{"no issuer reference", []string{"verification", "false"}, 400, codes.InvalidArgument},
		{"both issuer references", []string{"verification", "false", "issuer_accreditation_id", id(t.IssuerID), "issuer_vs_id", id(t.Outsider.VsID)}, 400, codes.InvalidArgument},
		{"an issuance naming a verifier", []string{"verification", "false", "issuer_accreditation_id", id(t.IssuerID), "verifier_accreditation_id", id(t.VerifierID)}, 400, codes.InvalidArgument},
		{"both verifier references", []string{"verification", "true", "issuer_accreditation_id", id(t.IssuerID), "verifier_accreditation_id", id(t.VerifierID),
			"verifier_vs_id", id(t.Outsider.VsID)}, 400, codes.InvalidArgument},
		{"a verifier entry as issuer", []string{"verification", "false", "issuer_accreditation_id", id(t.VerifierID)}, 400, codes.InvalidArgument},
		{"an issuer entry as verifier", []string{"verification", "true", "issuer_accreditation_id", id(t.IssuerID), "verifier_accreditation_id", id(t.GrantorID)}, 400, codes.InvalidArgument},
		{"a verifier entry that is not active", []string{"verification", "true", "issuer_accreditation_id", id(t.IssuerID), "verifier_accreditation_id", id(t.PendingVerifierID)}, 400, codes.InvalidArgument},
		{"issuer by the service of an active issuer entry", []string{"verification", "false", "issuer_vs_id", id(t.Issuer.VsID)}, 400, codes.InvalidArgument},
		{"verifier by the service of an active verifier entry", []string{"verification", "true", "issuer_accreditation_id", id(t.IssuerID), "verifier_vs_id", id(t.Verifier.VsID)}, 400, codes.InvalidArgument},
		{"an unknown issuer entry", []string{"verification", "false", "issuer_accreditation_id", lib.QryMaxU64}, 404, codes.NotFound},
		{"an unknown issuer service", []string{"verification", "false", "issuer_vs_id", lib.QryMaxU64}, 404, codes.NotFound},
	}
	for _, f := range refused {
		r := find(f.kv...)
		c.Check("Find Beneficiaries refuses "+f.name, r.Refused(f.status, int(f.code)), r)
	}
	r, _ = lib.QryGet(ctx, "/ac/v1/beneficiaries", url.Values{"schema_id": {lib.QryMaxU64}, "issuer_accreditation_id": {id(t.IssuerID)}})
	c.Check("Find Beneficiaries refuses an unknown schema: 404", r.Refused(404, int(codes.NotFound)), r)
	other, err := t.CreateSchema(client, ctx, t.ID, nil)
	if err == nil {
		r, _ = lib.QryGet(ctx, "/ac/v1/beneficiaries", lib.QryParams("schema_id", id(other), "verification", "false", "issuer_accreditation_id", id(t.IssuerID)))
		c.Check("Find Beneficiaries refuses an issuer entry of another schema", r.Refused(400, int(codes.InvalidArgument)), r)
	}

	// A barred entry receives nothing [MOD-AC-QRY-4-3]: the controller excludes the grantor's participation.
	exclude := func(on bool) error {
		_, err := t.Send(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: t.Policy, Signer: t.DelegateAddr, VsId: t.Grantor.VsID, SchemaId: t.SchemaID,
			Role: tdtypes.AccreditationRole_ISSUER_GRANTOR, Excluded: on})
		return err
	}
	if err := exclude(true); err != nil {
		return err
	}
	r = find("verification", "true", "issuer_accreditation_id", id(t.IssuerID), "verifier_accreditation_id", id(t.VerifierID))
	c.Check("Find Beneficiaries: a barred grantor left out of a presentation", r.OK() && qryEqualIDs(ids(r, "accreditations"), []uint64{t.RootID, t.IssuerID}), r)
	r = find("verification", "false", "issuer_accreditation_id", id(t.IssuerID))
	c.Check("Find Beneficiaries: a barred grantor left out of an issuance", r.OK() && qryEqualIDs(ids(r, "accreditations"), []uint64{t.RootID}), r)
	r = list("vs_id", fmt.Sprint(t.Grantor.VsID), "only_valid", "true")
	c.Check("List only_valid leaves out a barred entry", r.OK() && r.Len("accreditations") == 0, r)
	r = list("vs_id", fmt.Sprint(t.Grantor.VsID))
	c.Check("List keeps the barred entry without only_valid", r.OK() && qryEqualIDs(ids(r, "accreditations"), []uint64{t.GrantorID}), r)
	if err := exclude(false); err != nil {
		return err
	}
	r = find("verification", "false", "issuer_accreditation_id", id(t.IssuerID))
	c.Check("Find Beneficiaries: the grantor again once the exclusion is lifted", r.OK() && qryEqualIDs(ids(r, "accreditations"), []uint64{t.RootID, t.GrantorID}), r)

	// A withdrawn pending entry no longer exists.
	_, err = t.Outsider.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: t.Outsider.Policy, Signer: t.Outsider.DelegateAddr, Id: t.PendingVerifierID})
	c.Check("withdraw the pending verifier entry", err == nil, err)
	r = get(t.PendingVerifierID)
	c.Check("Get a withdrawn entry: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	r = list("vs_id", ovs)
	c.Check("List no longer returns the withdrawn entry", r.OK() && qryEqualIDs(ids(r, "accreditations"), []uint64{t.PendingIssuerID}), r)
	return c.Err()
}
