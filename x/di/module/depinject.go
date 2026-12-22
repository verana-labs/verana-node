package di

import (
	"cosmossdk.io/core/address"
	"cosmossdk.io/core/appmodule"
	"cosmossdk.io/core/store"
	"cosmossdk.io/depinject"
	"cosmossdk.io/depinject/appconfig"
	"github.com/cosmos/cosmos-sdk/codec"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/di/keeper"
	"github.com/verana-labs/verana-node/x/di/types"
)

var _ depinject.OnePerModuleType = AppModule{}

// IsOnePerModuleType implements the depinject.OnePerModuleType interface.
func (AppModule) IsOnePerModuleType() {}

func init() {
	appconfig.Register(
		&types.Module{},
		appconfig.Provide(
			ProvideModule,
			ProvideCorporationKeeperForDI,
		),
	)
}

// ProvideCorporationKeeperForDI supplies ditypes.CorporationKeeper for MOD-DI
// AUTHZ-CHECK-5, sourced from the concrete x/co keeper.
func ProvideCorporationKeeperForDI(co cokeeper.Keeper) types.CorporationKeeper {
	return keeper.NewCoAsDICorporationKeeper(co)
}

type ModuleInputs struct {
	depinject.In

	Config       *types.Module
	StoreService store.KVStoreService
	Cdc          codec.Codec
	AddressCodec address.Codec

	AuthKeeper              types.AuthKeeper
	DelegationKeeper        types.DelegationKeeper
	CorporationKeeper       types.CorporationKeeper
	VerifiableServiceKeeper types.VerifiableServiceKeeper
	TrustDepositKeeper      types.TrustDepositKeeper
	CredentialSchemaKeeper  types.CredentialSchemaKeeper
	EcosystemKeeper         types.EcosystemKeeper
	ExchangeRateKeeper      types.ExchangeRateKeeper
	BankKeeper              types.BankKeeper
}

type ModuleOutputs struct {
	depinject.Out

	DiKeeper keeper.Keeper
	Module   appmodule.AppModule
}

func ProvideModule(in ModuleInputs) ModuleOutputs {
	if in.Config.Authority == "" {
		panic("x/di requires an explicit authority")
	}
	authority := authtypes.NewModuleAddressOrBech32Address(in.Config.Authority)
	k := keeper.NewKeeper(
		in.StoreService,
		in.Cdc,
		in.AddressCodec,
		authority,
		in.DelegationKeeper,
		in.CorporationKeeper,
		in.VerifiableServiceKeeper,
		in.TrustDepositKeeper,
		in.CredentialSchemaKeeper,
		in.EcosystemKeeper,
		in.ExchangeRateKeeper,
		in.BankKeeper,
	)
	m := NewAppModule(in.Cdc, k, in.AuthKeeper)

	return ModuleOutputs{DiKeeper: k, Module: m}
}
