package types

import (
	"fmt"
	"time"
)

var digestAlgorithms = map[string]DigestAlgorithm{
	"sha384": DigestAlgorithm_DIGEST_ALGORITHM_SHA384,
	"sha512": DigestAlgorithm_DIGEST_ALGORITHM_SHA512,
}

// Token is the lowercase token the API uses for a, empty when unspecified.
func (a DigestAlgorithm) Token() string {
	switch a {
	case DigestAlgorithm_DIGEST_ALGORITHM_SHA384:
		return "sha384"
	case DigestAlgorithm_DIGEST_ALGORITHM_SHA512:
		return "sha512"
	}
	return ""
}

// Record is the stored form of cs, without its id.
func (cs *CredentialSchema) Record() (CredentialSchemaRecord, error) {
	alg, ok := digestAlgorithms[cs.DigestAlgorithm]
	if !ok {
		return CredentialSchemaRecord{}, fmt.Errorf("invalid digest_algorithm %q", cs.DigestAlgorithm)
	}
	if err := ValidatePresentationValidityPeriod(cs.PresentationMode, cs.PresentationValidityPeriod); err != nil {
		return CredentialSchemaRecord{}, err
	}
	return CredentialSchemaRecord{
		EcosystemId:                              cs.EcosystemId,
		Created:                                  cs.Created.Unix(),
		Archived:                                 cs.Archived,
		JsonSchema:                               cs.JsonSchema,
		IssuerGrantorAccreditationValidityPeriod: cs.IssuerGrantorAccreditationValidityPeriod,
		VerifierGrantorAccreditationValidityPeriod: cs.VerifierGrantorAccreditationValidityPeriod,
		IssuerAccreditationValidityPeriod:          cs.IssuerAccreditationValidityPeriod,
		VerifierAccreditationValidityPeriod:        cs.VerifierAccreditationValidityPeriod,
		HolderAccreditationValidityPeriod:          cs.HolderAccreditationValidityPeriod,
		IssuerOnboardingMode:                       cs.IssuerOnboardingMode,
		VerifierOnboardingMode:                     cs.VerifierOnboardingMode,
		HolderOnboardingMode:                       cs.HolderOnboardingMode,
		SubjectKind:                                cs.SubjectKind,
		PresentationMode:                           cs.PresentationMode,
		CredentialFormat:                           cs.CredentialFormat,
		CredentialAnchoring:                        cs.CredentialAnchoring,
		PricingAssetType:                           cs.PricingAssetType,
		VerifierCredentialSchemaIds:                cs.VerifierCredentialSchemaIds,
		PresentationValidityPeriod:                 uint32(cs.PresentationValidityPeriod / time.Second),
		PricingAsset:                               cs.PricingAsset,
		DigestAlgorithm:                            alg,
		RootAccreditationIds:                       cs.RootAccreditationIds,
	}, nil
}

// CredentialSchema is the API form of the record stored under id.
func (r *CredentialSchemaRecord) CredentialSchema(id uint64) CredentialSchema {
	return CredentialSchema{
		Id:                                       id,
		EcosystemId:                              r.EcosystemId,
		Created:                                  time.Unix(r.Created, 0).UTC(),
		Archived:                                 r.Archived,
		JsonSchema:                               r.JsonSchema,
		IssuerGrantorAccreditationValidityPeriod: r.IssuerGrantorAccreditationValidityPeriod,
		VerifierGrantorAccreditationValidityPeriod: r.VerifierGrantorAccreditationValidityPeriod,
		IssuerAccreditationValidityPeriod:          r.IssuerAccreditationValidityPeriod,
		VerifierAccreditationValidityPeriod:        r.VerifierAccreditationValidityPeriod,
		HolderAccreditationValidityPeriod:          r.HolderAccreditationValidityPeriod,
		IssuerOnboardingMode:                       r.IssuerOnboardingMode,
		VerifierOnboardingMode:                     r.VerifierOnboardingMode,
		HolderOnboardingMode:                       r.HolderOnboardingMode,
		SubjectKind:                                r.SubjectKind,
		PresentationMode:                           r.PresentationMode,
		CredentialFormat:                           r.CredentialFormat,
		CredentialAnchoring:                        r.CredentialAnchoring,
		PricingAssetType:                           r.PricingAssetType,
		VerifierCredentialSchemaIds:                r.VerifierCredentialSchemaIds,
		PresentationValidityPeriod:                 time.Duration(r.PresentationValidityPeriod) * time.Second,
		PricingAsset:                               r.PricingAsset,
		DigestAlgorithm:                            r.DigestAlgorithm.Token(),
		RootAccreditationIds:                       r.RootAccreditationIds,
	}
}
