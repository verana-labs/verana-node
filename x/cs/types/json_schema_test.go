package types_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/cs/types"
)

const (
	draft04   = "http://json-schema.org/draft-04/schema#"
	draft06   = "http://json-schema.org/draft-06/schema#"
	draft07   = "http://json-schema.org/draft-07/schema#"
	draft2019 = "https://json-schema.org/draft/2019-09/schema"
	draft2020 = "https://json-schema.org/draft/2020-12/schema"
)

// schemaDoc returns a schema of the given draft whose property "a" is property,
// with extra members appended at the root.
func schemaDoc(draft, property, extra string) string {
	return fmt.Sprintf(`{"$schema":%q,"title":"T","description":"d","type":"object","properties":{"a":%s}%s}`, draft, property, extra)
}

// nested wraps {} in n levels of open and close.
func nested(open, close string, n int) string {
	return strings.Repeat(open, n) + `{}` + strings.Repeat(close, n)
}

// The verdicts of the pinned jsonschema module: a module version that changes one is consensus-breaking.
func TestValidateJSONSchema_Verdicts(t *testing.T) {
	str := `{"type":"string"}`
	tests := []struct {
		name   string
		schema string
		valid  bool
	}{
		{"2020-12 string property", schemaDoc(draft2020, str, ""), true},
		{"2020-12 $defs, $ref, oneOf and prefixItems", schemaDoc(draft2020, `{"$defs":{"n":{"type":"integer"}},"oneOf":[{"$ref":"#/properties/a/$defs/n"},{"type":"array","prefixItems":[{"type":"string"}]}]}`, ""), true},
		{"2020-12 type 42", schemaDoc(draft2020, `{"type":42}`, ""), false},
		{"2020-12 minLength not a number", schemaDoc(draft2020, `{"type":"string","minLength":"x"}`, ""), false},
		{"2020-12 required not an array", schemaDoc(draft2020, str, `,"required":"a"`), false},
		{"2020-12 repeated required", schemaDoc(draft2020, str, `,"required":["a","a"]`), false},
		{"2020-12 submitted $id not a string", schemaDoc(draft2020, str, `,"$id":42`), true},
		{"2020-12 submitted $id with a fragment", schemaDoc(draft2020, str, `,"$id":"https://x.example/s#v1"`), true},
		{"2020-12 lookahead pattern", schemaDoc(draft2020, `{"type":"string","pattern":"^(?=.*[A-Z]).+$"}`, ""), false},
		{"2020-12 unparseable pattern", schemaDoc(draft2020, `{"type":"string","pattern":"(["}`, ""), false},
		{"2020-12 multipleOf 1e-300", schemaDoc(draft2020, `{"type":"number","multipleOf":1e-300}`, ""), false},
		{"2020-12 multipleOf that rounds to 0", schemaDoc(draft2020, `{"type":"number","multipleOf":1e-330}`, ""), false},
		{"2020-12 number beyond float64", schemaDoc(draft2020, `{"type":"number","maximum":1e999}`, ""), false},
		{"2019-09 refused", schemaDoc(draft2019, str, ""), false},
		{"draft-07 refused", schemaDoc(draft07, str, ""), false},
		{"draft-06 refused", schemaDoc(draft06, str, ""), false},
		{"draft-04 refused", schemaDoc(draft04, str, ""), false},
		{"2020-12 integer beyond float64 precision", schemaDoc(draft2020, `{"type":"integer","maximum":9007199254740993}`, ""), false},
		{"2020-12 const of 23 digits", schemaDoc(draft2020, `{"const":12345678901234567890123}`, ""), false},
		{"2020-12 numbers spelled another way than JCS", schemaDoc(draft2020, `{"type":"number","minimum":-0,"multipleOf":2.00,"maximum":1E2}`, ""), true},
		{"duplicate key", schemaDoc(draft2020, str, `,"title":"U"`), false},
		{"duplicate key spelled with an escape", schemaDoc(draft2020, str, `,"\u0074itle":"T"`), false},
		{"nested duplicate key", schemaDoc(draft2020, `{"type":"string","type":"string"}`, ""), false},
		{"2020-12 required of an exponent string and a number", schemaDoc(draft2020, str, `,"required":["1e-999999",0]`), false},
		{"nested 64 levels deep", schemaDoc(draft2020, nested(`{"items":`, `}`, 61), ""), true},
		{"nested 65 levels deep", schemaDoc(draft2020, nested(`{"items":`, `}`, 62), ""), false},
		{"array nested 65 levels deep", schemaDoc(draft2020, `{"default":`+nested(`[`, `]`, 61)+`}`, ""), false},
		{"root not an object", `[]`, false},
		{"null", `null`, false},
		{"empty", ``, false},
		{"root type array", strings.Replace(schemaDoc(draft2020, str, ""), `"type":"object"`, `"type":"array"`, 1), false},
		{"no title", strings.Replace(schemaDoc(draft2020, str, ""), `"title":"T",`, "", 1), false},
		{"empty properties", fmt.Sprintf(`{"$schema":%q,"title":"T","description":"d","type":"object","properties":{}}`, draft2020), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := types.ValidateJSONSchema(tc.schema)
			if tc.valid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}

// $schema is the URI of draft 2020-12, written exactly.
func TestValidateJSONSchema_SchemaURL(t *testing.T) {
	require.NoError(t, types.ValidateJSONSchema(schemaDoc(draft2020, `{"type":"string"}`, "")))
	for _, url := range []string{
		draft2020 + "#",
		"http://json-schema.org/draft/2020-12/schema",
		"https://json-schema.org/draft/2020-12/schema/",
		"HTTPS://json-schema.org/draft/2020-12/schema",
		draft2019, draft07, draft06, draft04,
		"https://json-schema.org/draft-08/schema",
		"not-a-uri",
		"file:///etc/hosts",
		"",
	} {
		require.ErrorContains(t, types.ValidateJSONSchema(schemaDoc(url, `{"type":"string"}`, "")), "$schema must be", url)
	}
	for _, schema := range []string{
		`{"title":"T","description":"d","type":"object","properties":{"a":{"type":"string"}}}`,
		`{"$schema":42,"title":"T","description":"d","type":"object","properties":{"a":{"type":"string"}}}`,
		`{"$schema":null,"title":"T","description":"d","type":"object","properties":{"a":{"type":"string"}}}`,
	} {
		require.Error(t, types.ValidateJSONSchema(schema), schema)
	}
}

// The schema is one resource: no nested $id or $schema string, no reference outside it, whatever member the
// object sits under and including the data of const, enum, default and examples.
func TestValidateJSONSchema_SelfContained(t *testing.T) {
	str := `{"type":"string"}`
	tests := []struct {
		name   string
		schema string
		want   string
	}{
		{"nested $id under properties' schema", schemaDoc(draft2020, `{"type":"object","$id":"https://x.example/a"}`, ""), "/properties/a/$id"},
		{"nested $id with the form of another schema", schemaDoc(draft2020, `{"type":"object","$id":"vpr:verana:vna:cs:2"}`, ""), "/properties/a/$id"},
		{"nested $schema", schemaDoc(draft2020, `{"type":"object","$schema":"`+draft2020+`"}`, ""), "/properties/a/$schema"},
		{"$id under $defs", schemaDoc(draft2020, str, `,"$defs":{"d":{"$id":"d.json"}}`), "/$defs/d/$id"},
		{"$id under definitions", schemaDoc(draft2020, str, `,"definitions":{"d":{"$id":"d.json"}}`), "/definitions/d/$id"},
		{"$id under dependencies", schemaDoc(draft2020, str, `,"dependencies":{"a":{"$id":"d.json"}}`), "/dependencies/a/$id"},
		{"$id under an extension keyword", schemaDoc(draft2020, str, `,"x-ext":{"deep":[{"$id":"d.json"}]}`), "/x-ext/deep/0/$id"},
		{"$id in const", schemaDoc(draft2020, `{"const":{"$id":"d.json"}}`, ""), "/properties/a/const/$id"},
		{"$schema in enum", schemaDoc(draft2020, `{"enum":[{"$schema":"x"}]}`, ""), "/properties/a/enum/0/$schema"},
		{"$id in default", schemaDoc(draft2020, `{"default":{"$id":"d.json"}}`, ""), "/properties/a/default/$id"},
		{"$id in examples", schemaDoc(draft2020, `{"examples":[[{"$id":"d.json"}]]}`, ""), "/properties/a/examples/0/0/$id"},
		{"external $ref", schemaDoc(draft2020, `{"$ref":"https://x.example/s.json"}`, ""), "/properties/a/$ref"},
		{"relative $ref", schemaDoc(draft2020, `{"$ref":"other.json#/a"}`, ""), "/properties/a/$ref"},
		{"empty $ref", schemaDoc(draft2020, `{"$ref":""}`, ""), "/properties/a/$ref"},
		{"external $dynamicRef", schemaDoc(draft2020, `{"$dynamicRef":"s.json#x"}`, ""), "/properties/a/$dynamicRef"},
		{"external $recursiveRef", schemaDoc(draft2020, `{"$recursiveRef":"s.json"}`, ""), "/properties/a/$recursiveRef"},
		{"external $ref in an extension keyword", schemaDoc(draft2020, str, `,"x-ext":{"$ref":"s.json"}`), "/x-ext/$ref"},
		{"external $ref in const", schemaDoc(draft2020, `{"const":{"$ref":"s.json"}}`, ""), "/properties/a/const/$ref"},
		{"external $ref at the root", schemaDoc(draft2020, str, `,"$ref":"s.json"`), "/$ref"},
		{"the first in key order", schemaDoc(draft2020, str, `,"$defs":{"z":{"$ref":"z.json"},"b":{"$id":"b.json"}}`), "/$defs/b/$id"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.ErrorContains(t, types.ValidateJSONSchema(tc.schema), tc.want)
		})
	}

	for name, schema := range map[string]string{
		"root $id of any value, replaced at execution": schemaDoc(draft2020, str, `,"$id":"https://x.example/s"`),
		"root $ref to the document":                    schemaDoc(draft2020, str, `,"$ref":"#/$defs/d","$defs":{"d":{"type":"string"}}`),
		"internal references":                          schemaDoc(draft2020, `{"$ref":"#/$defs/d"}`, `,"$defs":{"d":{"type":"string"}}`),
		"$dynamicRef to a fragment":                    schemaDoc(draft2020, `{"$dynamicRef":"#node"}`, `,"$defs":{"n":{"$dynamicAnchor":"node"}}`),
		"$recursiveRef to a fragment in data":          schemaDoc(draft2020, `{"const":{"$recursiveRef":"#"}}`, ""),
		"properties named $id, $schema and $ref":       schemaDoc(draft2020, `{"type":"object","properties":{"$id":{"type":"string"},"$schema":{"type":"string"},"$ref":{"type":"string"}}}`, ""),
		"a property named $id under $defs":             schemaDoc(draft2020, str, `,"$defs":{"d":{"properties":{"$id":{"type":"string"}}}}`),
		"$id and $ref that are not strings":            schemaDoc(draft2020, `{"const":{"$id":1,"$schema":null,"$ref":{"a":1}}}`, ""),
		"data without such a member":                   schemaDoc(draft2020, `{"const":{"a":"$id","b":"s.json"},"enum":["$ref"]}`, ""),
	} {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, types.ValidateJSONSchema(schema))
		})
	}
}

// The refusal names the first failure by location and counts the others, the
// same text on every node whatever the size of the schema.
func TestValidateJSONSchema_ErrorText(t *testing.T) {
	schema := schemaDoc(draft2020, `{"type":42}`, `,"required":"a","$defs":{"b":{"minLength":"x"},"c":{"maxLength":-1},"d":{"pattern":7},"e":{"items":5}}`)
	for range 50 {
		require.EqualError(t, types.ValidateJSONSchema(schema), "not a valid JSON Schema: at '/$defs/b/minLength': got string, want integer (first of 7 failures)")
	}

	var defs []string
	for i := 0; len(strings.Join(defs, ",")) < 8000; i++ {
		defs = append(defs, fmt.Sprintf(`"d%d":{"type":%d}`, i, i))
	}
	err := types.ValidateJSONSchema(schemaDoc(draft2020, `{"type":"string"}`, `,"$defs":{`+strings.Join(defs, ",")+`}`))
	require.Error(t, err)
	require.Less(t, len(err.Error()), 200, err.Error())
}

// json_schema is I-JSON, the input of JCS: what encoding/json would replace
// with U+FFFD is refused, not stored.
func TestValidateJSONSchema_IJSON(t *testing.T) {
	for bad, want := range map[string]string{
		schemaDoc(draft2020, `{"type":"string","pattern":"^\ud800$"}`, ""): "unpaired surrogate",
		schemaDoc(draft2020, `{"const":"\udc00"}`, ""):                     "unpaired surrogate",
		schemaDoc(draft2020, `{"const":"\ud800\u0041"}`, ""):               "unpaired surrogate",
		schemaDoc(draft2020, `{"const":"a\ud83d"}`, ""):                    "unpaired surrogate",
		schemaDoc(draft2020, `{"type":"string"}`, `,"\ud800":1`):           "unpaired surrogate",
		schemaDoc(draft2020, `{"const":"\uffff"}`, ""):                     "noncharacter U+FFFF",
		schemaDoc(draft2020, `{"const":"\uFDD0"}`, ""):                     "noncharacter U+FDD0",
		schemaDoc(draft2020, `{"const":"\udbff\udfff"}`, ""):               "noncharacter U+10FFFF",
		schemaDoc(draft2020, "{\"const\":\"\uFFFE\"}", ""):                 "noncharacter U+FFFE",
		schemaDoc(draft2020, "{\"const\":\"\U0001FFFF\"}", ""):             "noncharacter U+1FFFF",
		schemaDoc(draft2020, "{\"const\":\"\xff\xfe\"}", ""):               "not valid UTF-8",
	} {
		require.ErrorContains(t, types.ValidateJSONSchema(bad), want, bad)
	}
	for _, good := range []string{
		schemaDoc(draft2020, `{"const":"\ud83d\ude00"}`, ""),
		schemaDoc(draft2020, `{"const":"\\ud800"}`, ""),
		schemaDoc(draft2020, `{"const":"\u00e9\ufffd\"\\"}`, ""),
		schemaDoc(draft2020, "{\"const\":\"\u00e9\U0001F600\uFFFD\"}", ""),
	} {
		require.NoError(t, types.ValidateJSONSchema(good), good)
	}
}

// The stored JCS form keeps every value submitted: a number that float64 changes
// and a duplicate key are refused, not rewritten.
func TestValidateJSONSchema_KeepsEveryValue(t *testing.T) {
	require.EqualError(t, types.ValidateJSONSchema(schemaDoc(draft2020, `{"type":"integer","maximum":9007199254740993}`, "")),
		"json schema number 9007199254740993 would be stored as 9007199254740992")
	require.EqualError(t, types.ValidateJSONSchema(schemaDoc(draft2020, `{"const":12345678901234567890123}`, "")),
		"json schema number 12345678901234567890123 would be stored as 1.2345678901234568e+22")
	require.EqualError(t, types.ValidateJSONSchema(schemaDoc(draft2020, `{"type":"number","multipleOf":1e-330}`, "")),
		"json schema number 1e-330 would be stored as 0")
	require.EqualError(t, types.ValidateJSONSchema(schemaDoc(draft2020, `{"type":"string"}`, `,"title":"U"`)),
		`json schema has a duplicate key "title"`)

	got, err := types.CanonicalizeWithID(schemaDoc(draft2020, `{"type":"number","minimum":-0,"multipleOf":1.50,"maximum":1E2}`, ""), "c", 1)
	require.NoError(t, err)
	require.Contains(t, got, `{"maximum":100,"minimum":0,"multipleOf":1.5,"type":"number"}`)
	_, err = types.CanonicalizeWithID(schemaDoc(draft2020, `{"type":"string"}`, `,"title":"U"`), "c", 1)
	require.ErrorContains(t, err, `duplicate key "title"`)
}
