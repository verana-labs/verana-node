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
	legacy.RegisterAminoMsg(cdc, &MsgStartOnboarding{}, "verana/x/ac/MsgStartOnboarding")
	legacy.RegisterAminoMsg(cdc, &MsgRenewOnboarding{}, "verana/x/ac/MsgRenewOnboarding")
	legacy.RegisterAminoMsg(cdc, &MsgValidateOnboarding{}, "verana/x/ac/MsgValidateOnboarding")
	legacy.RegisterAminoMsg(cdc, &MsgWithdrawOnboardingRequest{}, "verana/x/ac/MsgWithdrawOnboarding")
	legacy.RegisterAminoMsg(cdc, &MsgCreateRootAccreditation{}, "verana/x/ac/MsgCreateRootAccreditation")
	legacy.RegisterAminoMsg(cdc, &MsgSetAccreditationEffectiveUntil{}, "verana/x/ac/MsgSetEffectiveUntil")
	legacy.RegisterAminoMsg(cdc, &MsgRevokeAccreditation{}, "verana/x/ac/MsgRevokeAccreditation")
	legacy.RegisterAminoMsg(cdc, &MsgSelfCreateAccreditation{}, "verana/x/ac/MsgSelfCreateAccreditation")
	legacy.RegisterAminoMsg(cdc, &MsgSlashParticipationTrustDeposit{}, "verana/x/ac/MsgSlashParticipation")
	legacy.RegisterAminoMsg(cdc, &MsgSetParticipationExclusion{}, "verana/x/ac/MsgSetExclusion")
	legacy.RegisterAminoMsg(cdc, &MsgTriggerResolver{}, "verana/x/ac/MsgTriggerResolver")
	legacy.RegisterAminoMsg(cdc, &MsgRecordCredentialIssuance{}, "verana/x/ac/MsgRecordIssuance")
	legacy.RegisterAminoMsg(cdc, &MsgRecordCredentialPresentation{}, "verana/x/ac/MsgRecordPresentation")
}

func RegisterInterfaces(registrar codectypes.InterfaceRegistry) {
	registrar.RegisterImplementations((*sdk.Msg)(nil),
		&MsgUpdateParams{},
		&MsgStartOnboarding{},
		&MsgRenewOnboarding{},
		&MsgValidateOnboarding{},
		&MsgWithdrawOnboardingRequest{},
		&MsgCreateRootAccreditation{},
		&MsgSetAccreditationEffectiveUntil{},
		&MsgRevokeAccreditation{},
		&MsgSelfCreateAccreditation{},
		&MsgSlashParticipationTrustDeposit{},
		&MsgSetParticipationExclusion{},
		&MsgTriggerResolver{},
		&MsgRecordCredentialIssuance{},
		&MsgRecordCredentialPresentation{},
	)
	msgservice.RegisterMsgServiceDesc(registrar, &_Msg_serviceDesc)
}
