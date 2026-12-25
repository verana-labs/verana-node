package journeys

import (
	"context"
	"fmt"

	gogoproto "github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

func init() {
	Register(Journey{ID: 1003, Area: "qry", Name: "Queries: Get Governance Framework Version, Get Ecosystem Acceptance", Run: RunQryGovernanceFrameworkJourney})
}

// RunQryGovernanceFrameworkJourney covers Get Governance Framework Version [MOD-GF-QRY-1] for a corporation, an
// ecosystem and the network framework, its document selection, and Get Ecosystem Acceptance [MOD-GF-QRY-2].
func RunQryGovernanceFrameworkJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	gfQ := gftypes.NewQueryClient(client.Context())
	co, err := lib.NewCorporation(client, ctx, lib.Unique("qgf"), detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM,
		detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT, detypes.MsgType_MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION)
	if err != nil {
		return err
	}
	ecoID, err := lib.QryCreateEcosystem(client, ctx, co, "en")
	if err != nil {
		return err
	}
	// Version 2 of the ecosystem: its de document precedes its en document.
	for _, lang := range []string{"de", "en"} {
		if err := lib.QryAddDoc(client, ctx, co, ecoID, 2, lang); err != nil {
			return err
		}
	}
	part, err := lib.NewParticipant(client, ctx, lib.Unique("qgf_p"), ecoID)
	if err != nil {
		return err
	}
	gfv := func(kv ...string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/gf/v1/get", lib.QryParams(kv...))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	grpcGFV := func(req *gftypes.QueryGetGovernanceFrameworkVersionRequest) func(context.Context) (gogoproto.Message, error) {
		return func(ctx context.Context) (gogoproto.Message, error) {
			return gfQ.GetGovernanceFrameworkVersion(ctx, req)
		}
	}
	kinds := map[string]string{"version.id": "u64", "version.ecosystem_id": "u64", "version.corporation_id": "u64", "version.created": "time",
		"version.version": "u32", "version.active_since": "time?", "version.documents.0.id": "u64", "version.documents.0.gfv_id": "u64",
		"version.documents.0.created": "time", "version.documents.0.language": "str", "version.documents.0.url": "str", "version.documents.0.digest_sri": "str"}

	// A corporation's version.
	corp, err := cotypes.NewQueryClient(client.Context()).GetCorporation(ctx, &cotypes.QueryGetCorporationRequest{CorporationId: co.ID})
	if err != nil || len(corp.Corporation.Versions) != 1 {
		return fmt.Errorf("corporation %d versions: %v", co.ID, err)
	}
	cgf := corp.Corporation.Versions[0].Id
	r := gfv("id", fmt.Sprint(cgf))
	c.Check("corporation version: 200 JSON", r.OK(), r)
	err = lib.QrySameAsGRPC(client, ctx, r, grpcGFV(&gftypes.QueryGetGovernanceFrameworkVersionRequest{Id: cgf}))
	c.Check("corporation version: REST equals gRPC", err == nil, err)
	c.Check("corporation version: field encodings", len(lib.QryKinds(r.JSON, kinds)) == 0, lib.QryKinds(r.JSON, kinds))
	c.Check("corporation version: snake_case keys", len(lib.QryNonSnake(r.JSON)) == 0, lib.QryNonSnake(r.JSON))
	c.Check("corporation version: owner is the corporation only, version 1 active", r.U64("version.id") == cgf && r.U64("version.corporation_id") == co.ID &&
		r.U64("version.ecosystem_id") == 0 && r.U64("version.version") == 1 && r.At("version.active_since") != nil, r)
	c.Check("corporation version: its creation document", r.Len("version.documents") == 1 && r.Str("version.documents.0.language") == "en" &&
		r.Str("version.documents.0.url") == lib.FixtureDocURL && r.Str("version.documents.0.digest_sri") == lib.FixtureDocSRI &&
		r.U64("version.documents.0.gfv_id") == cgf, r)

	// An ecosystem's versions and the document selection of preferred_language [MOD-GF-QRY-1-3].
	eco, err := ectypes.NewQueryClient(client.Context()).GetEcosystem(ctx, &ectypes.QueryGetEcosystemRequest{Id: ecoID})
	if err != nil || len(eco.Ecosystem.Versions) != 2 {
		return fmt.Errorf("ecosystem %d versions: %v", ecoID, err)
	}
	e1, e2 := eco.Ecosystem.Versions[0].Id, eco.Ecosystem.Versions[1].Id
	r = gfv("id", fmt.Sprint(e1))
	c.Check("ecosystem version: owner is the ecosystem only", r.OK() && r.U64("version.ecosystem_id") == ecoID && r.U64("version.corporation_id") == 0 &&
		r.U64("version.version") == 1, r)
	r = gfv("id", fmt.Sprint(e2))
	c.Check("ecosystem draft: version 2, not active, both documents", r.OK() && r.U64("version.version") == 2 && r.At("version.active_since") == nil &&
		qryDocs([]any{r.At("version")}) == "2:de,en", r)
	selections := []struct {
		name, lang, want string
	}{
		{"preferred_language present: its document", "de", "2:de"},
		{"preferred_language absent: the ecosystem's language before the earliest", "it", "2:en"},
		{"preferred_language en", "en", "2:en"},
	}
	for _, s := range selections {
		r := gfv("id", fmt.Sprint(e2), "preferred_language", s.lang)
		c.Check(s.name, r.OK() && qryDocs([]any{r.At("version")}) == s.want, r)
		err := lib.QrySameAsGRPC(client, ctx, r, grpcGFV(&gftypes.QueryGetGovernanceFrameworkVersionRequest{Id: e2, PreferredLanguage: s.lang}))
		c.Check(s.name+": REST equals gRPC", err == nil, err)
	}

	// The network framework: no owner; without a subject language the earliest document is selected.
	params, err := gfQ.Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	for _, nid := range params.NetworkGovernanceFrameworkVersions {
		r := gfv("id", fmt.Sprint(nid))
		c.Check(fmt.Sprintf("network version %d: no ecosystem, no corporation, documents", nid), r.OK() && r.U64("version.ecosystem_id") == 0 &&
			r.U64("version.corporation_id") == 0 && r.Len("version.documents") >= 1, r)
		docs := r.List("version.documents")
		var earliest any
		for _, d := range docs {
			if earliest == nil || lib.QryTime(lib.QryAt(d, "created")).Before(lib.QryTime(lib.QryAt(earliest, "created"))) ||
				(lib.QryTime(lib.QryAt(d, "created")).Equal(lib.QryTime(lib.QryAt(earliest, "created"))) && lib.QryU64(lib.QryAt(d, "id")) < lib.QryU64(lib.QryAt(earliest, "id"))) {
				earliest = d
			}
		}
		one := gfv("id", fmt.Sprint(nid), "preferred_language", "zz")
		c.Check(fmt.Sprintf("network version %d: a language it lacks selects the earliest document", nid), one.OK() && one.Len("version.documents") == 1 &&
			lib.QryU64(one.At("version.documents.0.id")) == lib.QryU64(lib.QryAt(earliest, "id")), one)
	}

	// Not found and invalid ids [MOD-GF-QRY-1-2].
	r = gfv("id", lib.QryMaxU64)
	c.Check("unknown version: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	_, err = gfQ.GetGovernanceFrameworkVersion(ctx, &gftypes.QueryGetGovernanceFrameworkVersionRequest{Id: 1<<64 - 1})
	c.Check("unknown version: gRPC NotFound", status.Code(err) == codes.NotFound, err)
	r = gfv("id", "0")
	c.Check("id 0: refused, no entry", r.Status == 404 || r.Status == 400, r)
	r = gfv("id", "v1")
	c.Check("id not a number: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)

	// Get Ecosystem Acceptance [MOD-GF-QRY-2].
	acc := func(eco, corp string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/gf/v1/acceptance", lib.QryParams("ecosystem_id", eco, "corporation_id", corp))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	accKinds := map[string]string{"acceptance.ecosystem_id": "u64", "acceptance.corporation_id": "u64", "acceptance.version": "u32", "acceptance.accepted": "time"}
	r = acc(fmt.Sprint(ecoID), fmt.Sprint(part.ID))
	c.Check("acceptance: 200 JSON", r.OK(), r)
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return gfQ.GetEcosystemAcceptance(ctx, &gftypes.QueryGetEcosystemAcceptanceRequest{EcosystemId: ecoID, CorporationId: part.ID})
	})
	c.Check("acceptance: REST equals gRPC", err == nil, err)
	c.Check("acceptance: field encodings", len(lib.QryKinds(r.JSON, accKinds)) == 0, lib.QryKinds(r.JSON, accKinds))
	c.Check("acceptance: snake_case keys", len(lib.QryNonSnake(r.JSON)) == 0, lib.QryNonSnake(r.JSON))
	c.Check("acceptance: the key and version 1", r.U64("acceptance.ecosystem_id") == ecoID && r.U64("acceptance.corporation_id") == part.ID &&
		r.U64("acceptance.version") == 1, r)
	first := lib.QryTime(r.At("acceptance.accepted"))
	if err := lib.QryActivate(client, ctx, co, ecoID); err != nil {
		return err
	}
	if err := part.AcceptEcosystem(client, ctx, ecoID); err != nil {
		return err
	}
	r = acc(fmt.Sprint(ecoID), fmt.Sprint(part.ID))
	c.Check("acceptance: the last version accepted and its time", r.OK() && r.U64("acceptance.version") == 2 && lib.QryTime(r.At("acceptance.accepted")).After(first), r)
	r = acc(fmt.Sprint(ecoID), lib.QryMaxU64)
	c.Check("acceptance of a corporation that accepted nothing: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	r = acc(lib.QryMaxU64, fmt.Sprint(part.ID))
	c.Check("acceptance of an unknown ecosystem: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	_, err = gfQ.GetEcosystemAcceptance(ctx, &gftypes.QueryGetEcosystemAcceptanceRequest{EcosystemId: ecoID, CorporationId: 1<<64 - 1})
	c.Check("acceptance not found: gRPC NotFound", status.Code(err) == codes.NotFound, err)
	r = acc("e", fmt.Sprint(part.ID))
	c.Check("ecosystem_id not a number: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	r = acc(fmt.Sprint(ecoID), "-2")
	c.Check("corporation_id not a uint64: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)

	// The acceptance of the network framework is on the corporation, that of a corporation framework on the delegate's authorization.
	cr, _ := lib.QryGet(ctx, "/co/v1/get", lib.QryParams("corporation_id", fmt.Sprint(part.ID)))
	c.Check("network framework acceptance read on the corporation", cr.OK() && cr.U64("corporation.accepted_ngf_version") == uint64(params.NgfVersion), cr)
	da, _ := lib.QryGet(ctx, "/de/v1/authz/get", lib.QryParams("corporation_id", fmt.Sprint(co.ID), "delegate", co.DelegateAddr))
	c.Check("corporation framework acceptance read on the delegate authorization", da.OK() && da.U64("delegate_authorization.accepted_cgf_version") == 1, da)
	return c.Err()
}
