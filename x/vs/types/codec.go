package types

import (
	"github.com/cosmos/cosmos-sdk/codec"
	"github.com/cosmos/cosmos-sdk/codec/legacy"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/msgservice"
)

func RegisterLegacyAminoCodec(cdc *codec.LegacyAmino) {
	legacy.RegisterAminoMsg(cdc, &MsgUpdateParams{}, "verana/x/vs/MsgUpdateParams")
	legacy.RegisterAminoMsg(cdc, &MsgRegisterVerifiableService{}, "verana/x/vs/MsgRegisterVS")
	legacy.RegisterAminoMsg(cdc, &MsgUpdateVerifiableService{}, "verana/x/vs/MsgUpdateVerifiableService")
	legacy.RegisterAminoMsg(cdc, &MsgRotateVerifiableIdentifier{}, "verana/x/vs/MsgRotateVID")
}

func RegisterInterfaces(registrar codectypes.InterfaceRegistry) {
	registrar.RegisterImplementations((*sdk.Msg)(nil),
		&MsgUpdateParams{},
		&MsgRegisterVerifiableService{},
		&MsgUpdateVerifiableService{},
		&MsgRotateVerifiableIdentifier{},
	)
	msgservice.RegisterMsgServiceDesc(registrar, &_Msg_serviceDesc)
}
