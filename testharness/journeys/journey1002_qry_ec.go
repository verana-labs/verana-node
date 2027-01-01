package journeys

import (
	"context"
	"fmt"

	gogoproto "github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

func init() {
	Register(Journey{ID: 1002, Area: "qry", Name: "Queries: Get Ecosystem", Run: RunQryEcosystemJourney})
}

// RunQryEcosystemJourney covers Get Ecosystem [MOD-ES-QRY-1] over REST and gRPC: the entry, its nested governance
// framework versions and documents, active_gf_only, preferred_language against the ecosystem's language, archiving,
// not found and invalid ids.
func RunQryEcosystemJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	co, err := lib.NewCorporation(client, ctx, lib.Unique("qec"), detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM, detypes.MsgType_MSG_TYPE_ARCHIVE_ECOSYSTEM,
		detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT, detypes.MsgType_MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION)
	if err != nil {
		return err
	}
	// The ecosystem's language differs from its corporation's, so the fallback names whose language it uses.
	ecoID, err := lib.QryCreateEcosystem(client, ctx, co, "fr")
	if err != nil {
		return err
	}
	before, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	if err := lib.QryThreeVersions(client, ctx, co, ecoID); err != nil {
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
	id := fmt.Sprint(ecoID)
	get := func(kv ...string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/ec/v1/get", lib.QryParams(append([]string{"id", id}, kv...)...))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	grpcGet := func(req *ectypes.QueryGetEcosystemRequest) func(context.Context) (gogoproto.Message, error) {
		return func(ctx context.Context) (gogoproto.Message, error) {
			return ectypes.NewQueryClient(client.Context()).GetEcosystem(ctx, req)
		}
	}

	r := get()
	c.Check("Get Ecosystem: 200 JSON", r.OK(), r)
	err = lib.QrySameAsGRPC(client, ctx, r, grpcGet(&ectypes.QueryGetEcosystemRequest{Id: ecoID}))
	c.Check("Get Ecosystem: REST equals gRPC", err == nil, err)
	c.Check("Get Ecosystem: snake_case keys", len(lib.QryNonSnake(r.JSON)) == 0, lib.QryNonSnake(r.JSON))
	kinds := map[string]string{"ecosystem.id": "u64", "ecosystem.vs_id": "u64", "ecosystem.created": "time", "ecosystem.archived": "bool",
		"ecosystem.language": "str", "ecosystem.active_version": "u32", "ecosystem.acceptance_deadline": "time?"}
	for i := range 3 {
		v := fmt.Sprintf("ecosystem.versions.%d.", i)
		for k, kind := range map[string]string{"id": "u64", "ecosystem_id": "u64", "corporation_id": "u64", "created": "time", "version": "u32",
			"active_since": "time?", "documents.0.id": "u64", "documents.0.gfv_id": "u64", "documents.0.created": "time",
			"documents.0.language": "str", "documents.0.url": "str", "documents.0.digest_sri": "str"} {
			kinds[v+k] = kind
		}
	}
	c.Check("Get Ecosystem: field encodings", len(lib.QryKinds(r.JSON, kinds)) == 0, lib.QryKinds(r.JSON, kinds))
	c.Check("entry: id, vs_id of the controller, language", r.U64("ecosystem.id") == ecoID && r.U64("ecosystem.vs_id") == co.VsID &&
		r.Str("ecosystem.language") == "fr", r)
	c.Check("entry: not archived at creation", r.At("ecosystem.archived") == false, r.At("ecosystem.archived"))
	c.Check("entry: created before the framework changes", !lib.QryTime(r.At("ecosystem.created")).IsZero() && !lib.QryTime(r.At("ecosystem.created")).After(before))
	c.Check("entry: active_version 2 after one activation", r.U64("ecosystem.active_version") == 2, r.At("ecosystem.active_version"))
	deadline := lib.QryTime(r.At("ecosystem.acceptance_deadline"))
	grace := gfp.Params.GfAcceptanceGraceMin
	c.Check("entry: acceptance_deadline is the activation time plus the grace", !deadline.Before(before.Add(grace)) && !deadline.After(after.Add(grace)), deadline)
	versions := r.List("ecosystem.versions")
	c.Check("nested: the three versions, in version order", len(versions) == 3 && qryVersionNumbers(versions) == "1,2,3", qryVersionNumbers(versions))
	for _, v := range versions {
		c.Check(fmt.Sprintf("nested: version %v belongs to the ecosystem only", lib.QryAt(v, "version")),
			lib.QryU64(lib.QryAt(v, "ecosystem_id")) == ecoID && lib.QryU64(lib.QryAt(v, "corporation_id")) == 0, v)
	}
	c.Check("nested: documents per version", qryDocs(versions) == "1:fr 2:en,fr 3:de,es", qryDocs(versions))
	if len(versions) == 3 {
		c.Check("nested: version 1 and 2 active, version 3 a draft", lib.QryAt(versions[0], "active_since") != nil && lib.QryAt(versions[1], "active_since") != nil &&
			lib.QryAt(versions[2], "active_since") == nil, versions)
	}

	views := []struct {
		name string
		kv   []string
		want string
		req  *ectypes.QueryGetEcosystemRequest
	}{
		{"active_gf_only keeps the active version", []string{"active_gf_only", "true"}, "2:en,fr", &ectypes.QueryGetEcosystemRequest{Id: ecoID, ActiveGfOnly: true}},
		{"preferred_language it: the ecosystem's language, else the earliest", []string{"preferred_language", "it"}, "1:fr 2:fr 3:es",
			&ectypes.QueryGetEcosystemRequest{Id: ecoID, PreferredLanguage: "it"}},
		{"preferred_language en", []string{"preferred_language", "en"}, "1:fr 2:en 3:es", &ectypes.QueryGetEcosystemRequest{Id: ecoID, PreferredLanguage: "en"}},
		{"preferred_language de", []string{"preferred_language", "de"}, "1:fr 2:fr 3:de", &ectypes.QueryGetEcosystemRequest{Id: ecoID, PreferredLanguage: "de"}},
		{"active_gf_only with preferred_language", []string{"active_gf_only", "true", "preferred_language", "en"}, "2:en",
			&ectypes.QueryGetEcosystemRequest{Id: ecoID, ActiveGfOnly: true, PreferredLanguage: "en"}},
	}
	for _, v := range views {
		r := get(v.kv...)
		c.Check(v.name, r.OK() && qryDocs(r.List("ecosystem.versions")) == v.want, qryDocs(r.List("ecosystem.versions")), " != ", v.want)
		err := lib.QrySameAsGRPC(client, ctx, r, grpcGet(v.req))
		c.Check(v.name+": REST equals gRPC", err == nil, err)
	}

	// Archiving is informational and shows on the entry.
	archive := func(on bool) error {
		_, err := co.Send(client, ctx, &ectypes.MsgArchiveEcosystem{Corporation: co.Policy, Signer: co.DelegateAddr, Id: ecoID, Archive: on})
		return err
	}
	err = archive(true)
	r = get()
	c.Check("archived ecosystem still returned, archived true", err == nil && r.OK() && r.At("ecosystem.archived") == true, err, r)
	err = archive(false)
	r = get()
	c.Check("unarchived ecosystem: archived false", err == nil && r.OK() && r.At("ecosystem.archived") == false, err, r)

	// Not found and invalid parameters.
	r, _ = lib.QryGet(ctx, "/ec/v1/get", lib.QryParams("id", lib.QryMaxU64))
	c.Check("unknown ecosystem: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	_, err = ectypes.NewQueryClient(client.Context()).GetEcosystem(ctx, &ectypes.QueryGetEcosystemRequest{Id: 1<<64 - 1})
	c.Check("unknown ecosystem: gRPC NotFound", status.Code(err) == codes.NotFound, err)
	for _, bad := range []struct{ name, value string }{{"id 0", "0"}, {"id not a number", "x1"}, {"id above uint64", "18446744073709551616"}} {
		r, _ := lib.QryGet(ctx, "/ec/v1/get", lib.QryParams("id", bad.value))
		c.Check(bad.name+": 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	}
	r, _ = lib.QryGet(ctx, "/ec/v1/get", nil)
	c.Check("missing id: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	_, err = ectypes.NewQueryClient(client.Context()).GetEcosystem(ctx, &ectypes.QueryGetEcosystemRequest{})
	c.Check("id 0: gRPC InvalidArgument", status.Code(err) == codes.InvalidArgument, err)
	return c.Err()
}
