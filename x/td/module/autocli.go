package trustdeposit

import (
	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"

	modulev1 "github.com/verana-labs/verana-node/api/verana/td/v1"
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
					RpcMethod: "GetTrustDeposit",
					Use:       "get-trust-deposit [corporation-id]",
					Short:     "Query trust deposit for a corporation",
					Long:      "Get the trust deposit information for a given corporation id",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{
							ProtoField: "corporation_id",
						},
					},
				},
				{
					RpcMethod: "GetParticipationTrustDeposit",
					Use:       "get-participation-trust-deposit [vs-id] [schema-id] [role]",
					Short:     "Query the trust deposit of a participation",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "vs_id"},
						{ProtoField: "schema_id"},
						{ProtoField: "role"},
					},
				},
				{
					RpcMethod: "GetEcosystemBar",
					Use:       "get-ecosystem-bar [ecosystem-id] [corporation-id]",
					Short:     "Query the barred participations of a corporation in an ecosystem",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "ecosystem_id"},
						{ProtoField: "corporation_id"},
					},
				},
				{
					RpcMethod: "GetNetworkGasPrice",
					Use:       "gas-price",
					Short:     "Query the network gas price and the gas caps of fee-granted transactions",
					Long:      "Returns network_gas_price, network_gas_price_native of the current epoch, the epoch and its end, and max_gas_per_msg_type. The fee of a transaction is its gas limit times network_gas_price_native, rounded up, in uvna. A fee-granted transaction must keep its gas limit within the sum of max_gas_per_msg_type over its messages; estimate it by simulating the transaction with its fee granter set.",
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
					RpcMethod: "SlashTrustDeposit",
					Skip:      true, // skipped because authority gated
				},
				{
					RpcMethod: "SetCorporationExclusion",
					Skip:      true, // skipped because authority gated
				},
				{
					RpcMethod: "RepaySlash",
					Use:       "repay-slash [corporation]",
					Short:     "Repay a slash debt in full",
					Long:      "Repay the network debt of the corporation, or with --vs-id, --schema-id and --role the debt of one of its participations, at the current rate.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"},
					},
				},
				// this line is used by ignite scaffolding # autocli/tx
			},
		},
	}
}
