package ecosystem // renamed from trustregistry per issue #305

import (
	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"

	modulev1 "github.com/verana-labs/verana-node/api/verana/ec/v1"
)

// AutoCLIOptions implements autocli.HasAutoCLIConfig.
func (am AppModule) AutoCLIOptions() *autocliv1.ModuleOptions {
	return &autocliv1.ModuleOptions{
		Query: &autocliv1.ServiceCommandDescriptor{
			Service: modulev1.Query_ServiceDesc.ServiceName,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod: "GetEcosystem",
					Use:       "get-ecosystem [id]",
					Short:     "Get an ecosystem by id, with nested governance framework data",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "id"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"active_gf_only":     {Name: "active-gf-only", DefaultValue: "false", Usage: "If true, include only the active GF version"},
						"preferred_language": {Name: "preferred-language", DefaultValue: "", Usage: "Preferred document language"},
					},
				},
				{RpcMethod: "Params", Use: "params", Short: "Get the current module parameters"},
			},
		},
		Tx: &autocliv1.ServiceCommandDescriptor{
			Service:              modulev1.Msg_ServiceDesc.ServiceName,
			EnhanceCustomCommand: true,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{RpcMethod: "UpdateParams", Skip: true}, // governance-only
				{
					RpcMethod: "CreateEcosystem",
					Use:       "create-ecosystem [corporation] [vs-id] [language] [doc-url] [doc-digest-sri]",
					Short:     "Create a new ecosystem on behalf of a corporation",
					Long:      "Create a new Ecosystem. The transaction is signed by `signer` on behalf of `corporation` (the policy_address of the controlling Corporation). The doc_url and doc_digest_sri seed v1 of the Ecosystem's Governance Framework.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"},
						{ProtoField: "vs_id"},
						{ProtoField: "language"},
						{ProtoField: "doc_url"},
						{ProtoField: "doc_digest_sri"},
					},
				},
				{
					RpcMethod: "UpdateEcosystem",
					Use:       "update-ecosystem [corporation] [id] [vs-id]",
					Short:     "Move an ecosystem to another identifier entry of its corporation",
					Long:      "[MOD-ES-MSG-2] --transition defaults to vid_rotation_max_transition; 0s ends the former identifier at once.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"},
						{ProtoField: "id"},
						{ProtoField: "vs_id"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"transition": {Usage: "how long the former identifier stays valid, in whole seconds; defaults to vid_rotation_max_transition, 0s ends it at once"},
					},
				},
				{
					RpcMethod: "ArchiveEcosystem",
					Use:       "archive-ecosystem [corporation] [id] [archive]",
					Short:     "Archive (true) or unarchive (false) an ecosystem",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"},
						{ProtoField: "id"},
						{ProtoField: "archive"},
					},
				},
			},
		},
	}
}
