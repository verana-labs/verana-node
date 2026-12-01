package gf

import (
	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"

	modulev1 "github.com/verana-labs/verana-node/api/verana/gf/v1"
)

// AutoCLIOptions implements the autocli.HasAutoCLIConfig interface.
func (am AppModule) AutoCLIOptions() *autocliv1.ModuleOptions {
	return &autocliv1.ModuleOptions{
		Query: &autocliv1.ServiceCommandDescriptor{
			Service: modulev1.Query_ServiceDesc.ServiceName,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod: "GetGovernanceFrameworkVersion",
					Use:       "get-governance-framework-version [id]",
					Short:     "Get a GovernanceFrameworkVersion by ID with its nested documents",
					Long:      "Get a GovernanceFrameworkVersion by ID. Returns the version + all nested GovernanceFrameworkDocument entries. Use --preferred-language to filter to one document per version.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "id"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"preferred_language": {
							Name:         "preferred-language",
							DefaultValue: "",
							Usage:        "If set, return only the document matching this BCP 47 language (falls back to all docs if no match).",
						},
					},
				},
				{
					RpcMethod: "ListGovernanceFrameworkVersions",
					Use:       "list-governance-framework-versions",
					Short:     "List GovernanceFrameworkVersions for an Ecosystem or Corporation",
					Long:      "List GovernanceFrameworkVersion entries owned by the target subject. Exactly one of --ecosystem-id and --corporation-id must be set. Results ordered by ascending version.",
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"ecosystem_id": {
							Name:         "ecosystem-id",
							DefaultValue: "0",
							Usage:        "Ecosystem ID (XOR with --corporation-id).",
						},
						"corporation_id": {
							Name:         "corporation-id",
							DefaultValue: "0",
							Usage:        "Corporation ID (uint64, XOR with --ecosystem-id).",
						},
						"active_only": {
							Name:         "active-only",
							DefaultValue: "false",
							Usage:        "If true, return only the entry corresponding to the subject's active_version.",
						},
						"preferred_language": {
							Name:         "preferred-language",
							DefaultValue: "",
							Usage:        "If set, return only one document per version, preferring this language.",
						},
						"response_max_size": {
							Name:         "response-max-size",
							DefaultValue: "64",
							Usage:        "Maximum results to return (1-1024, default 64).",
						},
					},
				},
				{
					RpcMethod: "Params",
					Use:       "params",
					Short:     "Get the current MOD-GF module parameters",
				},
			},
		},
		Tx: &autocliv1.ServiceCommandDescriptor{
			Service: modulev1.Msg_ServiceDesc.ServiceName,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod: "AddGovernanceFrameworkDocument",
					Use:       "add-governance-framework-document [doc-language] [doc-url] [doc-digest-sri] [version]",
					Short:     "[MOD-GF-MSG-1] Add a document to a draft governance framework version",
					Long:      "Add or replace a document of a draft version of an ecosystem's framework (--corporation and --ecosystem-id), of the corporation's own framework (--corporation) or, signed by the council, of the network framework (--network). The signer (--from) is an authorized delegate, the corporation's policy_address on the group-proposal path, or the council account on the network path.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "doc_language"},
						{ProtoField: "doc_url"},
						{ProtoField: "doc_digest_sri"},
						{ProtoField: "version"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"corporation":  {Usage: "policy_address of the corporation; absent with --network"},
						"ecosystem_id": {Usage: "ecosystem whose framework is targeted; omit for the corporation's own"},
						"network":      {Usage: "target the network governance framework (signer: the council account)"},
					},
				},
				{
					RpcMethod: "IncreaseActiveGovernanceFrameworkVersion",
					Use:       "increase-active-gf-version",
					Short:     "[MOD-GF-MSG-2] Activate the next governance framework version",
					Long:      "Activate the next version of an ecosystem's framework (--corporation and --ecosystem-id), of the corporation's own framework (--corporation) or, signed by the council, of the network framework (--network). The next version must exist and have a document in the subject's language. The signer (--from) is an authorized delegate, the corporation's policy_address on the group-proposal path, or the council account on the network path.",
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"corporation":  {Usage: "policy_address of the corporation; absent with --network"},
						"ecosystem_id": {Usage: "ecosystem whose framework is targeted; omit for the corporation's own"},
						"network":      {Usage: "target the network governance framework (signer: the council account)"},
					},
				},
				{
					RpcMethod: "UpdateParams",
					Skip:      true, // governance-only
				},
			},
		},
	}
}
