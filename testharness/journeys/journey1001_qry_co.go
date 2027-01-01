package journeys

import (
	"context"
	"fmt"
	"slices"
	"strings"

	gogoproto "github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

func init() {
	Register(Journey{ID: 1001, Area: "qry", Name: "Queries: Get Corporation", Run: RunQryCorporationJourney})
}

// RunQryCorporationJourney covers Get Corporation [MOD-CO-QRY-1] over REST and gRPC: the entry, its nested
// governance framework versions and documents, active_gf_only, preferred_language, not found and invalid ids.
func RunQryCorporationJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	co, err := lib.NewCorporation(client, ctx, lib.Unique("qco"), detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT,
		detypes.MsgType_MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION)
	if err != nil {
		return err
	}
	before, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	if err := lib.QryThreeVersions(client, ctx, co, 0); err != nil {
		return err
	}
	after, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	gfp, err := gftypes.NewQueryClient(client.Context()).Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	id := fmt.Sprint(co.ID)
	get := func(kv ...string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/co/v1/get", lib.QryParams(append([]string{"corporation_id", id}, kv...)...))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	grpcGet := func(req *cotypes.QueryGetCorporationRequest) func(context.Context) (gogoproto.Message, error) {
		return func(ctx context.Context) (gogoproto.Message, error) {
			return cotypes.NewQueryClient(client.Context()).GetCorporation(ctx, req)
		}
	}

	// The entry and all its versions.
	r := get()
	c.Check("Get Corporation: 200 JSON", r.OK(), r)
	err = lib.QrySameAsGRPC(client, ctx, r, grpcGet(&cotypes.QueryGetCorporationRequest{CorporationId: co.ID}))
	c.Check("Get Corporation: REST equals gRPC", err == nil, err)
	c.Check("Get Corporation: snake_case keys", len(lib.QryNonSnake(r.JSON)) == 0, lib.QryNonSnake(r.JSON))
	kinds := map[string]string{"corporation.id": "u64", "corporation.policy_address": "addr", "corporation.vs_id": "u64", "corporation.created": "time",
		"corporation.language": "str", "corporation.active_version": "u32", "corporation.sponsor_corporation_id": "u64",
		"corporation.accepted_ngf_version": "u32", "corporation.acceptance_deadline": "time?"}
	for i := range 3 {
		v := fmt.Sprintf("corporation.versions.%d.", i)
		for k, kind := range map[string]string{"id": "u64", "ecosystem_id": "u64", "corporation_id": "u64", "created": "time", "version": "u32",
			"active_since": "time?", "documents.0.id": "u64", "documents.0.gfv_id": "u64", "documents.0.created": "time",
			"documents.0.language": "str", "documents.0.url": "str", "documents.0.digest_sri": "str"} {
			kinds[v+k] = kind
		}
	}
	c.Check("Get Corporation: field encodings", len(lib.QryKinds(r.JSON, kinds)) == 0, lib.QryKinds(r.JSON, kinds))
	c.Check("entry: id, policy_address, vs_id, language", r.U64("corporation.id") == co.ID && r.Str("corporation.policy_address") == co.Policy &&
		r.U64("corporation.vs_id") == co.VsID && r.Str("corporation.language") == "en", r)
	created := lib.QryTime(r.At("corporation.created"))
	c.Check("entry: created before the framework changes", !created.IsZero() && !created.After(before), created)
	c.Check("entry: active_version 2 after one activation", r.U64("corporation.active_version") == 2, r.At("corporation.active_version"))
	c.Check("entry: accepted_ngf_version is the network version in force at creation", r.U64("corporation.accepted_ngf_version") == uint64(gfp.NgfVersion),
		r.At("corporation.accepted_ngf_version"), " != ", gfp.NgfVersion)
	c.Check("entry: no sponsor elected", r.U64("corporation.sponsor_corporation_id") == 0, r.At("corporation.sponsor_corporation_id"))
	deadline := lib.QryTime(r.At("corporation.acceptance_deadline"))
	grace := gfp.Params.GfAcceptanceGraceMin
	c.Check("entry: acceptance_deadline is the activation time plus the grace", !deadline.Before(before.Add(grace)) && !deadline.After(after.Add(grace)),
		deadline, " not in [", before.Add(grace), ", ", after.Add(grace), "]")
	vs, err := lib.QryGet(ctx, "/vs/v1/get", lib.QryParams("id", fmt.Sprint(r.U64("corporation.vs_id"))))
	c.Check("entry: vs_id is a service entry the corporation owns", err == nil && vs.OK() && vs.U64("verifiable_service.corporation_id") == co.ID, vs)

	versions := r.List("corporation.versions")
	c.Check("nested: the three versions, in version order", len(versions) == 3 && qryVersionNumbers(versions) == "1,2,3", qryVersionNumbers(versions))
	for _, v := range versions {
		c.Check(fmt.Sprintf("nested: version %v belongs to the corporation only", lib.QryAt(v, "version")),
			lib.QryU64(lib.QryAt(v, "corporation_id")) == co.ID && lib.QryU64(lib.QryAt(v, "ecosystem_id")) == 0, v)
		for _, d := range qryList(lib.QryAt(v, "documents")) {
			c.Check(fmt.Sprintf("nested: documents of version %v point to it", lib.QryAt(v, "version")), lib.QryU64(lib.QryAt(d, "gfv_id")) == lib.QryU64(lib.QryAt(v, "id")), d)
		}
	}
	c.Check("nested: documents per version", qryDocs(versions) == "1:en 2:en,fr 3:de,es", qryDocs(versions))
	if len(versions) == 3 {
		c.Check("nested: version 1 and 2 active, version 3 a draft", lib.QryAt(versions[0], "active_since") != nil && lib.QryAt(versions[1], "active_since") != nil &&
			lib.QryAt(versions[2], "active_since") == nil, versions)
		c.Check("nested: version 1 holds the creation document", lib.QryAt(versions[0], "documents.0.url") == lib.FixtureDocURL &&
			lib.QryAt(versions[0], "documents.0.digest_sri") == lib.FixtureDocSRI, versions[0])
		c.Check("nested: version 3 holds the documents added", lib.QryAt(versions[2], "documents.0.url") == lib.QryDocURL(3, "de"), versions[2])
	}

	// active_gf_only and preferred_language.
	views := []struct {
		name string
		kv   []string
		want string
		req  *cotypes.QueryGetCorporationRequest
	}{
		{"active_gf_only keeps the active version", []string{"active_gf_only", "true"}, "2:en,fr",
			&cotypes.QueryGetCorporationRequest{CorporationId: co.ID, ActiveGfOnly: true}},
		{"preferred_language fr: the fr document, else the corporation's language, else the earliest", []string{"preferred_language", "fr"}, "1:en 2:fr 3:es",
			&cotypes.QueryGetCorporationRequest{CorporationId: co.ID, PreferredLanguage: "fr"}},
		{"preferred_language de", []string{"preferred_language", "de"}, "1:en 2:en 3:de",
			&cotypes.QueryGetCorporationRequest{CorporationId: co.ID, PreferredLanguage: "de"}},
		{"preferred_language matches a tag in another case", []string{"preferred_language", "FR"}, "1:en 2:fr 3:es",
			&cotypes.QueryGetCorporationRequest{CorporationId: co.ID, PreferredLanguage: "FR"}},
		{"active_gf_only with preferred_language", []string{"active_gf_only", "true", "preferred_language", "fr"}, "2:fr",
			&cotypes.QueryGetCorporationRequest{CorporationId: co.ID, ActiveGfOnly: true, PreferredLanguage: "fr"}},
		{"active_gf_only false returns everything", []string{"active_gf_only", "false"}, "1:en 2:en,fr 3:de,es",
			&cotypes.QueryGetCorporationRequest{CorporationId: co.ID}},
	}
	for _, v := range views {
		r := get(v.kv...)
		c.Check(v.name, r.OK() && qryDocs(r.List("corporation.versions")) == v.want, qryDocs(r.List("corporation.versions")), " != ", v.want)
		err := lib.QrySameAsGRPC(client, ctx, r, grpcGet(v.req))
		c.Check(v.name+": REST equals gRPC", err == nil, err)
	}

	// Not found and invalid parameters [MOD-CO-QRY-1-2].
	r, _ = lib.QryGet(ctx, "/co/v1/get", lib.QryParams("corporation_id", lib.QryMaxU64))
	c.Check("unknown corporation: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	_, err = cotypes.NewQueryClient(client.Context()).GetCorporation(ctx, &cotypes.QueryGetCorporationRequest{CorporationId: 1<<64 - 1})
	c.Check("unknown corporation: gRPC NotFound", status.Code(err) == codes.NotFound, err)
	for _, bad := range []struct{ name, value string }{{"corporation_id 0", "0"}, {"corporation_id not a number", "abc"},
		{"negative corporation_id", "-1"}, {"corporation_id above uint64", "18446744073709551616"}} {
		r, _ := lib.QryGet(ctx, "/co/v1/get", lib.QryParams("corporation_id", bad.value))
		c.Check(bad.name+": 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	}
	r, _ = lib.QryGet(ctx, "/co/v1/get", nil)
	c.Check("missing corporation_id: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	r, _ = lib.QryGet(ctx, "/co/v1/get", lib.QryParams("corporation_id", id, "active_gf_only", "maybe"))
	c.Check("active_gf_only not a boolean: 400", r.Refused(400, int(codes.InvalidArgument)), r)
	_, err = cotypes.NewQueryClient(client.Context()).GetCorporation(ctx, &cotypes.QueryGetCorporationRequest{})
	c.Check("corporation_id 0: gRPC InvalidArgument", status.Code(err) == codes.InvalidArgument, err)
	return c.Err()
}

// qryList reads a JSON array.
func qryList(v any) []any {
	a, _ := v.([]any)
	return a
}

// qryVersionNumbers lists the version numbers of nested versions.
func qryVersionNumbers(versions []any) string {
	var out []string
	for _, v := range versions {
		out = append(out, fmt.Sprint(lib.QryU64(lib.QryAt(v, "version"))))
	}
	return strings.Join(out, ",")
}

// qryDocs renders nested versions as "version:languages" sorted by language, e.g. "1:en 2:en,fr".
func qryDocs(versions []any) string {
	var out []string
	for _, v := range versions {
		var langs []string
		for _, d := range qryList(lib.QryAt(v, "documents")) {
			s, _ := lib.QryAt(d, "language").(string)
			langs = append(langs, s)
		}
		slices.Sort(langs)
		out = append(out, fmt.Sprintf("%d:%s", lib.QryU64(lib.QryAt(v, "version")), strings.Join(langs, ",")))
	}
	return strings.Join(out, " ")
}
