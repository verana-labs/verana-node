package journeys

import (
	"context"
	"fmt"
	"strings"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	gogoproto "github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
)

func init() {
	Register(Journey{ID: 1004, Area: "qry", Name: "Queries: Get Credential Schema, Render JSON Schema, no List", Run: RunQryCredentialSchemasJourney})
}

// RunQryCredentialSchemasJourney covers Get Credential Schema [MOD-CS-QRY-2] and Render JSON Schema [MOD-CS-QRY-3]
// over REST and gRPC, and that List Credential Schemas [MOD-CS-QRY-1] no longer exists.
func RunQryCredentialSchemasJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	csQ := cstypes.NewQueryClient(client.Context())
	co, err := lib.NewCorporation(client, ctx, lib.Unique("qcs"), detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM,
		detypes.MsgType_MSG_TYPE_CREATE_CREDENTIAL_SCHEMA, detypes.MsgType_MSG_TYPE_ARCHIVE_CREDENTIAL_SCHEMA)
	if err != nil {
		return err
	}
	ecoID, err := lib.QryCreateEcosystem(client, ctx, co, "en")
	if err != nil {
		return err
	}
	pre, err := client.RPC.Status(ctx)
	if err != nil {
		return err
	}
	// Three schemas in one transaction.
	var ids []uint64
	var first string
	for batch := range 1 {
		msgs := make([]sdk.Msg, 3)
		for i := range msgs {
			m := lib.QrySchemaMsg(co, ecoID, fmt.Sprintf("QryCredential%d_%d_%d", time.Now().UnixNano(), batch, i))
			if first == "" {
				first = m.JsonSchema
			}
			msgs[i] = m
		}
		evs, err := co.Send(client, ctx, msgs...)
		if err != nil {
			return fmt.Errorf("create schemas: %w", err)
		}
		for _, e := range evs.Of("create_credential_schema") {
			ids = append(ids, e.Uint("schema_id"))
		}
	}
	if len(ids) != 3 {
		return fmt.Errorf("created %d schemas, not 3", len(ids))
	}
	vprID, err := lib.QueryVprID(client, ctx)
	if err != nil {
		return err
	}

	// MOD-CS-QRY-1 is void: the List route is gone.
	r, err := lib.QryGet(ctx, "/cs/v1/list", lib.QryParams("ecosystem_id", fmt.Sprint(ecoID)))
	c.Check("List Credential Schemas is not served", err == nil && r.Status >= 400, err, r)
	eco := fmt.Sprint(ecoID)

	// An archived schema is still returned by Get and Render.
	archived := ids[1]
	_, err = co.Send(client, ctx, &cstypes.MsgArchiveCredentialSchema{Corporation: co.Policy, Signer: co.DelegateAddr, Id: archived, Archive: true})
	if err != nil {
		return err
	}
	r, _ = lib.QryGet(ctx, fmt.Sprintf("/cs/v1/get/%d", archived), nil)
	c.Check("Get: an archived schema is returned with archived true", r.OK() && r.At("schema.archived") == true, r)

	// Get Credential Schema [MOD-CS-QRY-2].
	id := ids[0]
	get, _ := lib.QryGet(ctx, fmt.Sprintf("/cs/v1/get/%d", id), nil)
	c.Check("Get: 200 JSON", get.OK(), get)
	err = lib.QrySameAsGRPC(client, ctx, get, func(ctx context.Context) (gogoproto.Message, error) {
		return csQ.GetCredentialSchema(ctx, &cstypes.QueryGetCredentialSchemaRequest{Id: id})
	})
	c.Check("Get: REST equals gRPC", err == nil, err)
	c.Check("Get: snake_case keys", len(lib.QryNonSnake(get.JSON)) == 0, lib.QryNonSnake(get.JSON))
	kinds := map[string]string{"schema.id": "u64", "schema.ecosystem_id": "u64", "schema.created": "time", "schema.archived": "bool", "schema.json_schema": "str",
		"schema.issuer_grantor_accreditation_validity_period": "u32", "schema.verifier_grantor_accreditation_validity_period": "u32",
		"schema.issuer_accreditation_validity_period": "u32", "schema.verifier_accreditation_validity_period": "u32",
		"schema.holder_accreditation_validity_period": "u32", "schema.issuer_onboarding_mode": "enum", "schema.verifier_onboarding_mode": "enum",
		"schema.verifier_credential_schema_ids": "u64s", "schema.holder_onboarding_mode": "enum", "schema.subject_kind": "enum",
		"schema.presentation_mode": "enum", "schema.credential_format": "enum", "schema.credential_anchoring": "enum",
		"schema.presentation_validity_period": "dur", "schema.pricing_asset_type": "enum", "schema.pricing_asset": "str",
		"schema.digest_algorithm": "str", "schema.root_accreditation_ids": "u64s"}
	c.Check("Get: field encodings", len(lib.QryKinds(get.JSON, kinds)) == 0, lib.QryKinds(get.JSON, kinds))
	want := map[string]any{"schema.ecosystem_id": eco, "schema.archived": false,
		"schema.issuer_onboarding_mode": "ISSUER_ONBOARDING_MODE_OPEN", "schema.verifier_onboarding_mode": "VERIFIER_ONBOARDING_MODE_OPEN",
		"schema.holder_onboarding_mode": "HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS", "schema.subject_kind": "SUBJECT_KIND_SERVICE",
		"schema.presentation_mode": "PRESENTATION_MODE_ON_REQUEST", "schema.credential_format": "CREDENTIAL_FORMAT_W3C_JSONLD",
		"schema.credential_anchoring": "CREDENTIAL_ANCHORING_DIGEST", "schema.presentation_validity_period": "0s",
		"schema.pricing_asset_type": "COIN", "schema.pricing_asset": "uvna", "schema.digest_algorithm": "sha384"}
	for path, v := range want {
		c.Check("Get: "+strings.TrimPrefix(path, "schema.")+" as created", get.At(path) == v, get.At(path), " != ", v)
	}
	c.Check("Get: no root accreditation yet", get.Len("schema.root_accreditation_ids") == 0, get.At("schema.root_accreditation_ids"))
	js := get.Str("schema.json_schema")
	doc, err := lib.QryDecode([]byte(js))
	canonical, jerr := lib.QryJCS(doc)
	c.Check("Get: json_schema stored canonical (JCS) [MOD-CS-MSG-1-3]", err == nil && jerr == nil && canonical == js, js)
	c.Check("Get: $id set to vpr:verana:<vpr id>:cs:<id>", lib.QryAt(doc, "$id") == fmt.Sprintf("vpr:verana:%s:cs:%d", vprID, id), lib.QryAt(doc, "$id"))
	r, _ = lib.QryGet(ctx, "/cs/v1/get", lib.QryParams("id", fmt.Sprint(id)))
	c.Check("Get at the spec path /cs/v1/get?id=", r.OK() && r.U64("schema.id") == id, r)
	r, _ = lib.QryGet(ctx, "/cs/v1/get/"+lib.QryMaxU64, nil)
	c.Check("Get unknown schema: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	_, err = csQ.GetCredentialSchema(ctx, &cstypes.QueryGetCredentialSchemaRequest{Id: 1<<64 - 1})
	c.Check("Get unknown schema: gRPC NotFound", qryCode(err) == codes.NotFound, err)
	r, _ = lib.QryGet(ctx, "/cs/v1/get/0", nil)
	c.Check("Get id 0: refused, no entry", r.Status == 404 || r.Status == 400, r)
	r, _ = lib.QryGet(ctx, "/cs/v1/get/abc", nil)
	c.Check("Get id not a number: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)

	// Render JSON Schema [MOD-CS-QRY-3].
	render, _ := lib.QryGet(ctx, fmt.Sprintf("/cs/v1/js/%d", id), nil)
	c.Check("Render: 200 with content type application/schema+json", render.Status == 200 && strings.HasPrefix(render.ContentType, "application/schema+json"), render)
	body := string(render.Body)
	rdoc, err := lib.QryDecode(render.Body)
	rcanon, jerr := lib.QryJCS(rdoc)
	c.Check("Render: the schema canonicalized with JCS", err == nil && jerr == nil && rcanon == body, body)
	c.Check("Render: the stored schema, its $id included", body == js, body, " != ", js)
	rg, err := csQ.RenderJsonSchema(ctx, &cstypes.QueryRenderJsonSchemaRequest{Id: id})
	c.Check("Render: REST body equals the gRPC schema", err == nil && rg.Schema == body, err)
	orig, _ := lib.QryDecode([]byte(first))
	sameButID := orig != nil && rdoc != nil
	if sameButID {
		o, _ := orig.(map[string]any)
		d, _ := rdoc.(map[string]any)
		delete(o, "$id")
		delete(d, "$id")
		sameButID = lib.QryDiff(o, d, "") == ""
	}
	c.Check("Render: the submitted schema, only $id replaced", sameButID)
	r, _ = lib.QryGet(ctx, fmt.Sprintf("/cs/v1/js/%d", archived), nil)
	c.Check("Render: an archived schema still renders", r.Status == 200, r)
	height := fmt.Sprint(pre.SyncInfo.LatestBlockHeight)
	r, _ = lib.QryGet(ctx, fmt.Sprintf("/cs/v1/get/%d", id), nil, "x-cosmos-block-height", height)
	c.Check("Get at a height before the schema existed: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	r, _ = lib.QryGet(ctx, fmt.Sprintf("/cs/v1/js/%d", id), nil, "x-cosmos-block-height", height)
	c.Check("Render at a height before the schema existed: 404 NotFound, as the other routes", r.Refused(404, int(codes.NotFound)), r)
	r, _ = lib.QryGet(ctx, "/cs/v1/js/"+lib.QryMaxU64, nil)
	c.Check("Render unknown schema: 404", r.Status == 404, r)
	c.Check("Render unknown schema: JSON error body (All APIs MUST return valid JSON)", r.JSON != nil && strings.HasPrefix(r.ContentType, "application/json"), r)
	r, _ = lib.QryGet(ctx, "/cs/v1/js/abc", nil)
	c.Check("Render id not a number: 400", r.Status == 400, r)
	_, err = csQ.RenderJsonSchema(ctx, &cstypes.QueryRenderJsonSchemaRequest{Id: 1<<64 - 1})
	c.Check("Render unknown schema: gRPC NotFound", qryCode(err) == codes.NotFound, err)
	return c.Err()
}

// qryEqualIDs reports whether two id lists are equal.
func qryEqualIDs(a, b []uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// qryCode is the gRPC code of err.
func qryCode(err error) codes.Code { return status.Code(err) }
