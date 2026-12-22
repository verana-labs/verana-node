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
					RpcMethod: "CreateCorporation",
					Use:       "create-corporation",
					Short:     "Create a corporation with its group, its first governance framework version and, with a vid, its own verifiable service entry",
					Long:      "[MOD-CO-MSG-1] Any account (--from) creates the group and its policy, which becomes the corporation's policy_address and the admin of both, and pays the creation fees. With --vid it registers the corporation's own verifiable service entry and pays the vs_creation_fee for it; without --vid no entry is registered, and --vs-account and the --vs-account-* flags are refused. --members takes one JSON member per flag ({\"address\":...,\"weight\":\"1\"}), --decision-policy a JSON ThresholdDecisionPolicy or PercentageDecisionPolicy with its @type, and --ngf-version the network governance framework version in force (ngf_version of `query gf params`). The --vs-account-* flags configure the VS account and require --vs-account-msg-types.",
				},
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
