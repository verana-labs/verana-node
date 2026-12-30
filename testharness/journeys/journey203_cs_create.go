package journeys

import (
	"context"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
)

func init() {
	Register(Journey{ID: 203, Area: "cs", Name: "Create Credential Schema: authorization, ownership, stored entry, canonical schema, events, group path", Run: RunCsCreateJourney})
}

// RunCsCreateJourney covers MOD-CS-MSG-1: AUTHZ-CHECK, the ecosystem ownership check, and the entry its
// execution persists, with the JSON Schema stored canonical (JCS) under the $id vpr:verana:<vpr id>:cs:<id>.
func RunCsCreateJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	own, eco, err := lib.EcController(client, ctx, "cs203_own")
	if err != nil {
		return err
	}
	other, err := lib.NewCorporation(client, ctx, "cs203_other", detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM)
	if err != nil {
		return err
	}
	otherEco, err := other.CreateEcosystem(client, ctx)
	if err != nil {
		return err
	}
	stranger, strangerAddr, err := lib.Account(client, ctx, "cs203_stranger")
	if err != nil {
		return err
	}
	vpr, err := lib.EcVprID(client, ctx)
	if err != nil {
		return err
	}

	// AUTHZ-CHECK-5, AUTHZ-CHECK-1 and the ecosystem checks.
	m := lib.EcSchemaMsg(other, otherEco)
	_, err = other.Send(client, ctx, m)
	c.Check("delegate not authorized for Create Credential Schema refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)
	m = lib.EcSchemaMsg(own, eco)
	m.Signer = strangerAddr
	_, err = lib.Send(client, ctx, stranger, m)
	c.Check("account with no delegate authorization refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	m.Corporation = strangerAddr
	_, err = lib.Send(client, ctx, stranger, m)
	c.Check("corporation that is not a registered policy address refused", lib.ErrIs(err, cotypes.ErrCorporationNotRegistered), err)
	_, _, err = lib.EcSendSchema(client, ctx, own, lib.EcSchemaMsg(own, otherEco))
	c.Check("ecosystem of another corporation refused", lib.ErrIs(err, cstypes.ErrEcosystemNotControlled), err)
	_, _, err = lib.EcSendSchema(client, ctx, own, lib.EcSchemaMsg(own, 1<<50))
	c.Check("unknown ecosystem refused", lib.ErrIs(err, ectypes.ErrEcosystemNotFound), err)
	_, _, err = lib.EcSendSchema(client, ctx, own, lib.EcSchemaMsg(own, 0))
	c.Check("missing ecosystem_id refused", lib.ErrHas(err, "ecosystem_id cannot be 0"), err)

	// Happy path with every attribute away from the fixture defaults; the submitted $id is replaced and the
	// document is stored canonical whatever its key order and whitespace.
	doc := lib.EcSchemaDoc(lib.Unique("Cs203"))
	doc["$id"] = "https://attacker.example/schemas/1"
	raw := "{\n  \"type\": \"object\",\n  \"title\": \"" + doc["title"].(string) + "\",\n  \"$id\": \"https://attacker.example/schemas/1\",\n" +
		"  \"description\": \"" + doc["description"].(string) + "\",\n  \"$schema\": \"https://json-schema.org/draft/2020-12/schema\",\n" +
		"  \"properties\": " + lib.EcJSON(doc["properties"]) + "\n}"
	pvp := time.Hour
	m = lib.EcSchemaMsg(own, eco)
	m.JsonSchema = raw
	m.IssuerGrantorAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 10}
	m.VerifierGrantorAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 20}
	m.IssuerAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 30}
	m.VerifierAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 40}
	m.HolderAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 50}
	m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	m.VerifierOnboardingMode = uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
	m.HolderOnboardingMode = uint32(cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS)
	m.PresentationMode = uint32(cstypes.PresentationMode_PRESENTATION_MODE_ON_APPROVAL)
	m.CredentialFormat = uint32(cstypes.CredentialFormat_CREDENTIAL_FORMAT_SD_JWT)
	m.CredentialAnchoring = uint32(cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST)
	m.PresentationValidityPeriod = &pvp
	m.PricingAssetType = uint32(cstypes.PricingAssetType_FIAT)
	m.PricingAsset = "EUR"
	m.DigestAlgorithm = "sha512"
	nf, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
	before := c.Balance(client, ctx, own.Policy)
	id, evs, err := lib.EcSendSchema(client, ctx, own, m)
	if !c.Check("authorized delegate creates a schema", err == nil && id > 0, err) {
		return c.Err()
	}
	c.Check("schema creation costs the corporation exactly credential_schema_creation_fee", before.Sub(c.Balance(client, ctx, own.Policy)).Equal(nf.CredentialSchema) &&
		evs.First(cstypes.EventTypeCreateCredentialSchema)[cstypes.AttributeKeyCreationFee] == nf.CredentialSchema.String(), before, " ", nf.CredentialSchema)
	canonical := lib.EcCanonical(doc, vpr, id)
	ev := evs.First(cstypes.EventTypeCreateCredentialSchema)
	c.Check("create_credential_schema carries module, schema_id, now and the stored json_schema", ev["module"] == cstypes.ModuleName && ev.Uint("schema_id") == id &&
		ev["now"] != "" && ev["json_schema"] == canonical && ev["credential_anchoring"] == "" && ev["msg"] == "", ev)
	s := c.EcGetSchema(client, ctx, id)
	now, _ := time.Parse(time.RFC3339, ev["now"])
	c.Check("stored $id is vpr:verana:<vpr id>:cs:<id> and the schema is JCS-canonical", s.JsonSchema == canonical, s.JsonSchema, " != ", canonical)
	c.Check("entry: ecosystem, created now, not archived, no root accreditation", s.Id == id && s.EcosystemId == eco && s.Created.Truncate(time.Second).Equal(now) &&
		!s.Archived && len(s.RootAccreditationIds) == 0, s.Id, s.EcosystemId, s.Created, s.Archived)
	c.Check("entry: the five validity periods", s.IssuerGrantorAccreditationValidityPeriod == 10 && s.VerifierGrantorAccreditationValidityPeriod == 20 &&
		s.IssuerAccreditationValidityPeriod == 30 && s.VerifierAccreditationValidityPeriod == 40 && s.HolderAccreditationValidityPeriod == 50, s)
	c.Check("entry: onboarding modes, no verifier schemas", s.IssuerOnboardingMode == cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS &&
		s.VerifierOnboardingMode == cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS &&
		s.HolderOnboardingMode == cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS && len(s.VerifierCredentialSchemaIds) == 0, s)
	c.Check("entry: declarations and presentation validity period", s.SubjectKind == cstypes.SubjectKind_SUBJECT_KIND_SERVICE &&
		s.PresentationMode == cstypes.PresentationMode_PRESENTATION_MODE_ON_APPROVAL && s.CredentialFormat == cstypes.CredentialFormat_CREDENTIAL_FORMAT_SD_JWT &&
		s.CredentialAnchoring == cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST && s.PresentationValidityPeriod == pvp, s)
	c.Check("entry: pricing and digest algorithm", s.PricingAssetType == cstypes.PricingAssetType_FIAT && s.PricingAsset == "EUR" && s.DigestAlgorithm == "sha512", s)
	r, err := cstypes.NewQueryClient(client.Context()).RenderJsonSchema(ctx, &cstypes.QueryRenderJsonSchemaRequest{Id: id})
	c.Check("Render JSON Schema returns the canonical schema", err == nil && r.Schema == canonical, err)

	// An absent presentation_validity_period is stored as 0; ids are auto-incremented.
	m = lib.EcSchemaMsg(own, eco)
	id2, _, err := lib.EcSendSchema(client, ctx, own, m)
	s = c.EcGetSchema(client, ctx, id2)
	c.Check("next schema gets a greater id, presentation_validity_period 0 when absent", err == nil && id2 > id && s.PresentationValidityPeriod == 0, err, id2)

	// The group-proposal path.
	m = lib.EcSchemaMsg(own, eco)
	m.Signer = own.Policy
	evs, err = own.Propose(client, ctx, m)
	ev = evs.First(cstypes.EventTypeCreateCredentialSchema)
	gid := ev.Uint("schema_id")
	s = c.EcGetSchema(client, ctx, gid)
	c.Check("the corporation creates a schema through a group proposal", err == nil && gid > 0 && s.EcosystemId == eco && ev["msg"] != "", err, ev)
	m = lib.EcSchemaMsg(own, otherEco)
	m.Signer = own.Policy
	_, err = own.Propose(client, ctx, m)
	c.Check("group path still checks the ecosystem's controller", lib.ErrHas(err, "not executed", cstypes.ErrEcosystemNotControlled.Error()), err)
	return c.Err()
}
