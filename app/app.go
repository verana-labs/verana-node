package app

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	gwruntime "github.com/grpc-ecosystem/grpc-gateway/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	ackeeper "github.com/verana-labs/verana-node/x/ac/keeper"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"

	_ "github.com/verana-labs/verana-node/x/ac/module" // import for side-effects
	_ "github.com/verana-labs/verana-node/x/co/module" // import for side-effects
	_ "github.com/verana-labs/verana-node/x/cs/module" // import for side-effects
	demodulekeeper "github.com/verana-labs/verana-node/x/de/keeper"
	dimodulekeeper "github.com/verana-labs/verana-node/x/di/keeper"
	dsmodulekeeper "github.com/verana-labs/verana-node/x/ds/keeper"
	_ "github.com/verana-labs/verana-node/x/ec/module" // import for side-effects
	_ "github.com/verana-labs/verana-node/x/gf/module" // import for side-effects
	poamodulekeeper "github.com/verana-labs/verana-node/x/poa/keeper"
	_ "github.com/verana-labs/verana-node/x/poa/module" // import for side-effects
	_ "github.com/verana-labs/verana-node/x/td/module"  // import for side-effects
	vsmodulekeeper "github.com/verana-labs/verana-node/x/vs/keeper"
	xrmodulekeeper "github.com/verana-labs/verana-node/x/xr/keeper"

	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"
	"github.com/verana-labs/verana-node/app/upgrades"

	_ "cosmossdk.io/api/cosmos/tx/config/v1" // import for side-effects
	clienthelpers "cosmossdk.io/client/v2/helpers"
	"cosmossdk.io/depinject"
	"cosmossdk.io/log/v2"
	abci "github.com/cometbft/cometbft/abci/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	_ "github.com/cosmos/cosmos-sdk/contrib/x/circuit" // import for side-effects
	circuitkeeper "github.com/cosmos/cosmos-sdk/contrib/x/circuit/keeper"
	_ "github.com/cosmos/cosmos-sdk/contrib/x/crisis" // import for side-effects
	crisiskeeper "github.com/cosmos/cosmos-sdk/contrib/x/crisis/keeper"
	nftkeeper "github.com/cosmos/cosmos-sdk/contrib/x/nft/keeper"
	_ "github.com/cosmos/cosmos-sdk/contrib/x/nft/module" // import for side-effects
	"github.com/cosmos/cosmos-sdk/runtime"
	"github.com/cosmos/cosmos-sdk/server"
	"github.com/cosmos/cosmos-sdk/server/api"
	"github.com/cosmos/cosmos-sdk/server/config"
	servertypes "github.com/cosmos/cosmos-sdk/server/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	"github.com/cosmos/cosmos-sdk/x/auth"
	authkeeper "github.com/cosmos/cosmos-sdk/x/auth/keeper"
	authsims "github.com/cosmos/cosmos-sdk/x/auth/simulation"
	_ "github.com/cosmos/cosmos-sdk/x/auth/tx/config" // import for side-effects
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	_ "github.com/cosmos/cosmos-sdk/x/auth/vesting" // import for side-effects
	"github.com/cosmos/cosmos-sdk/x/authz"
	authzkeeper "github.com/cosmos/cosmos-sdk/x/authz/keeper"
	_ "github.com/cosmos/cosmos-sdk/x/authz/module" // import for side-effects
	_ "github.com/cosmos/cosmos-sdk/x/bank"         // import for side-effects
	bankkeeper "github.com/cosmos/cosmos-sdk/x/bank/keeper"
	_ "github.com/cosmos/cosmos-sdk/x/consensus" // import for side-effects
	consensuskeeper "github.com/cosmos/cosmos-sdk/x/consensus/keeper"
	_ "github.com/cosmos/cosmos-sdk/x/evidence" // import for side-effects
	evidencekeeper "github.com/cosmos/cosmos-sdk/x/evidence/keeper"
	evidencetypes "github.com/cosmos/cosmos-sdk/x/evidence/types"
	feegrantkeeper "github.com/cosmos/cosmos-sdk/x/feegrant/keeper"
	_ "github.com/cosmos/cosmos-sdk/x/feegrant/module" // import for side-effects
	"github.com/cosmos/cosmos-sdk/x/genutil"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"
	_ "github.com/cosmos/cosmos-sdk/x/params" // import for side-effects
	paramskeeper "github.com/cosmos/cosmos-sdk/x/params/keeper"
	paramstypes "github.com/cosmos/cosmos-sdk/x/params/types"
	_ "github.com/cosmos/cosmos-sdk/x/slashing" // import for side-effects
	slashingkeeper "github.com/cosmos/cosmos-sdk/x/slashing/keeper"
	slashingtypes "github.com/cosmos/cosmos-sdk/x/slashing/types"
	_ "github.com/cosmos/cosmos-sdk/x/staking" // import for side-effects
	stakingkeeper "github.com/cosmos/cosmos-sdk/x/staking/keeper"
	_ "github.com/cosmos/cosmos-sdk/x/upgrade" // import for side-effects
	upgradekeeper "github.com/cosmos/cosmos-sdk/x/upgrade/keeper"
	_ "github.com/cosmos/ibc-go/v11/modules/apps/27-interchain-accounts" // import for side-effects
	icacontrollerkeeper "github.com/cosmos/ibc-go/v11/modules/apps/27-interchain-accounts/controller/keeper"
	icahostkeeper "github.com/cosmos/ibc-go/v11/modules/apps/27-interchain-accounts/host/keeper"
	ibctransferkeeper "github.com/cosmos/ibc-go/v11/modules/apps/transfer/keeper"
	ibckeeper "github.com/cosmos/ibc-go/v11/modules/core/keeper"
	"github.com/verana-labs/cosmos-group"
	groupkeeper "github.com/verana-labs/cosmos-group/keeper"
	_ "github.com/verana-labs/cosmos-group/module" // import for side-effects

	comodulekeeper "github.com/verana-labs/verana-node/x/co/keeper"
	ecmodulekeeper "github.com/verana-labs/verana-node/x/ec/keeper"
	gfmodulekeeper "github.com/verana-labs/verana-node/x/gf/keeper"

	credentialschemamodulekeeper "github.com/verana-labs/verana-node/x/cs/keeper"

	trustdepositmodulekeeper "github.com/verana-labs/verana-node/x/td/keeper"

	// this line is used by starport scaffolding # stargate/app/moduleImport

	protocolpoolkeeper "github.com/cosmos/cosmos-sdk/x/protocolpool/keeper"
	"github.com/verana-labs/verana-node/docs"
)

const (
	AccountAddressPrefix = "verana"
	Name                 = "verana"
)

var (
	// DefaultNodeHome default home directories for the application daemon
	DefaultNodeHome string
)

var (
	_ runtime.AppI            = (*App)(nil)
	_ servertypes.Application = (*App)(nil)
)

// App extends an ABCI application, but with most of its parameters exported.
// They are exported for convenience in creating helper functions, as object
// capabilities aren't needed for testing.
type App struct {
	*runtime.App
	legacyAmino       *codec.LegacyAmino
	appCodec          codec.Codec
	txConfig          client.TxConfig
	interfaceRegistry codectypes.InterfaceRegistry
	configurator      module.Configurator

	// keepers
	AccountKeeper         authkeeper.AccountKeeper
	BankKeeper            bankkeeper.Keeper
	StakingKeeper         *stakingkeeper.Keeper
	ConsensusParamsKeeper consensuskeeper.Keeper

	SlashingKeeper       slashingkeeper.Keeper
	CrisisKeeper         *crisiskeeper.Keeper
	UpgradeKeeper        *upgradekeeper.Keeper
	ParamsKeeper         paramskeeper.Keeper
	AuthzKeeper          authzkeeper.Keeper
	EvidenceKeeper       evidencekeeper.Keeper
	FeeGrantKeeper       feegrantkeeper.Keeper
	GroupKeeper          groupkeeper.Keeper
	NFTKeeper            nftkeeper.Keeper
	CircuitBreakerKeeper circuitkeeper.Keeper
	ProtocolPoolKeeper   protocolpoolkeeper.Keeper

	// IBC
	IBCKeeper           *ibckeeper.Keeper // IBC Keeper must be a pointer in the app, so we can SetRouter on it correctly
	ICAControllerKeeper *icacontrollerkeeper.Keeper
	ICAHostKeeper       *icahostkeeper.Keeper
	TransferKeeper      *ibctransferkeeper.Keeper

	EcosystemKeeper        ecmodulekeeper.Keeper
	CoKeeper               comodulekeeper.Keeper
	GfKeeper               gfmodulekeeper.Keeper
	CredentialschemaKeeper credentialschemamodulekeeper.Keeper
	AcKeeper               ackeeper.Keeper
	TrustdepositKeeper     trustdepositmodulekeeper.Keeper
	DeKeeper               demodulekeeper.Keeper
	DiKeeper               dimodulekeeper.Keeper
	XrKeeper               xrmodulekeeper.Keeper
	VsKeeper               vsmodulekeeper.Keeper
	DsKeeper               dsmodulekeeper.Keeper
	PoaKeeper              poamodulekeeper.Keeper
	// this line is used by starport scaffolding # stargate/app/keeperDeclaration

	// simulation manager
	sm *module.SimulationManager
}

func init() {
	var err error
	clienthelpers.EnvPrefix = Name
	DefaultNodeHome, err = clienthelpers.GetNodeHomeDirectory("." + Name)
	if err != nil {
		panic(err)
	}
}

// AppConfig returns the default app config.
func AppConfig() depinject.Config {
	return depinject.Configs(
		appConfig,
		// Alternatively, load the app config from a YAML file.
		// appconfig.LoadYAML(AppConfigYAML),
		depinject.Supply(
			// supply custom module basics
			map[string]module.AppModuleBasic{
				genutiltypes.ModuleName: genutil.NewAppModuleBasic(genutiltypes.DefaultMessageValidator),
				// this line is used by starport scaffolding # stargate/appConfig/moduleBasic
			},
		),
	)
}

func (app *App) GetCredentialSchemaKeeper() credentialschemamodulekeeper.Keeper {
	return app.CredentialschemaKeeper
}

func (app *App) GetEcosystemKeeper() ecmodulekeeper.Keeper {
	return app.EcosystemKeeper
}

func (app *App) GetAcKeeper() ackeeper.Keeper {
	return app.AcKeeper
}

func (app *App) GetTrustDepositKeeper() trustdepositmodulekeeper.Keeper {
	return app.TrustdepositKeeper
}

func (app *App) GetBankKeeper() bankkeeper.Keeper {
	return app.BankKeeper
}

func (app *App) GetAccountKeeper() authkeeper.AccountKeeper {
	return app.AccountKeeper
}

// New returns a reference to an initialized App.
func New(
	logger log.Logger,
	db dbm.DB,
	loadLatest bool,
	appOpts servertypes.AppOptions,
	baseAppOptions ...func(*baseapp.BaseApp),
) (*App, error) {
	var (
		app         = &App{}
		appBuilder  *runtime.AppBuilder
		groupRouter = &groupRouter{}
		proposals   = &proposalRouter{groupRouter: groupRouter}

		// merge the AppConfig and other configuration in one config
		appConfig = depinject.Configs(
			AppConfig(),
			depinject.Supply(
				appOpts, // supply app options
				logger,  // supply logger
				// Supply with IBC keeper getter for the IBC modules with App Wiring.
				// The IBC Keeper cannot be passed because it has not been initiated yet.
				// Passing the getter, the app IBC Keeper will always be accessible.
				// This needs to be removed after IBC supports App Wiring.
				app.GetIBCKeeper,
				groupRouter,
				proposals,

				// here alternative options can be supplied to the DI container.
				// those options can be used f.e to override the default behavior of some modules.
				// for instance supplying a custom address codec for not using bech32 addresses.
				// read the depinject documentation and depinject module wiring for more information
				// on available options and how to use them.
			),
			// x/group and x/authz dispatch through the fenced router, x/group marking proposal executions; every other module keeps the plain one
			depinject.BindInterface(messageRouterType, "github.com/cosmos/cosmos-sdk/baseapp/*baseapp.MsgServiceRouter"),
			depinject.BindInterfaceInModule(group.ModuleName, messageRouterType, proposalRouterType),
			depinject.BindInterfaceInModule(authz.ModuleName, messageRouterType, groupRouterType),
			depinject.Provide(ProvideSlashingStakingKeeper, ProvideEvidenceStakingKeeper),
			depinject.BindInterfaceInModule(slashingtypes.ModuleName, slashingStakingKeeperType, slashingStakingType),
			depinject.BindInterfaceInModule(evidencetypes.ModuleName, evidenceStakingKeeperType, evidenceStakingType),
		)
	)

	if err := depinject.Inject(appConfig,
		&appBuilder,
		&app.appCodec,
		&app.legacyAmino,
		&app.txConfig,
		&app.interfaceRegistry,
		&app.AccountKeeper,
		&app.BankKeeper,
		&app.StakingKeeper,
		&app.ConsensusParamsKeeper,
		&app.SlashingKeeper,
		&app.CrisisKeeper,
		&app.UpgradeKeeper,
		&app.ParamsKeeper,
		&app.AuthzKeeper,
		&app.EvidenceKeeper,
		&app.FeeGrantKeeper,
		&app.NFTKeeper,
		&app.GroupKeeper,
		&app.CircuitBreakerKeeper,
		&app.ProtocolPoolKeeper,
		&app.EcosystemKeeper,
		&app.GfKeeper,
		&app.CoKeeper,
		&app.CredentialschemaKeeper,
		&app.AcKeeper,
		&app.TrustdepositKeeper,
		&app.DeKeeper,
		&app.DiKeeper,
		&app.XrKeeper,
		&app.VsKeeper,
		&app.DsKeeper,
		&app.PoaKeeper,

		// this line is used by starport scaffolding # stargate/app/keeperDefinition
	); err != nil {
		panic(err)
	}

	// Wire the x/feegrant keeper into MOD-DE (realizes FeeGrant as an allowance).
	app.DeKeeper.SetFeegrantKeeper(newDeFeegrantAdapter(app.FeeGrantKeeper))
	// Wire MOD-GF into MOD-DE for GF-CHECK-2 (AUTHZ-CHECK-1 step 4).
	app.DeKeeper.SetGovernanceFrameworkKeeper(app.GfKeeper)
	// Wire MOD-VS into MOD-DE (vs_account_fee_period, the VsAccountBudget rows and the VS account index).
	app.DeKeeper.SetVerifiableServiceKeeper(app.VsKeeper)
	// Wire MOD-TD into MOD-DE (max_gas_per_msg_type, the sponsorship fee allowance filter).
	app.DeKeeper.SetNetworkFeeKeeper(app.TrustdepositKeeper)
	// MOD-XR reads main_fiat_currency from MOD-TD.
	app.XrKeeper.SetTrustDepositKeeper(app.TrustdepositKeeper)
	// Wire MOD-TD into the distribution module (main_fiat_currency); x/td calls its epoch payout.
	app.DsKeeper.SetTrustDepositKeeper(app.TrustdepositKeeper)
	// MOD-VS prices vs_creation_fee in main_fiat_currency and refuses a barred corporation.
	app.VsKeeper.SetTrustDepositKeeper(app.TrustdepositKeeper)
	// MOD-TD resolves the corporation of a participation through its service entry.
	app.TrustdepositKeeper.SetVerifiableServiceKeeper(app.VsKeeper)
	// MOD-TD reads the ecosystem of a participation's schema from MOD-CS (BAR-CHECK-2).
	app.TrustdepositKeeper.SetCredentialSchemaKeeper(app.CredentialschemaKeeper)
	// MOD-DI reads the authority set of Revoke Digest from MOD-AC.
	app.DiKeeper.SetAccreditationKeeper(acAsDIAccreditationKeeper{k: app.AcKeeper})

	// add to default baseapp options
	// enable optimistic execution
	baseAppOptions = append(baseAppOptions, baseapp.SetOptimisticExecution())

	// build app
	app.App = appBuilder.Build(db, baseAppOptions...)
	groupRouter.inner, groupRouter.fence = app.MsgServiceRouter(), app.PoaKeeper
	proposals.cdc = app.appCodec

	// AUTHZ-CHECK-4 reads the fee granter the ante handler stores per tx.
	app.SetAnteHandler(demodulekeeper.NewFeeGranterAnteHandler(app.newAnteHandler()))

	// register legacy modules
	if err := app.registerIBCModules(appOpts); err != nil {
		return nil, err
	}

	if err := app.setAnteHandler(); err != nil {
		return nil, err
	}

	// Proposers leave out the transactions that would be included without paying their fee; validators reject a block that holds one.
	app.SetPrepareProposal(app.newPrepareProposalHandler())
	app.SetProcessProposal(app.newProcessProposalHandler())

	if err := app.capAuthzPruning(); err != nil {
		return nil, err
	}

	// register streaming services
	if err := app.RegisterStreamingServices(appOpts, app.kvStoreKeys()); err != nil {
		return nil, err
	}

	/****  Module Options ****/

	app.ModuleManager.RegisterInvariants(app.CrisisKeeper)

	// create the simulation manager and define the order of the modules for deterministic simulations
	overrideModules := map[string]module.AppModuleSimulation{
		authtypes.ModuleName: auth.NewAppModule(app.appCodec, app.AccountKeeper, authsims.RandomGenesisAccounts, app.GetSubspace(authtypes.ModuleName)),
	}
	app.sm = module.NewSimulationManagerFromAppModules(app.ModuleManager.Modules, overrideModules)
	app.sm.RegisterStoreDecoders()

	// A custom InitChainer sets if extra pre-init-genesis logic is required.
	// This is necessary for manually registered modules that do not support app wiring.
	// Manually set the module version map as shown below.
	// The upgrade module will automatically handle de-duplication of the module version map.
	app.SetInitChainer(func(ctx sdk.Context, req *abci.RequestInitChain) (*abci.ResponseInitChain, error) {
		if err := app.UpgradeKeeper.SetModuleVersionMap(ctx, app.ModuleManager.GetVersionMap()); err != nil {
			return nil, err
		}
		namedVprID, err := namesVprID(req.AppStateBytes)
		if err != nil {
			return nil, err
		}
		if err := app.prepareGenesis(ctx, req); err != nil {
			return nil, err
		}
		res, err := app.App.InitChainer(ctx, req)
		if err != nil {
			return nil, err
		}
		if err := app.finishGenesis(ctx, namedVprID); err != nil {
			return nil, err
		}
		return res, nil
	})

	// Use the configurator from the runtime.App (which was used during Build)
	// This ensures migrations registered in RegisterServices are available
	app.configurator = app.App.Configurator()

	// Set up upgrade handlers
	app.setupUpgradeHandlers()
	app.setupUpgradeStoreLoaders()

	if err := app.Load(loadLatest); err != nil {
		return nil, err
	}

	return app, nil
}

func (app *App) setupUpgradeStoreLoaders() {
	upgradeInfo, err := app.UpgradeKeeper.ReadUpgradeInfoFromDisk()
	if err != nil {
		panic(fmt.Sprintf("failed to read upgrade info from disk %s", err))
	}

	if app.UpgradeKeeper.IsSkipHeight(upgradeInfo.Height) {
		return
	}

	for _, upgrade := range upgrades.Upgrades {
		if upgradeInfo.Name == upgrade.UpgradeName {
			app.SetStoreLoader(upgradetypes.UpgradeStoreLoader(upgradeInfo.Height, &upgrade.StoreUpgrades))
		}
	}
}

func (app *App) setupUpgradeHandlers() {
	for _, u := range upgrades.Upgrades {
		app.UpgradeKeeper.SetUpgradeHandler(
			u.UpgradeName,
			u.CreateUpgradeHandler(
				app.ModuleManager,
				app.configurator,
				app.BaseApp,
				app,
			),
		)
	}
}

// LegacyAmino returns App's amino codec.
//
// NOTE: This is solely to be used for testing purposes as it may be desirable
// for modules to register their own custom testing types.
func (app *App) LegacyAmino() *codec.LegacyAmino {
	return app.legacyAmino
}

// AppCodec returns App's app codec.
//
// NOTE: This is solely to be used for testing purposes as it may be desirable
// for modules to register their own custom testing types.
func (app *App) AppCodec() codec.Codec {
	return app.appCodec
}

// InterfaceRegistry returns App's interfaceRegistry.
func (app *App) InterfaceRegistry() codectypes.InterfaceRegistry {
	return app.interfaceRegistry
}

// TxConfig returns App's tx config.
func (app *App) TxConfig() client.TxConfig {
	return app.txConfig
}

// GetKey returns the KVStoreKey for the provided store key.
func (app *App) GetKey(storeKey string) *storetypes.KVStoreKey {
	kvStoreKey, ok := app.UnsafeFindStoreKey(storeKey).(*storetypes.KVStoreKey)
	if !ok {
		return nil
	}
	return kvStoreKey
}

// GetMemKey returns the MemoryStoreKey for the provided store key.
func (app *App) GetMemKey(storeKey string) *storetypes.MemoryStoreKey {
	key, ok := app.UnsafeFindStoreKey(storeKey).(*storetypes.MemoryStoreKey)
	if !ok {
		return nil
	}

	return key
}

// kvStoreKeys returns all the kv store keys registered inside App.
func (app *App) kvStoreKeys() map[string]*storetypes.KVStoreKey {
	keys := make(map[string]*storetypes.KVStoreKey)
	for _, k := range app.GetStoreKeys() {
		if kv, ok := k.(*storetypes.KVStoreKey); ok {
			keys[kv.Name()] = kv
		}
	}

	return keys
}

// GetSubspace returns a param subspace for a given module name.
func (app *App) GetSubspace(moduleName string) paramstypes.Subspace {
	subspace, _ := app.ParamsKeeper.GetSubspace(moduleName)
	return subspace
}

// GetIBCKeeper returns the IBC keeper.
func (app *App) GetIBCKeeper() *ibckeeper.Keeper {
	return app.IBCKeeper
}

// SimulationManager implements the SimulationApp interface.
func (app *App) SimulationManager() *module.SimulationManager {
	return app.sm
}

// RegisterAPIRoutes registers all application module routes with the provided
// API server.
func (app *App) RegisterAPIRoutes(apiSvr *api.Server, apiConfig config.APIConfig) {
	app.App.RegisterAPIRoutes(apiSvr, apiConfig)
	// register swagger API in app.go so that other applications can override easily
	if err := server.RegisterSwaggerAPI(apiSvr.ClientCtx, apiSvr.Router, apiConfig.Swagger); err != nil {
		panic(err)
	}

	// [MOD-CS-QRY-3] Render Json Schema over REST at /cs/v1/js/{id}, returning
	// the raw canonical schema with content type application/schema+json (the
	// grpc-gateway route wraps it in JSON as application/json instead).
	// Headers in and errors out go through the gateway like every other route.
	gw := apiSvr.GRPCGatewayRouter
	apiSvr.Router.HandleFunc("/cs/v1/js/{id}", func(w http.ResponseWriter, r *http.Request) {
		_, marshaler := gwruntime.MarshalerForRequest(gw, r)
		ctx, err := gwruntime.AnnotateContext(r.Context(), gw, r)
		if err != nil {
			gwruntime.HTTPError(r.Context(), gw, marshaler, w, r, err)
			return
		}
		id, err := strconv.ParseUint(mux.Vars(r)["id"], 10, 64)
		if err != nil {
			gwruntime.HTTPError(ctx, gw, marshaler, w, r, status.Errorf(codes.InvalidArgument, "type mismatch, parameter: id, error: %v", err))
			return
		}
		var md gwruntime.ServerMetadata
		resp, err := cstypes.NewQueryClient(apiSvr.ClientCtx).RenderJsonSchema(ctx, &cstypes.QueryRenderJsonSchemaRequest{Id: id},
			grpc.Header(&md.HeaderMD), grpc.Trailer(&md.TrailerMD))
		ctx = gwruntime.NewServerMetadataContext(r.Context(), md)
		if err != nil {
			gwruntime.HTTPError(ctx, gw, marshaler, w, r, err)
			return
		}
		for _, opt := range gw.GetForwardResponseOptions() {
			if err := opt(ctx, w, resp); err != nil {
				gwruntime.HTTPError(ctx, gw, marshaler, w, r, err)
				return
			}
		}
		w.Header().Set("Content-Type", "application/schema+json")
		_, _ = w.Write([]byte(resp.Schema))
	}).Methods(http.MethodGet)

	// register app's OpenAPI routes.
	docs.RegisterOpenAPIService(Name, apiSvr.Router)
}

// GetMaccPerms returns a copy of the module account permissions
//
// NOTE: This is solely to be used for testing purposes.
func GetMaccPerms() map[string][]string {
	dup := make(map[string][]string)
	for _, perms := range moduleAccPerms {
		dup[perms.Account] = perms.Permissions
	}
	return dup
}

// BlockedAddresses returns all the app's blocked account addresses.
func BlockedAddresses() map[string]bool {
	result := make(map[string]bool)
	if len(blockAccAddrs) > 0 {
		for _, addr := range blockAccAddrs {
			result[addr] = true
		}
	} else {
		for addr := range GetMaccPerms() {
			result[addr] = true
		}
	}
	return result
}
