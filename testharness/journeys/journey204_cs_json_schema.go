package journeys

import (
	"context"
	"fmt"
	"strings"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
)

func init() {
	Register(Journey{ID: 204, Area: "cs", Name: "Create Credential Schema: JSON Schema validity, drafts, required fields and the size limit", Run: RunCsJSONSchemaJourney})
}

// RunCsJSONSchemaJourney covers the json_schema check of MOD-CS-MSG-1-2-1: a valid JSON Schema of at most
// credential_schema_schema_max_size bytes, stored canonical under its registry $id.
func RunCsJSONSchemaJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	own, eco, err := lib.EcController(client, ctx, "cs204_own")
	if err != nil {
		return err
	}
	vpr, err := lib.EcVprID(client, ctx)
	if err != nil {
		return err
	}
	send := func(schema string) (uint64, error) {
		m := lib.EcSchemaMsg(own, eco)
		m.JsonSchema = schema
		id, _, err := lib.EcSendSchema(client, ctx, own, m)
		return id, err
	}
	doc := func(edit func(map[string]any)) string {
		d := lib.EcSchemaDoc(lib.Unique("Cs204"))
		if edit != nil {
			edit(d)
		}
		return lib.EcJSON(d)
	}
	invalid := cstypes.ErrInvalidJSONSchema.Error()
	refused := func(name, schema string, parts ...string) {
		_, err := send(schema)
		c.Check(name, lib.ErrHas(err, append([]string{invalid}, parts...)...), err)
	}

	refused("empty json_schema refused", "", "cannot be empty")
	refused("text that is not JSON refused", `{"title": "x",`, "invalid JSON")
	refused("JSON array refused", `[{"type":"object"}]`, "must be a JSON object")
	refused("data after the schema refused", doc(nil)+` {}`, "invalid JSON")
	for _, f := range []string{"$schema", "type", "title", "description"} {
		refused("schema without "+f+" refused", doc(func(d map[string]any) { delete(d, f) }), "missing required field: "+f)
	}
	refused("root type other than object refused", doc(func(d map[string]any) { d["type"] = "array" }), "root schema type must be 'object'")
	refused("empty title refused", doc(func(d map[string]any) { d["title"] = "" }), "title must be a non-empty string")
	refused("non-string description refused", doc(func(d map[string]any) { d["description"] = 7 }), "description must be a non-empty string")
	refused("schema without properties refused", doc(func(d map[string]any) { delete(d, "properties") }), "non-empty properties")
	refused("schema with empty properties refused", doc(func(d map[string]any) { d["properties"] = map[string]any{} }), "non-empty properties")
	refused("unknown $schema draft refused", doc(func(d map[string]any) { d["$schema"] = "https://example.com/my-schema" }), fmt.Sprintf("$schema must be %q", cstypes.SchemaDraft))
	refused("property type that is not a type name refused", doc(func(d map[string]any) {
		d["properties"] = map[string]any{"age": map[string]any{"type": 5}}
	}), "not a valid JSON Schema")
	refused("negative minLength refused", doc(func(d map[string]any) {
		d["properties"] = map[string]any{"name": map[string]any{"type": "string", "minLength": -1}}
	}), "not a valid JSON Schema")
	valid := doc(nil)
	refused("duplicate key refused", strings.Replace(valid, `{"$schema"`, `{"title":"dup","$schema"`, 1), "duplicate key")

	// Draft 2020-12 is the only draft accepted.
	for _, draft := range []string{
		"http://json-schema.org/draft-04/schema#",
		"http://json-schema.org/draft-06/schema#",
		"http://json-schema.org/draft-07/schema#",
		"https://json-schema.org/draft/2019-09/schema",
	} {
		refused("schema of draft "+draft+" refused", doc(func(d map[string]any) { d["$schema"] = draft }), fmt.Sprintf("$schema must be %q", cstypes.SchemaDraft))
	}
	_, err = send(doc(func(d map[string]any) { d["$schema"] = cstypes.SchemaDraft }))
	c.Check("schema of draft 2020-12 accepted", err == nil, err)

	// A deep but valid schema is a valid JSON Schema.
	deep := map[string]any{"type": "string"}
	for range 70 {
		deep = map[string]any{"type": "object", "properties": map[string]any{"n": deep}}
	}
	_, err = send(doc(func(d map[string]any) { d["properties"] = map[string]any{"deep": deep} }))
	c.Known("a valid schema nested 140 levels deep accepted", err == nil, "node refuses nesting beyond 64 levels (cs MaxJSONSchemaDepth), the spec sets no depth limit")

	// The size limit is credential_schema_schema_max_size bytes of the submitted json_schema.
	p, err := cstypes.NewQueryClient(client.Context()).Params(ctx, &cstypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	max := int(p.Params.CredentialSchemaSchemaMaxSize)
	sized := func(n int) (map[string]any, string) {
		d := lib.EcSchemaDoc(lib.Unique("Cs204Max"))
		base := len(lib.EcJSON(d))
		if n < base {
			return d, lib.EcJSON(d)
		}
		d["description"] = d["description"].(string) + strings.Repeat("x", n-base)
		return d, lib.EcJSON(d)
	}
	atMax, s := sized(max)
	id, err := send(s)
	c.Check(fmt.Sprintf("schema of exactly %d bytes accepted", max), len(s) == max && err == nil, len(s), err)
	if err == nil {
		got := c.EcGetSchema(client, ctx, id)
		c.Check("the schema at the limit is stored whole, canonical", got.JsonSchema == lib.EcCanonical(atMax, vpr, id), len(got.JsonSchema))
	}
	_, s = sized(max + 1)
	_, err = send(s)
	c.Check(fmt.Sprintf("schema of %d bytes refused", max+1), len(s) == max+1 && lib.ErrHas(err, invalid, fmt.Sprintf("exceeds %d bytes", max)), err)
	return c.Err()
}
