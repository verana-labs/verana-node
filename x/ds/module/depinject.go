package ds

import (
	"cosmossdk.io/core/address"
	"cosmossdk.io/core/appmodule"
	"cosmossdk.io/core/store"
	"cosmossdk.io/depinject"
	"cosmossdk.io/depinject/appconfig"
	"github.com/cosmos/cosmos-sdk/codec"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"

	"github.com/verana-labs/verana-node/x/ds/keeper"
	"github.com/verana-labs/verana-node/x/ds/types"
)

var _ depinject.OnePerModuleType = AppModule{}

// IsOnePerModuleType implements the depinject.OnePerModuleType interface.
func (AppModule) IsOnePerModuleType() {}

func init() {
	appconfig.Register(
		&types.Module{},
		appconfig.Provide(ProvideModule),
	)
}

type ModuleInputs struct {
	depinject.In

	Config       *types.Module
	StoreService store.KVStoreService
	Cdc          codec.Codec
	AddressCodec address.Codec

	AccountKeeper      types.AccountKeeper
	BankKeeper         types.BankKeeper
	StakingKeeper      types.StakingKeeper
	ExchangeRateKeeper types.ExchangeRateKeeper
}

type ModuleOutputs struct {
	depinject.Out

	DsKeeper keeper.Keeper
	Module   appmodule.AppModule
	// x/bank applies it to every send
	SendRestriction banktypes.SendRestrictionFn
}

func ProvideModule(in ModuleInputs) ModuleOutputs {
	if in.Config.Authority == "" {
		panic("x/ds requires an explicit authority")
	}
	authority := authtypes.NewModuleAddressOrBech32Address(in.Config.Authority)
	k := keeper.NewKeeper(in.StoreService, in.Cdc, in.AddressCodec, authority, in.AccountKeeper, in.BankKeeper, in.StakingKeeper, in.ExchangeRateKeeper)
	m := NewAppModule(in.Cdc, k)

	return ModuleOutputs{DsKeeper: k, Module: m, SendRestriction: keeper.PoolSendRestriction}
}
