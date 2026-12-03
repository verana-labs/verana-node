package types

import (
	"github.com/cosmos/cosmos-sdk/codec"
	"github.com/cosmos/cosmos-sdk/codec/legacy"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/msgservice"
)

func RegisterLegacyAminoCodec(cdc *codec.LegacyAmino) {
	legacy.RegisterAminoMsg(cdc, &MsgUpdateParams{}, "verana/x/ac/MsgUpdateParams")
	legacy.RegisterAminoMsg(cdc, &MsgSlashParticipationTrustDeposit{}, "verana/x/ac/MsgSlashParticipation")
	legacy.RegisterAminoMsg(cdc, &MsgSetParticipationExclusion{}, "verana/x/ac/MsgSetExclusion")
	legacy.RegisterAminoMsg(cdc, &MsgTriggerResolver{}, "verana/x/ac/MsgTriggerResolver")
}

func RegisterInterfaces(registrar codectypes.InterfaceRegistry) {
	registrar.RegisterImplementations((*sdk.Msg)(nil),
		&MsgUpdateParams{},
		&MsgSlashParticipationTrustDeposit{},
		&MsgSetParticipationExclusion{},
		&MsgTriggerResolver{},
	)
	msgservice.RegisterMsgServiceDesc(registrar, &_Msg_serviceDesc)
}
