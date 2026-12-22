package co

import (
	"context"
	"encoding/json"
	"fmt"

	"cosmossdk.io/core/appmodule"
	"cosmossdk.io/core/store"
	"cosmossdk.io/depinject"
	"cosmossdk.io/log/v2"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/codec"
	cdctypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/grpc-ecosystem/grpc-gateway/runtime"
	groupkeeper "github.com/verana-labs/cosmos-group/keeper"

	modulev1 "github.com/verana-labs/verana-node/api/verana/co/module/v1"
	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/co/types"
	dekeeper "github.com/verana-labs/verana-node/x/de/keeper"
	gfkeeper "github.com/verana-labs/verana-node/x/gf/keeper"
	vskeeper "github.com/verana-labs/verana-node/x/vs/keeper"
)

var (
	_ module.AppModuleBasic      = (*AppModule)(nil)
	_ module.HasGenesis          = (*AppModule)(nil)
	_ module.HasInvariants       = (*AppModule)(nil)
	_ module.HasConsensusVersion = (*AppModule)(nil)

	_ appmodule.AppModule       = (*AppModule)(nil)
	_ appmodule.HasBeginBlocker = (*AppModule)(nil)
	_ appmodule.HasEndBlocker   = (*AppModule)(nil)
)

// ----------------------------------------------------------------------------
// AppModuleBasic
// ----------------------------------------------------------------------------

type AppModuleBasic struct {
	cdc codec.BinaryCodec
}

func NewAppModuleBasic(cdc codec.BinaryCodec) AppModuleBasic {
	return AppModuleBasic{cdc: cdc}
}

func (AppModuleBasic) Name() string { return types.ModuleName }

func (AppModuleBasic) RegisterLegacyAminoCodec(cdc *codec.LegacyAmino) {
	types.RegisterLegacyAminoCodec(cdc)
}

func (a AppModuleBasic) RegisterInterfaces(reg cdctypes.InterfaceRegistry) {
	types.RegisterInterfaces(reg)
}

func (AppModuleBasic) DefaultGenesis(cdc codec.JSONCodec) json.RawMessage {
	return cdc.MustMarshalJSON(types.DefaultGenesis())
}

func (AppModuleBasic) ValidateGenesis(cdc codec.JSONCodec, _ client.TxEncodingConfig, bz json.RawMessage) error {
	var gs types.GenesisState
	if err := cdc.UnmarshalJSON(bz, &gs); err != nil {
		return fmt.Errorf("failed to unmarshal %s genesis state: %w", types.ModuleName, err)
	}
	return gs.Validate()
}

func (AppModuleBasic) RegisterGRPCGatewayRoutes(clientCtx client.Context, mux *runtime.ServeMux) {
	if err := types.RegisterQueryHandlerClient(context.Background(), mux, types.NewQueryClient(clientCtx)); err != nil {
		panic(err)
	}
}

// ----------------------------------------------------------------------------
// AppModule
// ----------------------------------------------------------------------------

type AppModule struct {
	AppModuleBasic

	keeper cokeeper.Keeper
}

func NewAppModule(cdc codec.Codec, k cokeeper.Keeper) AppModule {
	return AppModule{
		AppModuleBasic: NewAppModuleBasic(cdc),
		keeper:         k,
	}
}

func (am AppModule) RegisterServices(cfg module.Configurator) {
	types.RegisterMsgServer(cfg.MsgServer(), cokeeper.NewMsgServerImpl(am.keeper))
	types.RegisterQueryServer(cfg.QueryServer(), cokeeper.NewQueryServerImpl(am.keeper))
}

func (am AppModule) RegisterInvariants(_ sdk.InvariantRegistry) {}

func (am AppModule) InitGenesis(ctx sdk.Context, cdc codec.JSONCodec, gs json.RawMessage) {
	var genState types.GenesisState
	cdc.MustUnmarshalJSON(gs, &genState)
	if err := am.keeper.InitGenesis(ctx, genState); err != nil {
		panic(err)
	}
}

func (am AppModule) ExportGenesis(ctx sdk.Context, cdc codec.JSONCodec) json.RawMessage {
	return cdc.MustMarshalJSON(am.keeper.ExportGenesis(ctx))
}

func (AppModule) ConsensusVersion() uint64 { return 1 }

func (am AppModule) BeginBlock(_ context.Context) error { return nil }

func (am AppModule) EndBlock(_ context.Context) error { return nil }

func (am AppModule) IsOnePerModuleType() {}

func (am AppModule) IsAppModule() {}

// ----------------------------------------------------------------------------
// App Wiring Setup
// ----------------------------------------------------------------------------

func init() {
	appmodule.Register(
		&modulev1.Module{},
		appmodule.Provide(ProvideModule),
	)
}

// ModuleInputs pulls the concrete x/group and x/gf keepers (rather than the
// adapter interfaces) so depinject doesn't need separate providers for the
// adapter shapes. The adapter wrap happens inside ProvideModule.
type ModuleInputs struct {
	depinject.In

	StoreService store.KVStoreService
	Cdc          codec.Codec
	Config       *modulev1.Module
	Logger       log.Logger

	DelegationKeeper types.DelegationKeeper
	GroupKeeper      groupkeeper.Keeper
	GFKeeper         gfkeeper.Keeper
	DeKeeper         dekeeper.Keeper
	VsKeeper         vskeeper.Keeper
	XrKeeper         types.ExchangeRateKeeper
	BankKeeper       types.BankKeeper
}

type ModuleOutputs struct {
	depinject.Out

	CoKeeper cokeeper.Keeper
	Module   appmodule.AppModule
}

func ProvideModule(in ModuleInputs) ModuleOutputs {
	if in.Config.Authority == "" {
		panic("x/co requires an explicit authority")
	}
	authority := authtypes.NewModuleAddressOrBech32Address(in.Config.Authority)
	k := cokeeper.NewKeeper(
		in.Cdc,
		in.StoreService,
		in.Logger,
		authority.String(),
		in.DelegationKeeper,
		cokeeper.NewGroupKeeperAdapter(in.GroupKeeper),
		cokeeper.NewGFKeeperAdapter(in.GFKeeper),
		in.VsKeeper,
		in.XrKeeper,
		in.BankKeeper,
	)

	// Cycle break: now that the MOD-CO keeper exists, wire it into MOD-GF.
	// The inner *corpKeeperRef in gfkeeper.Keeper is shared by all by-value
	// copies, so this propagates to the msg server and query server that
	// RegisterServices instantiates downstream.
	in.GFKeeper.SetCorporationKeeper(cokeeper.NewCoAsGFCorporationKeeper(k))

	// Cycle break (#308): MOD-CO depends on MOD-DE's DelegationKeeper for
	// AUTHZ-CHECK-1, and MOD-DE needs MOD-CO for AUTHZ-CHECK-5. Wire MOD-CO into
	// MOD-DE post-construction via the shared *corpKeeperRef.
	in.DeKeeper.SetCorporationKeeper(cokeeper.NewCoAsDeCorporationKeeper(k))
	in.VsKeeper.SetCorporationKeeper(cokeeper.NewCoAsVSCorporationKeeper(k))

	m := NewAppModule(in.Cdc, k)
	return ModuleOutputs{CoKeeper: k, Module: m}
}
