package types

import (
	"math"
	"time"

	errorsmod "cosmossdk.io/errors"

	"github.com/verana-labs/verana-node/util/paramkeys"
)

const (
	// placeholder; the governance framework defines the fee
	DefaultCredentialSchemaCreationFee = uint64(0)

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
	creationFee uint64,
	schemaMaxSize uint64,
	issuerGrantorMaxDays uint32,
	verifierGrantorMaxDays uint32,
	issuerMaxDays uint32,
	verifierMaxDays uint32,
	holderMaxDays uint32,
	presentationMaxDays uint32,
) Params {
	return Params{
		CredentialSchemaCreationFee:                                       creationFee,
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
		DefaultCredentialSchemaCreationFee,
		DefaultCredentialSchemaSchemaMaxSize,
		DefaultCredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays,
		DefaultCredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays,
		DefaultCredentialSchemaIssuerAccreditationValidityPeriodMaxDays,
		DefaultCredentialSchemaVerifierAccreditationValidityPeriodMaxDays,
		DefaultCredentialSchemaHolderAccreditationValidityPeriodMaxDays,
		DefaultCredentialSchemaPresentationValidityPeriodMaxDays,
	)
}

// Validate checks [MOD-CS-MSG-4-2-1] (every maximum > 0; the creation fee is unsigned, so never below 0) and that the presentation maximum fits the record.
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

var updatable = map[string]paramkeys.Setter[Params]{
	"credential_schema_creation_fee": func(d *Params, s Params) { d.CredentialSchemaCreationFee = s.CredentialSchemaCreationFee },
	"credential_schema_schema_max_size": func(d *Params, s Params) {
		d.CredentialSchemaSchemaMaxSize = s.CredentialSchemaSchemaMaxSize
	},
	"credential_schema_issuer_grantor_accreditation_validity_period_max_days": func(d *Params, s Params) {
		d.CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays = s.CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays
	},
	"credential_schema_verifier_grantor_accreditation_validity_period_max_days": func(d *Params, s Params) {
		d.CredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays = s.CredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays
	},
	"credential_schema_issuer_accreditation_validity_period_max_days": func(d *Params, s Params) {
		d.CredentialSchemaIssuerAccreditationValidityPeriodMaxDays = s.CredentialSchemaIssuerAccreditationValidityPeriodMaxDays
	},
	"credential_schema_verifier_accreditation_validity_period_max_days": func(d *Params, s Params) {
		d.CredentialSchemaVerifierAccreditationValidityPeriodMaxDays = s.CredentialSchemaVerifierAccreditationValidityPeriodMaxDays
	},
	"credential_schema_holder_accreditation_validity_period_max_days": func(d *Params, s Params) {
		d.CredentialSchemaHolderAccreditationValidityPeriodMaxDays = s.CredentialSchemaHolderAccreditationValidityPeriodMaxDays
	},
	"credential_schema_presentation_validity_period_max_days": func(d *Params, s Params) {
		d.CredentialSchemaPresentationValidityPeriodMaxDays = s.CredentialSchemaPresentationValidityPeriodMaxDays
	},
}

// Update returns p with the parameters of u named in keys [MOD-CS-MSG-4-3].
func (p Params) Update(u Params, keys []string) (Params, error) {
	return paramkeys.Apply(p, u, keys, updatable, ErrInvalidParams)
}
