package types

// Event types and attribute keys for the credential schema module.
const (
	EventTypeCreateCredentialSchema  = "create_credential_schema"
	EventTypeUpdateCredentialSchema  = "update_credential_schema"
	EventTypeArchiveCredentialSchema = "archive_credential_schema"
	EventTypeUpdateModuleParameters  = "update_module_parameters"

	AttributeKeyJSONSchema                                 = "json_schema"
	AttributeKeyCredentialAnchoring                        = "credential_anchoring"
	AttributeKeyIssuerGrantorAccreditationValidityPeriod   = "issuer_grantor_accreditation_validity_period"
	AttributeKeyVerifierGrantorAccreditationValidityPeriod = "verifier_grantor_accreditation_validity_period"
	AttributeKeyIssuerAccreditationValidityPeriod          = "issuer_accreditation_validity_period"
	AttributeKeyVerifierAccreditationValidityPeriod        = "verifier_accreditation_validity_period"
	AttributeKeyHolderAccreditationValidityPeriod          = "holder_accreditation_validity_period"
	AttributeKeyPresentationValidityPeriod                 = "presentation_validity_period"
	AttributeKeyVerifierCredentialSchemaIDs                = "verifier_credential_schema_ids"
	AttributeKeyCreationFee                                = "creation_fee"
	AttributeKeyFundingAccount                             = "funding_account"
)
