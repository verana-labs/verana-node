package types

import (
	"fmt"
	"math"
	"time"

	"cosmossdk.io/errors"
)

func specified(v int32, names map[int32]string) bool {
	_, ok := names[v]
	return ok && v != 0
}

func validateOnboardingModes(issuer IssuerOnboardingMode, verifier VerifierOnboardingMode, holder HolderOnboardingMode) error {
	if !specified(int32(issuer), IssuerOnboardingMode_name) {
		return fmt.Errorf("invalid issuer_onboarding_mode %d", issuer)
	}
	if !specified(int32(verifier), VerifierOnboardingMode_name) {
		return fmt.Errorf("invalid verifier_onboarding_mode %d", verifier)
	}
	if !specified(int32(holder), HolderOnboardingMode_name) {
		return fmt.Errorf("invalid holder_onboarding_mode %d", holder)
	}
	return nil
}

// validateVerifierCredentialSchemaIDs checks that ids is set iff the mode is
// CREDENTIAL; the referenced schemas are checked against state by the keeper.
func validateVerifierCredentialSchemaIDs(mode VerifierOnboardingMode, ids []uint64) error {
	credential := mode == VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL
	if credential != (len(ids) > 0) {
		return errors.Wrap(ErrInvalidVerifierSchemas, "verifier_credential_schema_ids must be set, non-empty, iff verifier_onboarding_mode is CREDENTIAL")
	}
	return validateVerifierCredentialSchemaIDList(ids)
}

func validateVerifierCredentialSchemaIDList(ids []uint64) error {
	if !distinctNonZero(ids) {
		return errors.Wrap(ErrInvalidVerifierSchemas, "verifier_credential_schema_ids must be distinct and non-zero")
	}
	return nil
}

func distinctNonZero(ids []uint64) bool {
	seen := make(map[uint64]bool, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

// ValidatePresentationValidityPeriod checks that d is a whole number of seconds
// the record can hold, and 0 for a PUBLIC schema; the keeper checks the governance maximum.
func ValidatePresentationValidityPeriod(mode PresentationMode, d time.Duration) error {
	if d < 0 || d%time.Second != 0 || d/time.Second > math.MaxUint32 {
		return errors.Wrapf(ErrInvalidValidityPeriod, "presentation_validity_period must be a whole number of seconds between 0 and %d", uint32(math.MaxUint32))
	}
	if mode == PresentationMode_PRESENTATION_MODE_PUBLIC && d != 0 {
		return errors.Wrap(ErrInvalidValidityPeriod, "presentation_validity_period must be 0 for a PUBLIC schema")
	}
	return nil
}

// validateDeclarations checks the immutable declarations of MOD-CS-MSG-1-2-1
// and their cross-field rules; anchoring is the value after the ANONCREDS default.
func validateDeclarations(subject SubjectKind, mode PresentationMode, format CredentialFormat, anchoring CredentialAnchoring, holder HolderOnboardingMode) error {
	switch subject {
	case SubjectKind_SUBJECT_KIND_SERVICE:
		if mode == PresentationMode_PRESENTATION_MODE_UNSPECIFIED {
			return fmt.Errorf("presentation_mode is mandatory for a SERVICE schema")
		}
		if !specified(int32(mode), PresentationMode_name) {
			return fmt.Errorf("invalid presentation_mode %d", mode)
		}
	case SubjectKind_SUBJECT_KIND_PERSON:
		if mode != PresentationMode_PRESENTATION_MODE_UNSPECIFIED {
			return fmt.Errorf("presentation_mode must be absent for a PERSON schema")
		}
		if holder != HolderOnboardingMode_HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS {
			return fmt.Errorf("a PERSON schema must use holder_onboarding_mode NO_ONBOARDING_PROCESS")
		}
	default:
		return fmt.Errorf("invalid subject_kind %d", subject)
	}

	if !specified(int32(format), CredentialFormat_name) {
		return fmt.Errorf("invalid credential_format %d", format)
	}
	if mode == PresentationMode_PRESENTATION_MODE_PUBLIC && format != CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD {
		return fmt.Errorf("a PUBLIC schema must use credential_format W3C_JSONLD")
	}
	if format == CredentialFormat_CREDENTIAL_FORMAT_MDOC && subject != SubjectKind_SUBJECT_KIND_PERSON {
		return fmt.Errorf("credential_format MDOC requires subject_kind PERSON")
	}

	if anchoring == CredentialAnchoring_CREDENTIAL_ANCHORING_UNSPECIFIED {
		return fmt.Errorf("credential_anchoring is mandatory unless credential_format is ANONCREDS")
	}
	if !specified(int32(anchoring), CredentialAnchoring_name) {
		return fmt.Errorf("invalid credential_anchoring %d", anchoring)
	}
	switch format {
	case CredentialFormat_CREDENTIAL_FORMAT_ANONCREDS:
		if anchoring != CredentialAnchoring_CREDENTIAL_ANCHORING_NO_DIGEST {
			return fmt.Errorf("credential_format ANONCREDS requires credential_anchoring NO_DIGEST")
		}
	case CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD:
		if anchoring == CredentialAnchoring_CREDENTIAL_ANCHORING_NO_DIGEST {
			return fmt.Errorf("credential_format W3C_JSONLD requires credential_anchoring DIGEST or REVOCABLE_DIGEST")
		}
	}
	return nil
}
