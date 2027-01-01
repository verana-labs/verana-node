package vs

import (
	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"

	"github.com/verana-labs/verana-node/x/vs/types"
)

// AutoCLIOptions implements the autocli.HasAutoCLIConfig interface.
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
					RpcMethod: "GetVerifiableService",
					Use:       "get",
					Short:     "Get a verifiable service entry by id or by its current vid",
					Long:      "[MOD-VS-QRY-1] Pass exactly one of --id and --vid.",
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"id":  {Name: "id", Usage: "id of the entry"},
						"vid": {Name: "vid", Usage: "current identifier of the entry, not a reserved one"},
					},
				},
				{
					RpcMethod:      "ListVerifiableServices",
					Use:            "list [vs-account]",
					Short:          "List the verifiable service entries of a VS account",
					Long:           "[MOD-VS-QRY-2] Entries whose vs_account is the given account, ordered by id.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "vs_account"}},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"response_max_size": {Name: "response-max-size", Usage: "maximum number of entries, 1 to 1024 (default 64)"},
					},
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
					RpcMethod: "RegisterVerifiableService",
					Use:       "register-verifiable-service [corporation] [vid]",
					Short:     "Register a VID owned by the corporation",
					Long:      "[MOD-VS-MSG-1] The signer (--from) is a delegate of the corporation, or its policy_address on the group-proposal path. The vs_creation_fee is paid from the corporation's funding account.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"},
						{ProtoField: "vid"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"vs_account":                 {Name: "vs-account", Usage: "account the service signs with"},
						"vs_account_msg_types":       {Name: "vs-account-msg-types", Usage: "message types the VS account may execute, among record-credential-issuance, record-credential-presentation, validate-onboarding, store-digest, revoke-digest and trigger-resolver (repeat the flag); triggers the configuration"},
						"vs_account_spend_limit":     {Name: "vs-account-spend-limit", Usage: "operation budget of the entry (repeat the flag for each denom)"},
						"vs_account_period":          {Name: "vs-account-period", Usage: "cycle of the operation budget, whole seconds"},
						"vs_account_fee_spend_limit": {Name: "vs-account-fee-spend-limit", Usage: "the entry's contribution to the VS account's fee allowance (repeat the flag for each denom)"},
					},
				},
				{
					RpcMethod: "UpdateVerifiableService",
					Use:       "update-verifiable-service [corporation] [vs-id]",
					Short:     "Set, replace or clear the VS account and the reserved identifier of an entry",
					Long:      "[MOD-VS-MSG-2] Without --vs-account and --clear-vs-account the VS account stays as it is. --vs-account without --vs-account-msg-types sets the account and clears its configuration and budget; --clear-vs-account clears all three. --reserved-vid holds an identifier for the next rotation and pays vs_creation_fee when it is new to the entry; omitted, the reserved identifier stays; --release-reserved-vid clears it. The signer (--from) is a delegate of the corporation, or its policy_address on the group-proposal path.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"},
						{ProtoField: "vs_id"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"vs_account":                 {Name: "vs-account", Usage: "new VS account, or the current one to change its configuration"},
						"vs_account_msg_types":       {Name: "vs-account-msg-types", Usage: "message types the VS account may execute, among record-credential-issuance, record-credential-presentation, validate-onboarding, store-digest, revoke-digest and trigger-resolver (repeat the flag); triggers the configuration"},
						"vs_account_spend_limit":     {Name: "vs-account-spend-limit", Usage: "operation budget of the entry (repeat the flag for each denom)"},
						"vs_account_period":          {Name: "vs-account-period", Usage: "cycle of the operation budget, whole seconds"},
						"vs_account_fee_spend_limit": {Name: "vs-account-fee-spend-limit", Usage: "the entry's contribution to the VS account's fee allowance (repeat the flag for each denom)"},
						"reserved_vid":               {Name: "reserved-vid", Usage: "DID to hold in reserve for the next rotation; pays vs_creation_fee when new to the entry"},
						"release_reserved_vid":       {Name: "release-reserved-vid", Usage: "clear the reserved identifier; not with --reserved-vid"},
						"clear_vs_account":           {Name: "clear-vs-account", Usage: "clear the VS account, its configuration and budget; not with --vs-account or --vs-account-*"},
					},
				},
				{
					RpcMethod: "RotateVerifiableIdentifier",
					Use:       "rotate-verifiable-identifier [vs-id] [vid]",
					Short:     "Swap the identifier of an entry with its reserved identifier",
					Long:      "[MOD-VS-MSG-3] The vid must be the reserved_vid of the entry (see update-verifiable-service --reserved-vid); the two strings swap and no fee is due. Not delegable: the signer (--from) is the corporation's policy_address, so the message runs through a group proposal (--generate-only). --transition defaults to vid_rotation_max_transition; 0s ends the former string at once.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "vs_id"},
						{ProtoField: "vid"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"transition": {Name: "transition", Usage: "transition window of the former vid in whole seconds, e.g. 72h; 0s ends it at once (default vid_rotation_max_transition)"},
					},
				},
			},
		},
	}
}
