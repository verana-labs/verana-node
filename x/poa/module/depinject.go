package poa

import (
	"cosmossdk.io/core/address"
	"cosmossdk.io/core/appmodule"
	"cosmossdk.io/core/store"
	"cosmossdk.io/depinject"
	"cosmossdk.io/depinject/appconfig"
	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/codec"
	consensuskeeper "github.com/cosmos/cosmos-sdk/x/consensus/keeper"
	slashingkeeper "github.com/cosmos/cosmos-sdk/x/slashing/keeper"
	stakingkeeper "github.com/cosmos/cosmos-sdk/x/staking/keeper"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	groupkeeper "github.com/verana-labs/cosmos-group/keeper"

	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/poa/keeper"
	"github.com/verana-labs/verana-node/x/poa/types"
)

var _ depinject.OnePerModuleType = AppModule{}

func init() {
	appconfig.Register(
		&types.Module{},
		appconfig.Provide(ProvideModule),
	)
}

type ModuleInputs struct {
	depinject.In

	Config          *types.Module
	StoreService    store.KVStoreService
	Cdc             codec.Codec
	AddressCodec    address.Codec
	StakingKeeper   *stakingkeeper.Keeper
	SlashingKeeper  slashingkeeper.Keeper
	ConsensusKeeper consensuskeeper.Keeper
	CoKeeper        cokeeper.Keeper
	GroupKeeper     groupkeeper.Keeper
	Router          *baseapp.MsgServiceRouter
}

type ModuleOutputs struct {
	depinject.Out

	PoaKeeper keeper.Keeper
	Module    appmodule.AppModule
	Hooks     stakingtypes.StakingHooksWrapper
}

func ProvideModule(in ModuleInputs) ModuleOutputs {
	if in.Config.Authority == "" {
		panic("x/poa requires an explicit authority")
	}
	k := keeper.NewKeeper(in.StoreService, in.Config.Authority, in.Cdc, in.AddressCodec, in.StakingKeeper, in.SlashingKeeper, in.ConsensusKeeper, in.CoKeeper, in.GroupKeeper, in.Router)
	return ModuleOutputs{PoaKeeper: k, Module: NewAppModule(k), Hooks: stakingtypes.StakingHooksWrapper{StakingHooks: k.Hooks()}}
}
