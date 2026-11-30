package ac

import (
	"cosmossdk.io/core/address"
	"cosmossdk.io/core/appmodule"
	"cosmossdk.io/core/store"
	"cosmossdk.io/depinject"
	"cosmossdk.io/depinject/appconfig"
	"github.com/cosmos/cosmos-sdk/codec"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	"github.com/verana-labs/verana-node/x/ac/keeper"
	"github.com/verana-labs/verana-node/x/ac/types"
	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
)

var _ depinject.OnePerModuleType = AppModule{}

// IsOnePerModuleType implements the depinject.OnePerModuleType interface.
func (AppModule) IsOnePerModuleType() {}

func init() {
	appconfig.Register(
		&types.Module{},
		appconfig.Provide(ProvideModule, ProvideCorporationKeeperForAC),
	)
}

type ModuleInputs struct {
	depinject.In

	Config       *types.Module
	StoreService store.KVStoreService
	Cdc          codec.Codec
	AddressCodec address.Codec

	TrustDepositKeeper      types.TrustDepositKeeper
	CredentialSchemaKeeper  types.CredentialSchemaKeeper
	VerifiableServiceKeeper types.VerifiableServiceKeeper

	CorporationKeeper         types.CorporationKeeper
	DelegationKeeper          types.DelegationKeeper
	GovernanceFrameworkKeeper types.GovernanceFrameworkKeeper
	EcosystemKeeper           types.EcosystemKeeper
	BankKeeper                types.BankKeeper
}

type ModuleOutputs struct {
	depinject.Out

	AcKeeper keeper.Keeper
	Module   appmodule.AppModule
}

func ProvideModule(in ModuleInputs) ModuleOutputs {
	if in.Config.Authority == "" {
		panic("x/ac requires an explicit authority")
	}
	authority := authtypes.NewModuleAddressOrBech32Address(in.Config.Authority)
	k := keeper.NewKeeper(in.StoreService, in.Cdc, in.AddressCodec, authority,
		in.TrustDepositKeeper, in.CredentialSchemaKeeper, in.VerifiableServiceKeeper)
	k.SetMsgKeepers(keeper.MsgKeepers{
		Corporation: in.CorporationKeeper,
		Delegation:  in.DelegationKeeper,
		GF:          in.GovernanceFrameworkKeeper,
		Ecosystem:   in.EcosystemKeeper,
		Bank:        in.BankKeeper,
	})
	m := NewAppModule(in.Cdc, k)

	return ModuleOutputs{AcKeeper: k, Module: m}
}

// ProvideCorporationKeeperForAC supplies the AUTHZ-CHECK-5 surface from the x/co keeper.
func ProvideCorporationKeeperForAC(co cokeeper.Keeper) types.CorporationKeeper {
	return keeper.NewCoAsACCorporationKeeper(co)
}
