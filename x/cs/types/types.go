package types

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/gowebpki/jcs"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/verana-labs/verana-node/util/iso4217"
)

const TypeMsgCreateCredentialSchema = "create_credential_schema"

var _ sdk.Msg = &MsgCreateCredentialSchema{}

// Route implements sdk.Msg
func (msg *MsgCreateCredentialSchema) Route() string {
	return RouterKey
}

// Type implements sdk.Msg
func (msg *MsgCreateCredentialSchema) Type() string {
	return TypeMsgCreateCredentialSchema
}

// GetSigners implements sdk.Msg
func (msg *MsgCreateCredentialSchema) GetSigners() []sdk.AccAddress {
	delegate, err := sdk.AccAddressFromBech32(msg.Signer)
	if err != nil {
		panic(err)
	}
	return []sdk.AccAddress{delegate}
}

// ValidateBasic implements sdk.Msg
func (msg *MsgCreateCredentialSchema) ValidateBasic() error {
	// Validate corporation address
	_, err := sdk.AccAddressFromBech32(msg.Corporation)
	if err != nil {
		return errors.Wrapf(sdkerrors.ErrInvalidAddress, "invalid corporation address (%s)", err)
	}

	// Validate signer address
	_, err = sdk.AccAddressFromBech32(msg.Signer)
	if err != nil {
		return errors.Wrapf(sdkerrors.ErrInvalidAddress, "invalid signer address (%s)", err)
	}

	// Check mandatory parameters
	if msg.EcosystemId == 0 {
		return errors.Wrap(sdkerrors.ErrInvalidRequest, "ecosystem_id cannot be 0")
	}

	// The handler checks json_schema once its size is bounded.
	if msg.JsonSchema == "" {
		return errors.Wrap(ErrInvalidJSONSchema, "json schema cannot be empty")
	}

	// Validate validity periods (must be >= 0)
	if err := validateValidityPeriods(msg); err != nil {
		return errors.Wrap(sdkerrors.ErrInvalidRequest, err.Error())
	}

	if err := validateOnboardingModes(IssuerOnboardingMode(msg.IssuerOnboardingMode), VerifierOnboardingMode(msg.VerifierOnboardingMode), HolderOnboardingMode(msg.HolderOnboardingMode)); err != nil {
		return errors.Wrap(sdkerrors.ErrInvalidRequest, err.Error())
	}
	if err := validateVerifierCredentialSchemaIDs(VerifierOnboardingMode(msg.VerifierOnboardingMode), msg.VerifierCredentialSchemaIds); err != nil {
		return err
	}
	anchoring := CredentialAnchoring(msg.CredentialAnchoring)
	if anchoring == CredentialAnchoring_CREDENTIAL_ANCHORING_UNSPECIFIED && CredentialFormat(msg.CredentialFormat) == CredentialFormat_CREDENTIAL_FORMAT_ANONCREDS {
		anchoring = CredentialAnchoring_CREDENTIAL_ANCHORING_NO_DIGEST
	}
	var pvp time.Duration
	if msg.PresentationValidityPeriod != nil {
		pvp = *msg.PresentationValidityPeriod
	}
	if err := validateDeclarations(SubjectKind(msg.SubjectKind), PresentationMode(msg.PresentationMode), CredentialFormat(msg.CredentialFormat), anchoring, HolderOnboardingMode(msg.HolderOnboardingMode)); err != nil {
		return errors.Wrap(sdkerrors.ErrInvalidRequest, err.Error())
	}
	if err := ValidatePresentationValidityPeriod(PresentationMode(msg.PresentationMode), pvp); err != nil {
		return err
	}

	// Validate pricing asset type and pricing asset
	if err := validatePricingAsset(PricingAssetType(msg.PricingAssetType), msg.PricingAsset); err != nil {
		return errors.Wrap(sdkerrors.ErrInvalidRequest, err.Error())
	}

	// Validate digest algorithm
	if err := validateDigestAlgorithm(msg.DigestAlgorithm); err != nil {
		return errors.Wrap(sdkerrors.ErrInvalidRequest, err.Error())
	}

	return nil
}

const (
	// MaxJSONSchemaDepth bounds the nesting of json_schema, so that its validation work grows linearly with its size.
	MaxJSONSchemaDepth = 64
	// JSONSchemaGasPerByte is charged per byte of json_schema before it is parsed, for the worst case of checking it.
	JSONSchemaGasPerByte = uint64(750)
)

// ValidateJSONSchema checks the JCS form of schemaJSON without its $id, which
// execution sets: the document Create stores and genesis checks again.
func ValidateJSONSchema(schemaJSON string) error {
	if schemaJSON == "" {
		return fmt.Errorf("json schema cannot be empty")
	}

	if err := checkIJSON(schemaJSON); err != nil {
		return err
	}
	schemaDoc, err := decodeSchema(schemaJSON)
	if err != nil {
		return err
	}

	// Check required fields (excluding $id since it's optional and will be set)
	requiredFields := []string{"$schema", "type", "title", "description"}
	for _, field := range requiredFields {
		if _, ok := schemaDoc[field]; !ok {
			return fmt.Errorf("missing required field: %s", field)
		}
	}

	// Validate type is 'object'
	if schemaType, ok := schemaDoc["type"].(string); !ok || schemaType != "object" {
		return fmt.Errorf("root schema type must be 'object'")
	}

	// Validate title is non-empty string
	if title, ok := schemaDoc["title"].(string); !ok || title == "" {
		return fmt.Errorf("title must be a non-empty string")
	}

	// Validate description is non-empty string
	if description, ok := schemaDoc["description"].(string); !ok || description == "" {
		return fmt.Errorf("description must be a non-empty string")
	}

	// Validate properties exist
	if properties, ok := schemaDoc["properties"].(map[string]interface{}); !ok || len(properties) == 0 {
		return fmt.Errorf("schema must define non-empty properties")
	}

	delete(schemaDoc, "$id")
	canonical, err := canonicalJSON(schemaDoc)
	if err != nil {
		return err
	}
	return validateAgainstMetaSchema(canonical, schemaDoc["$schema"])
}

// checkIJSON refuses what I-JSON (RFC 7493), the input of JCS, excludes and
// encoding/json would replace with U+FFFD: invalid UTF-8, a \u escape of an
// unpaired surrogate, and a noncharacter, raw or escaped.
func checkIJSON(s string) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("json schema is not valid UTF-8")
	}
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r != '\\':
			i += size
		case i+1 < len(s) && s[i+1] == 'u':
			hi, ok := hex4(s, i+2)
			if !ok {
				return nil // the decoder refuses a malformed escape
			}
			r, i = hi, i+6
			if utf16.IsSurrogate(hi) {
				lo, ok := hex4(s, i+2)
				if hi >= 0xDC00 || !ok || !strings.HasPrefix(s[i:], `\u`) || lo < 0xDC00 || lo > 0xDFFF {
					return fmt.Errorf("json schema has an unpaired surrogate escape at byte %d", i-6)
				}
				r, i = utf16.DecodeRune(hi, lo), i+6
			}
		default:
			i += 2
		}
		if isNoncharacter(r) {
			return fmt.Errorf("json schema has the noncharacter U+%04X", r)
		}
	}
	return nil
}

func hex4(s string, at int) (rune, bool) {
	if at+4 > len(s) {
		return 0, false
	}
	v, err := strconv.ParseUint(s[at:at+4], 16, 16)
	return rune(v), err == nil
}

func isNoncharacter(r rune) bool {
	return r >= 0xFDD0 && r <= 0xFDEF || r&0xFFFE == 0xFFFE
}

// decodeSchema parses a json_schema object, refusing a duplicate key, a number
// whose float64 (the value JCS stores) differs from it, and nesting deeper than
// MaxJSONSchemaDepth.
func decodeSchema(schemaJSON string) (map[string]any, error) {
	dec := json.NewDecoder(strings.NewReader(schemaJSON))
	dec.UseNumber()
	v, err := decodeValue(dec, 0)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("invalid JSON format: data after the top-level value")
	}
	doc, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("json schema must be a JSON object")
	}
	return doc, nil
}

func decodeValue(dec *json.Decoder, depth int) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("invalid JSON format: %w", err)
	}
	switch t := tok.(type) {
	case json.Delim:
		if depth == MaxJSONSchemaDepth {
			return nil, fmt.Errorf("json schema nests deeper than %d levels", MaxJSONSchemaDepth)
		}
		if t == '[' {
			a := []any{}
			for dec.More() {
				v, err := decodeValue(dec, depth+1)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
			return a, closeToken(dec)
		}
		m := map[string]any{}
		for dec.More() {
			k, err := dec.Token()
			if err != nil {
				return nil, fmt.Errorf("invalid JSON format: %w", err)
			}
			key := k.(string)
			if _, ok := m[key]; ok {
				return nil, fmt.Errorf("json schema has a duplicate key %q", key)
			}
			if m[key], err = decodeValue(dec, depth+1); err != nil {
				return nil, err
			}
		}
		return m, closeToken(dec)
	case json.Number:
		return exactFloat(t)
	}
	return tok, nil
}

func closeToken(dec *json.Decoder) error {
	if _, err := dec.Token(); err != nil {
		return fmt.Errorf("invalid JSON format: %w", err)
	}
	return nil
}

// exactFloat returns the float64 of n, if it has the decimal value of n.
func exactFloat(n json.Number) (float64, error) {
	f, err := strconv.ParseFloat(n.String(), 64)
	if err != nil {
		return 0, fmt.Errorf("json schema number %s is out of the float64 range", n)
	}
	if decimal(n.String()) != decimal(strconv.FormatFloat(f, 'e', -1, 64)) {
		stored, _ := jcs.NumberToJSON(f)
		return 0, fmt.Errorf("json schema number %s would be stored as %s", n, stored)
	}
	return f, nil
}

// decimal returns the sign, significant digits and exponent of a JSON number,
// the same for two numbers of the same value.
func decimal(n string) string {
	sign := ""
	if strings.HasPrefix(n, "-") {
		sign, n = "-", n[1:]
	}
	mantissa, e, hasExp := strings.Cut(strings.ToLower(n), "e")
	whole, frac, _ := strings.Cut(mantissa, ".")
	digits := strings.TrimLeft(whole+frac, "0")
	if digits == "" {
		return "0"
	}
	exp := 0
	if hasExp {
		var err error
		if exp, err = strconv.Atoi(e); err != nil {
			return ""
		}
	}
	significant := strings.TrimRight(digits, "0")
	return sign + significant + "e" + strconv.Itoa(exp-len(frac)+len(digits)-len(significant))
}

// metaSchemas maps each supported $schema, without its "#" and with https, to its
// compiled meta-schema; they are embedded in the library, so nothing is fetched.
var metaSchemas = sync.OnceValue(func() map[string]*jsonschema.Schema {
	c := jsonschema.NewCompiler()
	c.UseLoader(nil)
	c.UseRegexpEngine(parseOnly)
	m := map[string]*jsonschema.Schema{}
	for _, url := range []string{
		"http://json-schema.org/draft-04/schema#",
		"http://json-schema.org/draft-06/schema#",
		"http://json-schema.org/draft-07/schema#",
		"https://json-schema.org/draft/2019-09/schema",
		"https://json-schema.org/draft/2020-12/schema",
	} {
		m[metaSchemaKey(url)] = c.MustCompile(url)
	}
	return m
})

// parseOnly decides a pattern as regexp.Compile does, by parsing it, and compiles
// it only when it is matched: format "regex" needs the verdict alone, and only the
// meta-schemas' own patterns are matched.
func parseOnly(pattern string) (jsonschema.Regexp, error) {
	if _, err := syntax.Parse(pattern, syntax.Perl); err != nil {
		return nil, err
	}
	return &parsedRegexp{pattern: pattern, compiled: sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(pattern) })}, nil
}

type parsedRegexp struct {
	pattern  string
	compiled func() *regexp.Regexp
}

func (r *parsedRegexp) String() string { return r.pattern }

func (r *parsedRegexp) MatchString(s string) bool { return r.compiled().MatchString(s) }

func metaSchemaKey(url string) string {
	return strings.Replace(strings.TrimSuffix(url, "#"), "http://", "https://", 1)
}

// validateAgainstMetaSchema checks that schemaJSON validates against the meta-schema
// of the draft its $schema names; $ref targets are not resolved.
func validateAgainstMetaSchema(schemaJSON string, schemaURL any) error {
	url, _ := schemaURL.(string)
	meta, ok := metaSchemas()[metaSchemaKey(url)]
	if !ok {
		return fmt.Errorf("$schema %q is not a supported JSON Schema draft (draft-04, -06, -07, 2019-09, 2020-12)", url)
	}
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(schemaJSON))
	if err != nil {
		return fmt.Errorf("invalid JSON format: %w", err)
	}
	if err := meta.Validate(doc); err != nil {
		return fmt.Errorf("not a valid JSON Schema: %s", firstFailure(err))
	}
	return nil
}

// firstFailure returns the first failure by location and the count of all, the
// same text whatever order the validator walked the schema in.
func firstFailure(err error) string {
	verr, ok := err.(*jsonschema.ValidationError)
	if !ok {
		return err.Error()
	}
	var failures []string
	var walk func(*jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) == 0 {
			failures = append(failures, e.Error())
		}
		for _, c := range e.Causes {
			walk(c)
		}
	}
	walk(verr)
	slices.Sort(failures)
	if len(failures) == 1 {
		return failures[0]
	}
	return fmt.Sprintf("%s (first of %d failures)", failures[0], len(failures))
}

// EnsureCanonicalID ensures the JSON schema has the canonical $id, updating it if needed.
// Short-circuits if the $id is already correct. Preserves original property ordering.
func EnsureCanonicalID(schemaJSON string, chainID string, schemaID uint64) (string, error) {
	canonicalID := fmt.Sprintf("vpr:verana:%s:cs:%d", chainID, schemaID)

	// Short-circuit: if the $id is already correct, return as-is to avoid unnecessary work
	// and prevent any formatting changes on the hot query path.
	var doc map[string]interface{}
	if err := json.Unmarshal([]byte(schemaJSON), &doc); err == nil {
		if existingID, ok := doc["$id"].(string); ok && existingID == canonicalID {
			return schemaJSON, nil
		}
	}

	return injectOrReplaceID(schemaJSON, canonicalID)
}

// injectOrReplaceID performs in-place string manipulation to inject or replace the "$id" field
// in a JSON schema string without unmarshaling/remarshaling, preserving original property ordering.
// The canonical $id is always placed as the first property in the JSON object.
func injectOrReplaceID(schemaJSON string, canonicalID string) (string, error) {
	// Validate it's valid JSON first
	if !json.Valid([]byte(schemaJSON)) {
		return "", fmt.Errorf("invalid JSON schema")
	}

	// JSON-escape the canonical ID value to prevent injection
	escapedID, err := json.Marshal(canonicalID)
	if err != nil {
		return "", fmt.Errorf("failed to JSON-escape canonical ID: %w", err)
	}

	// Remove existing "$id" field if present
	cleaned, err := removeJSONField(schemaJSON, "$id")
	if err != nil {
		return "", fmt.Errorf("failed to remove existing $id: %w", err)
	}

	// Find the opening brace of the JSON object
	openBrace := -1
	for i, c := range cleaned {
		if c == '{' {
			openBrace = i
			break
		}
	}
	if openBrace == -1 {
		return "", fmt.Errorf("JSON schema is not an object")
	}

	// Build the $id entry to inject (using JSON-escaped value)
	idEntry := fmt.Sprintf(`"$id": %s`, string(escapedID))

	// Examine content after opening brace to determine formatting
	rest := cleaned[openBrace+1:]
	hasOtherProps := false
	for _, c := range rest {
		if c == '"' {
			hasOtherProps = true
			break
		}
		if c == '}' {
			break
		}
	}

	// Detect indentation style from existing content
	indent := detectIndent(cleaned)

	var result string
	if hasOtherProps {
		if indent != "" {
			// Pretty-printed: inject with matching indentation.
			// Ensure rest starts on its own line with proper indent.
			restTrimmed := trimLeadingWhitespace(rest)
			result = cleaned[:openBrace+1] + "\n" + indent + idEntry + ",\n" + indent + restTrimmed
		} else {
			// Compact: inject inline
			result = cleaned[:openBrace+1] + idEntry + "," + rest
		}
	} else {
		if indent != "" {
			result = cleaned[:openBrace+1] + "\n" + indent + idEntry + rest
		} else {
			result = cleaned[:openBrace+1] + idEntry + rest
		}
	}

	// Validate output is still valid JSON as a safety net
	if !json.Valid([]byte(result)) {
		return "", fmt.Errorf("internal error: produced invalid JSON after $id injection")
	}

	return result, nil
}

// removeJSONField removes a top-level field from a JSON object string by performing
// character-level scanning, preserving all other content exactly as-is.
func removeJSONField(jsonStr string, field string) (string, error) {
	target := fmt.Sprintf(`"%s"`, field)
	bytes := []byte(jsonStr)
	n := len(bytes)

	// Find the target key at the top level (depth == 1, i.e. inside the root object)
	depth := 0
	i := 0
	for i < n {
		c := bytes[i]

		if c == '"' {
			// Read the entire string (skip escaped chars)
			start := i
			i++
			for i < n && bytes[i] != '"' {
				if bytes[i] == '\\' {
					i++ // skip escaped character
				}
				i++
			}
			i++ // skip closing quote

			// Check if this is our target key at depth 1
			if depth == 1 {
				keyStr := string(bytes[start:i])
				if keyStr == target {
					// Found the key. Now find the colon and the value that follows.
					keyStart := start

					// Scan backwards to include any leading whitespace/newline
					ws := keyStart
					for ws > 0 && (bytes[ws-1] == ' ' || bytes[ws-1] == '\t' || bytes[ws-1] == '\n' || bytes[ws-1] == '\r') {
						ws--
					}

					// Find colon after key
					ci := i
					for ci < n && bytes[ci] != ':' {
						ci++
					}
					ci++ // skip colon

					// Skip whitespace after colon
					for ci < n && (bytes[ci] == ' ' || bytes[ci] == '\t' || bytes[ci] == '\n' || bytes[ci] == '\r') {
						ci++
					}

					// Skip the value
					valEnd, err := skipJSONValue(bytes, ci)
					if err != nil {
						return "", err
					}

					// Handle trailing comma: either remove a comma after the value, or before the key
					end := valEnd
					// Check for trailing comma
					ti := end
					for ti < n && (bytes[ti] == ' ' || bytes[ti] == '\t' || bytes[ti] == '\n' || bytes[ti] == '\r') {
						ti++
					}
					if ti < n && bytes[ti] == ',' {
						end = ti + 1
						result := string(bytes[:ws]) + string(bytes[end:])
						return result, nil
					}

					// No trailing comma — check for leading comma
					lc := ws
					for lc > 0 && (bytes[lc-1] == ' ' || bytes[lc-1] == '\t' || bytes[lc-1] == '\n' || bytes[lc-1] == '\r') {
						lc--
					}
					if lc > 0 && bytes[lc-1] == ',' {
						result := string(bytes[:lc-1]) + string(bytes[end:])
						return result, nil
					}

					// No commas at all — just remove the field
					result := string(bytes[:ws]) + string(bytes[end:])
					return result, nil
				}
			}
			continue
		}

		if c == '{' || c == '[' {
			depth++
		} else if c == '}' || c == ']' {
			depth--
		}
		i++
	}

	// Field not found, return original
	return jsonStr, nil
}

// skipJSONValue advances past a single JSON value starting at bytes[i] and returns the index after it.
func skipJSONValue(bytes []byte, i int) (int, error) {
	n := len(bytes)
	if i >= n {
		return 0, fmt.Errorf("unexpected end of JSON")
	}

	c := bytes[i]

	switch c {
	case '"':
		// String
		i++
		for i < n && bytes[i] != '"' {
			if bytes[i] == '\\' {
				i++
			}
			i++
		}
		i++ // closing quote
		return i, nil

	case '{', '[':
		// Object or array — track matching braces/brackets
		closer := byte('}')
		if c == '[' {
			closer = ']'
		}
		depth := 1
		i++
		for i < n && depth > 0 {
			if bytes[i] == '"' {
				i++
				for i < n && bytes[i] != '"' {
					if bytes[i] == '\\' {
						i++
					}
					i++
				}
			} else if bytes[i] == c {
				depth++
			} else if bytes[i] == closer {
				depth--
			}
			i++
		}
		return i, nil

	default:
		// Number, bool, null — advance until delimiter
		for i < n && bytes[i] != ',' && bytes[i] != '}' && bytes[i] != ']' && bytes[i] != ' ' && bytes[i] != '\t' && bytes[i] != '\n' && bytes[i] != '\r' {
			i++
		}
		return i, nil
	}
}

// detectIndent detects the indentation string used in a JSON document by looking
// at the first indented line after the opening brace.
func detectIndent(jsonStr string) string {
	inObject := false
	i := 0
	for i < len(jsonStr) {
		if jsonStr[i] == '{' {
			inObject = true
			i++
			continue
		}
		if inObject && jsonStr[i] == '\n' {
			i++
			// Collect whitespace
			start := i
			for i < len(jsonStr) && (jsonStr[i] == ' ' || jsonStr[i] == '\t') {
				i++
			}
			if i > start && i < len(jsonStr) && jsonStr[i] != '}' {
				return jsonStr[start:i]
			}
			continue
		}
		i++
	}
	return ""
}

// trimLeadingWhitespace removes leading whitespace characters (spaces, tabs, newlines)
// from a string.
func trimLeadingWhitespace(s string) string {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	return s[i:]
}

// CanonicalizeJCS serializes a JSON string using the JSON Canonicalization Scheme (JCS)
// as defined in RFC 8785: keys sorted alphabetically, no insignificant whitespace.
// json.Marshal on interface{} sorts map keys in Unicode code point order, satisfying JCS.
func CanonicalizeJCS(schemaJSON string) (string, error) {
	canonical, err := jcs.Transform([]byte(schemaJSON))
	if err != nil {
		return "", fmt.Errorf("failed to JCS-canonicalize JSON: %w", err)
	}
	return string(canonical), nil
}

// CanonicalizeWithID sets the canonical $id and JCS-canonicalizes in a single parse.
func CanonicalizeWithID(schemaJSON string, chainID string, schemaID uint64) (string, error) {
	doc, err := decodeSchema(schemaJSON)
	if err != nil {
		return "", err
	}
	doc["$id"] = fmt.Sprintf("vpr:verana:%s:cs:%d", chainID, schemaID)
	return canonicalJSON(doc)
}

// canonicalJSON returns the JCS form of doc, its numbers as float64.
func canonicalJSON(doc map[string]interface{}) (string, error) {
	b, err := json.Marshal(doc)
	if err != nil {
		return "", fmt.Errorf("failed to marshal JSON schema: %w", err)
	}
	return CanonicalizeJCS(string(b))
}

func validateValidityPeriods(msg *MsgCreateCredentialSchema) error {
	// [MOD-CS-MSG-1-2-1] All validity period fields are mandatory
	if msg.GetIssuerGrantorAccreditationValidityPeriod() == nil {
		return fmt.Errorf("issuer_grantor_accreditation_validity_period is mandatory")
	}
	if msg.GetVerifierGrantorAccreditationValidityPeriod() == nil {
		return fmt.Errorf("verifier_grantor_accreditation_validity_period is mandatory")
	}
	if msg.GetIssuerAccreditationValidityPeriod() == nil {
		return fmt.Errorf("issuer_accreditation_validity_period is mandatory")
	}
	if msg.GetVerifierAccreditationValidityPeriod() == nil {
		return fmt.Errorf("verifier_accreditation_validity_period is mandatory")
	}
	if msg.GetHolderAccreditationValidityPeriod() == nil {
		return fmt.Errorf("holder_accreditation_validity_period is mandatory")
	}

	return nil
}

func validatePricingAsset(assetType PricingAssetType, asset string) error {
	if asset == "" {
		return fmt.Errorf("pricing_asset is mandatory")
	}
	switch assetType {
	case PricingAssetType_FIAT:
		if _, ok := iso4217.MinorUnits(asset); !ok {
			return fmt.Errorf("pricing_asset %q is not a valid ISO-4217 currency code", asset)
		}
	case PricingAssetType_COIN:
		if err := sdk.ValidateDenom(asset); err != nil {
			return fmt.Errorf("pricing_asset must be a valid Cosmos denom when pricing_asset_type is COIN: %w", err)
		}
	default:
		return fmt.Errorf("pricing_asset_type must be COIN or FIAT")
	}
	return nil
}

func validateDigestAlgorithm(algorithm string) error {
	if algorithm == "" {
		return fmt.Errorf("digest_algorithm is mandatory")
	}
	if _, ok := digestAlgorithms[algorithm]; !ok {
		return fmt.Errorf("invalid digest_algorithm '%s': must be one of sha384, sha512", algorithm)
	}
	return nil
}

func (msg *MsgUpdateCredentialSchema) ValidateBasic() error {
	// Validate corporation address
	_, err := sdk.AccAddressFromBech32(msg.Corporation)
	if err != nil {
		return errors.Wrapf(sdkerrors.ErrInvalidAddress, "invalid corporation address (%s)", err)
	}

	// Validate signer address
	_, err = sdk.AccAddressFromBech32(msg.Signer)
	if err != nil {
		return errors.Wrapf(sdkerrors.ErrInvalidAddress, "invalid signer address (%s)", err)
	}

	if msg.Id == 0 {
		return errors.Wrap(sdkerrors.ErrInvalidRequest, "id cannot be 0")
	}

	if msg.GetIssuerGrantorAccreditationValidityPeriod() == nil {
		return errors.Wrap(sdkerrors.ErrInvalidRequest, "issuer_grantor_accreditation_validity_period is mandatory")
	}
	if msg.GetVerifierGrantorAccreditationValidityPeriod() == nil {
		return errors.Wrap(sdkerrors.ErrInvalidRequest, "verifier_grantor_accreditation_validity_period is mandatory")
	}
	if msg.GetIssuerAccreditationValidityPeriod() == nil {
		return errors.Wrap(sdkerrors.ErrInvalidRequest, "issuer_accreditation_validity_period is mandatory")
	}
	if msg.GetVerifierAccreditationValidityPeriod() == nil {
		return errors.Wrap(sdkerrors.ErrInvalidRequest, "verifier_accreditation_validity_period is mandatory")
	}
	if msg.GetHolderAccreditationValidityPeriod() == nil {
		return errors.Wrap(sdkerrors.ErrInvalidRequest, "holder_accreditation_validity_period is mandatory")
	}
	if msg.PresentationValidityPeriod != nil {
		if err := ValidatePresentationValidityPeriod(PresentationMode_PRESENTATION_MODE_UNSPECIFIED, *msg.PresentationValidityPeriod); err != nil {
			return err
		}
	}
	return validateVerifierCredentialSchemaIDList(msg.VerifierCredentialSchemaIds)
}

func (msg *MsgArchiveCredentialSchema) ValidateBasic() error {
	// Validate corporation address
	_, err := sdk.AccAddressFromBech32(msg.Corporation)
	if err != nil {
		return errors.Wrapf(sdkerrors.ErrInvalidAddress, "invalid corporation address (%s)", err)
	}

	// Validate signer address
	_, err = sdk.AccAddressFromBech32(msg.Signer)
	if err != nil {
		return errors.Wrapf(sdkerrors.ErrInvalidAddress, "invalid signer address (%s)", err)
	}

	if msg.Id == 0 {
		return errors.Wrap(sdkerrors.ErrInvalidRequest, "credential schema id is required")
	}

	return nil
}
