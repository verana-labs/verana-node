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
					RpcMethod:      "CreateRootAccreditation",
					Use:            "create-root [corporation] [schema-id] [vs-id] [validation-fees] [issuance-fees] [verification-fees]",
					Short:          "Create the root ECOSYSTEM accreditation of a credential schema",
					Long:           "[MOD-AC-MSG-7]",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "corporation"}, {ProtoField: "schema_id"}, {ProtoField: "vs_id"}, {ProtoField: "validation_fees"}, {ProtoField: "issuance_fees"}, {ProtoField: "verification_fees"}},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"effective_from":  {Usage: "start of the window, RFC 3339 in whole seconds, not before the block time (default the block time)"},
						"effective_until": {Usage: "end of the window, exclusive, RFC 3339 in whole seconds (unset: no end)"},
					},
				},
				{
					RpcMethod:      "SetAccreditationEffectiveUntil",
					Use:            "set-effective-until [corporation] [id] [effective-until]",
					Short:          "Set the end of an accreditation's window",
					Long:           "[MOD-AC-MSG-8]",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "corporation"}, {ProtoField: "id"}, {ProtoField: "effective_until"}},
				},
				{
					RpcMethod:      "RevokeAccreditation",
					Use:            "revoke [corporation] [id]",
					Short:          "Revoke a validated accreditation",
					Long:           "[MOD-AC-MSG-9]",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "corporation"}, {ProtoField: "id"}},
				},
				{
					RpcMethod:      "SelfCreateAccreditation",
					Use:            "self-create [corporation] [role] [validator-accreditation-id] [vs-id]",
					Short:          "Self-create an ISSUER or VERIFIER accreditation under a root",
					Long:           "[MOD-AC-MSG-14] role is issuer or verifier.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "corporation"}, {ProtoField: "role"}, {ProtoField: "validator_accreditation_id"}, {ProtoField: "vs_id"}},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"effective_from":    {Usage: "start of the window, RFC 3339 in whole seconds, not before the block time and inside the root's window (default the block time)"},
						"effective_until":   {Usage: "end of the window, exclusive, RFC 3339 in whole seconds; required under a root that ends, and not after it"},
						"verification_fees": {Usage: "fees a verifier pays this issuer per verification, in the schema's pricing asset (issuer only)"},
						"validation_fees":   {Usage: "fees a holder pays this issuer per onboarding process, in the schema's pricing asset (issuer only)"},
					},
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
