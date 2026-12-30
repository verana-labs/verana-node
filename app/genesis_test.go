package app_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	servertypes "github.com/cosmos/cosmos-sdk/server/types"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/cosmos-sdk/x/authz"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	protocolpooltypes "github.com/cosmos/cosmos-sdk/x/protocolpool/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/app"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

var genesisTime = time.Unix(0, 0).UTC()

func uvna(n int64) sdk.Coins { return sdk.NewCoins(sdk.NewInt64Coin(tdtypes.BondDenom, n)) }

func TestInitChain_CreatesEveryModuleAccount(t *testing.T) {
	c, _ := seatedChain(t)
	ctx := c.app.NewContext(true)
	for name := range app.GetMaccPerms() {
		acc := c.app.AccountKeeper.GetAccount(ctx, authtypes.NewModuleAddress(name))
		require.NotNil(t, acc, name)
		require.Implements(t, (*sdk.ModuleAccountI)(nil), acc, name)
	}
	_, ec := app.GetMaccPerms()[ectypes.ModuleName]
	require.False(t, ec)
}

// A send to a module address before the module's first transfer must not break the module.
func TestModuleAccounts_ReceiveBeforeFirstUse(t *testing.T) {
	c, corps := seatedChain(t)
	blocked := app.BlockedAddresses()
	for name := range app.GetMaccPerms() {
		addr := authtypes.NewModuleAddress(name)
		res := c.block(t, c.signed(t, corps[1].key, banktypes.NewMsgSend(corps[1].member(), addr, uvna(1))))
		if blocked[name] {
			require.NotZero(t, res.TxResults[0].Code, name)
		} else {
			require.Zero(t, res.TxResults[0].Code, "%s: %s", name, res.TxResults[0].Log)
		}
	}
	ctx := c.app.NewContext(true)
	for name := range app.GetMaccPerms() {
		require.Implements(t, (*sdk.ModuleAccountI)(nil), c.app.AccountKeeper.GetAccount(ctx, authtypes.NewModuleAddress(name)), name)
		cache, _ := ctx.CacheContext()
		require.NoError(t, c.app.BankKeeper.SendCoinsFromAccountToModule(cache, corps[1].member(), name, uvna(1)), name)
	}
}

func TestInitChain_RejectsWrongAccountAtModuleAddress(t *testing.T) {
	pool := authtypes.NewBaseAccountWithAddress(authtypes.NewModuleAddress(dstypes.ModuleName))
	for _, tc := range []struct {
		name string
		acc  authtypes.GenesisAccount
		err  string
	}{
		{"plain account", authtypes.NewBaseAccountWithAddress(authtypes.NewModuleAddress(protocolpooltypes.ProtocolPoolEscrowAccount)), "is not the protocolpool_escrow module account"},
		{"plain account at the pool", pool, "is not the ds module account"},
		{"pool without burner", authtypes.NewEmptyModuleAccount(dstypes.ModuleName), "is not the ds module account"},
		{"pool of another name", authtypes.NewModuleAccount(pool, "pool", authtypes.Burner), "is not the ds module account"},
		{"pool", authtypes.NewEmptyModuleAccount(dstypes.ModuleName, authtypes.Burner), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			gs, _ := councilGenesis(t, a, 3)
			mutate(t, a, gs, authtypes.ModuleName, func(g *authtypes.GenesisState) {
				accs, err := authtypes.UnpackAccounts(g.Accounts)
				require.NoError(t, err)
				g.Accounts, err = authtypes.PackAccounts(append(accs, tc.acc))
				require.NoError(t, err)
			})
			if tc.err == "" {
				require.NoError(t, initChain(t, a, gs))
			} else {
				require.ErrorContains(t, initChain(t, a, gs), tc.err)
			}
		})
	}
}

func TestInitChain_RequiresGenesisExchangeRate(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*xrtypes.GenesisState)
		err    string
	}{
		{"missing", func(g *xrtypes.GenesisState) {
			g.ExchangeRates, g.ExchangeRateAuthorizations = nil, nil
		}, "genesis exchange rate entry is required"},
		{"pair of another currency", func(g *xrtypes.GenesisState) { g.ExchangeRates[0].BaseAsset = "EUR" }, "genesis exchange rate entry is required"},
		{"pair of another denom", func(g *xrtypes.GenesisState) { g.ExchangeRates[0].QuoteAsset = "stake" }, "genesis exchange rate entry is required"},
		{"disabled", func(g *xrtypes.GenesisState) { g.ExchangeRates[0].State = false }, "genesis exchange rate entry is required"},
		{"expired", func(g *xrtypes.GenesisState) { g.ExchangeRates[0].Expires = genesisTime }, "genesis exchange rate entry is required"},
		{"no feeder", func(g *xrtypes.GenesisState) { g.ExchangeRateAuthorizations = nil }, "no feeder"},
		{"feeder expired", func(g *xrtypes.GenesisState) { g.ExchangeRateAuthorizations[0].Expiration = genesisTime }, "no feeder"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			gs, _ := councilGenesis(t, a, 3)
			app.SetGenesisExchangeRate(a.AppCodec(), gs, genesisTime)
			mutate(t, a, gs, xrtypes.ModuleName, tc.mutate)
			require.ErrorContains(t, initChainAsIs(t, a, gs), tc.err)
		})
	}
}

// setGenesisParam sets (or, with an empty value, removes) key of the params of module in the raw genesis state.
func setGenesisParam(t *testing.T, gs map[string]json.RawMessage, module, key, value string) {
	t.Helper()
	var state map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(gs[module], &state))
	var params map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(state["params"], &params))
	if value == "" {
		delete(params, key)
	} else {
		params[key] = json.RawMessage(value)
	}
	var err error
	state["params"], err = json.Marshal(params)
	require.NoError(t, err)
	gs[module], err = json.Marshal(state)
	require.NoError(t, err)
}

func TestInitChain_RequiresEveryNumberParam(t *testing.T) {
	required := []struct{ module, key string }{
		{cotypes.ModuleName, "corporation_creation_fee"}, {ectypes.ModuleName, "ecosystem_creation_fee"},
		{cstypes.ModuleName, "credential_schema_creation_fee"}, {gftypes.ModuleName, "gf_document_creation_fee"},
		{ditypes.ModuleName, "digest_creation_fee"}, {vstypes.ModuleName, "vs_creation_fee"},
		{vstypes.ModuleName, "vs_max_published_credentials"}, {vstypes.ModuleName, "vs_max_document_size"},
	}
	prepare := func(t *testing.T) (*app.App, map[string]json.RawMessage) {
		a := newTestApp(t)
		gs, _ := councilGenesis(t, a, 3)
		app.SetGenesisExchangeRate(a.AppCodec(), gs, genesisTime)
		return a, gs
	}
	for _, f := range required {
		module, key := f.module, f.key
		t.Run(key+" absent", func(t *testing.T) {
			a, gs := prepare(t)
			setGenesisParam(t, gs, module, key, "")
			require.ErrorContains(t, initChainAsIs(t, a, gs), "params."+key+" must be present")
		})
		t.Run(key+" negative", func(t *testing.T) {
			a, gs := prepare(t)
			setGenesisParam(t, gs, module, key, `"-1"`)
			require.ErrorContains(t, initChainAsIs(t, a, gs), "params."+key+" must be a number greater than or equal to 0")
		})
		t.Run(key+" zero and set", func(t *testing.T) {
			values := []string{`"0"`, `"250"`}
			if key == "vs_max_document_size" {
				values = values[1:] // must be greater than 0
			}
			for _, v := range values {
				a, gs := prepare(t)
				setGenesisParam(t, gs, module, key, v)
				require.NoError(t, initChainAsIs(t, a, gs), v)
			}
		})
	}
	t.Run("module absent", func(t *testing.T) {
		a, gs := prepare(t)
		delete(gs, ditypes.ModuleName)
		require.ErrorContains(t, initChainAsIs(t, a, gs), "genesis state of di")
	})
}

func TestInitChain_RequiresCompleteCorporations(t *testing.T) {
	later := genesisTime.Add(time.Second)
	for _, tc := range []struct {
		name   string
		mutate func(*testing.T, *app.App, map[string]json.RawMessage)
		err    string
	}{
		{"vs_id of another corporation", func(t *testing.T, a *app.App, gs map[string]json.RawMessage) {
			mutate(t, a, gs, cotypes.ModuleName, func(g *cotypes.GenesisState) { g.Corporations[1].VsId = g.Corporations[0].VsId })
		}, "corporation 2: vs_id 1 is owned by corporation 1"},
		{"vs_id missing", func(t *testing.T, a *app.App, gs map[string]json.RawMessage) {
			mutate(t, a, gs, cotypes.ModuleName, func(g *cotypes.GenesisState) { g.Corporations[1].VsId = 99 })
		}, "corporation 2: vs_id 99"},
		{"no framework", func(t *testing.T, a *app.App, gs map[string]json.RawMessage) {
			mutate(t, a, gs, gftypes.ModuleName, func(g *gftypes.GenesisState) {
				g.Versions = g.Versions[:len(g.Versions)-1]
				g.Documents = g.Documents[:len(g.Documents)-1]
			})
		}, "corporation 3 has no governance framework version 1"},
		{"framework active later", func(t *testing.T, a *app.App, gs map[string]json.RawMessage) {
			mutate(t, a, gs, gftypes.ModuleName, func(g *gftypes.GenesisState) { g.Versions[2].ActiveSince = &later })
		}, "governance framework of corporation 2 must be version 1, active since the genesis time"},
		{"framework without document", func(t *testing.T, a *app.App, gs map[string]json.RawMessage) {
			mutate(t, a, gs, gftypes.ModuleName, func(g *gftypes.GenesisState) { g.Documents = g.Documents[:len(g.Documents)-1] })
		}, "governance framework of corporation 3 has no document"},
		{"active version 2", func(t *testing.T, a *app.App, gs map[string]json.RawMessage) {
			mutate(t, a, gs, cotypes.ModuleName, func(g *cotypes.GenesisState) { g.Corporations[0].ActiveVersion = 2 })
		}, "corporation 1 must have active_version 1 and accepted_ngf_version 1"},
		{"network framework 2 accepted", func(t *testing.T, a *app.App, gs map[string]json.RawMessage) {
			mutate(t, a, gs, cotypes.ModuleName, func(g *cotypes.GenesisState) { g.Corporations[0].AcceptedNgfVersion = 2 })
		}, "corporation 1: accepted_ngf_version 2 is above version 1 of the network governance framework in force"},
		{"group administered by a member", func(t *testing.T, a *app.App, gs map[string]json.RawMessage) {
			mutateCouncil(t, a, gs, func(g *group.GenesisState) { g.Groups[2].Admin = g.GroupMembers[3].Member.Address })
		}, "corporation 2 must administer its own group"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			gs, _ := councilGenesis(t, a, 3)
			tc.mutate(t, a, gs)
			require.ErrorContains(t, initChain(t, a, gs), tc.err)
		})
	}
}

// [GCO] A genesis corporation names its service; an exported one may name none.
func TestInitChain_CorporationWithoutVsID(t *testing.T) {
	price := math.LegacyMustNewDecFromStr("0.25")
	for _, export := range []bool{false, true} {
		a := newTestApp(t)
		gs, _ := councilGenesis(t, a, 3)
		mutate(t, a, gs, cotypes.ModuleName, func(g *cotypes.GenesisState) { g.Corporations[1].VsId = 0 })
		if !export {
			require.ErrorContains(t, initChain(t, a, gs), "corporation 2 must have a vs_id")
			continue
		}
		mutate(t, a, gs, gftypes.ModuleName, func(g *gftypes.GenesisState) { g.NetworkGovernance.VprId = "council-test" })
		mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.NetworkGasPriceNative, g.LastBlockTime = &price, &genesisTime })
		require.NoError(t, initExport(t, a, gs))
		co, err := a.CoKeeper.GetCorporation(a.NewContext(false), 2)
		require.NoError(t, err)
		require.Zero(t, co.VsId)
	}
}

// A corporation administers its group in either spelling of its policy address.
func TestInitChain_GroupAdministeredInUpperCase(t *testing.T) {
	a := newTestApp(t)
	gs, c := councilGenesis(t, a, 3)
	mutateCouncil(t, a, gs, func(g *group.GenesisState) {
		for _, grp := range g.Groups {
			if grp.Admin == c[1].policy.String() {
				grp.Admin = strings.ToUpper(grp.Admin)
			}
		}
	})
	require.NoError(t, initChain(t, a, gs))
}

func TestInitChain_ChecksEcosystemService(t *testing.T) {
	for _, tc := range []struct {
		vsID uint64
		err  string
	}{{1, ""}, {99, "ecosystem 1: vs_id 99"}} {
		a := newTestApp(t)
		gs, _ := councilGenesis(t, a, 3)
		mutate(t, a, gs, ectypes.ModuleName, func(g *ectypes.GenesisState) {
			g.Ecosystems = []ectypes.Ecosystem{{Id: 1, VsId: tc.vsID, Language: "en", Created: genesisTime, ActiveVersion: 1}}
			g.Counters = []ectypes.Counter{{EntityType: "ec", Value: 1}}
		})
		if tc.err == "" {
			require.NoError(t, initChain(t, a, gs))
		} else {
			require.ErrorContains(t, initChain(t, a, gs), tc.err)
		}
	}
}

func TestInitChain_RequiresNetworkFrameworkVersion1(t *testing.T) {
	later := genesisTime.Add(time.Second)
	for _, tc := range []struct {
		name   string
		mutate func(*gftypes.GenesisState)
		err    string
		panics bool
	}{
		{"not listed", func(g *gftypes.GenesisState) { g.NetworkGovernance.NetworkGovernanceFrameworkVersions = nil }, "must list version 1 of the network governance framework", true},
		{"active later", func(g *gftypes.GenesisState) { g.Versions[0].ActiveSince = &later }, "after the genesis time", true},
		{"without document", func(g *gftypes.GenesisState) { g.Documents = g.Documents[1:] }, "network_governance_framework_versions[0]: version 1", true},
		{"acceptance deadline", func(g *gftypes.GenesisState) { g.NetworkGovernance.NgfAcceptanceDeadline = &later }, "ngf_acceptance_deadline", false},
		{"corporation framework listed", func(g *gftypes.GenesisState) {
			g.NetworkGovernance.NetworkGovernanceFrameworkVersions = []uint64{2}
		}, "2 is not a network governance framework version", true},
		{"draft listed", func(g *gftypes.GenesisState) {
			g.Versions = append(g.Versions, gftypes.GovernanceFrameworkVersion{Id: 9, Version: 2})
			g.GfvCounter = 9
			g.NetworkGovernance.NetworkGovernanceFrameworkVersions = []uint64{1, 9}
		}, "network_governance_framework_versions must list only version 1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			gs, _ := councilGenesis(t, a, 3)
			mutate(t, a, gs, gftypes.ModuleName, tc.mutate)
			if tc.panics {
				require.Contains(t, initChainPanic(t, a, gs), tc.err)
			} else {
				require.ErrorContains(t, initChain(t, a, gs), tc.err)
			}
		})
	}
}

// [NGG] Version 1 of every framework may be active since a genesis time with fractions of a second; it is stored in whole seconds.
func TestInitChain_FrameworksActiveSinceASubSecondGenesisTime(t *testing.T) {
	at := genesisTime.Add(604667968 * time.Nanosecond)
	a := newTestApp(t)
	gs, _ := councilGenesis(t, a, 3)
	mutate(t, a, gs, gftypes.ModuleName, func(g *gftypes.GenesisState) {
		for i := range g.Versions {
			g.Versions[i].ActiveSince = &at
		}
	})
	require.NoError(t, initChainRequest(t, a, gs, abci.RequestInitChain{Time: at}))

	ctx := a.NewContext(false)
	n := 0
	require.NoError(t, a.GfKeeper.GFVersion.Walk(ctx, nil, func(_ uint64, v gftypes.GovernanceFrameworkVersion) (bool, error) {
		require.Equal(t, genesisTime, v.ActiveSince.UTC())
		n++
		return false, nil
	}))
	require.Equal(t, 4, n)
}

// initChainPanic runs InitChain on gs, which a module's InitGenesis refuses by panicking, and returns the panic.
func initChainPanic(t *testing.T, a *app.App, gs map[string]json.RawMessage) (msg string) {
	t.Helper()
	defer func() { msg = fmt.Sprint(recover()) }()
	_ = initChain(t, a, gs)
	return "no panic"
}

func TestInitChain_FirstGenesisStartsTheIndex(t *testing.T) {
	epoch := uint64(0)
	rate := math.LegacyMustNewDecFromStr("0.002")
	for _, tc := range []struct {
		name   string
		mutate func(*tdtypes.GenesisState)
		err    string
		panics bool
	}{
		{"index moved", func(g *tdtypes.GenesisState) { g.TuPegValue = math.LegacyNewDec(50) }, "tu_peg_value must equal tu_peg_value_genesis", true},
		{"pending decay rate", func(g *tdtypes.GenesisState) { g.PendingTuDecayRate = &rate }, "a first genesis starts the index", false},
		{"closed epoch", func(g *tdtypes.GenesisState) { g.LastClosedEpoch = &epoch }, "invalid td genesis state", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			gs, _ := councilGenesis(t, a, 3)
			mutate(t, a, gs, tdtypes.ModuleName, tc.mutate)
			if tc.panics {
				require.Contains(t, initChainPanic(t, a, gs), tc.err)
			} else {
				require.ErrorContains(t, initChain(t, a, gs), tc.err)
			}
		})
	}
	// an epoch origin before the genesis time
	a := newTestApp(t)
	gs, _ := councilGenesis(t, a, 3)
	origin := genesisTime
	mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.EpochOrigin = &origin })
	app.SetGenesisExchangeRate(a.AppCodec(), gs, genesisTime)
	require.ErrorContains(t, initChainRequest(t, a, gs, abci.RequestInitChain{Time: genesisTime.Add(time.Hour)}), "a first genesis starts the index")
}

// [GLO] The first genesis takes vpr_id from its chain id; an export carries it.
func TestInitChain_VprID(t *testing.T) {
	setVprID := func(id string) func(*gftypes.GenesisState) {
		return func(g *gftypes.GenesisState) { g.NetworkGovernance.VprId = id }
	}
	price := math.LegacyMustNewDecFromStr("0.25")
	for _, tc := range []struct {
		name   string
		export bool
		vprID  string
		err    string
		want   string
	}{
		{name: "first genesis derives it", want: "council-test"},
		{name: "first genesis names it", vprID: "council-test", want: "council-test"},
		{name: "first genesis names another", vprID: "other", err: `the vpr_id of a first genesis is its chain id without the -<n> ending, "council-test", got "other"`},
		{name: "export carries it", export: true, vprID: "vna-mainnet", want: "vna-mainnet"},
		{name: "export without it", export: true, err: "an exported genesis carries vpr_id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			gs, _ := councilGenesis(t, a, 3)
			mutate(t, a, gs, gftypes.ModuleName, setVprID(tc.vprID))
			var err error
			if tc.export {
				mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.NetworkGasPriceNative, g.LastBlockTime = &price, &genesisTime })
				err = initExport(t, a, gs)
			} else {
				err = initChain(t, a, gs)
			}
			if tc.err != "" {
				require.ErrorIs(t, err, gftypes.ErrInvalidVprID)
				require.ErrorContains(t, err, tc.err)
				return
			}
			require.NoError(t, err)
			got, err := a.GfKeeper.VprID(a.NewContext(false))
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestInitChain_SupplyIsTheTotalSupply(t *testing.T) {
	price := math.LegacyMustNewDecFromStr("0.25")
	for _, tc := range []struct {
		name     string
		exported bool
		delta    int64
		err      string
	}{
		{"first genesis, equal", false, 0, ""},
		{"first genesis, below", false, 1, "is not vna_total_supply"},
		{"first genesis, above", false, -1, "is not vna_total_supply"},
		{"exported, below", true, 1, ""},
		{"exported, above", true, -1, "exceeds vna_total_supply"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			gs, _ := councilGenesis(t, a, 3)
			mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) {
				g.Params.VnaTotalSupply = uint64(int64(g.Params.VnaTotalSupply) + tc.delta)
				if tc.exported {
					g.NetworkGasPriceNative, g.LastBlockTime = &price, &genesisTime
				}
			})
			start := initChain
			if tc.exported {
				start = initExport
			}
			if tc.err == "" {
				require.NoError(t, start(t, a, gs))
			} else {
				require.ErrorContains(t, start(t, a, gs), tc.err)
			}
		})
	}
}

// A genesis carrying network_gas_price_native is an export and starts above height 1.
func TestInitChain_ExportStartsAboveHeight1(t *testing.T) {
	price := math.LegacyMustNewDecFromStr("0.25")
	for _, tc := range []struct {
		name   string
		height int64
		err    string
	}{
		{"height 1", 1, "a genesis that carries network_gas_price_native is an export, whose initial_height is above 1"},
		{"height 0", 0, "a genesis that carries network_gas_price_native is an export"},
		{"height 2", 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			gs, _ := councilGenesis(t, a, 3)
			mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.NetworkGasPriceNative, g.LastBlockTime = &price, &genesisTime })
			app.SetGenesisExchangeRate(a.AppCodec(), gs, genesisTime)
			err := initChainRequest(t, a, gs, abci.RequestInitChain{InitialHeight: tc.height})
			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, sdkerrors.ErrInvalidHeight)
				require.ErrorContains(t, err, tc.err)
			}
		})
	}
}

// No state the chain reaches accepts a network framework version above the one in force.
func TestInitChain_ExportedAcceptedNetworkFrameworkVersion(t *testing.T) {
	for _, tc := range []struct {
		accepted uint32
		err      string
	}{{1, ""}, {2, "corporation 2: accepted_ngf_version 2 is above version 1 of the network governance framework in force"}} {
		a := newTestApp(t)
		gs, _ := councilGenesis(t, a, 3)
		price := math.LegacyMustNewDecFromStr("0.25")
		mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.NetworkGasPriceNative, g.LastBlockTime = &price, &genesisTime })
		mutate(t, a, gs, cotypes.ModuleName, func(g *cotypes.GenesisState) { g.Corporations[1].AcceptedNgfVersion = tc.accepted })
		err := initExport(t, a, gs)
		if tc.err == "" {
			require.NoError(t, err)
		} else {
			require.ErrorIs(t, err, gftypes.ErrInvalidVersion)
			require.ErrorContains(t, err, tc.err)
		}
	}
}

func TestInitChain_FirstGenesisRules(t *testing.T) {
	later := genesisTime.Add(time.Hour)
	for _, tc := range []struct {
		name   string
		mutate func(*testing.T, *app.App, map[string]json.RawMessage, []corp)
		params func(*cmtproto.ConsensusParams)
		err    error
		text   string
	}{
		{"unlimited block gas", nil, func(p *cmtproto.ConsensusParams) { p.Block.MaxGas = -1 }, sdkerrors.ErrInvalidGasLimit, "a first genesis sets consensus block max_gas above 0"},
		{"zero block gas", nil, func(p *cmtproto.ConsensusParams) { p.Block.MaxGas = 0 }, sdkerrors.ErrInvalidGasLimit, "max_gas above 0"},
		{"validator blocks", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, c []corp) {
			mutate(t, a, gs, dstypes.ModuleName, func(g *dstypes.GenesisState) {
				g.ValidatorBlocks = []dstypes.GenesisValidatorBlocks{{ValidatorAddress: sdk.ValAddress(c[0].policy).String(), SignedBlocks: 5, MemberBlocks: 9}}
				g.EpochBlocks = 9
			})
		}, nil, sdkerrors.ErrInvalidRequest, "a first genesis holds no validator_blocks, epoch_blocks 0 and unmeasured_block false"},
		{"epoch blocks", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, dstypes.ModuleName, func(g *dstypes.GenesisState) { g.EpochBlocks = 9 })
		}, nil, sdkerrors.ErrInvalidRequest, "a first genesis holds no validator_blocks, epoch_blocks 0 and unmeasured_block false"},
		{"unmeasured block", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, dstypes.ModuleName, func(g *dstypes.GenesisState) { g.UnmeasuredBlock = true })
		}, nil, sdkerrors.ErrInvalidRequest, "unmeasured_block false"},
		{"rate updated after the genesis time", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, xrtypes.ModuleName, func(g *xrtypes.GenesisState) { g.ExchangeRates[0].Updated = later })
		}, nil, xrtypes.ErrInvalidRequest, "the genesis exchange rate entry is updated at 1970-01-01 01:00:00 +0000 UTC, after the genesis time"},
		{"placeholder network framework document", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, gftypes.ModuleName, func(g *gftypes.GenesisState) { g.Documents[0].Url = gftypes.DefaultNGFDocURL })
		}, nil, gftypes.ErrInvalidURL, "the network governance framework document is the placeholder https://example.com/network-governance-framework.pdf"},
		{"network framework document of empty content", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, gftypes.ModuleName, func(g *gftypes.GenesisState) { g.Documents[0].DigestSri = gftypes.DefaultNGFDocDigestSRI })
		}, nil, gftypes.ErrInvalidDigestSRI, "has the digest of empty content"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			gs, c := councilGenesis(t, a, 3)
			app.SetGenesisExchangeRate(a.AppCodec(), gs, genesisTime)
			if tc.mutate != nil {
				tc.mutate(t, a, gs, c)
			}
			params := *simtestutil.DefaultConsensusParams
			block := *params.Block
			params.Block = &block
			params.Authority = nil
			if tc.params != nil {
				tc.params(&params)
			}
			err := initChainRequest(t, a, gs, abci.RequestInitChain{ConsensusParams: &params})
			require.ErrorIs(t, err, tc.err)
			require.ErrorContains(t, err, tc.text)
		})
	}
}

// [XRG] A first genesis anchors the genesis exchange rate at its rate in epoch 0 and gives the launch feeder a pace and a bound.
func TestInitChain_FirstGenesisExchangeRateAnchorAndFeeder(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*xrtypes.GenesisState)
		err    string
	}{
		{"anchored at the rate", func(*xrtypes.GenesisState) {}, ""},
		{"anchor_rate differs", func(g *xrtypes.GenesisState) { g.ExchangeRates[0].AnchorRate = 999_999 }, "not its rate"},
		{"anchor_epoch above the current epoch", func(g *xrtypes.GenesisState) { g.ExchangeRates[0].AnchorEpoch = 1 }, "anchor_epoch 1 is above the current epoch 0"},
		{"no anchor_rate", func(g *xrtypes.GenesisState) { g.ExchangeRates[0].AnchorRate = 0 }, "anchor_rate must be greater than 0"},
		{"feeder without min_interval", func(g *xrtypes.GenesisState) { g.ExchangeRateAuthorizations[0].MinInterval = 0 }, "needs min_interval"},
		{"feeder without max_deviation_bps", func(g *xrtypes.GenesisState) { g.ExchangeRateAuthorizations[0].MaxDeviationBps = 0 }, "needs max_deviation_bps"},
		{"rate x max_deviation_bps below 10000", func(g *xrtypes.GenesisState) {
			g.ExchangeRates[0].Rate, g.ExchangeRates[0].AnchorRate, g.ExchangeRateAuthorizations[0].MaxDeviationBps = 9, 9, 1000
		}, "lets its rate move by one unit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			gs, _ := councilGenesis(t, a, 3)
			app.SetGenesisExchangeRate(a.AppCodec(), gs, genesisTime)
			mutate(t, a, gs, xrtypes.ModuleName, tc.mutate)
			// a module refusing its genesis state panics in InitChain
			err := func() (err error) {
				defer func() {
					if r := recover(); r != nil {
						err = fmt.Errorf("%v", r)
					}
				}()
				return initChainRequest(t, a, gs, abci.RequestInitChain{ConsensusParams: firstGenesisParams()})
			}()
			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.err)
			}
		})
	}
}

func firstGenesisParams() *cmtproto.ConsensusParams {
	params := *simtestutil.DefaultConsensusParams
	block := *params.Block
	params.Block = &block
	params.Authority = nil
	return &params
}

// An exported genesis keeps the genesis exchange rate entry, which may be disabled, expired and without a feeder.
func TestInitChain_ExportKeepsTheGenesisRateEntry(t *testing.T) {
	price := math.LegacyMustNewDecFromStr("0.25")
	for _, tc := range []struct {
		name   string
		mutate func(*xrtypes.GenesisState)
		err    string
	}{
		{"missing", func(g *xrtypes.GenesisState) { g.ExchangeRates, g.ExchangeRateAuthorizations = nil, nil }, "the genesis exchange rate entry is required"},
		{"disabled, expired, no feeder", func(g *xrtypes.GenesisState) {
			g.ExchangeRates[0].State, g.ExchangeRates[0].Expires, g.ExchangeRateAuthorizations = false, genesisTime, nil
		}, ""},
		{"moved anchor and a rate that drifted below 10000", func(g *xrtypes.GenesisState) {
			g.ExchangeRates[0].Rate, g.ExchangeRates[0].AnchorRate, g.ExchangeRates[0].AnchorEpoch = 9_000, 11_000, 0
		}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			gs, _ := councilGenesis(t, a, 3)
			mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.NetworkGasPriceNative, g.LastBlockTime = &price, &genesisTime })
			app.SetGenesisExchangeRate(a.AppCodec(), gs, genesisTime)
			mutate(t, a, gs, xrtypes.ModuleName, tc.mutate)
			err := initChainRequest(t, a, gs, abci.RequestInitChain{InitialHeight: 2})
			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.err)
			}
		})
	}
}

// [TUG] An exported genesis carries the index, the epoch state and network_gas_price_native unchanged.
func TestExportImport_RoundTrip(t *testing.T) {
	c, corps := seatedChain(t)
	res := c.block(t, c.signed(t, corps[1].key, banktypes.NewMsgSend(corps[1].member(), corps[2].member(), uvna(5))))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	c.now = genesisTime.Add(24*time.Hour + time.Second)
	c.block(t)
	// a rate the next import would price gas at, were it to recompute
	ctx := c.app.NewNextBlockContext(cmtproto.Header{ChainID: "council-test", Height: c.height + 1, Time: c.now})
	xr, err := c.app.XrKeeper.ExchangeRates.Get(ctx, 1)
	require.NoError(t, err)
	xr.AnchorRate, xr.AnchorEpoch = xr.Rate, 1
	xr.Rate *= 3
	require.NoError(t, c.app.XrKeeper.ExchangeRates.Set(ctx, 1, xr))
	wantXr := xr
	c.block(t)

	ctx = c.app.NewContext(true)
	td := c.app.TrustdepositKeeper
	price, err := td.NetworkGasPriceNative.Get(ctx)
	require.NoError(t, err)
	peg, err := td.TuPegValue.Get(ctx)
	require.NoError(t, err)
	require.True(t, peg.LT(tdtypes.DefaultTuPegValueGenesis))
	origin, err := td.EpochOrigin.Get(ctx)
	require.NoError(t, err)
	closed, err := td.LastClosedEpoch.Get(ctx)
	require.NoError(t, err)
	supply := c.app.BankKeeper.GetSupply(ctx, tdtypes.BondDenom)

	exported, err := c.app.ExportAppStateAndValidators(false, nil, nil)
	require.NoError(t, err)
	b := newTestApp(t)
	_, err = b.InitChain(&abci.RequestInitChain{
		ChainId: "council-test", AppStateBytes: exported.AppState, InitialHeight: exported.Height,
		ConsensusParams: &exported.ConsensusParams, Time: c.now,
	})
	require.NoError(t, err)
	d := &liveChain{app: b, height: exported.Height - 1, now: c.now.Add(time.Second)}
	d.block(t)

	ctx = b.NewContext(true)
	td = b.TrustdepositKeeper
	got, err := td.NetworkGasPriceNative.Get(ctx)
	require.NoError(t, err)
	require.True(t, price.Equal(got), "%s != %s", price, got)
	gotPeg, err := td.TuPegValue.Get(ctx)
	require.NoError(t, err)
	require.True(t, peg.Equal(gotPeg))
	gotOrigin, err := td.EpochOrigin.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, origin, gotOrigin)
	gotClosed, err := td.LastClosedEpoch.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, closed, gotClosed)
	require.True(t, supply.Equal(b.BankKeeper.GetSupply(ctx, tdtypes.BondDenom)))
	// the anchor survives, and the pair is found through the rebuilt index
	gotXr, err := b.XrKeeper.ExchangeRates.Get(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, wantXr.AnchorRate, gotXr.AnchorRate)
	require.Equal(t, wantXr.AnchorEpoch, gotXr.AnchorEpoch)
	_, _, err = b.XrKeeper.LastGenesisRate(ctx)
	require.NoError(t, err)
	members, err := b.PoaKeeper.CouncilMembers(ctx)
	require.NoError(t, err)
	require.Len(t, members, 3)

	res = d.block(t, d.signed(t, corps[1].key, banktypes.NewMsgSend(corps[1].member(), corps[2].member(), uvna(5))))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
}

// [TUG] An export carries the time of its last block, the earliest genesis time it imports at.
func TestExportImport_GenesisTimeFromLastBlock(t *testing.T) {
	c, _ := seatedChain(t)
	c.block(t)
	exported, err := c.app.ExportAppStateAndValidators(false, nil, nil)
	require.NoError(t, err)
	require.Equal(t, c.now, exportTime(t, c.app, exported))

	for _, tc := range []struct {
		name  string
		start time.Time
		err   string
	}{
		{"the original genesis time", genesisTime, "genesis_time 1970-01-01T00:00:00Z is before last_block_time 1970-01-01T00:00:02Z"},
		{"just before the last block", c.now.Add(-time.Nanosecond), "is before last_block_time"},
		{"the last block time", c.now, ""},
		{"later", c.now.Add(time.Hour), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newTestApp(t)
			_, err := b.InitChain(&abci.RequestInitChain{
				ChainId: "council-test", AppStateBytes: exported.AppState, InitialHeight: exported.Height,
				ConsensusParams: &exported.ConsensusParams, Time: tc.start,
			})
			if tc.err == "" {
				require.NoError(t, err)
				(&liveChain{app: b, height: exported.Height - 1, now: tc.start}).block(t)
			} else {
				require.ErrorIs(t, err, sdkerrors.ErrInvalidRequest)
				require.ErrorContains(t, err, tc.err)
			}
		})
	}
}

// A first genesis may start above height 1: it has no last block to name.
func TestInitChain_FirstGenesisAboveHeightOne(t *testing.T) {
	a := newTestApp(t)
	gs, _ := councilGenesis(t, a, 3)
	app.SetGenesisExchangeRate(a.AppCodec(), gs, time.Unix(0, 0).UTC())
	require.NoError(t, initChainRequest(t, a, gs, abci.RequestInitChain{InitialHeight: 5}))
}

// [TUG] An export without the time of its last block is invalid.
func TestExportImport_RefusesMissingLastBlockTime(t *testing.T) {
	c, _ := seatedChain(t)
	exported, err := c.app.ExportAppStateAndValidators(false, nil, nil)
	require.NoError(t, err)
	for name, at := range map[string]*time.Time{"absent": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			b := newTestApp(t)
			var gs map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(exported.AppState, &gs))
			mutate(t, b, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.LastBlockTime = at })
			bz, err := json.Marshal(gs)
			require.NoError(t, err)
			_, err = b.InitChain(&abci.RequestInitChain{
				ChainId: "council-test", AppStateBytes: bz, InitialHeight: exported.Height,
				ConsensusParams: &exported.ConsensusParams, Time: genesisTime,
			})
			require.ErrorIs(t, err, sdkerrors.ErrInvalidRequest)
			require.ErrorContains(t, err, "an exported genesis carries last_block_time")
		})
	}
}

// A rolled back store keeps no commit time, so the export reads it from the staking historical info.
func TestExport_LastBlockTimeAfterRollback(t *testing.T) {
	for _, tc := range []struct {
		name    string
		entries uint32
		err     string
	}{{"from historical info", 10, ""}, {"no historical info", 0, "run one block first"}} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			gs, _ := councilGenesis(t, a, 3)
			mutate(t, a, gs, stakingtypes.ModuleName, func(g *stakingtypes.GenesisState) { g.Params.HistoricalEntries = tc.entries })
			require.NoError(t, initChain(t, a, gs))
			c := &liveChain{app: a, now: genesisTime}
			c.block(t)
			c.block(t)
			want := c.now
			c.block(t)
			require.NoError(t, a.CommitMultiStore().RollbackToVersion(c.height-1))

			exported, err := a.ExportAppStateAndValidators(false, nil, nil)
			if tc.err != "" {
				require.ErrorContains(t, err, tc.err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, want, exportTime(t, a, exported))
			require.NoError(t, importExport(t, exported))
		})
	}
}

// [MOD-CO] A corporation's group and policy stay administered by its policy address on every genesis.
func TestExportImport_RefusesForeignCorporationAdmin(t *testing.T) {
	c, corps := seatedChain(t)
	victim, foreign := corps[1].policy.String(), corps[2].member().String()
	exported, err := c.app.ExportAppStateAndValidators(false, nil, nil)
	require.NoError(t, err)
	for name, edit := range map[string]func(*group.GenesisState){
		"group admin": func(cg *group.GenesisState) {
			for _, g := range cg.Groups {
				if g.Admin == victim {
					g.Admin = foreign
				}
			}
		},
		"policy admin": func(cg *group.GenesisState) {
			for _, p := range cg.GroupPolicies {
				if p.Address == victim {
					p.Admin = foreign
				}
			}
		},
	} {
		for _, withoutService := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, without vs_id %v", name, withoutService), func(t *testing.T) {
				var gs map[string]json.RawMessage
				require.NoError(t, json.Unmarshal(exported.AppState, &gs))
				mutateCouncil(t, c.app, gs, edit)
				if withoutService {
					mutate(t, c.app, gs, cotypes.ModuleName, func(g *cotypes.GenesisState) {
						for i := range g.Corporations {
							if g.Corporations[i].PolicyAddress == victim {
								g.Corporations[i].VsId = 0
							}
						}
					})
				}
				bz, err := json.Marshal(gs)
				require.NoError(t, err)
				edited := exported
				edited.AppState = bz
				require.ErrorContains(t, importExport(t, edited), "must administer its own group and group policy")
			})
		}
	}
}

// An export restarted at or after the expiration of absolute-expiry fee allowances drops the allowances and keeps
// their FeeGrant and Sponsorship entries; periodic and later allowances are kept too.
func TestExportImport_DropsExpiredFeeAllowances(t *testing.T) {
	for _, tc := range []struct {
		name  string
		delay time.Duration
	}{{"at the expiration", 0}, {"after the expiration", time.Hour}} {
		t.Run(tc.name, func(t *testing.T) {
			c, corps := seatedChain(t)
			co, sponsor, sponsored := corps[1], corps[0], corps[2]
			exp, far, period := c.now.Add(time.Minute), c.now.Add(48*time.Hour), time.Hour
			newAddr := func() sdk.AccAddress { return sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address()) }
			basic, periodic, later, plain := newAddr(), newAddr(), newAddr(), newAddr()
			grant := func(grantee sdk.AccAddress, expiration time.Time, period *time.Duration) sdk.Msg {
				m := &detypes.MsgGrantDelegateAuthorization{
					Corporation: co.policy.String(), Signer: co.policy.String(), Grantee: grantee.String(),
					MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, Expiration: &expiration, FeegrantSpendLimit: uvna(1000),
				}
				if period != nil {
					m.AuthzSpendLimit, m.AuthzSpendLimitPeriod, m.FeegrantSpendLimitPeriod = uvna(1000), period, period
				}
				return m
			}
			ctx := c.app.NewContext(true)
			coID, err := c.app.CoKeeper.CorporationByPolicyAddr.Get(ctx, co.policy)
			require.NoError(t, err)
			sponsorID, err := c.app.CoKeeper.CorporationByPolicyAddr.Get(ctx, sponsor.policy)
			require.NoError(t, err)
			sponsoredID, err := c.app.CoKeeper.CorporationByPolicyAddr.Get(ctx, sponsored.policy)
			require.NoError(t, err)

			requireExecuted(t, c.block(t, c.asCorp(t, co, grant(basic, exp, nil), grant(periodic, exp, &period), grant(later, far, nil))).TxResults[0])
			requireExecuted(t, c.block(t, c.asCorp(t, sponsor, &detypes.MsgGrantSponsorship{
				Signer: sponsor.policy.String(), SponsoredCorporationId: sponsoredID, CoversFees: true, Expiration: &exp,
			})).TxResults[0])
			plainGrant, err := feegrant.NewMsgGrantAllowance(&feegrant.BasicAllowance{Expiration: &exp}, co.member(), plain)
			require.NoError(t, err)
			res := c.block(t, c.signed(t, co.key, plainGrant))
			require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)

			slots := []struct {
				granter, grantee sdk.AccAddress
				kept             bool
			}{
				{co.policy, basic, false}, {co.policy, periodic, true}, {co.policy, later, true},
				{sponsor.policy, sponsored.policy, false}, {co.member(), plain, false},
			}
			ctx = c.app.NewContext(true)
			for _, s := range slots {
				_, err := c.app.FeeGrantKeeper.GetAllowance(ctx, s.granter, s.grantee)
				require.NoError(t, err, s.grantee.String())
			}
			has, err := c.app.DeKeeper.FeeGrants.Has(ctx, collections.Join(coID, basic.String()))
			require.NoError(t, err)
			require.True(t, has)

			exported, err := c.app.ExportAppStateAndValidators(false, nil, nil)
			require.NoError(t, err)
			start := exp.Add(tc.delay)
			b := newTestApp(t)
			_, err = b.InitChain(&abci.RequestInitChain{
				ChainId: "council-test", AppStateBytes: exported.AppState, InitialHeight: exported.Height,
				ConsensusParams: &exported.ConsensusParams, Time: start,
			})
			require.NoError(t, err)
			(&liveChain{app: b, height: exported.Height - 1, now: start}).block(t)

			ctx = b.NewContext(true)
			for _, s := range slots {
				_, err := b.FeeGrantKeeper.GetAllowance(ctx, s.granter, s.grantee)
				if s.kept {
					require.NoError(t, err, s.grantee.String())
				} else {
					require.ErrorIs(t, err, collections.ErrNotFound, s.grantee.String())
				}
			}
			for grantee, kept := range map[string]bool{basic.String(): true, periodic.String(): true, later.String(): true} {
				has, err := b.DeKeeper.FeeGrants.Has(ctx, collections.Join(coID, grantee))
				require.NoError(t, err)
				require.Equal(t, kept, has, grantee)
			}
			has, err = b.DeKeeper.Sponsorships.Has(ctx, collections.Join(sponsorID, sponsoredID))
			require.NoError(t, err)
			require.True(t, has)
		})
	}
}

// An export restarted at or after the expiration of an x/authz grant drops the grant, as the next block would have done,
// and keeps a later one.
func TestExportImport_DropsExpiredAuthzGrants(t *testing.T) {
	for _, tc := range []struct {
		name  string
		delay time.Duration
	}{{"at the expiration", 0}, {"after the expiration", time.Hour}} {
		t.Run(tc.name, func(t *testing.T) {
			c, corps := seatedChain(t)
			granter, soon, late := corps[0].member(), corps[1].member(), corps[2].member()
			url := sdk.MsgTypeURL(&banktypes.MsgSend{})
			exp, far := c.now.Add(time.Minute), c.now.Add(48*time.Hour)
			msgs := make([]sdk.Msg, 0, 2)
			for _, g := range []struct {
				grantee    sdk.AccAddress
				expiration time.Time
			}{{soon, exp}, {late, far}} {
				m, err := authz.NewMsgGrant(granter, g.grantee, authz.NewGenericAuthorization(url), &g.expiration)
				require.NoError(t, err)
				msgs = append(msgs, m)
			}
			res := c.block(t, c.signed(t, corps[0].key, msgs...))
			require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)

			exported, err := c.app.ExportAppStateAndValidators(false, nil, nil)
			require.NoError(t, err)
			b := newTestApp(t)
			_, err = b.InitChain(&abci.RequestInitChain{
				ChainId: "council-test", AppStateBytes: exported.AppState, InitialHeight: exported.Height,
				ConsensusParams: &exported.ConsensusParams, Time: exp.Add(tc.delay),
			})
			require.NoError(t, err)
			(&liveChain{app: b, height: exported.Height - 1, now: exp.Add(tc.delay)}).block(t)

			ctx := b.NewContext(true)
			dropped, _ := b.AuthzKeeper.GetAuthorization(ctx, soon, granter, url)
			require.Nil(t, dropped)
			kept, _ := b.AuthzKeeper.GetAuthorization(ctx, late, granter, url)
			require.NotNil(t, kept)
		})
	}
}

// exportTime is the last block time an export carries, zero when it carries none.
func exportTime(t *testing.T, a *app.App, exported servertypes.ExportedApp) time.Time {
	t.Helper()
	var state map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(exported.AppState, &state))
	var td tdtypes.GenesisState
	require.NoError(t, a.AppCodec().UnmarshalJSON(state[tdtypes.ModuleName], &td))
	if td.LastBlockTime == nil {
		return time.Time{}
	}
	return *td.LastBlockTime
}

// A zero-height export would carry network_gas_price_native at initial height 0, which no node imports.
func TestExport_RefusesZeroHeight(t *testing.T) {
	c, _ := seatedChain(t)
	_, err := c.app.ExportAppStateAndValidators(true, nil, nil)
	require.ErrorIs(t, err, sdkerrors.ErrNotSupported)
	require.ErrorContains(t, err, "a zero-height export cannot be imported: export at the last height")
}

// initChainAsIs runs InitChain without the test genesis exchange rate.
func initChainAsIs(t *testing.T, a *app.App, gs map[string]json.RawMessage) error {
	t.Helper()
	return initChainRequest(t, a, gs, abci.RequestInitChain{})
}
