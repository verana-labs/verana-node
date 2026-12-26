package di

import (
	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"

	"github.com/verana-labs/verana-node/x/di/types"
)

// AutoCLIOptions implements the autocli.HasAutoCLIConfig interface.
func (am AppModule) AutoCLIOptions() *autocliv1.ModuleOptions {
	return &autocliv1.ModuleOptions{
		Query: &autocliv1.ServiceCommandDescriptor{
			Service: types.Query_serviceDesc.ServiceName,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod:      "GetDigest",
					Use:            "get-digest [digest]",
					Short:          "Get a digest entry; the digest is given in base64 or hex",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "digest"}},
				},
				{RpcMethod: "Params", Use: "params", Short: "Get the current module parameters"},
			},
		},
		Tx: &autocliv1.ServiceCommandDescriptor{
			Service:              types.Msg_serviceDesc.ServiceName,
			EnhanceCustomCommand: true,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{RpcMethod: "UpdateParams", Skip: true}, // governance-only
				{
					RpcMethod: "StoreDigest",
					Use:       "store-digest [corporation] [vs-id] [digest]",
					Short:     "Anchor a digest under one of the corporation's verifiable service entries",
					Long:      "[MOD-DI-MSG-1] Store Digest. The digest is 48 or 64 bytes, given in base64 or hex; --expires sets when the entry is deleted.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"},
						{ProtoField: "vs_id"},
						{ProtoField: "digest"},
					},
				},
				{
					RpcMethod: "RevokeDigest",
					Use:       "revoke-digest [corporation] [digest]",
					Short:     "Revoke a digest",
					Long:      "[MOD-DI-MSG-2] Revoke Digest. The digest is given in base64 or hex; a VS account acting in the context of an accreditation passes --accreditation-id.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"},
						{ProtoField: "digest"},
					},
				},
			},
		},
	}
}
