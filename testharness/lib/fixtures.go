package lib

// GenerateSimpleSchema generates a simple schema with just a name property
func GenerateSimpleSchema(trustRegistryID string) string {
	return `{
  "$id": "vpr:verana:VPR_CHAIN_ID/cs/v1/js/VPR_CREDENTIAL_SCHEMA_ID",
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "ExampleCredential",
  "description": "ExampleCredential using JsonSchema",
  "type": "object",
  "properties": {
    "credentialSubject": {
      "type": "object",
      "properties": {
        "id": {
          "type": "string",
          "format": "uri"
        },
        "firstName": {
          "type": "string",
          "minLength": 0,
          "maxLength": 256
        },
        "lastName": {
          "type": "string",
          "minLength": 1,
          "maxLength": 256
        },
        "expirationDate": {
          "type": "string",
          "format": "date"
        },
        "countryOfResidence": {
          "type": "string",
          "minLength": 2,
          "maxLength": 2
        }
      },
      "required": [
        "id",
        "lastName",
        "birthDate",
        "expirationDate",
        "countryOfResidence"
      ]
    }
  }
}`
}

type JourneyResult struct {
	EcosystemID string
	SchemaID    string
	DID         string

	GroupID         string
	GroupPolicyAddr string
	DelegateAddr    string
	AdminAddr       string
	Member1Addr     string
	Member2Addr     string

	GFV2Id    string // GFV id for corp's own v2 governance framework version
	EcAlphaId string // Ecosystem id created in Journey 020
}
