package types_test

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/testutil/paramcheck"
	"github.com/verana-labs/verana-node/x/cs/types"
)

func TestParams_DefaultsMatchGLO(t *testing.T) {
	p := types.DefaultParams()
	require.Equal(t, uint64(8192), p.CredentialSchemaSchemaMaxSize)
	require.Equal(t, uint64(0), p.CredentialSchemaCreationFee)
	for _, v := range []uint32{
		p.CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays,
		p.CredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays,
		p.CredentialSchemaIssuerAccreditationValidityPeriodMaxDays,
		p.CredentialSchemaVerifierAccreditationValidityPeriodMaxDays,
		p.CredentialSchemaHolderAccreditationValidityPeriodMaxDays,
		p.CredentialSchemaPresentationValidityPeriodMaxDays,
	} {
		require.Equal(t, uint32(3650), v)
	}
	require.NoError(t, p.Validate())
}

func TestParams_Validate(t *testing.T) {
	tests := []struct {
		name string
		edit func(p *types.Params)
	}{
		{"schema_max_size", func(p *types.Params) { p.CredentialSchemaSchemaMaxSize = 0 }},
		{"issuer_grantor", func(p *types.Params) { p.CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays = 0 }},
		{"verifier_grantor", func(p *types.Params) { p.CredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays = 0 }},
		{"issuer", func(p *types.Params) { p.CredentialSchemaIssuerAccreditationValidityPeriodMaxDays = 0 }},
		{"verifier", func(p *types.Params) { p.CredentialSchemaVerifierAccreditationValidityPeriodMaxDays = 0 }},
		{"holder", func(p *types.Params) { p.CredentialSchemaHolderAccreditationValidityPeriodMaxDays = 0 }},
		{"presentation", func(p *types.Params) { p.CredentialSchemaPresentationValidityPeriodMaxDays = 0 }},
		{"presentation beyond the record", func(p *types.Params) {
			p.CredentialSchemaPresentationValidityPeriodMaxDays = types.MaxPresentationValidityPeriodDays + 1
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := types.DefaultParams()
			tc.edit(&p)
			require.ErrorIs(t, p.Validate(), types.ErrInvalidParams)
		})
	}
}

// The largest maximum keeps every period it allows in the uint32 seconds of the record.
func TestParams_PresentationMaximumFitsTheRecord(t *testing.T) {
	p := types.DefaultParams()
	p.CredentialSchemaPresentationValidityPeriodMaxDays = types.MaxPresentationValidityPeriodDays
	require.NoError(t, p.Validate())
	require.LessOrEqual(t, uint64(types.MaxPresentationValidityPeriodDays)*86400, uint64(math.MaxUint32))
}

func TestParams_ValidateNamesFirstInvalidField(t *testing.T) {
	p := types.DefaultParams()
	p.CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays = 0
	p.CredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays = 0
	p.CredentialSchemaPresentationValidityPeriodMaxDays = 0
	for i := 0; i < 50; i++ {
		require.ErrorContains(t, p.Validate(), "credential_schema_issuer_grantor_accreditation_validity_period_max_days must be positive")
	}
}

func TestValidatePresentationValidityPeriodMax(t *testing.T) {
	p := types.DefaultParams()
	day := 24 * time.Hour
	require.NoError(t, p.ValidatePresentationValidityPeriodMax(time.Duration(p.CredentialSchemaPresentationValidityPeriodMaxDays)*day))
	require.Error(t, p.ValidatePresentationValidityPeriodMax(time.Duration(p.CredentialSchemaPresentationValidityPeriodMaxDays)*day+time.Second))

	// a maximum past the time.Duration range must not overflow
	p.CredentialSchemaPresentationValidityPeriodMaxDays = math.MaxUint32
	require.NoError(t, p.ValidatePresentationValidityPeriodMax(time.Duration(math.MaxUint32)*time.Second))
}

func TestParams_UpdateSetsEveryField(t *testing.T) {
	cur := types.DefaultParams()
	paramcheck.RequireSetters(t, cur, types.NewParams(1, 2, 3, 4, 5, 6, 7, 8), cur.Update)
}

func TestParams_RefusesForeignKeys(t *testing.T) {
	cur := types.DefaultParams()
	for _, key := range []string{"gf_document_creation_fee", "corporation_creation_fee", "credential_schema_creation_deposit"} {
		_, err := cur.Update(types.NewParams(1, 2, 3, 4, 5, 6, 7, 8), []string{key})
		require.ErrorIs(t, err, types.ErrInvalidParams, key)
	}
}
