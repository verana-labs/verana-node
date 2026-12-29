package types

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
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

// SchemaDraft is the only draft json_schema may be written for.
const SchemaDraft = "https://json-schema.org/draft/2020-12/schema"

const (
	// MaxJSONSchemaDepth bounds the nesting of json_schema, so that the checks grow linearly with its size. Its JCS form
	// grows with the square of the members of one object: about 1 s at 128 kB, all the gas of a block.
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

	if schemaDoc["$schema"] != SchemaDraft {
		return fmt.Errorf("$schema must be %q", SchemaDraft)
	}
	if err := checkSelfContained(schemaDoc, nil); err != nil {
		return err
	}

	delete(schemaDoc, "$id")
	canonical, err := canonicalJSON(schemaDoc)
	if err != nil {
		return err
	}
	if err := validateAgainstMetaSchema(canonical); err != nil {
		return err
	}
	return checkSchemaRules(schemaDoc)
}

// checkSelfContained walks the document, whatever the keyword a member is under: below the root no object has a
// string $id or $schema, and no string $ref, $dynamicRef or $recursiveRef leaves the document.
func checkSelfContained(v any, path []string) error {
	switch t := v.(type) {
	case []any:
		for i, e := range t {
			if err := checkSelfContained(e, append(path, strconv.Itoa(i))); err != nil {
				return err
			}
		}
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(t)) {
			if s, ok := t[k].(string); ok {
				at := func() string { return "/" + strings.Join(append(path, k), "/") }
				switch {
				case (k == "$id" || k == "$schema") && len(path) > 0:
					return fmt.Errorf("%s: only the root of the schema may have a string %s", at(), k)
				case (k == "$ref" || k == "$dynamicRef" || k == "$recursiveRef") && !strings.HasPrefix(s, "#"):
					return fmt.Errorf("%s: %s must start with #, a schema resolves no reference outside itself", at(), k)
				}
			}
			if err := checkSelfContained(t[k], append(path, k)); err != nil {
				return err
			}
		}
	}
	return nil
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

// metaSchema is the compiled meta-schema of draft 2020-12, embedded in the library, so nothing is fetched.
var metaSchema = sync.OnceValue(func() *jsonschema.Schema {
	c := jsonschema.NewCompiler()
	c.UseLoader(nil)
	c.UseRegexpEngine(parseOnly)
	return c.MustCompile(SchemaDraft)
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

// validateAgainstMetaSchema checks that schemaJSON validates against the meta-schema of draft 2020-12; $ref targets are
// not resolved.
func validateAgainstMetaSchema(schemaJSON string) error {
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(schemaJSON))
	if err != nil {
		return fmt.Errorf("invalid JSON format: %w", err)
	}
	if err := metaSchema().Validate(doc); err != nil {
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
	var failures []*jsonschema.ValidationError
	var walk func(*jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) == 0 {
			failures = append(failures, e)
		}
		for _, c := range e.Causes {
			walk(c)
		}
	}
	walk(verr)
	first := slices.MinFunc(failures, compareFailures).Error()
	if len(failures) == 1 {
		return first
	}
	return fmt.Sprintf("%s (first of %d failures)", first, len(failures))
}

// compareFailures orders by location, then by text. It builds the text of no location, as each repeats every name above it.
func compareFailures(a, b *jsonschema.ValidationError) int {
	if c := slices.Compare(a.InstanceLocation, b.InstanceLocation); c != 0 {
		return c
	}
	text := func(e *jsonschema.ValidationError) string {
		bare := *e
		bare.InstanceLocation = nil
		return bare.Error()
	}
	return strings.Compare(text(a), text(b))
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

// SchemaID is the $id of credential schema id in the VPR vprID.
func SchemaID(vprID string, id uint64) string {
	return fmt.Sprintf("vpr:verana:%s:cs:%d", vprID, id)
}

// CanonicalizeWithID sets the $id of the schema and JCS-canonicalizes in a single parse.
func CanonicalizeWithID(schemaJSON string, vprID string, schemaID uint64) (string, error) {
	doc, err := decodeSchema(schemaJSON)
	if err != nil {
		return "", err
	}
	doc["$id"] = SchemaID(vprID, schemaID)
	return canonicalJSON(doc)
}

// CheckSchemaID refuses a stored schema whose root $id is not the one of credential schema id in the VPR vprID.
func CheckSchemaID(schemaJSON string, vprID string, id uint64) error {
	doc, err := decodeSchema(schemaJSON)
	if err != nil {
		return err
	}
	if got, want := doc["$id"], SchemaID(vprID, id); got != want {
		return fmt.Errorf("$id is %v, want %q", got, want)
	}
	return nil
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
