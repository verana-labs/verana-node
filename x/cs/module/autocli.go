package credentialschema

import (
	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"

	modulev1 "github.com/verana-labs/verana-node/api/verana/cs/v1"
)

// AutoCLIOptions implements the autocli.HasAutoCLIConfig interface.
func (am AppModule) AutoCLIOptions() *autocliv1.ModuleOptions {
	return &autocliv1.ModuleOptions{
		Query: &autocliv1.ServiceCommandDescriptor{
			Service: modulev1.Query_ServiceDesc.ServiceName,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod: "Params",
					Use:       "params",
					Short:     "Shows the parameters of the module",
				},
				{
					RpcMethod: "ListCredentialSchemas",
					Use:       "list-schemas",
					Short:     "List credential schemas with optional filters",
					Long: `List credential schemas with optional filters.
Example:
$ veranad query cs list-schemas
$ veranad query cs list-schemas --ecosystem_id 1 --only_active --response_max_size 100`,
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"ecosystem_id": {
							Name:         "ecosystem_id",
							Usage:        "Filter by ecosystem ID",
							DefaultValue: "0",
						},
						"response_max_size": {
							Name:         "response_max_size",
							Usage:        "Maximum number of results (1-1024, default 64)",
							DefaultValue: "64",
						},
					},
				},
				{
					RpcMethod: "GetCredentialSchema",
					Use:       "get-schema [id]",
					Short:     "Get a credential schema by ID",
					Long: `Get a credential schema by its ID.

Example:
$ veranad query cs get-schema 1`,
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "id"},
					},
				},
				{
					RpcMethod: "RenderJsonSchema",
					Use:       "render-json-schema [id]",
					Short:     "Get the JSON schema definition",
					Long: `Render the JSON schema definition for a credential schema.
Response will be in application/schema+json format.

Example:
$ veranad query cs render-json-schema 1`,
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{
							ProtoField: "id",
						},
					},
				},
				// this line is used by ignite scaffolding # autocli/query
			},
		},
		Tx: &autocliv1.ServiceCommandDescriptor{
			Service:              modulev1.Msg_ServiceDesc.ServiceName,
			EnhanceCustomCommand: true, // only required if you want to use the custom command
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod: "UpdateParams",
					Skip:      true, // skipped because authority gated
				},
				{
					RpcMethod: "CreateCredentialSchema",
					Use:       "create-credential-schema [ecosystem-id] [json-schema] [issuer-mode] [verifier-mode] [holder-onboarding-mode] [pricing-asset-type] [pricing-asset] [digest-algorithm] [subject-kind] [credential-format]",
					Short:     "Create a new credential schema",
					Long: `Create a new credential schema of an ecosystem the corporation controls.

Parameters:
- ecosystem-id: Ecosystem ID
- json-schema: JSON schema (its $id is set to vpr:verana:<chain id>:cs:<id>)
- issuer-mode: 1=OPEN, 2=ECOSYSTEM_ONBOARDING_PROCESS, 3=GRANTOR_ONBOARDING_PROCESS
- verifier-mode: as issuer-mode, or 4=CREDENTIAL (requires --verifier-credential-schema-ids)
- holder-onboarding-mode: 1=ISSUER_ONBOARDING_PROCESS, 2=NO_ONBOARDING_PROCESS
- pricing-asset-type: 2=COIN, 3=FIAT
- pricing-asset: denom for COIN, ISO-4217 code for FIAT
- digest-algorithm: sha384 or sha512
- subject-kind: 1=SERVICE, 2=PERSON
- credential-format: 1=W3C_JSONLD, 2=ANONCREDS, 3=SD_JWT, 4=MDOC

Flags:
- --presentation-mode: 1=PUBLIC, 2=ON_REQUEST, 3=ON_APPROVAL; mandatory for SERVICE, absent for PERSON
- --credential-anchoring: 1=NO_DIGEST, 2=DIGEST, 3=REVOCABLE_DIGEST; NO_DIGEST when absent for ANONCREDS
- --presentation-validity-period: e.g. 720h (0 when absent)
- --verifier-credential-schema-ids: SERVICE and PUBLIC schemas, when verifier-mode is CREDENTIAL
- the five --*-accreditation-validity-period flags (mandatory): days as JSON, '{"value":365}', '{}' for 0 (never expires)

Example:
$ veranad tx cs create-credential-schema 1 "$(cat schema.json)" 2 2 1 2 uvna sha384 1 1 --corporation <policy-address> --presentation-mode 2 --credential-anchoring 2 --issuer-grantor-accreditation-validity-period '{"value":365}' --verifier-grantor-accreditation-validity-period '{"value":365}' --issuer-accreditation-validity-period '{"value":365}' --verifier-accreditation-validity-period '{"value":180}' --holder-accreditation-validity-period '{}' --from <delegate>`,
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "ecosystem_id"},
						{ProtoField: "json_schema"},
						{ProtoField: "issuer_onboarding_mode"},
						{ProtoField: "verifier_onboarding_mode"},
						{ProtoField: "holder_onboarding_mode"},
						{ProtoField: "pricing_asset_type"},
						{ProtoField: "pricing_asset"},
						{ProtoField: "digest_algorithm"},
						{ProtoField: "subject_kind"},
						{ProtoField: "credential_format"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"issuer_grantor_accreditation_validity_period": {
							Name:  "issuer-grantor-accreditation-validity-period",
							Usage: `Accreditation validity period for issuer grantors in days, as JSON: '{"value":N}', '{}' for 0 (never expires); mandatory`,
						},
						"verifier_grantor_accreditation_validity_period": {
							Name:  "verifier-grantor-accreditation-validity-period",
							Usage: `Accreditation validity period for verifier grantors in days, as JSON: '{"value":N}', '{}' for 0 (never expires); mandatory`,
						},
						"issuer_accreditation_validity_period": {
							Name:  "issuer-accreditation-validity-period",
							Usage: `Accreditation validity period for issuers in days, as JSON: '{"value":N}', '{}' for 0 (never expires); mandatory`,
						},
						"verifier_accreditation_validity_period": {
							Name:  "verifier-accreditation-validity-period",
							Usage: `Accreditation validity period for verifiers in days, as JSON: '{"value":N}', '{}' for 0 (never expires); mandatory`,
						},
						"holder_accreditation_validity_period": {
							Name:  "holder-accreditation-validity-period",
							Usage: `Accreditation validity period for holders in days, as JSON: '{"value":N}', '{}' for 0 (never expires); mandatory`,
						},
						"presentation_mode": {
							Usage: "1=PUBLIC, 2=ON_REQUEST, 3=ON_APPROVAL; mandatory for a SERVICE schema, absent for a PERSON schema",
						},
						"credential_anchoring": {
							Usage: "1=NO_DIGEST, 2=DIGEST, 3=REVOCABLE_DIGEST; NO_DIGEST when absent for ANONCREDS",
						},
						"presentation_validity_period": {
							Usage: "Presentation validity period in whole seconds, e.g. 720h (0 when absent; 0 for a PUBLIC schema)",
						},
						"verifier_credential_schema_ids": {
							Usage: "Ids of SERVICE and PUBLIC schemas, e.g. 3,4; only with verifier-mode 4=CREDENTIAL",
						},
					},
				},
				{
					RpcMethod: "UpdateCredentialSchema",
					Use:       "update [id]",
					Short:     "Update a credential schema's mutable attributes",
					Long: `Update the accreditation validity periods (mandatory, in days), and optionally the presentation validity period and the verifier credential schemas, of an existing credential schema.

The five --*-accreditation-validity-period flags are days as JSON, '{"value":365}', '{}' for 0 (never expires).

Example:
$ veranad tx cs update 1 --corporation <policy-address> --issuer-grantor-accreditation-validity-period '{"value":365}' --verifier-grantor-accreditation-validity-period '{"value":365}' --issuer-accreditation-validity-period '{"value":365}' --verifier-accreditation-validity-period '{"value":180}' --holder-accreditation-validity-period '{}' --presentation-validity-period 720h --from <delegate>`,
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "id"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"issuer_grantor_accreditation_validity_period": {
							Name:  "issuer-grantor-accreditation-validity-period",
							Usage: `Accreditation validity period for issuer grantors in days, as JSON: '{"value":N}', '{}' for 0 (never expires); mandatory`,
						},
						"verifier_grantor_accreditation_validity_period": {
							Name:  "verifier-grantor-accreditation-validity-period",
							Usage: `Accreditation validity period for verifier grantors in days, as JSON: '{"value":N}', '{}' for 0 (never expires); mandatory`,
						},
						"issuer_accreditation_validity_period": {
							Name:  "issuer-accreditation-validity-period",
							Usage: `Accreditation validity period for issuers in days, as JSON: '{"value":N}', '{}' for 0 (never expires); mandatory`,
						},
						"verifier_accreditation_validity_period": {
							Name:  "verifier-accreditation-validity-period",
							Usage: `Accreditation validity period for verifiers in days, as JSON: '{"value":N}', '{}' for 0 (never expires); mandatory`,
						},
						"holder_accreditation_validity_period": {
							Name:  "holder-accreditation-validity-period",
							Usage: `Accreditation validity period for holders in days, as JSON: '{"value":N}', '{}' for 0 (never expires); mandatory`,
						},
						"presentation_validity_period": {
							Usage: "New presentation validity period in whole seconds, e.g. 720h; unchanged when absent",
						},
						"verifier_credential_schema_ids": {
							Usage: "New list of SERVICE and PUBLIC schema ids, e.g. 3,4, replacing the current one; unchanged when absent",
						},
					},
				},
				{
					RpcMethod: "ArchiveCredentialSchema",
					Use:       "archive [id] [archive]",
					Short:     "Archive or unarchive a credential schema",
					Long:      "Set the archive status of a credential schema. Use true to archive, false to unarchive",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{
							ProtoField: "id",
						},
						{
							ProtoField: "archive",
						},
					},
				},
				// this line is used by ignite scaffolding # autocli/tx
			},
		},
	}
}
