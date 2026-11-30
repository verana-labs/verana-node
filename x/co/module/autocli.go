package co

import (
	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"

	modulev1 "github.com/verana-labs/verana-node/api/verana/co/v1"
)

// AutoCLIOptions implements the autocli.HasAutoCLIConfig interface.
func (am AppModule) AutoCLIOptions() *autocliv1.ModuleOptions {
	return &autocliv1.ModuleOptions{
		Query: &autocliv1.ServiceCommandDescriptor{
			Service: modulev1.Query_ServiceDesc.ServiceName,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod:      "GetCorporation",
					Use:            "get-corporation [corporation-id]",
					Short:          "Get a Corporation by ID",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "corporation_id"}},
				},
				{
					RpcMethod: "Params",
					Use:       "params",
					Short:     "Get the current MOD-CO module parameters",
				},
			},
		},
		Tx: &autocliv1.ServiceCommandDescriptor{
			Service:              modulev1.Msg_ServiceDesc.ServiceName,
			EnhanceCustomCommand: true,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{RpcMethod: "UpdateParams", Skip: true}, // governance-only
				{
					RpcMethod:      "UpdateCorporation",
					Use:            "update-corporation [corporation] [vs-id]",
					Short:          "Point a Corporation at another of its verifiable service entries",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "corporation"}, {ProtoField: "vs_id"}},
				},
				{
					RpcMethod:      "SetSponsor",
					Use:            "set-sponsor [sponsor-corporation-id]",
					Short:          "Elect a sponsor (0 clears it); executed through a corporation proposal",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "sponsor_corporation_id"}},
				},
			},
		},
	}
}
