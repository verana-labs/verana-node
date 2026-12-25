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
		{"2020-12 $defs, $ref, oneOf and prefixItems", schemaDoc(draft2020, `{"$defs":{"n":{"type":"integer"}},"oneOf":[{"$ref":"#/$defs/n"},{"type":"array","prefixItems":[{"type":"string"}]}]}`, ""), true},
		{"2020-12 type 42", schemaDoc(draft2020, `{"type":42}`, ""), false},
		{"2020-12 minLength not a number", schemaDoc(draft2020, `{"type":"string","minLength":"x"}`, ""), false},
		{"2020-12 required not an array", schemaDoc(draft2020, str, `,"required":"a"`), false},
		{"2020-12 repeated required", schemaDoc(draft2020, str, `,"required":["a","a"]`), false},
		{"2020-12 submitted $id not a string", schemaDoc(draft2020, str, `,"$id":42`), true},
		{"2020-12 submitted $id with a fragment", schemaDoc(draft2020, str, `,"$id":"https://x.example/s#v1"`), true},
		{"2020-12 lookahead pattern", schemaDoc(draft2020, `{"type":"string","pattern":"^(?=.*[A-Z]).+$"}`, ""), true},
		{"2020-12 unparseable pattern", schemaDoc(draft2020, `{"type":"string","pattern":"(["}`, ""), true},
		{"2020-12 multipleOf 1e-300", schemaDoc(draft2020, `{"type":"number","multipleOf":1e-300}`, ""), true},
		{"2020-12 multipleOf that rounds to 0", schemaDoc(draft2020, `{"type":"number","multipleOf":1e-330}`, ""), false},
		{"2020-12 number beyond float64", schemaDoc(draft2020, `{"type":"number","maximum":1e999}`, ""), false},
		{"2019-09 $recursiveRef", schemaDoc(draft2019, `{"$recursiveRef":"#"}`, ""), true},
		{"draft-07 if and then", schemaDoc(draft07, `{"if":{"type":"string"},"then":{"minLength":1}}`, ""), true},
		{"draft-07 lookahead pattern", schemaDoc(draft07, `{"type":"string","pattern":"^(?=.*[A-Z]).+$"}`, ""), false},
		{"draft-07 unparseable pattern", schemaDoc(draft07, `{"type":"string","pattern":"(["}`, ""), false},
		{"draft-06 numeric exclusiveMinimum", schemaDoc(draft06, `{"type":"number","exclusiveMinimum":5}`, ""), true},
		{"draft-04 numeric exclusiveMinimum", schemaDoc(draft04, `{"type":"number","exclusiveMinimum":5}`, ""), false},
		{"draft-04 boolean exclusiveMinimum", schemaDoc(draft04, `{"type":"number","minimum":5,"exclusiveMinimum":true}`, ""), true},
		{"draft-04 enum of a string and a number with the same text", schemaDoc(draft04, `{"enum":["1",1]}`, ""), true},
		{"draft-07 enum of a string and a number with the same text", schemaDoc(draft07, `{"enum":["1",1]}`, ""), true},
		{"draft-04 enum of a string and a number with the same text in an anyOf branch of the meta-schema", schemaDoc(draft04, `{"items":{"enum":["1",1.0]}}`, ""), true},
		{"draft-04 enum of a string and a number with the same text, over 20 items", schemaDoc(draft04, `{"enum":["1",1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20]}`, ""), true},
		{"draft-04 enum equal in float64", schemaDoc(draft04, `{"enum":[1,1.00000000000000000001]}`, ""), false},
		{"draft-04 enum of exponents that round to 0", schemaDoc(draft04, `{"enum":[1e-999999,2e-999999]}`, ""), false},
		{"2020-12 integer beyond float64 precision", schemaDoc(draft2020, `{"type":"integer","maximum":9007199254740993}`, ""), false},
		{"2020-12 const of 23 digits", schemaDoc(draft2020, `{"const":12345678901234567890123}`, ""), false},
		{"2020-12 numbers spelled another way than JCS", schemaDoc(draft2020, `{"type":"number","minimum":-0,"multipleOf":1.50,"maximum":1E2}`, ""), true},
		{"duplicate key", schemaDoc(draft2020, str, `,"title":"U"`), false},
		{"duplicate key spelled with an escape", schemaDoc(draft2020, str, `,"\u0074itle":"T"`), false},
		{"nested duplicate key", schemaDoc(draft2020, `{"type":"string","type":"string"}`, ""), false},
		{"draft-07 enum of an exponent string and a number", schemaDoc(draft07, `{"enum":["1e-999999",0]}`, ""), true},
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

// $schema names a draft with or without its trailing "#", over http or https.
func TestValidateJSONSchema_SchemaURL(t *testing.T) {
	for _, draft := range []string{"draft-04/schema", "draft-06/schema", "draft-07/schema", "draft/2019-09/schema", "draft/2020-12/schema"} {
		for _, scheme := range []string{"http://", "https://"} {
			for _, suffix := range []string{"", "#"} {
				url := scheme + "json-schema.org/" + draft + suffix
				require.NoError(t, types.ValidateJSONSchema(schemaDoc(url, `{"type":"string"}`, "")), url)
			}
		}
	}
	for _, url := range []string{
		"https://json-schema.org/draft/2020-12/schema/",
		"https://json-schema.org/draft/2020-12/schema##",
		"HTTPS://json-schema.org/draft/2020-12/schema",
		"https://json-schema.org/draft-08/schema",
		"not-a-uri",
		"file:///etc/hosts",
		"",
	} {
		require.ErrorContains(t, types.ValidateJSONSchema(schemaDoc(url, `{"type":"string"}`, "")), "is not a supported JSON Schema draft", url)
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
