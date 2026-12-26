package types_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/cs/types"
)

// patternDoc returns a schema whose property "a" is a string of the given pattern.
func patternDoc(pattern string) string {
	return schemaDoc(draft2020, fmt.Sprintf(`{"type":"string","pattern":%q}`, pattern), "")
}

// A regular expression holds only the constructs of [TR-3], read as ECMA-262 under the u flag.
func TestValidateJSONSchema_Regexp(t *testing.T) {
	for _, re := range []string{
		``, `abc`, `^[A-Z]{2}-\d{3}$`, `a|b|`, `()`, `(?:ab)+?`, `a*?b??c+?`, `.`, `[^a-z\d_]`, `[-a]`, `[a-]`, `[a-b-c]`,
		`[\-]`, `[[]`, `[]`, `[^]`, `\^\$\\\.\*\+\?\(\)\[\]\{\}\|\/`, `\t\n\r\f\v`, `\x41\u0041\u{1F600}\u{0}`,
		`[\uD83D\uDE00-\uD83D\uDE01]`, `\w\W\s\S\D`, `[\w\s]`, `é😀/`, `a{0}`, `a{1000}`, `a{2,1000}`, `a{1000,}`,
		`a{001}`, `(a{10}){100}`, `(a{30}|b{40}){20}`, `(a{10}b{100})`,
	} {
		require.NoError(t, types.ValidateJSONSchema(patternDoc(re)), re)
	}
	for re, want := range map[string]string{
		`(?=a)`:            "only ( and (?: open a group",
		`(?!a)`:            "only ( and (?: open a group",
		`(?<=a)`:           "only ( and (?: open a group",
		`(?<n>a)`:          "only ( and (?: open a group",
		`(?i)a`:            "only ( and (?: open a group",
		`(?i:a)`:           "only ( and (?: open a group",
		`(a)\1`:            `escape \1`,
		`\k<n>`:            `escape \k`,
		`\p{L}`:            `escape \p`,
		`\P{L}`:            `escape \P`,
		`a\b`:              `escape \b`,
		`\B`:               `escape \B`,
		`[\b]`:             `escape \b`,
		`\0`:               `escape \0`,
		`\cA`:              `escape \c`,
		`\-`:               `escape \-`,
		`\a`:               `escape \a`,
		`\x4`:              `\x without two hex digits`,
		`\u004`:            `\u without four hex digits`,
		`\u{110000}`:       `\u{} beyond U+10FFFF`,
		`\u{}`:             `malformed \u{}`,
		`a{1001}`:          "more than 1000",
		`a{0,1001}`:        "more than 1000",
		`a{99999999999}`:   "more than 1000",
		`(a{10}){101}`:     "more than 1000",
		`((a{2}){2}){251}`: "more than 1000",
		`(a{2000}){0}`:     "more than 1000",
		`a{2,1}`:           "n greater than m",
		`a{`:               "{ without a count",
		`a{,5}`:            "{ without a count",
		`a{1`:              "unclosed {",
		`a{1,2`:            "unclosed {",
		`*a`:               "nothing to repeat",
		`a**`:              "nothing to repeat",
		`a*??`:             "nothing to repeat",
		`^*`:               "nothing to repeat",
		`(|*)`:             "nothing to repeat",
		`a]`:               "unescaped ]",
		`a}`:               "unescaped }",
		`(a`:               "unclosed (",
		`a)`:               "unmatched )",
		`[a`:               "unclosed [",
		`[z-a]`:            "range out of order",
		`[\d-z]`:           "a range of a class escape",
		`[a-\w]`:           "a range of a class escape",
		`a\`:               `\ at the end`,
	} {
		require.ErrorContains(t, types.ValidateJSONSchema(patternDoc(re)), want, re)
	}
}

// pattern and the member names under patternProperties count at any depth, data included; a pattern that is not a
// string, and a property named pattern, are not regular expressions.
func TestValidateJSONSchema_RegexpPlaces(t *testing.T) {
	for schema, want := range map[string]string{
		schemaDoc(draft2020, `{"type":"object","patternProperties":{"^(?=x)":{}}}`, ""): "/properties/a/patternProperties/^(?=x): regular expression",
		schemaDoc(draft2020, `{"const":{"pattern":"\\p{L}"}}`, ""):                      "/properties/a/const/pattern: regular expression",
		schemaDoc(draft2020, `{"examples":[{"patternProperties":{"a{5000}":1}}]}`, ""):  "/properties/a/examples/0/patternProperties/a{5000}",
		schemaDoc(draft2020, `{"type":"string"}`, `,"x-ext":{"pattern":"(?<n>a)"}`):     "/x-ext/pattern",
	} {
		require.ErrorContains(t, types.ValidateJSONSchema(schema), want, schema)
	}
	for _, schema := range []string{
		schemaDoc(draft2020, `{"type":"object","properties":{"pattern":{"type":"string"},"patternProperties":{"type":"object"}}}`, ""),
		schemaDoc(draft2020, `{"const":{"pattern":5,"patternProperties":"(?=x)"}}`, ""),
		schemaDoc(draft2020, `{"enum":["(?=x)","\\p{L}"]}`, ""),
	} {
		require.NoError(t, types.ValidateJSONSchema(schema), schema)
	}
}

// The check of a pattern is one pass over it: the largest schema of nested groups and escapes is read at once.
func TestValidateJSONSchema_RegexpLinear(t *testing.T) {
	for _, re := range []string{
		strings.Repeat("(", 3000) + strings.Repeat(")", 3000),
		strings.Repeat(`[\u{10FFFF}-\u{10FFFF}]`, 300),
		strings.Repeat("(?:a|", 1000) + strings.Repeat(")", 1000),
	} {
		start := time.Now()
		require.NoError(t, types.ValidateJSONSchema(patternDoc(re)))
		require.Less(t, time.Since(start), 200*time.Millisecond)
	}
}

// A multipleOf that is a number is an integer, at any depth, data included.
func TestValidateJSONSchema_MultipleOf(t *testing.T) {
	for schema, want := range map[string]string{
		schemaDoc(draft2020, `{"type":"number","multipleOf":0.01}`, ""):         "/properties/a/multipleOf: multipleOf is not an integer",
		schemaDoc(draft2020, `{"type":"number","multipleOf":2.5}`, ""):          "/properties/a/multipleOf",
		schemaDoc(draft2020, `{"const":{"multipleOf":0.5}}`, ""):                "/properties/a/const/multipleOf",
		schemaDoc(draft2020, `{"type":"string"}`, `,"x":[{"multipleOf":1e-5}]`): "/x/0/multipleOf",
	} {
		require.ErrorContains(t, types.ValidateJSONSchema(schema), want, schema)
	}
	for _, schema := range []string{
		schemaDoc(draft2020, `{"type":"integer","multipleOf":5}`, ""),
		schemaDoc(draft2020, `{"type":"number","multipleOf":1e300}`, ""),
		schemaDoc(draft2020, `{"type":"number","multipleOf":2.0}`, ""),
		schemaDoc(draft2020, `{"const":{"multipleOf":-3,"x":"0.5"}}`, ""),
		schemaDoc(draft2020, `{"type":"object","properties":{"multipleOf":{"type":"number"}}}`, ""),
	} {
		require.NoError(t, types.ValidateJSONSchema(schema), schema)
	}
}

// No two objects of the document give the same anchor name, by $anchor or $dynamicAnchor, data included.
func TestValidateJSONSchema_Anchors(t *testing.T) {
	for schema, want := range map[string]string{
		schemaDoc(draft2020, `{"$anchor":"x"}`, `,"$defs":{"d":{"$anchor":"x"}}`):        "anchor name also given at",
		schemaDoc(draft2020, `{"$anchor":"x"}`, `,"$defs":{"d":{"$dynamicAnchor":"x"}}`): "anchor name also given at",
		schemaDoc(draft2020, `{"$anchor":"x","const":{"$anchor":"x"}}`, ""):              "/properties/a/const/$anchor: anchor name also given at /properties/a",
		schemaDoc(draft2020, `{"enum":[{"$dynamicAnchor":"y"},{"$anchor":"y"}]}`, ""):    "/properties/a/enum/1/$anchor",
	} {
		require.ErrorContains(t, types.ValidateJSONSchema(schema), want, schema)
	}
	for _, schema := range []string{
		schemaDoc(draft2020, `{"$anchor":"x","$dynamicAnchor":"x"}`, ""),
		schemaDoc(draft2020, `{"$anchor":"x"}`, `,"$defs":{"d":{"$anchor":"y"}}`),
		schemaDoc(draft2020, `{"type":"object","properties":{"$anchor":{"type":"string"}}}`, `,"$defs":{"d":{"$anchor":"p"}}`),
	} {
		require.NoError(t, types.ValidateJSONSchema(schema), schema)
	}
}

// A reference names the root, a subschema by a JSON Pointer, or an anchor that a subschema gives; one in data
// counts too, and an anchor in data is no target.
func TestValidateJSONSchema_References(t *testing.T) {
	defs := `,"$defs":{"d":{"type":"string","$anchor":"named"},"a/b~c":{"type":"string"},"e":{"anyOf":[{"type":"string"}]}}`
	for _, ref := range []string{"#", "#/$defs/d", "#named", "#/$defs/a~1b~0c", "#/$defs/a~1b%7E0c", "#/$defs/e/anyOf/0"} {
		require.NoError(t, types.ValidateJSONSchema(schemaDoc(draft2020, `{"$ref":"`+ref+`"}`, defs)), ref)
	}
	for _, ref := range []string{
		"#/$defs/missing", "#/$defs", "#/$defs/e/anyOf", "#/$defs/e/anyOf/00", "#/$defs/e/anyOf/1", "#/$defs/d/type",
		"#/$defs/a~2b", "#/$defs/a~", "#other", "#/properties/a/const", "#%zz", "#/$defs/d/",
	} {
		require.ErrorContains(t, types.ValidateJSONSchema(schemaDoc(draft2020, `{"$ref":"`+ref+`"}`, defs)), "/properties/a/$ref: points to nothing", ref)
	}
	for schema, want := range map[string]string{
		schemaDoc(draft2020, `{"$dynamicRef":"#node"}`, ""):                                              "/properties/a/$dynamicRef: points to nothing",
		schemaDoc(draft2020, `{"const":{"$ref":"#/nope"}}`, ""):                                          "/properties/a/const/$ref: points to nothing",
		schemaDoc(draft2020, `{"const":{"$recursiveRef":"#x"}}`, ""):                                     "/properties/a/const/$recursiveRef: points to nothing",
		schemaDoc(draft2020, `{"$ref":"#inData","const":{"$anchor":"inData"}}`, ""):                      "/properties/a/$ref: points to nothing",
		schemaDoc(draft2020, `{"$ref":"#/properties/a/x-ext/s","x-ext":{"s":{}}}`, ""):                   "/properties/a/$ref: points to nothing",
		schemaDoc(draft2020, `{"$ref":"#/$defs/d/const"}`, `,"$defs":{"d":{"const":{"type":"string"}}}`): "/properties/a/$ref: points to nothing",
	} {
		require.ErrorContains(t, types.ValidateJSONSchema(schema), want, schema)
	}
}

// No subschema reaches itself through $ref, $dynamicRef and the keywords that apply a subschema to the same value;
// a recursion through a property, an item or a property name is no loop.
func TestValidateJSONSchema_Loops(t *testing.T) {
	for schema, want := range map[string]string{
		schemaDoc(draft2020, `{"type":"string"}`, `,"$ref":"#"`):                                                                 "#: loop of references",
		schemaDoc(draft2020, `{"$ref":"#/properties/a"}`, ""):                                                                    "#/properties/a: loop of references",
		schemaDoc(draft2020, `{"$ref":"#/$defs/b"}`, `,"$defs":{"b":{"$ref":"#/$defs/c"},"c":{"$ref":"#/$defs/b"}}`):             "loop of references",
		schemaDoc(draft2020, `{"type":"string"}`, `,"$defs":{"b":{"allOf":[{"$ref":"#/$defs/b"}]}}`):                             "#/$defs/b: loop of references",
		schemaDoc(draft2020, `{"type":"string"}`, `,"$defs":{"b":{"not":{"$ref":"#b"},"$anchor":"b"}}`):                          "loop of references",
		schemaDoc(draft2020, `{"type":"string"}`, `,"$defs":{"b":{"if":true,"then":{"$dynamicRef":"#b"},"$dynamicAnchor":"b"}}`): "loop of references",
		schemaDoc(draft2020, `{"type":"string"}`, `,"$defs":{"b":{"dependentSchemas":{"x":{"$ref":"#/$defs/b"}}}}`):              "loop of references",
		schemaDoc(draft2020, `{"type":"string"}`, `,"$defs":{"b":{"anyOf":[true,{"oneOf":[{"else":{"$ref":"#/$defs/b"}}]}]}}`):   "loop of references",
	} {
		require.ErrorContains(t, types.ValidateJSONSchema(schema), want, schema)
	}
	for _, schema := range []string{
		schemaDoc(draft2020, `{"type":"object","properties":{"child":{"$ref":"#"}}}`, ""),
		schemaDoc(draft2020, `{"type":"array","items":{"$ref":"#/properties/a"}}`, ""),
		schemaDoc(draft2020, `{"type":"array","prefixItems":[{"$ref":"#/properties/a"}],"contains":{"$ref":"#/properties/a"}}`, ""),
		schemaDoc(draft2020, `{"type":"object","propertyNames":{"$ref":"#/$defs/n"},"additionalProperties":{"$ref":"#/properties/a"}}`, `,"$defs":{"n":{"type":"string"}}`),
		schemaDoc(draft2020, `{"type":"object","patternProperties":{"^x":{"$ref":"#/properties/a"}},"unevaluatedProperties":{"$ref":"#"}}`, ""),
		schemaDoc(draft2020, `{"$ref":"#/$defs/b"}`, `,"$defs":{"b":{"allOf":[{"$ref":"#/$defs/c"},{"$ref":"#/$defs/c"}]},"c":{"type":"string"}}`),
		schemaDoc(draft2020, `{"type":"string","contentSchema":{"$ref":"#/properties/a"}}`, ""),
	} {
		require.NoError(t, types.ValidateJSONSchema(schema), schema)
	}
}

// definitions, dependencies, $recursiveAnchor and $recursiveRef are refused at the root and in a subschema, whatever
// their value, and only there: a property may bear one of these names.
func TestValidateJSONSchema_DeprecatedMembers(t *testing.T) {
	for schema, want := range map[string]string{
		schemaDoc(draft2020, `{"type":"string"}`, `,"definitions":{"d":{"type":"string"}}`): "/definitions: deprecated in draft 2020-12",
		schemaDoc(draft2020, `{"type":"string"}`, `,"dependencies":{"a":["b"]}`):            "/dependencies: deprecated",
		schemaDoc(draft2020, `{"type":"string","$recursiveAnchor":"x"}`, ""):                "/properties/a/$recursiveAnchor: deprecated",
		schemaDoc(draft2020, `{"$recursiveRef":"#"}`, ""):                                   "/properties/a/$recursiveRef: deprecated",
		schemaDoc(draft2020, `{"type":"string"}`, `,"$defs":{"d":{"definitions":{}}}`):      "/$defs/d/definitions: deprecated",
		schemaDoc(draft2020, `{"type":"array","items":{"dependencies":{}}}`, ""):            "/properties/a/items/dependencies: deprecated",
	} {
		require.ErrorContains(t, types.ValidateJSONSchema(schema), want, schema)
	}
	for _, schema := range []string{
		schemaDoc(draft2020, `{"type":"object","properties":{"definitions":{"type":"string"},"dependencies":{"type":"string"},"$recursiveRef":{"type":"string"}}}`, ""),
		schemaDoc(draft2020, `{"const":{"definitions":{},"dependencies":{},"$recursiveAnchor":true}}`, ""),
		schemaDoc(draft2020, `{"type":"string"}`, `,"x-ext":{"definitions":{}}`),
		schemaDoc(draft2020, `{"type":"object","required":["definitions"],"dependentRequired":{"dependencies":["a"]}}`, ""),
	} {
		require.NoError(t, types.ValidateJSONSchema(schema), schema)
	}
}
