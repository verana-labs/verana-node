package ac

import (
	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"

	"github.com/verana-labs/verana-node/x/ac/types"
)

func (am AppModule) AutoCLIOptions() *autocliv1.ModuleOptions {
	return &autocliv1.ModuleOptions{
		Query: &autocliv1.ServiceCommandDescriptor{
			Service: types.Query_serviceDesc.ServiceName,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod: "Params",
					Use:       "params",
					Short:     "Shows the parameters of the module",
				},
				{
					RpcMethod:      "GetAccreditation",
					Use:            "get [id]",
					Short:          "Get an accreditation entry",
					Long:           "[MOD-AC-QRY-2]",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "id"}},
				},
				{
					RpcMethod:      "ListAccreditations",
					Use:            "list [vs-id]",
					Short:          "List the accreditation entries of a verifiable service entry",
					Long:           "[MOD-AC-QRY-1] Entries of the service entry, optionally of one schema and role, ordered by id. --only-valid keeps the active ones.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "vs_id"}},
				},
			},
		},
		Tx: &autocliv1.ServiceCommandDescriptor{
			Service:              types.Msg_serviceDesc.ServiceName,
			EnhanceCustomCommand: true,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod: "UpdateParams",
					Skip:      true, // skipped because authority gated
				},
				{
					RpcMethod: "SlashParticipationTrustDeposit",
					Use:       "slash-participation-trust-deposit [corporation] [vs-id] [schema-id] [role] [percent]",
					Short:     "Slash a participation's trust units",
					Long:      "Slash the given fraction, a decimal in (0, 1] such as 0.5, of the trust units of participation (vs-id, schema-id, role); with --exclude the ecosystem controller also excludes it.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"}, {ProtoField: "vs_id"}, {ProtoField: "schema_id"}, {ProtoField: "role"}, {ProtoField: "percent"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"exclude": {Usage: "also exclude the participation until the ecosystem controller lifts it (controller only)"},
					},
				},
				{
					RpcMethod: "SetParticipationExclusion",
					Use:       "set-participation-exclusion [corporation] [vs-id] [schema-id] [role] [excluded]",
					Short:     "Set or lift the exclusion of a participation",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"}, {ProtoField: "vs_id"}, {ProtoField: "schema_id"}, {ProtoField: "role"}, {ProtoField: "excluded"},
					},
				},
				{
					RpcMethod: "TriggerResolver",
					Use:       "trigger-resolver [corporation]",
					Short:     "Ask for a trust resolution of a service entry",
					Long:      "Ask for a trust resolution of the service entry --vs-id, or of the entry of accreditation --id; exactly one of the two.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"},
					},
				},
			},
		},
	}
}
