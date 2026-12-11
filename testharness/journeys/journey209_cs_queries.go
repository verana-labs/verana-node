package journeys

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
)

func init() {
	Register(Journey{ID: 209, Area: "cs", Name: "Credential schema queries: List filters and bounds, Get, Render JSON Schema (REST content type), Params", Run: RunCsQueriesJourney})
}

// RunCsQueriesJourney covers MOD-CS-QRY-1 (ecosystem_id, only_active, response_max_size 1..1024, default 64,
// ordered by id), MOD-CS-QRY-2, MOD-CS-QRY-3 (canonical, application/schema+json over REST) and MOD-CS-QRY-4.
func RunCsQueriesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	own, eco, err := lib.EcController(client, ctx, "cs209_own")
	if err != nil {
		return err
	}
	chain, err := lib.EcChainID(client, ctx)
	if err != nil {
		return err
	}
	var ids []uint64
	docs := map[uint64]map[string]any{}
	for i := range 3 {
		m := lib.EcSchemaMsg(own, eco)
		d := lib.EcSchemaDoc(lib.Unique(fmt.Sprintf("Cs209n%d", i)))
		m.JsonSchema = lib.EcJSON(d)
		id, _, err := lib.EcSendSchema(client, ctx, own, m)
		if err != nil {
			return err
		}
		ids, docs[id] = append(ids, id), d
	}
	if _, err := own.Send(client, ctx, &cstypes.MsgArchiveCredentialSchema{Corporation: own.Policy, Signer: own.DelegateAddr, Id: ids[1], Archive: true}); err != nil {
		return err
	}
	q := cstypes.NewQueryClient(client.Context())
	list := func(req *cstypes.QueryListCredentialSchemasRequest) ([]cstypes.CredentialSchema, error) {
		r, err := q.ListCredentialSchemas(ctx, req)
		if err != nil {
			return nil, err
		}
		return r.Schemas, nil
	}
	idsOf := func(ss []cstypes.CredentialSchema) string {
		var out []uint64
		for _, s := range ss {
			out = append(out, s.Id)
		}
		return fmt.Sprint(out)
	}

	// MOD-CS-QRY-1.
	got, err := list(&cstypes.QueryListCredentialSchemasRequest{EcosystemId: eco})
	c.Check("ecosystem_id filter returns the ecosystem's schemas ordered by id", err == nil && idsOf(got) == fmt.Sprint(ids), err, idsOf(got))
	canonical := err == nil
	for _, s := range got {
		canonical = canonical && s.JsonSchema == lib.EcCanonical(docs[s.Id], chain, s.Id) && s.EcosystemId == eco
	}
	c.Check("listed schemas carry their canonical json_schema", canonical)
	got, err = list(&cstypes.QueryListCredentialSchemasRequest{EcosystemId: eco, OnlyActive: true})
	c.Check("only_active leaves the archived schema out", err == nil && idsOf(got) == fmt.Sprint([]uint64{ids[0], ids[2]}), err, idsOf(got))
	got, err = list(&cstypes.QueryListCredentialSchemasRequest{EcosystemId: eco, ResponseMaxSize: 2})
	c.Check("response_max_size 2 returns the first two by id", err == nil && idsOf(got) == fmt.Sprint(ids[:2]), err, idsOf(got))
	got, err = list(&cstypes.QueryListCredentialSchemasRequest{EcosystemId: eco, ResponseMaxSize: 1, OnlyActive: true})
	c.Check("response_max_size 1 with only_active", err == nil && idsOf(got) == fmt.Sprint(ids[:1]), err, idsOf(got))
	got, err = list(&cstypes.QueryListCredentialSchemasRequest{EcosystemId: eco, ResponseMaxSize: 1024})
	c.Check("response_max_size 1024 accepted", err == nil && len(got) == 3, err, idsOf(got))
	_, err = list(&cstypes.QueryListCredentialSchemasRequest{EcosystemId: eco, ResponseMaxSize: 1025})
	c.Check("response_max_size 1025 refused", status.Code(err) == codes.InvalidArgument, err)
	got, err = list(&cstypes.QueryListCredentialSchemasRequest{})
	ordered := err == nil && len(got) > 0 && len(got) <= 64
	for i := 1; ordered && i < len(got); i++ {
		ordered = got[i-1].Id < got[i].Id
	}
	c.Check("unfiltered list: at most 64 by default, ordered by id", ordered, err, len(got))
	got, err = list(&cstypes.QueryListCredentialSchemasRequest{EcosystemId: 1 << 50})
	c.Check("unknown ecosystem: empty list", err == nil && len(got) == 0, err, idsOf(got))

	// MOD-CS-QRY-2.
	r, err := q.GetCredentialSchema(ctx, &cstypes.QueryGetCredentialSchemaRequest{Id: ids[1]})
	c.Check("Get Credential Schema returns the entry", err == nil && r.Schema.Id == ids[1] && r.Schema.EcosystemId == eco && r.Schema.Archived &&
		r.Schema.JsonSchema == lib.EcCanonical(docs[ids[1]], chain, ids[1]), err)
	_, err = q.GetCredentialSchema(ctx, &cstypes.QueryGetCredentialSchemaRequest{Id: 1 << 50})
	c.Check("Get Credential Schema of an unknown id is NotFound", status.Code(err) == codes.NotFound, err)

	// MOD-CS-QRY-3.
	want := lib.EcCanonical(docs[ids[0]], chain, ids[0])
	rr, err := q.RenderJsonSchema(ctx, &cstypes.QueryRenderJsonSchemaRequest{Id: ids[0]})
	c.Check("Render JSON Schema returns the canonical schema", err == nil && rr.Schema == want, err)
	_, err = q.RenderJsonSchema(ctx, &cstypes.QueryRenderJsonSchemaRequest{Id: 1 << 50})
	c.Check("Render JSON Schema of an unknown id is NotFound", status.Code(err) == codes.NotFound, err)
	code, ctype, body, err := lib.EcRestGet(ctx, fmt.Sprintf("/cs/v1/js/%d", ids[0]))
	c.Check("REST render: the schema itself, as application/schema+json", err == nil && code == 200 && strings.HasPrefix(ctype, "application/schema+json") &&
		string(body) == want, err, code, ctype, string(body))
	code, _, _, err = lib.EcRestGet(ctx, fmt.Sprintf("/cs/v1/js/%d", uint64(1<<50)))
	c.Check("REST render of an unknown id is 404", err == nil && code == 404, err, code)

	// MOD-CS-QRY-4.
	p, err := q.Params(ctx, &cstypes.QueryParamsRequest{})
	pp := p.GetParams()
	c.Check("cs Params returns the seven parameters, all positive", err == nil && pp.CredentialSchemaSchemaMaxSize > 0 &&
		pp.CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays > 0 && pp.CredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays > 0 &&
		pp.CredentialSchemaIssuerAccreditationValidityPeriodMaxDays > 0 && pp.CredentialSchemaVerifierAccreditationValidityPeriodMaxDays > 0 &&
		pp.CredentialSchemaHolderAccreditationValidityPeriodMaxDays > 0 && pp.CredentialSchemaPresentationValidityPeriodMaxDays > 0, err, pp)
	code, _, body, err = lib.EcRestGet(ctx, "/cs/v1/params")
	var rest struct {
		Params map[string]any `json:"params"`
	}
	jerr := json.Unmarshal(body, &rest)
	c.Check("cs Params over REST lists the same seven keys", err == nil && code == 200 && jerr == nil && len(rest.Params) == 7 &&
		fmt.Sprint(rest.Params["credential_schema_schema_max_size"]) == fmt.Sprint(pp.CredentialSchemaSchemaMaxSize), err, code, string(body))
	return c.Err()
}
