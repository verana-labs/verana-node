package types

import (
	"fmt"
	"math"
)

// this line is used by starport scaffolding # genesis/types/import

// DefaultIndex is the default global index
const DefaultIndex uint64 = 1

// DefaultGenesis returns the default genesis state
func DefaultGenesis() *GenesisState {
	return &GenesisState{
		Params:            DefaultParams(),
		CredentialSchemas: []CredentialSchema{},
		SchemaCounter:     0, // Start counter at 0
	}
}

// Validate performs basic genesis state validation returning an error upon any
// failure.
func (gs GenesisState) Validate() error {
	if err := gs.Params.Validate(); err != nil {
		return fmt.Errorf("invalid params: %w", err)
	}

	byID := make(map[uint64]*CredentialSchema, len(gs.CredentialSchemas))
	var maxSchemaID uint64
	for i := range gs.CredentialSchemas {
		cs := &gs.CredentialSchemas[i]
		if err := cs.validate(); err != nil {
			return fmt.Errorf("credential schema at index %d: %w", i, err)
		}
		if byID[cs.Id] != nil {
			return fmt.Errorf("duplicate credential schema ID found in genesis state: %d", cs.Id)
		}
		byID[cs.Id] = cs
		maxSchemaID = max(maxSchemaID, cs.Id)
	}
	for _, cs := range gs.CredentialSchemas {
		for _, id := range cs.VerifierCredentialSchemaIds {
			ref := byID[id]
			if ref == nil || ref.SubjectKind != SubjectKind_SUBJECT_KIND_SERVICE || ref.PresentationMode != PresentationMode_PRESENTATION_MODE_PUBLIC {
				return fmt.Errorf("credential schema %d: verifier credential schema %d must be a SERVICE and PUBLIC schema of the genesis", cs.Id, id)
			}
		}
	}
	if gs.SchemaCounter == math.MaxUint64 {
		return ErrIDCounterExhausted.Wrap("schema_counter must be below the maximum uint64")
	}
	if gs.SchemaCounter < maxSchemaID {
		return fmt.Errorf("schema_counter %d is less than the highest schema id %d", gs.SchemaCounter, maxSchemaID)
	}
	return nil
}

// validate checks what a stored schema always satisfies; the size limit and the
// governance maxima are message preconditions, and a stored schema may predate a lower one.
func (cs *CredentialSchema) validate() error {
	if cs.Id == 0 {
		return fmt.Errorf("invalid id 0")
	}
	if cs.EcosystemId == 0 {
		return fmt.Errorf("invalid ecosystem_id 0")
	}
	if cs.Created.IsZero() || cs.Created.Nanosecond() != 0 {
		return fmt.Errorf("created must be set to a whole second")
	}
	if err := ValidateJSONSchema(cs.JsonSchema); err != nil {
		return ErrInvalidJSONSchema.Wrap(err.Error())
	}
	if canonical, err := CanonicalizeJCS(cs.JsonSchema); err != nil || canonical != cs.JsonSchema {
		return ErrInvalidJSONSchema.Wrap("json_schema is not in canonical (RFC 8785) form")
	}
	if err := validateOnboardingModes(cs.IssuerOnboardingMode, cs.VerifierOnboardingMode, cs.HolderOnboardingMode); err != nil {
		return err
	}
	if err := validateVerifierCredentialSchemaIDs(cs.VerifierOnboardingMode, cs.VerifierCredentialSchemaIds); err != nil {
		return err
	}
	if err := validateDeclarations(cs.SubjectKind, cs.PresentationMode, cs.CredentialFormat, cs.CredentialAnchoring, cs.HolderOnboardingMode); err != nil {
		return err
	}
	if err := ValidatePresentationValidityPeriod(cs.PresentationMode, cs.PresentationValidityPeriod); err != nil {
		return err
	}
	if err := validatePricingAsset(cs.PricingAssetType, cs.PricingAsset); err != nil {
		return err
	}
	if err := validateDigestAlgorithm(cs.DigestAlgorithm); err != nil {
		return err
	}
	if !distinctNonZero(cs.RootAccreditationIds) {
		return fmt.Errorf("root_accreditation_ids must be distinct and non-zero")
	}
	return nil
}
