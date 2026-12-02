package types

import (
	"math"
	"time"

	errorsmod "cosmossdk.io/errors"
)

const (
	DefaultCredentialSchemaSchemaMaxSize                                     = uint64(8192)
	DefaultCredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays   = uint32(3650)
	DefaultCredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays = uint32(3650)
	DefaultCredentialSchemaIssuerAccreditationValidityPeriodMaxDays          = uint32(3650)
	DefaultCredentialSchemaVerifierAccreditationValidityPeriodMaxDays        = uint32(3650)
	DefaultCredentialSchemaHolderAccreditationValidityPeriodMaxDays          = uint32(3650)
	DefaultCredentialSchemaPresentationValidityPeriodMaxDays                 = uint32(3650)

	// MaxPresentationValidityPeriodDays is the most days the uint32 seconds of the record hold.
	MaxPresentationValidityPeriodDays = uint32(math.MaxUint32 / 86400)
)

// NewParams creates a new Params instance.
func NewParams(
	schemaMaxSize uint64,
	issuerGrantorMaxDays uint32,
	verifierGrantorMaxDays uint32,
	issuerMaxDays uint32,
	verifierMaxDays uint32,
	holderMaxDays uint32,
	presentationMaxDays uint32,
) Params {
	return Params{
		CredentialSchemaSchemaMaxSize:                                     schemaMaxSize,
		CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays:   issuerGrantorMaxDays,
		CredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays: verifierGrantorMaxDays,
		CredentialSchemaIssuerAccreditationValidityPeriodMaxDays:          issuerMaxDays,
		CredentialSchemaVerifierAccreditationValidityPeriodMaxDays:        verifierMaxDays,
		CredentialSchemaHolderAccreditationValidityPeriodMaxDays:          holderMaxDays,
		CredentialSchemaPresentationValidityPeriodMaxDays:                 presentationMaxDays,
	}
}

// DefaultParams returns the GLO defaults.
func DefaultParams() Params {
	return NewParams(
		DefaultCredentialSchemaSchemaMaxSize,
		DefaultCredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays,
		DefaultCredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays,
		DefaultCredentialSchemaIssuerAccreditationValidityPeriodMaxDays,
		DefaultCredentialSchemaVerifierAccreditationValidityPeriodMaxDays,
		DefaultCredentialSchemaHolderAccreditationValidityPeriodMaxDays,
		DefaultCredentialSchemaPresentationValidityPeriodMaxDays,
	)
}

// Validate checks [MOD-CS-MSG-4-2-1] (every value > 0) and that the presentation maximum fits the record.
func (p Params) Validate() error {
	if p.CredentialSchemaSchemaMaxSize == 0 {
		return errorsmod.Wrap(ErrInvalidParams, "credential_schema_schema_max_size must be positive")
	}
	for _, f := range []struct {
		name string
		v    uint32
	}{
		{"credential_schema_issuer_grantor_accreditation_validity_period_max_days", p.CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays},
		{"credential_schema_verifier_grantor_accreditation_validity_period_max_days", p.CredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays},
		{"credential_schema_issuer_accreditation_validity_period_max_days", p.CredentialSchemaIssuerAccreditationValidityPeriodMaxDays},
		{"credential_schema_verifier_accreditation_validity_period_max_days", p.CredentialSchemaVerifierAccreditationValidityPeriodMaxDays},
		{"credential_schema_holder_accreditation_validity_period_max_days", p.CredentialSchemaHolderAccreditationValidityPeriodMaxDays},
		{"credential_schema_presentation_validity_period_max_days", p.CredentialSchemaPresentationValidityPeriodMaxDays},
	} {
		if f.v == 0 {
			return errorsmod.Wrapf(ErrInvalidParams, "%s must be positive", f.name)
		}
	}
	if p.CredentialSchemaPresentationValidityPeriodMaxDays > MaxPresentationValidityPeriodDays {
		return errorsmod.Wrapf(ErrInvalidParams, "credential_schema_presentation_validity_period_max_days must be at most %d", MaxPresentationValidityPeriodDays)
	}
	return nil
}

// ValidateAccreditationValidityPeriods checks the five periods, in days, against their maxima.
func (p Params) ValidateAccreditationValidityPeriods(issuerGrantor, verifierGrantor, issuer, verifier, holder uint32) error {
	for _, f := range []struct {
		name   string
		v, max uint32
	}{
		{"issuer_grantor_accreditation_validity_period", issuerGrantor, p.CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays},
		{"verifier_grantor_accreditation_validity_period", verifierGrantor, p.CredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays},
		{"issuer_accreditation_validity_period", issuer, p.CredentialSchemaIssuerAccreditationValidityPeriodMaxDays},
		{"verifier_accreditation_validity_period", verifier, p.CredentialSchemaVerifierAccreditationValidityPeriodMaxDays},
		{"holder_accreditation_validity_period", holder, p.CredentialSchemaHolderAccreditationValidityPeriodMaxDays},
	} {
		if f.v > f.max {
			return errorsmod.Wrapf(ErrInvalidValidityPeriod, "%s exceeds %d days", f.name, f.max)
		}
	}
	return nil
}

// ValidatePresentationValidityPeriodMax checks d against credential_schema_presentation_validity_period_max_days.
func (p Params) ValidatePresentationValidityPeriodMax(d time.Duration) error {
	if d < 0 || uint64(d/time.Second) > uint64(p.CredentialSchemaPresentationValidityPeriodMaxDays)*86400 {
		return errorsmod.Wrapf(ErrInvalidValidityPeriod, "presentation_validity_period exceeds %d days", p.CredentialSchemaPresentationValidityPeriodMaxDays)
	}
	return nil
}
