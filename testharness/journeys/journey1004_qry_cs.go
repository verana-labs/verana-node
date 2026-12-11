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
	Register(Journey{ID: 1004, Area: "qry", Name: "Queries: List and Get Credential Schemas, Render JSON Schema", Run: RunQryCredentialSchemasJourney})
}

// RunQryCredentialSchemasJourney covers List Credential Schemas [MOD-CS-QRY-1] with its filters and response_max_size
// bounds (65 schemas in one ecosystem), Get Credential Schema [MOD-CS-QRY-2] and Render JSON Schema [MOD-CS-QRY-3].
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
	// 65 schemas, one more than the default page, 13 per transaction.
	var ids []uint64
	var first string
	for batch := range 5 {
		msgs := make([]sdk.Msg, 13)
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
	if len(ids) != 65 {
		return fmt.Errorf("created %d schemas, not 65", len(ids))
	}
	st, err := client.RPC.Status(ctx)
	if err != nil {
		return err
	}
	chainID := st.NodeInfo.Network

	list := func(kv ...string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/cs/v1/list", lib.QryParams(kv...))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	eco := fmt.Sprint(ecoID)
	listIDs := func(r *lib.QryResponse) []uint64 {
		var out []uint64
		for _, s := range r.List("schemas") {
			out = append(out, lib.QryU64(lib.QryAt(s, "id")))
		}
		return out
	}

	// response_max_size: default 64, between 1 and 1,024 [MOD-CS-QRY-1-2].
	r := list("ecosystem_id", eco)
	c.Check("List: default page of 64, by id", r.OK() && qryEqualIDs(listIDs(r), ids[:64]), listIDs(r))
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return csQ.ListCredentialSchemas(ctx, &cstypes.QueryListCredentialSchemasRequest{EcosystemId: ecoID})
	})
	c.Check("List: REST equals gRPC", err == nil, err)
	c.Check("List: snake_case keys", len(lib.QryNonSnake(r.JSON)) == 0, lib.QryNonSnake(r.JSON))
	r = list("ecosystem_id", eco, "response_max_size", "1024")
	c.Check("List: response_max_size 1024 returns all 65", r.OK() && qryEqualIDs(listIDs(r), ids), listIDs(r))
	r = list("ecosystem_id", eco, "response_max_size", "1")
	c.Check("List: response_max_size 1 returns the lowest id", r.OK() && qryEqualIDs(listIDs(r), ids[:1]), listIDs(r))
	r = list("ecosystem_id", eco, "response_max_size", "65")
	c.Check("List: response_max_size 65", r.OK() && qryEqualIDs(listIDs(r), ids), listIDs(r))
	r = list("ecosystem_id", eco, "response_max_size", "1025")
	c.Check("List: response_max_size 1025 refused, 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	_, err = csQ.ListCredentialSchemas(ctx, &cstypes.QueryListCredentialSchemasRequest{EcosystemId: ecoID, ResponseMaxSize: 1025})
	c.Check("List: response_max_size 1025 refused over gRPC", qryCode(err) == codes.InvalidArgument, err)
	r = list("ecosystem_id", eco, "response_max_size", "-1")
	c.Check("List: negative response_max_size: 400", r.Refused(400, int(codes.InvalidArgument)), r)
	for _, s := range r.List("schemas") {
		c.Check("List: entries of the ecosystem only", lib.QryU64(lib.QryAt(s, "ecosystem_id")) == ecoID, s)
	}
	r = list("ecosystem_id", lib.QryMaxU64)
	c.Check("List: an ecosystem without schemas returns an empty list", r.OK() && r.Len("schemas") == 0, r)
	r = list("response_max_size", "1024")
	all := listIDs(r)
	increasing := r.OK() && len(all) > 0
	for i := 1; i < len(all); i++ {
		increasing = increasing && all[i] > all[i-1]
	}
	c.Check("List without a filter: ordered by id", increasing, all)

	// only_active hides archived entries.
	archived := ids[1]
	_, err = co.Send(client, ctx, &cstypes.MsgArchiveCredentialSchema{Corporation: co.Policy, Signer: co.DelegateAddr, Id: archived, Archive: true})
	if err != nil {
		return err
	}
	r = list("ecosystem_id", eco, "only_active", "true", "response_max_size", "1024")
	active := append([]uint64{ids[0]}, ids[2:]...)
	c.Check("List only_active: the archived schema left out", r.OK() && qryEqualIDs(listIDs(r), active), listIDs(r))
	r = list("ecosystem_id", eco, "only_active", "false", "response_max_size", "2")
	c.Check("List only_active false: the archived schema listed, archived true", r.OK() && qryEqualIDs(listIDs(r), ids[:2]) &&
		r.At("schemas.1.archived") == true && r.At("schemas.0.archived") == false, r)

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
	listed := list("ecosystem_id", eco, "response_max_size", "1")
	c.Check("Get: the same entry List returns", listed.OK() && lib.QryDiff(listed.At("schemas.0"), get.At("schema"), "") == "", lib.QryDiff(listed.At("schemas.0"), get.At("schema"), ""))
	js := get.Str("schema.json_schema")
	doc, err := lib.QryDecode([]byte(js))
	canonical, jerr := lib.QryJCS(doc)
	c.Check("Get: json_schema stored canonical (JCS) [MOD-CS-MSG-1-3]", err == nil && jerr == nil && canonical == js, js)
	c.Check("Get: $id set to vpr:verana:<chain id>:cs:<id>", lib.QryAt(doc, "$id") == fmt.Sprintf("vpr:verana:%s:cs:%d", chainID, id), lib.QryAt(doc, "$id"))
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
