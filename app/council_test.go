package app_test

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/log/v2"
	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/baseapp"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	circuittypes "github.com/cosmos/cosmos-sdk/contrib/x/circuit/types"
	"github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	servertypes "github.com/cosmos/cosmos-sdk/server/types"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/cosmos-sdk/x/authz"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	consensustypes "github.com/cosmos/cosmos-sdk/x/consensus/types"
	slashingtypes "github.com/cosmos/cosmos-sdk/x/slashing/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"
	gogoproto "github.com/cosmos/gogoproto/proto"
	icagenesistypes "github.com/cosmos/ibc-go/v11/modules/apps/27-interchain-accounts/genesis/types"
	icahosttypes "github.com/cosmos/ibc-go/v11/modules/apps/27-interchain-accounts/host/types"
	icatypes "github.com/cosmos/ibc-go/v11/modules/apps/27-interchain-accounts/types"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/app"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	poakeeper "github.com/verana-labs/verana-node/x/poa/keeper"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func newTestApp(t *testing.T) *app.App {
	t.Helper()
	a, err := app.New(log.NewNopLogger(), dbm.NewMemDB(), true,
		simtestutil.NewAppOptionsWithFlagHome(t.TempDir()), baseapp.SetChainID("council-test"))
	require.NoError(t, err)
	return a
}

// corp is a genesis corporation with one signing member key.
type corp struct {
	key    *secp256k1.PrivKey
	policy sdk.AccAddress
	cons   cryptotypes.PrivKey
}

func (c corp) member() sdk.AccAddress { return sdk.AccAddress(c.key.PubKey().Address()) }

const memberFunds = 10_000_000

const (
	testNGFDocURL       = "https://example.org/network-governance-framework.pdf"
	testNGFDocDigestSRI = "sha384-C0cSNAEpjLIwSGDvgzOPYZe5sHk8xzdYYOt8qFiZnw7GITb5Pr3hclfqq4YVTkLm"
)

// councilGenesis seats n corporations; the first runs the only genesis validator and every policy holds one bond.
func councilGenesis(t *testing.T, a *app.App, n int) (map[string]json.RawMessage, []corp) {
	t.Helper()
	gs := a.DefaultGenesis()
	var accs []authtypes.GenesisAccount
	var bals []banktypes.Balance
	spec := app.GenesisCouncil{
		Percentage: poatypes.CouncilPercentage, VotingPeriod: time.Hour, MinExecutionPeriod: poatypes.MinCouncilMinExecutionPeriod, Metadata: "test council", MaxValidators: 25,
		NetworkFramework: &app.GenesisDocument{Language: "en", URL: testNGFDocURL, DigestSRI: testNGFDocDigestSRI},
	}
	corps := make([]corp, n)
	for i := range corps {
		corps[i] = corp{key: secp256k1.GenPrivKey(), policy: poatypes.GroupPolicyAddress(uint64(i + 2))}
		member := corps[i].member()
		accs = append(accs, authtypes.NewBaseAccount(member, nil, uint64(i+1), 0))
		bals = append(bals, banktypes.Balance{Address: member.String(), Coins: sdk.NewCoins(sdk.NewInt64Coin(sdk.DefaultBondDenom, memberFunds), sdk.NewInt64Coin(tdtypes.BondDenom, 1e12))})
		gc := app.GenesisCorporation{
			Vid: fmt.Sprintf("did:example:corp%d", i), Language: "en", Members: []string{member.String()},
			DocURL: gftypes.DefaultNGFDocURL, DocDigestSRI: gftypes.DefaultNGFDocDigestSRI,
			Funds: sdk.NewCoins(sdk.NewCoin(sdk.DefaultBondDenom, sdk.DefaultPowerReduction)),
		}
		if i == 0 {
			corps[i].cons = ed25519.GenPrivKey()
			gc.Validator = &app.GenesisValidator{Moniker: "node0", PubKey: corps[i].cons.PubKey()}
		}
		spec.Corporations = append(spec.Corporations, gc)
	}
	authGen := authtypes.NewGenesisState(authtypes.DefaultParams(), accs)
	gs[authtypes.ModuleName] = a.AppCodec().MustMarshalJSON(authGen)
	bankGen := banktypes.DefaultGenesisState()
	bankGen.Balances = bals
	gs[banktypes.ModuleName] = a.AppCodec().MustMarshalJSON(bankGen)
	require.NoError(t, app.SetGenesisCouncil(a.AppCodec(), gs, spec, time.Unix(0, 0).UTC()))
	app.SetGenesisTotalSupply(a.AppCodec(), gs)
	app.SetGenesisExchangeRate(a.AppCodec(), gs, time.Unix(0, 0).UTC())
	// named, as an export carries it
	mutate(t, a, gs, gftypes.ModuleName, func(g *gftypes.GenesisState) { g.NetworkGovernance.VprId = "council-test" })
	return gs, corps
}

func initChain(t *testing.T, a *app.App, gs map[string]json.RawMessage) error {
	t.Helper()
	app.SetGenesisExchangeRate(a.AppCodec(), gs, time.Unix(0, 0).UTC())
	return initChainRequest(t, a, gs, abci.RequestInitChain{})
}

// initExport runs InitChain on gs as the import of an export, at initial height 2.
func initExport(t *testing.T, a *app.App, gs map[string]json.RawMessage) error {
	t.Helper()
	app.SetGenesisExchangeRate(a.AppCodec(), gs, time.Unix(0, 0).UTC())
	return initChainRequest(t, a, gs, abci.RequestInitChain{InitialHeight: 2})
}

// initChainRequest runs InitChain on gs as it is, with the test chain id, genesis time and consensus params (no
// consensus-level authority, as a real genesis) unless req sets them.
func initChainRequest(t *testing.T, a *app.App, gs map[string]json.RawMessage, req abci.RequestInitChain) error {
	t.Helper()
	bz, err := json.Marshal(gs)
	require.NoError(t, err)
	req.AppStateBytes = bz
	if req.ChainId == "" {
		req.ChainId = "council-test"
	}
	if req.Time.IsZero() {
		req.Time = time.Unix(0, 0).UTC()
	}
	if req.ConsensusParams == nil {
		params := *simtestutil.DefaultConsensusParams
		params.Authority = nil
		req.ConsensusParams = &params
	}
	_, err = a.InitChain(&req)
	return err
}

// importExport starts a fresh app from an export, at the export's initial height.
func importExport(t *testing.T, exported servertypes.ExportedApp) error {
	t.Helper()
	params := *simtestutil.DefaultConsensusParams
	params.Authority = nil
	a := newTestApp(t)
	_, err := a.InitChain(&abci.RequestInitChain{
		ChainId: "council-test", AppStateBytes: exported.AppState, InitialHeight: exported.Height, ConsensusParams: &params, Time: exportTime(t, a, exported),
	})
	return err
}

// initChainWith starts the chain with the given consensus-level authority; a real genesis leaves it empty.
func initChainWith(a *app.App, appState []byte, auth *cmtproto.AuthorityParams) error {
	params := *simtestutil.DefaultConsensusParams
	params.Authority = auth
	_, err := a.InitChain(&abci.RequestInitChain{
		ChainId: "council-test", AppStateBytes: appState, ConsensusParams: &params, Time: time.Unix(0, 0).UTC(),
	})
	return err
}

func mutate[T any, PT interface {
	*T
	gogoproto.Message
}](t *testing.T, a *app.App, gs map[string]json.RawMessage, module string, fn func(PT)) {
	t.Helper()
	state := PT(new(T))
	require.NoError(t, a.AppCodec().UnmarshalJSON(gs[module], state))
	fn(state)
	bz, err := a.AppCodec().MarshalJSON(state)
	require.NoError(t, err)
	gs[module] = bz
}

func mutateCouncil(t *testing.T, a *app.App, gs map[string]json.RawMessage, fn func(*group.GenesisState)) {
	t.Helper()
	mutate(t, a, gs, group.ModuleName, fn)
}

// dropFromCouncil removes a seat from the council group in genesis.
func dropFromCouncil(t *testing.T, a *app.App, gs map[string]json.RawMessage, addr string) {
	t.Helper()
	mutateCouncil(t, a, gs, func(cg *group.GenesisState) {
		kept := cg.GroupMembers[:0]
		for _, m := range cg.GroupMembers {
			if m.GroupId == 1 && m.Member.Address == addr {
				continue
			}
			kept = append(kept, m)
		}
		cg.GroupMembers = kept
		n := 0
		for _, m := range kept {
			if m.GroupId == 1 {
				n++
			}
		}
		cg.Groups[0].TotalWeight = fmt.Sprint(n)
	})
}

func TestInitChain_RequiresCouncil(t *testing.T) {
	a := newTestApp(t)
	gs, _ := councilGenesis(t, a, 3)
	mutateCouncil(t, a, gs, func(cg *group.GenesisState) {
		cg.GroupPolicies = cg.GroupPolicies[1:]
	})
	require.ErrorContains(t, initChain(t, a, gs), "no council group policy")
}

func TestInitChain_AcceptsCouncilOfCorporations(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	require.NoError(t, initChain(t, a, gs))
	(&liveChain{app: a, now: time.Unix(0, 0).UTC()}).block(t)

	ctx := a.NewContext(true)
	members, err := a.PoaKeeper.CouncilMembers(ctx)
	require.NoError(t, err)
	require.Len(t, members, 3)
	for i, c := range corps {
		co, err := a.CoKeeper.ResolveCorporationByPolicyAddress(ctx, c.policy.String())
		require.NoError(t, err)
		require.EqualValues(t, i+1, co.Id)
		vs, err := a.VsKeeper.GetVerifiableService(ctx, co.VsId)
		require.NoError(t, err)
		require.Equal(t, co.Id, vs.CorporationId)
		require.Equal(t, fmt.Sprintf("did:example:corp%d", i), vs.Vid)
		info, err := a.GroupKeeper.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: c.policy.String()})
		require.NoError(t, err)
		require.Equal(t, c.policy.String(), info.Info.Admin)
	}
	v, err := a.StakingKeeper.GetValidator(ctx, sdk.ValAddress(corps[0].policy))
	require.NoError(t, err)
	require.True(t, v.IsBonded())
	require.True(t, v.Tokens.Equal(sdk.DefaultPowerReduction))
}

func TestInitChain_RequiresThreeCorporations(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	dropFromCouncil(t, a, gs, corps[2].policy.String())
	require.ErrorContains(t, initChain(t, a, gs), "at least 3")
}

func TestInitChain_RejectsMemberWithoutCorporation(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 4)
	dropFromCouncil(t, a, gs, corps[3].policy.String())
	mutate(t, a, gs, cotypes.ModuleName, func(co *cotypes.GenesisState) {
		co.Corporations = co.Corporations[:3]
		co.Corporations[2].PolicyAddress = corps[3].policy.String()
	})
	require.ErrorContains(t, initChain(t, a, gs), "is not a corporation")
}

func TestInitChain_RejectsCorporationWithoutPolicy(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	key := corps[2].member().String()
	mutateCouncil(t, a, gs, func(cg *group.GenesisState) {
		for _, m := range cg.GroupMembers {
			if m.GroupId == 1 && m.Member.Address == corps[2].policy.String() {
				m.Member.Address = key
			}
		}
	})
	mutate(t, a, gs, cotypes.ModuleName, func(co *cotypes.GenesisState) {
		co.Corporations[2].PolicyAddress = key
	})
	require.ErrorContains(t, initChain(t, a, gs), "has no group policy")
}

func TestInitChain_RejectsCouncilPolicyBelowTwoThirds(t *testing.T) {
	windows := &group.DecisionPolicyWindows{VotingPeriod: time.Hour}
	for _, policy := range []group.DecisionPolicy{
		&group.PercentageDecisionPolicy{Percentage: "0.5", Windows: windows},
		&group.ThresholdDecisionPolicy{Threshold: "1", Windows: windows},
	} {
		a := newTestApp(t)
		gs, _ := councilGenesis(t, a, 3)
		mutateCouncil(t, a, gs, func(cg *group.GenesisState) {
			require.NoError(t, cg.GroupPolicies[0].SetDecisionPolicy(policy))
		})
		require.ErrorIs(t, initChain(t, a, gs), poatypes.ErrCouncilIntegrity)
	}
}

func councilWindows(t *testing.T, a *app.App, gs map[string]json.RawMessage, voting, minExec time.Duration) {
	t.Helper()
	mutateCouncil(t, a, gs, func(cg *group.GenesisState) {
		i := slices.IndexFunc(cg.GroupPolicies, func(p *group.GroupPolicyInfo) bool { return p.Address == app.CouncilAuthority })
		require.NoError(t, cg.GroupPolicies[i].SetDecisionPolicy(&group.PercentageDecisionPolicy{
			Percentage: poatypes.CouncilPercentage, Windows: &group.DecisionPolicyWindows{VotingPeriod: voting, MinExecutionPeriod: minExec},
		}))
	})
}

// The bounds hold at a first genesis; an exported one keeps the windows its chain ran with.
func TestInitChain_CouncilWindowBounds(t *testing.T) {
	minExec := poatypes.MinCouncilMinExecutionPeriod
	for name, tc := range map[string]struct {
		voting, minExec time.Duration
		err             string
	}{
		"voting too short":        {time.Second, minExec, "council voting period 1s outside"},
		"voting too long":         {poatypes.MaxCouncilVotingPeriod + time.Second, minExec, "outside"},
		"execution too early":     {time.Hour, 0, "council min execution period 0s below"},
		"no time left to execute": {time.Hour, 365 * 24 * time.Hour, "leaves less than"},
		"shortest":                {poatypes.MinCouncilVotingPeriod, minExec, ""},
		"longest":                 {poatypes.MaxCouncilVotingPeriod, poatypes.MaxCouncilVotingPeriod + poatypes.GroupMaxExecutionPeriod - poatypes.MinCouncilExecutionWindow, ""},
	} {
		t.Run(name, func(t *testing.T) {
			a := newTestApp(t)
			gs, _ := councilGenesis(t, a, 3)
			councilWindows(t, a, gs, tc.voting, tc.minExec)
			err := initChain(t, a, gs)
			if tc.err == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, poatypes.ErrCouncilIntegrity)
			require.ErrorContains(t, err, tc.err)
		})
	}
}

// A corporation administers its own policy, so one that can never pass a proposal stays locked.
func TestInitChain_CorporationWindows(t *testing.T) {
	longest := time.Hour + poatypes.GroupMaxExecutionPeriod
	windows := func(voting, minExec time.Duration) *group.DecisionPolicyWindows {
		return &group.DecisionPolicyWindows{VotingPeriod: voting, MinExecutionPeriod: minExec}
	}
	for name, tc := range map[string]struct {
		policy group.DecisionPolicy
		err    string
	}{
		"negative voting period":               {&group.ThresholdDecisionPolicy{Threshold: "1", Windows: windows(-time.Hour, 0)}, "corporation 2: voting period -1h0m0s is not positive"},
		"negative voting period of percentage": {&group.PercentageDecisionPolicy{Percentage: "1", Windows: windows(-1, 0)}, "corporation 2: voting period -1ns is not positive"},
		"no time left to execute":              {&group.ThresholdDecisionPolicy{Threshold: "1", Windows: windows(time.Hour, longest+1)}, "corporation 2: min execution period 337h0m0.000000001s leaves no time to execute"},
		"shortest":                             {&group.ThresholdDecisionPolicy{Threshold: "1", Windows: windows(1, 0)}, ""},
		"longest execution":                    {&group.ThresholdDecisionPolicy{Threshold: "1", Windows: windows(time.Hour, longest)}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			a := newTestApp(t)
			gs, corps := councilGenesis(t, a, 3)
			mutateCouncil(t, a, gs, func(cg *group.GenesisState) {
				i := slices.IndexFunc(cg.GroupPolicies, func(p *group.GroupPolicyInfo) bool { return p.Address == corps[1].policy.String() })
				require.NoError(t, cg.GroupPolicies[i].SetDecisionPolicy(tc.policy))
			})
			err := initChain(t, a, gs)
			if tc.err == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, sdkerrors.ErrInvalidRequest)
			require.ErrorContains(t, err, tc.err)
		})
	}
}

func TestImportExport_KeepsCouncilWindowsOutsideTheBounds(t *testing.T) {
	c, _ := seatedChain(t)
	exported, err := c.app.ExportAppStateAndValidators(false, nil, nil)
	require.NoError(t, err)
	var gs map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(exported.AppState, &gs))
	councilWindows(t, c.app, gs, time.Second, 0)
	exported.AppState, err = json.Marshal(gs)
	require.NoError(t, err)
	require.NoError(t, importExport(t, exported))
}

func TestInitChain_RejectsDelegatedCouncilAuthority(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	key := corps[1].member().String()
	bz, err := json.Marshal(gs)
	require.NoError(t, err)
	require.ErrorContains(t, initChainWith(a, bz, &cmtproto.AuthorityParams{Authority: key}), "consensus authority")

	a = newTestApp(t)
	gs, _ = councilGenesis(t, a, 3)
	exp := time.Unix(3600, 0).UTC()
	auth, err := codectypes.NewAnyWithValue(authz.NewGenericAuthorization(sdk.MsgTypeURL(&poatypes.MsgAddValidator{})))
	require.NoError(t, err)
	mutate(t, a, gs, authz.ModuleName, func(g *authz.GenesisState) {
		g.Authorization = append(g.Authorization, authz.GrantAuthorization{Granter: app.CouncilAuthority, Grantee: key, Authorization: auth, Expiration: &exp})
	})
	require.ErrorContains(t, initChain(t, a, gs), "council account grants")

	a = newTestApp(t)
	gs, _ = councilGenesis(t, a, 3)
	mutate(t, a, gs, circuittypes.ModuleName, func(g *circuittypes.GenesisState) {
		g.AccountPermissions = append(g.AccountPermissions, &circuittypes.GenesisAccountPermissions{
			Address: key, Permissions: &circuittypes.Permissions{Level: circuittypes.Permissions_LEVEL_SUPER_ADMIN},
		})
	})
	require.ErrorContains(t, initChain(t, a, gs), "circuit breaker permission")

	a = newTestApp(t)
	gs, _ = councilGenesis(t, a, 3)
	bz, err = json.Marshal(gs)
	require.NoError(t, err)
	require.ErrorContains(t, initChainWith(a, bz, &cmtproto.AuthorityParams{Authority: strings.ToUpper(app.CouncilAuthority)}), "consensus authority")

	a = newTestApp(t)
	gs, _ = councilGenesis(t, a, 3)
	mutate(t, a, gs, circuittypes.ModuleName, func(g *circuittypes.GenesisState) {
		g.DisabledTypeUrls = append(g.DisabledTypeUrls, sdk.MsgTypeURL(&group.MsgVote{}))
	})
	require.ErrorContains(t, initChain(t, a, gs), "disables "+sdk.MsgTypeURL(&group.MsgVote{}))
}

func TestInitChain_RejectsCorporationAuthzGrant(t *testing.T) {
	exp := time.Unix(3600, 0).UTC()
	for name, auth := range map[string]authz.Authorization{
		"bank send":   authz.NewGenericAuthorization(sdk.MsgTypeURL(&banktypes.MsgSend{})),
		"vpr message": authz.NewGenericAuthorization(sdk.MsgTypeURL(&poatypes.MsgAddValidator{})),
		"send":        banktypes.NewSendAuthorization(sdk.NewCoins(sdk.NewInt64Coin(sdk.DefaultBondDenom, 1)), nil),
	} {
		a := newTestApp(t)
		gs, corps := councilGenesis(t, a, 3)
		any, err := codectypes.NewAnyWithValue(auth)
		require.NoError(t, err)
		grant := func(granter sdk.AccAddress) func(*authz.GenesisState) {
			return func(g *authz.GenesisState) {
				g.Authorization = append(g.Authorization, authz.GrantAuthorization{Granter: granter.String(), Grantee: corps[0].member().String(), Authorization: any, Expiration: &exp})
			}
		}
		mutate(t, a, gs, authz.ModuleName, grant(corps[1].policy))
		require.ErrorContains(t, initChain(t, a, gs), "corporation "+corps[1].policy.String()+" grants", name)

		a = newTestApp(t)
		gs, corps = councilGenesis(t, a, 3)
		mutate(t, a, gs, authz.ModuleName, grant(corps[1].member()))
		require.NoError(t, initChain(t, a, gs), name)
	}
}

func TestInitChain_RejectsValidatorOutsideCouncil(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 4)
	dropFromCouncil(t, a, gs, corps[0].policy.String())
	require.ErrorContains(t, initChain(t, a, gs), "not a council member")
}

func TestInitChain_RejectsOpenICAHost(t *testing.T) {
	for _, allow := range []string{"*", sdk.MsgTypeURL(&cotypes.MsgCreateCorporation{}), sdk.MsgTypeURL(&poatypes.MsgAddValidator{})} {
		a := newTestApp(t)
		gs, _ := councilGenesis(t, a, 3)
		mutate(t, a, gs, icatypes.ModuleName, func(ica *icagenesistypes.GenesisState) {
			ica.HostGenesisState.Params.AllowMessages = []string{allow}
		})
		require.ErrorContains(t, initChain(t, a, gs), "ica host allow_messages", allow)
	}
}

func TestInitChain_RejectsForeignPolicyAdmin(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	mutateCouncil(t, a, gs, func(cg *group.GenesisState) { cg.GroupPolicies[0].Admin = corps[0].policy.String() })
	require.ErrorContains(t, initChain(t, a, gs), "policy admin must be the policy")
}

func TestInitChain_RejectsUnbondingBelowEvidenceAge(t *testing.T) {
	a := newTestApp(t)
	gs, _ := councilGenesis(t, a, 3)
	mutate(t, a, gs, stakingtypes.ModuleName, func(s *stakingtypes.GenesisState) { s.Params.UnbondingTime = time.Minute })
	require.ErrorContains(t, initChain(t, a, gs), "below the evidence max_age_duration")

	params := *simtestutil.DefaultConsensusParams
	params.Authority = nil
	params.Evidence = &cmtproto.EvidenceParams{MaxAgeDuration: time.Minute, MaxAgeNumBlocks: poatypes.MinEvidenceMaxAgeNumBlocks - 1, MaxBytes: 10000}
	require.ErrorContains(t, initChainRequest(t, newTestApp(t), gs, abci.RequestInitChain{ConsensusParams: &params}), "max_age_num_blocks")
	params.Evidence.MaxAgeNumBlocks = poatypes.MinEvidenceMaxAgeNumBlocks
	require.NoError(t, initChainRequest(t, newTestApp(t), gs, abci.RequestInitChain{ConsensusParams: &params}))
}

func TestInitChain_RejectsSlashFraction(t *testing.T) {
	for _, set := range []func(*slashingtypes.Params){
		func(p *slashingtypes.Params) { p.SlashFractionDowntime = math.LegacyMustNewDecFromStr("0.0001") },
		func(p *slashingtypes.Params) { p.SlashFractionDoubleSign = math.LegacyMustNewDecFromStr("0.05") },
	} {
		a := newTestApp(t)
		gs, _ := councilGenesis(t, a, 3)
		mutate(t, a, gs, slashingtypes.ModuleName, func(s *slashingtypes.GenesisState) { set(&s.Params) })
		require.ErrorIs(t, initChain(t, a, gs), poatypes.ErrValidatorParams)
	}
}

// x/group stores a member address as written; the seat of the genesis validator is upper case here.
func TestInitChain_AcceptsSeatStoredInUppercase(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	mutateCouncil(t, a, gs, func(cg *group.GenesisState) {
		for _, m := range cg.GroupMembers {
			if m.GroupId == 1 && m.Member.Address == corps[0].policy.String() {
				m.Member.Address = strings.ToUpper(m.Member.Address)
			}
		}
	})
	require.NoError(t, initChain(t, a, gs))
	c := &liveChain{app: a, now: time.Unix(0, 0).UTC()}
	c.block(t)
	ctx := a.NewContext(true)
	member, err := a.PoaKeeper.IsCouncilMember(ctx, corps[0].policy.String())
	require.NoError(t, err)
	require.True(t, member)
	res, err := poakeeper.NewQueryServerImpl(a.PoaKeeper).Council(ctx, &poatypes.QueryCouncilRequest{})
	require.NoError(t, err)
	require.Contains(t, res.Members, corps[0].policy.String())
	require.Empty(t, res.ValidatorsWithoutSeat)
}

func TestInitChain_RejectsWeightedMember(t *testing.T) {
	a := newTestApp(t)
	gs, _ := councilGenesis(t, a, 3)
	mutateCouncil(t, a, gs, func(cg *group.GenesisState) { cg.GroupMembers[0].Member.Weight = "2"; cg.Groups[0].TotalWeight = "4" })
	require.ErrorContains(t, initChain(t, a, gs), "has weight 2")
}

func prebake(t *testing.T, cg *group.GenesisState, status group.ProposalStatus, msg sdk.Msg) {
	t.Helper()
	now := time.Unix(0, 0).UTC()
	p := &group.Proposal{
		Id: 1, GroupPolicyAddress: app.CouncilAuthority, Proposers: []string{cg.GroupMembers[0].Member.Address},
		SubmitTime: now, GroupVersion: 1, GroupPolicyVersion: 1, Status: status,
		VotingPeriodEnd: now.Add(time.Hour), ExecutorResult: group.PROPOSAL_EXECUTOR_RESULT_NOT_RUN, Title: "t", Summary: "s",
		FinalTallyResult: group.TallyResult{YesCount: "0", NoCount: "0", AbstainCount: "0", NoWithVetoCount: "0"},
	}
	require.NoError(t, p.SetMsgs([]sdk.Msg{msg}))
	cg.ProposalSeq = 1
	cg.Proposals = []*group.Proposal{p}
}

// Genesis proposals are fenced when they execute, against the state of that block.
func TestInitChain_PrebakedFencedProposalFailsAtExecution(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	mutateCouncil(t, a, gs, func(cg *group.GenesisState) {
		prebake(t, cg, group.PROPOSAL_STATUS_ACCEPTED, &stakingtypes.MsgDelegate{DelegatorAddress: app.CouncilAuthority, ValidatorAddress: "v", Amount: sdk.NewInt64Coin("stake", 1)})
	})
	require.NoError(t, initChain(t, a, gs))
	c := &liveChain{app: a, now: time.Unix(0, 0).UTC()}
	c.block(t)
	c.now = c.now.Add(poatypes.MinCouncilMinExecutionPeriod)
	res := c.block(t, c.signed(t, corps[0].key, &group.MsgExec{ProposalId: 1, Executor: corps[0].member().String()}))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	_, ok := lastProposal(t, res.TxResults[0])
	require.False(t, ok)
	require.Contains(t, res.TxResults[0].Log+fmt.Sprint(res.TxResults[0].Events), "not allowed under proof of authority")
}

func TestInitChain_PrebakedProposalsAreFencedByTheGroupRouter(t *testing.T) {
	council := func(msg sdk.Msg) func([]corp) (string, sdk.Msg) {
		return func([]corp) (string, sdk.Msg) { return app.CouncilAuthority, msg }
	}
	short := stakingtypes.DefaultParams()
	short.UnbondingTime = time.Second
	window := &group.MsgUpdateGroupPolicyDecisionPolicy{Admin: app.CouncilAuthority, GroupPolicyAddress: app.CouncilAuthority}
	require.NoError(t, window.SetDecisionPolicy(&group.PercentageDecisionPolicy{
		Percentage: poatypes.CouncilPercentage, Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Second},
	}))
	for _, tc := range []struct {
		name  string
		build func(corps []corp) (policy string, msg sdk.Msg)
		err   string
	}{
		{"unbonding_time below the evidence window", council(&stakingtypes.MsgUpdateParams{Authority: app.CouncilAuthority, Params: short}), "below the evidence max_age_duration"},
		{"slash fraction", council(&slashingtypes.MsgUpdateParams{Authority: app.CouncilAuthority, Params: slashingtypes.DefaultParams()}), "slash_fraction_downtime must be 0"},
		{"council voting period", council(window), "council voting period 1s outside"},
		{"corporation admin", func(corps []corp) (string, sdk.Msg) {
			return corps[1].policy.String(), &group.MsgUpdateGroupAdmin{Admin: corps[1].policy.String(), GroupId: 3, NewAdmin: corps[2].member().String()}
		}, "must stay its policy"},
		{"corporation policy admin", func(corps []corp) (string, sdk.Msg) {
			policy := corps[1].policy.String()
			return policy, &group.MsgUpdateGroupPolicyAdmin{Admin: policy, GroupPolicyAddress: policy, NewAdmin: corps[2].member().String()}
		}, "must stay its policy"},
		{"council vote through authz", func(corps []corp) (string, sdk.Msg) {
			vote, err := codectypes.NewAnyWithValue(&group.MsgVote{ProposalId: 2, Voter: corps[2].policy.String(), Option: group.VOTE_OPTION_YES})
			require.NoError(t, err)
			return corps[1].policy.String(), &authz.MsgExec{Grantee: corps[1].policy.String(), Msgs: []*codectypes.Any{vote}}
		}, "must be executed through a proposal of"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			gs, corps := councilGenesis(t, a, 3)
			policy, msg := tc.build(corps)
			mutateCouncil(t, a, gs, func(cg *group.GenesisState) {
				prebake(t, cg, group.PROPOSAL_STATUS_ACCEPTED, msg)
				// proposal 2 is what the wrapped vote names
				voted := *cg.Proposals[0]
				voted.Id, voted.Messages = 2, nil
				cg.Proposals[0].GroupPolicyAddress = policy
				cg.Proposals = append(cg.Proposals, &voted)
				cg.ProposalSeq = 2
			})
			require.NoError(t, initChain(t, a, gs))
			c := &liveChain{app: a, now: time.Unix(0, 0).UTC()}
			c.block(t)
			c.now = c.now.Add(poatypes.MinCouncilMinExecutionPeriod)
			res := c.block(t, c.signed(t, corps[0].key, &group.MsgExec{ProposalId: 1, Executor: corps[0].member().String()})).TxResults[0]
			require.Zero(t, res.Code, res.Log)
			var result, logs string
			for _, ev := range res.Events {
				if ev.Type == "cosmos.group.v1.EventExec" {
					result, logs = attr(ev, "result"), attr(ev, "logs")
				}
			}
			require.Equal(t, group.PROPOSAL_EXECUTOR_RESULT_FAILURE.String(), result)
			require.Contains(t, logs, tc.err)
		})
	}
}

func TestInitChain_KeepsHistoricalProposals(t *testing.T) {
	a := newTestApp(t)
	gs, _ := councilGenesis(t, a, 3)
	mutateCouncil(t, a, gs, func(cg *group.GenesisState) {
		prebake(t, cg, group.PROPOSAL_STATUS_REJECTED, &stakingtypes.MsgDelegate{DelegatorAddress: app.CouncilAuthority, ValidatorAddress: "v", Amount: sdk.NewInt64Coin("stake", 1)})
	})
	require.NoError(t, initChain(t, a, gs))
}

// GOV-1 seats a corporation through the AUTHZ-CHECK-5 index alone: a lapsed
// network framework acceptance stops the corporation's own acts, not its seat.
func TestInitChain_SeatIgnoresNetworkFrameworkAcceptance(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	at := time.Unix(0, 0).UTC()
	// an exported genesis, whose network framework may have moved on
	price := math.LegacyMustNewDecFromStr("0.25")
	mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.NetworkGasPriceNative, g.LastBlockTime = &price, &at })
	mutate(t, a, gs, gftypes.ModuleName, func(g *gftypes.GenesisState) {
		gfvID, gfdID := g.GfvCounter+1, g.GfdCounter+1
		g.Versions = append(g.Versions, gftypes.GovernanceFrameworkVersion{Id: gfvID, Created: at, Version: 2, ActiveSince: &at})
		g.Documents = append(g.Documents, gftypes.GovernanceFrameworkDocument{
			Id: gfdID, GfvId: gfvID, Created: at, Language: "en", Url: gftypes.DefaultNGFDocURL, DigestSri: gftypes.DefaultNGFDocDigestSRI,
		})
		g.GfvCounter, g.GfdCounter = gfvID, gfdID
		g.NetworkGovernance = gftypes.NetworkGovernance{NetworkGovernanceFrameworkVersions: []uint64{1, gfvID}, NgfAcceptanceDeadline: &at, VprId: "council-test"}
	})
	mutateCouncil(t, a, gs, func(cg *group.GenesisState) {
		prebake(t, cg, group.PROPOSAL_STATUS_SUBMITTED, &group.MsgUpdateGroupMembers{
			Admin: app.CouncilAuthority, GroupId: 1,
			MemberUpdates: []group.MemberRequest{{Address: corps[1].policy.String(), Weight: "1"}},
		})
	})
	require.NoError(t, initExport(t, a, gs))
	(&liveChain{app: a, height: 1, now: at}).block(t)

	ctx := a.NewContext(true).WithBlockTime(at.Add(time.Second))
	_, err := a.CoKeeper.ResolveCorporationByPolicyAddress(ctx, corps[1].policy.String())
	require.ErrorIs(t, err, gftypes.ErrGFNotAccepted)
}

func TestGenesisValidator_SignsBlocks(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	require.NoError(t, initChain(t, a, gs))
	c := &liveChain{app: a, now: time.Unix(0, 0).UTC()}
	c.block(t)

	consAddr := sdk.ConsAddress(corps[0].cons.PubKey().Address())
	c.height++
	c.now = c.now.Add(time.Second)
	_, err := a.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: c.height, Time: c.now,
		DecidedLastCommit: abci.CommitInfo{Votes: []abci.VoteInfo{{
			Validator: abci.Validator{Address: consAddr, Power: 1}, BlockIdFlag: cmtproto.BlockIDFlagCommit,
		}}},
	})
	require.NoError(t, err)
	_, err = a.Commit()
	require.NoError(t, err)
	info, err := a.SlashingKeeper.GetValidatorSigningInfo(a.NewContext(true), consAddr)
	require.NoError(t, err)
	require.Equal(t, consAddr.String(), info.Address)
}

func TestGenesisValidator_CountedPerBlock(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	require.NoError(t, initChain(t, a, gs))
	c := &liveChain{app: a, now: time.Unix(0, 0).UTC()}
	c.block(t)

	c.height++
	c.now = c.now.Add(time.Second)
	_, err := a.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: c.height, Time: c.now,
		DecidedLastCommit: abci.CommitInfo{Votes: []abci.VoteInfo{{
			Validator: abci.Validator{Address: corps[0].cons.PubKey().Address(), Power: 1}, BlockIdFlag: cmtproto.BlockIDFlagCommit,
		}}},
	})
	require.NoError(t, err)
	_, err = a.Commit()
	require.NoError(t, err)

	ctx := a.NewContext(true)
	got, err := a.DsKeeper.ValidatorBlocks.Get(ctx, sdk.ValAddress(corps[0].policy))
	require.NoError(t, err)
	require.Equal(t, dstypes.ValidatorBlocks{SignedBlocks: 1, MemberBlocks: 1}, got)
	n, err := a.DsKeeper.EpochBlocks.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, uint64(1), n)
}

func TestSeatAndUnseat_ThroughStaking(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	require.NoError(t, initChain(t, a, gs))
	_, err := a.FinalizeBlock(&abci.RequestFinalizeBlock{Height: 1, Time: time.Unix(1, 0).UTC()})
	require.NoError(t, err)
	_, err = a.Commit()
	require.NoError(t, err)

	ctx := a.NewUncachedContext(false, cmtproto.Header{Height: 2, Time: time.Unix(2, 0).UTC()})
	supply0 := a.BankKeeper.GetSupply(ctx, sdk.DefaultBondDenom)
	member := corps[1].policy
	pk, err := codectypes.NewAnyWithValue(ed25519.GenPrivKey().PubKey())
	require.NoError(t, err)
	srv := poakeeper.NewMsgServerImpl(a.PoaKeeper)

	_, err = srv.AddValidator(ctx, &poatypes.MsgAddValidator{Authority: app.CouncilAuthority, ValidatorAddress: member.String(), Description: poatypes.Description{Moniker: "m"}, Pubkey: pk})
	require.NoError(t, err)
	require.True(t, a.BankKeeper.GetBalance(ctx, member, sdk.DefaultBondDenom).IsZero())
	require.True(t, supply0.Equal(a.BankKeeper.GetSupply(ctx, sdk.DefaultBondDenom)))
	updates, err := a.StakingKeeper.EndBlocker(ctx)
	require.NoError(t, err)
	require.Len(t, updates, 1)
	require.EqualValues(t, 1, updates[0].Power)

	_, err = srv.RemoveValidator(ctx, &poatypes.MsgRemoveValidator{Authority: app.CouncilAuthority, ValidatorAddress: member.String()})
	require.NoError(t, err)
	updates, err = a.StakingKeeper.EndBlocker(ctx)
	require.NoError(t, err)
	require.Len(t, updates, 1)
	require.EqualValues(t, 0, updates[0].Power)
	require.True(t, supply0.Equal(a.BankKeeper.GetSupply(ctx, sdk.DefaultBondDenom)))

	v, err := a.StakingKeeper.GetValidator(ctx, sdk.ValAddress(member))
	require.NoError(t, err)
	require.True(t, v.IsUnbonding(), v.Status.String())
	ubd, err := a.StakingKeeper.GetUnbondingDelegation(ctx, member, sdk.ValAddress(member))
	require.NoError(t, err)
	require.True(t, ubd.Entries[0].Balance.Equal(sdk.DefaultPowerReduction))
}

func TestReseatAfterUnbonding_ReturnsBondAndRebondsKeptRecord(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	require.NoError(t, initChain(t, a, gs))
	(&liveChain{app: a, now: time.Unix(0, 0).UTC()}).block(t)

	member := corps[1].policy
	valAddr := sdk.ValAddress(member)
	pk, err := codectypes.NewAnyWithValue(ed25519.GenPrivKey().PubKey())
	require.NoError(t, err)
	srv := poakeeper.NewMsgServerImpl(a.PoaKeeper)
	block := func(height int64, at time.Time, fn func(ctx sdk.Context)) []abci.ValidatorUpdate {
		ctx := a.NewUncachedContext(false, cmtproto.Header{Height: height, Time: at})
		if fn != nil {
			fn(ctx)
		}
		updates, err := a.StakingKeeper.EndBlocker(ctx)
		require.NoError(t, err)
		return updates
	}
	seat := func(ctx sdk.Context) {
		_, err := srv.AddValidator(ctx, &poatypes.MsgAddValidator{Authority: app.CouncilAuthority, ValidatorAddress: member.String(), Description: poatypes.Description{Moniker: "m"}, Pubkey: pk})
		require.NoError(t, err)
	}
	unseat := func(ctx sdk.Context) {
		_, err := srv.RemoveValidator(ctx, &poatypes.MsgRemoveValidator{Authority: app.CouncilAuthority, ValidatorAddress: member.String()})
		require.NoError(t, err)
	}
	t0 := time.Unix(100, 0).UTC()
	unbonding, err := a.StakingKeeper.UnbondingTime(a.NewUncachedContext(false, cmtproto.Header{Height: 2, Time: t0}))
	require.NoError(t, err)

	block(2, t0, seat)
	block(3, t0.Add(time.Second), unseat)
	block(4, t0.Add(unbonding+2*time.Second), nil) // matures: bond back with the corporation, record kept for evidence
	ctx := a.NewUncachedContext(false, cmtproto.Header{Height: 5})
	v, err := a.StakingKeeper.GetValidator(ctx, valAddr)
	require.NoError(t, err)
	require.True(t, v.IsUnbonding())
	require.True(t, a.BankKeeper.GetBalance(ctx, member, sdk.DefaultBondDenom).Amount.Equal(sdk.DefaultPowerReduction))

	updates := block(5, t0.Add(unbonding+3*time.Second), seat)
	require.Len(t, updates, 1)
	updates = block(6, t0.Add(unbonding+4*time.Second), unseat)
	require.Len(t, updates, 1)
	require.EqualValues(t, 0, updates[0].Power)
	v, err = a.StakingKeeper.GetValidator(a.NewUncachedContext(false, cmtproto.Header{Height: 7}), valAddr)
	require.NoError(t, err, "record deleted while CometBFT still holds the validator")
	require.True(t, v.IsUnbonding())
}

func TestAddValidator_NeedsOperatorBond(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	mutate(t, a, gs, banktypes.ModuleName, func(b *banktypes.GenesisState) {
		for i, bal := range b.Balances {
			if bal.Address == corps[1].policy.String() {
				b.Balances = append(b.Balances[:i], b.Balances[i+1:]...)
				break
			}
		}
	})
	require.NoError(t, initChain(t, a, gs))
	(&liveChain{app: a, now: time.Unix(0, 0).UTC()}).block(t)
	ctx := a.NewUncachedContext(false, cmtproto.Header{Height: 2, Time: time.Unix(2, 0).UTC()})
	supply0 := a.BankKeeper.GetSupply(ctx, sdk.DefaultBondDenom)
	pk, err := codectypes.NewAnyWithValue(ed25519.GenPrivKey().PubKey())
	require.NoError(t, err)
	_, err = poakeeper.NewMsgServerImpl(a.PoaKeeper).AddValidator(ctx, &poatypes.MsgAddValidator{
		Authority: app.CouncilAuthority, ValidatorAddress: corps[1].policy.String(), Description: poatypes.Description{Moniker: "m"}, Pubkey: pk,
	})
	require.ErrorContains(t, err, "insufficient funds")
	require.True(t, supply0.Equal(a.BankKeeper.GetSupply(ctx, sdk.DefaultBondDenom)))
}

func TestAuthorities_AreTheCouncil(t *testing.T) {
	a := newTestApp(t)
	council := sdk.MustAccAddressFromBech32(app.CouncilAuthority)
	require.Equal(t, council.Bytes(), a.XrKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.PoaKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.StakingKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.SlashingKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.BankKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.AccountKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.CrisisKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.ConsensusParamsKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.IBCKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.TransferKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.ICAHostKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.ICAControllerKeeper.GetAuthority())
	upgrade, err := a.UpgradeKeeper.Authority(a.NewContext(true), &upgradetypes.QueryAuthorityRequest{})
	require.NoError(t, err)
	require.Equal(t, app.CouncilAuthority, upgrade.Address)
	require.Equal(t, council.Bytes(), a.CircuitBreakerKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.ProtocolPoolKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.CoKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.CredentialschemaKeeper.GetAuthority())
	require.Equal(t, council.Bytes(), a.DeKeeper.GetAuthority())
	require.Equal(t, council.Bytes(), a.DiKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.EcosystemKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.GfKeeper.GetAuthority())
	require.Equal(t, council.Bytes(), a.AcKeeper.GetAuthority())
	require.Equal(t, app.CouncilAuthority, a.TrustdepositKeeper.GetAuthority())
	require.Equal(t, council.Bytes(), a.VsKeeper.GetAuthority())
	require.Equal(t, council.Bytes(), a.DsKeeper.GetAuthority())
}

func TestModuleAccounts_OnlyTransferMints(t *testing.T) {
	for name, perms := range app.GetMaccPerms() {
		for _, p := range perms {
			if p == authtypes.Minter {
				require.Equal(t, "transfer", name)
			}
		}
	}
	_, mint := app.GetMaccPerms()["mint"]
	require.False(t, mint)
	_, distr := app.GetMaccPerms()["distribution"]
	require.False(t, distr)
}

// NET-FEE-2: the required fee, not the declared one, goes whole to the distribution pool; nothing is minted.
func TestSupply_StaysFixedAndFeesGoToThePool(t *testing.T) {
	c, corps := seatedChain(t)
	ctx := c.app.NewContext(true)
	supply0 := c.app.BankKeeper.GetSupply(ctx, tdtypes.BondDenom)
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	collector := authtypes.NewModuleAddress(authtypes.FeeCollectorName)
	pool0 := c.app.BankKeeper.GetBalance(ctx, pool, tdtypes.BondDenom)
	payer0 := c.app.BankKeeper.GetBalance(ctx, corps[0].member(), tdtypes.BondDenom)

	send := banktypes.NewMsgSend(corps[0].member(), corps[1].member(), sdk.NewCoins(sdk.NewInt64Coin(sdk.DefaultBondDenom, 1)))
	res := c.block(t, c.signedWithFee(t, corps[0].key, txFee.MulInt(math.NewInt(3)), send))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	for i := 0; i < 5; i++ {
		c.block(t)
	}

	ctx = c.app.NewContext(true)
	require.True(t, supply0.Equal(c.app.BankKeeper.GetSupply(ctx, tdtypes.BondDenom)))
	require.Equal(t, pool0.Add(txFee[0]), c.app.BankKeeper.GetBalance(ctx, pool, tdtypes.BondDenom))
	require.Equal(t, payer0.Sub(txFee[0]), c.app.BankKeeper.GetBalance(ctx, corps[0].member(), tdtypes.BondDenom))
	require.True(t, c.app.BankKeeper.GetBalance(ctx, collector, tdtypes.BondDenom).IsZero())
}

// liveChain drives the app block by block with signed transactions.
type liveChain struct {
	app    *app.App
	height int64
	now    time.Time
}

func (c *liveChain) block(t *testing.T, txs ...[]byte) *abci.ResponseFinalizeBlock {
	t.Helper()
	c.height++
	c.now = c.now.Add(time.Second)
	res, err := c.app.FinalizeBlock(&abci.RequestFinalizeBlock{Height: c.height, Time: c.now, Txs: txs})
	require.NoError(t, err)
	_, err = c.app.Commit()
	require.NoError(t, err)
	return res
}

// txFee is the required fee of a txGas tx at the 0.25 uvna gas price of the test genesis.
const txGas = 2_000_000

var txFee = sdk.NewCoins(sdk.NewInt64Coin(tdtypes.BondDenom, txGas/4))

func (c *liveChain) signed(t *testing.T, priv cryptotypes.PrivKey, msgs ...sdk.Msg) []byte {
	t.Helper()
	return c.signedWithFee(t, priv, txFee, msgs...)
}

func (c *liveChain) signedWithFee(t *testing.T, priv cryptotypes.PrivKey, fee sdk.Coins, msgs ...sdk.Msg) []byte {
	t.Helper()
	acc := c.app.AccountKeeper.GetAccount(c.app.NewContext(true), sdk.AccAddress(priv.PubKey().Address()))
	require.NotNil(t, acc)
	tx, err := simtestutil.GenSignedMockTx(rand.New(rand.NewSource(1)), c.app.TxConfig(), msgs, fee, txGas, "council-test",
		[]uint64{acc.GetAccountNumber()}, []uint64{acc.GetSequence()}, priv)
	require.NoError(t, err)
	bz, err := c.app.TxConfig().TxEncoder()(tx)
	require.NoError(t, err)
	return bz
}

// asCorp has a corporation execute msgs through its own threshold-1 group.
func (c *liveChain) asCorp(t *testing.T, co corp, msgs ...sdk.Msg) []byte {
	t.Helper()
	p := &group.MsgSubmitProposal{GroupPolicyAddress: co.policy.String(), Proposers: []string{co.member().String()}, Title: "t", Summary: "s", Exec: group.Exec_EXEC_TRY}
	require.NoError(t, p.SetMsgs(msgs))
	return c.signed(t, co.key, p)
}

func attr(ev abci.Event, key string) string {
	for _, a := range ev.Attributes {
		if a.Key == key {
			return strings.Trim(a.Value, "\"")
		}
	}
	return ""
}

// lastProposal returns the last proposal id submitted in a tx and whether every group execution in it succeeded.
func lastProposal(t *testing.T, res *abci.ExecTxResult) (uint64, bool) {
	t.Helper()
	var id uint64
	ok := true
	for _, ev := range res.Events {
		switch ev.Type {
		case "cosmos.group.v1.EventSubmitProposal":
			_, err := fmt.Sscan(attr(ev, "proposal_id"), &id)
			require.NoError(t, err)
		case "cosmos.group.v1.EventExec":
			if attr(ev, "result") != group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String() {
				ok = false
			}
		}
	}
	return id, ok
}

// councilVote submits msgs to the council from corps[0] and has the given corporations vote yes; returns the exec result.
func (c *liveChain) councilVote(t *testing.T, corps []corp, voters []int, msgs ...sdk.Msg) *abci.ExecTxResult {
	t.Helper()
	submit := &group.MsgSubmitProposal{GroupPolicyAddress: app.CouncilAuthority, Proposers: []string{corps[0].policy.String()}, Title: "t", Summary: "s"}
	require.NoError(t, submit.SetMsgs(msgs))
	res := c.block(t, c.asCorp(t, corps[0], submit))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	id, ok := lastProposal(t, res.TxResults[0])
	require.True(t, ok)

	var votes [][]byte
	for _, i := range voters {
		votes = append(votes, c.asCorp(t, corps[i], &group.MsgVote{ProposalId: id, Voter: corps[i].policy.String(), Option: group.VOTE_OPTION_YES}))
	}
	res = c.block(t, votes...)
	for _, r := range res.TxResults {
		require.Zero(t, r.Code, r.Log)
		_, ok := lastProposal(t, r)
		require.True(t, ok)
	}
	c.now = c.now.Add(poatypes.MinCouncilMinExecutionPeriod)
	res = c.block(t, c.signed(t, corps[0].key, &group.MsgExec{ProposalId: id, Executor: corps[0].member().String()}))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	return res.TxResults[0]
}

// seatedChain starts a chain with a council of three corporations and one genesis validator.
func seatedChain(t *testing.T) (*liveChain, []corp) {
	t.Helper()
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	require.NoError(t, initChain(t, a, gs))
	c := &liveChain{app: a, now: time.Unix(0, 0).UTC()}
	c.block(t)
	return c, corps
}

func TestAnte_RejectsDelegationTx(t *testing.T) {
	c, corps := seatedChain(t)
	valoper := sdk.ValAddress(corps[0].policy).String()
	delegate := &stakingtypes.MsgDelegate{DelegatorAddress: corps[1].member().String(), ValidatorAddress: valoper, Amount: sdk.NewInt64Coin(sdk.DefaultBondDenom, 1)}

	res := c.block(t, c.signed(t, corps[1].key, delegate))
	require.Equal(t, poatypes.ErrMsgNotAllowed.ABCICode(), res.TxResults[0].Code, res.TxResults[0].Log)
	require.Equal(t, poatypes.ModuleName, res.TxResults[0].Codespace)

	proposal := &group.MsgSubmitProposal{GroupPolicyAddress: app.CouncilAuthority, Proposers: []string{corps[1].policy.String()}, Title: "t", Summary: "s"}
	require.NoError(t, proposal.SetMsgs([]sdk.Msg{delegate}))
	res = c.block(t, c.asCorp(t, corps[1], proposal))
	require.Equal(t, poatypes.ErrMsgNotAllowed.ABCICode(), res.TxResults[0].Code, res.TxResults[0].Log)
	require.Equal(t, poatypes.ModuleName, res.TxResults[0].Codespace)

	send := banktypes.NewMsgSend(corps[1].member(), corps[0].member(), sdk.NewCoins(sdk.NewInt64Coin(sdk.DefaultBondDenom, 1)))
	res = c.block(t, c.signed(t, corps[1].key, send))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
}

func TestAnte_RefusesCouncilLeave(t *testing.T) {
	c, corps := seatedChain(t)
	res := c.block(t, c.asCorp(t, corps[2], &group.MsgLeaveGroup{Address: corps[2].policy.String(), GroupId: 1}))
	require.Equal(t, poatypes.ErrCouncilIntegrity.ABCICode(), res.TxResults[0].Code, res.TxResults[0].Log)
}

func TestProposal_CorporationsSeatValidator(t *testing.T) {
	c, corps := seatedChain(t)
	supply0 := c.app.BankKeeper.GetSupply(c.app.NewContext(true), sdk.DefaultBondDenom)
	consPk, err := codectypes.NewAnyWithValue(ed25519.GenPrivKey().PubKey())
	require.NoError(t, err)

	exec := c.councilVote(t, corps, []int{0, 1}, &poatypes.MsgAddValidator{
		Authority: app.CouncilAuthority, ValidatorAddress: corps[1].policy.String(), Description: poatypes.Description{Moniker: "m1"}, Pubkey: consPk,
	})
	_, ok := lastProposal(t, exec)
	require.True(t, ok)

	ctx := c.app.NewContext(true)
	v, err := c.app.StakingKeeper.GetValidator(ctx, sdk.ValAddress(corps[1].policy))
	require.NoError(t, err)
	require.True(t, v.IsBonded())
	require.True(t, v.Tokens.Equal(sdk.DefaultPowerReduction))
	require.True(t, supply0.Equal(c.app.BankKeeper.GetSupply(ctx, sdk.DefaultBondDenom)))
}

func TestProposal_CouncilAdmitsOnlyCorporations(t *testing.T) {
	c, corps := seatedChain(t)
	key := corps[1].member().String()
	submit := &group.MsgSubmitProposal{GroupPolicyAddress: app.CouncilAuthority, Proposers: []string{corps[0].policy.String()}, Title: "t", Summary: "s"}
	require.NoError(t, submit.SetMsgs([]sdk.Msg{&group.MsgUpdateGroupMembers{
		Admin: app.CouncilAuthority, GroupId: 1, MemberUpdates: []group.MemberRequest{{Address: key, Weight: "1"}},
	}}))
	res := c.block(t, c.asCorp(t, corps[0], submit))
	require.Equal(t, poatypes.ErrNotACorporation.ABCICode(), res.TxResults[0].Code, res.TxResults[0].Log)
}

func TestProposal_CouncilAdmitsCorporation(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 4)
	dropFromCouncil(t, a, gs, corps[3].policy.String())
	require.NoError(t, initChain(t, a, gs))
	c := &liveChain{app: a, now: time.Unix(0, 0).UTC()}
	c.block(t)

	exec := c.councilVote(t, corps, []int{0, 1}, &group.MsgUpdateGroupMembers{
		Admin: app.CouncilAuthority, GroupId: 1, MemberUpdates: []group.MemberRequest{{Address: corps[3].policy.String(), Weight: "1"}},
	})
	_, ok := lastProposal(t, exec)
	require.True(t, ok)
	member, err := a.PoaKeeper.IsCouncilMember(a.NewContext(true), corps[3].policy.String())
	require.NoError(t, err)
	require.True(t, member)
}

func TestProposal_CouncilAuthorityIsNotDelegable(t *testing.T) {
	c, corps := seatedChain(t)
	exp := c.now.Add(time.Hour)
	grant, err := authz.NewMsgGrant(sdk.MustAccAddressFromBech32(app.CouncilAuthority), corps[1].member(),
		authz.NewGenericAuthorization(sdk.MsgTypeURL(&poatypes.MsgAddValidator{})), &exp)
	require.NoError(t, err)
	cp := simtestutil.DefaultConsensusParams
	consensus := &consensustypes.MsgUpdateParams{
		Authority: app.CouncilAuthority, Block: cp.Block, Evidence: cp.Evidence, Validator: cp.Validator,
		Auth: &cmtproto.AuthorityParams{Authority: corps[1].member().String()},
	}
	circuit := &circuittypes.MsgAuthorizeCircuitBreaker{
		Granter: app.CouncilAuthority, Grantee: corps[1].member().String(), Permissions: &circuittypes.Permissions{Level: circuittypes.Permissions_LEVEL_SUPER_ADMIN},
	}
	upper := &consensustypes.MsgUpdateParams{
		Authority: app.CouncilAuthority, Block: cp.Block, Evidence: cp.Evidence, Validator: cp.Validator,
		Auth: &cmtproto.AuthorityParams{Authority: strings.ToUpper(app.CouncilAuthority)},
	}
	trip := &circuittypes.MsgTripCircuitBreaker{Authority: app.CouncilAuthority, MsgTypeUrls: []string{sdk.MsgTypeURL(&group.MsgExec{})}}
	for _, msg := range []sdk.Msg{grant, consensus, circuit, upper, trip} {
		submit := &group.MsgSubmitProposal{GroupPolicyAddress: app.CouncilAuthority, Proposers: []string{corps[0].policy.String()}, Title: "t", Summary: "s"}
		require.NoError(t, submit.SetMsgs([]sdk.Msg{msg}))
		res := c.block(t, c.asCorp(t, corps[0], submit))
		require.Equal(t, poatypes.ErrCouncilIntegrity.ABCICode(), res.TxResults[0].Code, res.TxResults[0].Log)
		require.Equal(t, poatypes.ModuleName, res.TxResults[0].Codespace)
	}
}

func TestProposal_ICAHostStaysFenced(t *testing.T) {
	c, corps := seatedChain(t)
	host := func(allow ...string) *icahosttypes.MsgUpdateParams {
		return &icahosttypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: icahosttypes.Params{HostEnabled: true, AllowMessages: allow}}
	}
	for _, allow := range []string{"*", sdk.MsgTypeURL(&stakingtypes.MsgCreateValidator{}), sdk.MsgTypeURL(&cotypes.MsgCreateCorporation{}), sdk.MsgTypeURL(&vstypes.MsgRotateVerifiableIdentifier{})} {
		submit := &group.MsgSubmitProposal{GroupPolicyAddress: app.CouncilAuthority, Proposers: []string{corps[0].policy.String()}, Title: "t", Summary: "s"}
		require.NoError(t, submit.SetMsgs([]sdk.Msg{host(allow)}))
		res := c.block(t, c.asCorp(t, corps[0], submit))
		require.Equal(t, poatypes.ErrICAHostAllowList.ABCICode(), res.TxResults[0].Code, res.TxResults[0].Log)
	}
	multiSend := sdk.MsgTypeURL(&banktypes.MsgMultiSend{})
	exec := c.councilVote(t, corps, []int{0, 1}, host(sdk.MsgTypeURL(&banktypes.MsgSend{}), multiSend))
	_, ok := lastProposal(t, exec)
	require.True(t, ok)
	require.Contains(t, c.app.ICAHostKeeper.GetParams(c.app.NewContext(true)).AllowMessages, multiSend)
}

// councilProposal builds a council proposal filed by proposer.
func councilProposal(t *testing.T, proposer corp, msgs ...sdk.Msg) *group.MsgSubmitProposal {
	t.Helper()
	p := &group.MsgSubmitProposal{GroupPolicyAddress: app.CouncilAuthority, Proposers: []string{proposer.policy.String()}, Title: "t", Summary: "s"}
	require.NoError(t, p.SetMsgs(msgs))
	return p
}

// voteAndExec has the given corporations vote yes on a council proposal, executes it and reports success.
func (c *liveChain) voteAndExec(t *testing.T, corps []corp, voters []int, id uint64) bool {
	t.Helper()
	var votes [][]byte
	for _, i := range voters {
		votes = append(votes, c.asCorp(t, corps[i], &group.MsgVote{ProposalId: id, Voter: corps[i].policy.String(), Option: group.VOTE_OPTION_YES}))
	}
	c.block(t, votes...)
	c.now = c.now.Add(poatypes.MinCouncilMinExecutionPeriod)
	res := c.block(t, c.signed(t, corps[0].key, &group.MsgExec{ProposalId: id, Executor: corps[0].member().String()}))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	_, ok := lastProposal(t, res.TxResults[0])
	return ok
}

// seatState reports whether the seat is a council member and whether it runs a validator holding tokens.
func seatState(t *testing.T, c *liveChain, seat corp) (member, validating bool) {
	t.Helper()
	ctx := c.app.NewContext(true)
	member, err := c.app.PoaKeeper.IsCouncilMember(ctx, seat.policy.String())
	require.NoError(t, err)
	v, err := c.app.StakingKeeper.GetValidator(ctx, sdk.ValAddress(seat.policy))
	return member, err == nil && v.Tokens.IsPositive()
}

func requireExportImports(t *testing.T, c *liveChain) {
	t.Helper()
	exported, err := c.app.ExportAppStateAndValidators(false, nil, nil)
	require.NoError(t, err)
	require.NoError(t, importExport(t, exported))
}

// seatAndCheck asserts that the seat still runs its validator and that an export imports.
func seatAndCheck(t *testing.T, c *liveChain, seat corp) {
	t.Helper()
	member, validating := seatState(t, c, seat)
	require.True(t, member)
	require.True(t, validating)
	requireExportImports(t, c)
}

func dropSeat(seat corp) *group.MsgUpdateGroupMembers {
	return &group.MsgUpdateGroupMembers{Admin: app.CouncilAuthority, GroupId: 1, MemberUpdates: []group.MemberRequest{{Address: seat.policy.String(), Weight: "0"}}}
}

func addValidatorMsg(t *testing.T, seat corp) *poatypes.MsgAddValidator {
	t.Helper()
	pk, err := codectypes.NewAnyWithValue(ed25519.GenPrivKey().PubKey())
	require.NoError(t, err)
	return &poatypes.MsgAddValidator{Authority: app.CouncilAuthority, ValidatorAddress: seat.policy.String(), Description: poatypes.Description{Moniker: "x"}, Pubkey: pk}
}

func fourSeatChain(t *testing.T) (*liveChain, []corp) {
	t.Helper()
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 4)
	require.NoError(t, initChain(t, a, gs))
	c := &liveChain{app: a, now: time.Unix(0, 0).UTC()}
	c.block(t)
	return c, corps
}

// A seat drop filed before its seat got a validator fails when it executes.
func TestProposal_SeatDropFailsOnceItsSeatValidates(t *testing.T) {
	c, corps := fourSeatChain(t)
	res := c.block(t, c.asCorp(t, corps[0], councilProposal(t, corps[0], dropSeat(corps[2]))))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	dropID, _ := lastProposal(t, res.TxResults[0])

	_, ok := lastProposal(t, c.councilVote(t, corps, []int{0, 1, 3}, addValidatorMsg(t, corps[2])))
	require.True(t, ok)
	require.False(t, c.voteAndExec(t, corps, []int{0, 1, 3}, dropID))
	seatAndCheck(t, c, corps[2])
}

// A corporation proposal holding the council seat drop fails when it executes after the seat got a validator.
func TestProposal_NestedSeatDropAfterItsSeatValidates(t *testing.T) {
	c, corps := fourSeatChain(t)
	pc := &group.MsgSubmitProposal{GroupPolicyAddress: corps[0].policy.String(), Proposers: []string{corps[0].member().String()}, Title: "t", Summary: "s"}
	require.NoError(t, pc.SetMsgs([]sdk.Msg{councilProposal(t, corps[0], dropSeat(corps[2]))}))
	res := c.block(t, c.signed(t, corps[0].key, pc))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	pcID, _ := lastProposal(t, res.TxResults[0])

	_, ok := lastProposal(t, c.councilVote(t, corps, []int{0, 1, 3}, addValidatorMsg(t, corps[2])))
	require.True(t, ok)
	res = c.block(t, c.signed(t, corps[0].key, &group.MsgVote{ProposalId: pcID, Voter: corps[0].member().String(), Option: group.VOTE_OPTION_YES, Exec: group.Exec_EXEC_TRY}))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	_, ok = lastProposal(t, res.TxResults[0])
	require.False(t, ok)
	seatAndCheck(t, c, corps[2])
}

// The ante checks a whole tx before it runs; the drop filed after the seat validates in the same tx still fails.
func TestProposal_SeatDropInTheTxThatSeatsItsValidator(t *testing.T) {
	c, corps := fourSeatChain(t)
	res := c.block(t, c.asCorp(t, corps[0], councilProposal(t, corps[0], addValidatorMsg(t, corps[2]))))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	addID, _ := lastProposal(t, res.TxResults[0])
	var votes [][]byte
	for _, i := range []int{0, 1, 3} {
		votes = append(votes, c.asCorp(t, corps[i], &group.MsgVote{ProposalId: addID, Voter: corps[i].policy.String(), Option: group.VOTE_OPTION_YES}))
	}
	c.block(t, votes...)

	corpSubmit := &group.MsgSubmitProposal{GroupPolicyAddress: corps[0].policy.String(), Proposers: []string{corps[0].member().String()}, Title: "t", Summary: "s", Exec: group.Exec_EXEC_TRY}
	require.NoError(t, corpSubmit.SetMsgs([]sdk.Msg{councilProposal(t, corps[0], dropSeat(corps[2]))}))
	c.now = c.now.Add(poatypes.MinCouncilMinExecutionPeriod)
	res = c.block(t, c.signed(t, corps[0].key, &group.MsgExec{ProposalId: addID, Executor: corps[0].member().String()}, corpSubmit))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	results := map[string]int{}
	for _, ev := range res.TxResults[0].Events {
		if ev.Type == "cosmos.group.v1.EventExec" {
			results[attr(ev, "result")]++
		}
	}
	require.Equal(t, map[string]int{group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String(): 1, group.PROPOSAL_EXECUTOR_RESULT_FAILURE.String(): 1}, results)
	seatAndCheck(t, c, corps[2])
}

// The council's authz exec is fenced like its direct messages, and carries no VPR message.
func TestProposal_CouncilAuthzExecIsFenced(t *testing.T) {
	c, corps := fourSeatChain(t)
	council := sdk.MustAccAddressFromBech32(app.CouncilAuthority)
	_, ok := lastProposal(t, c.councilVote(t, corps, []int{0, 1, 3}, addValidatorMsg(t, corps[2])))
	require.True(t, ok)
	c.block(t)

	exec := authz.NewMsgExec(council, []sdk.Msg{dropSeat(corps[2])})
	res := c.block(t, c.asCorp(t, corps[0], councilProposal(t, corps[0], &exec)))
	requireRefused(t, res.TxResults[0], poatypes.ErrCouncilIntegrity)
	seatAndCheck(t, c, corps[2])

	carried := authz.NewMsgExec(council, []sdk.Msg{addValidatorMsg(t, corps[3])})
	res = c.block(t, c.asCorp(t, corps[0], councilProposal(t, corps[0], &carried)))
	requireRefused(t, res.TxResults[0], poatypes.ErrVPRMsgThroughAuthz)
}

func TestProposal_SeatAndDropInOneProposalFailInEitherOrder(t *testing.T) {
	for name, order := range map[string]func(corp) []sdk.Msg{
		"seat then drop": func(s corp) []sdk.Msg { return []sdk.Msg{addValidatorMsg(t, s), dropSeat(s)} },
		"drop then seat": func(s corp) []sdk.Msg { return []sdk.Msg{dropSeat(s), addValidatorMsg(t, s)} },
	} {
		c, corps := fourSeatChain(t)
		_, ok := lastProposal(t, c.councilVote(t, corps, []int{0, 1, 3}, order(corps[2])...))
		require.False(t, ok, name)
		member, validating := seatState(t, c, corps[2])
		require.True(t, member, name)
		require.False(t, validating, name)
		requireExportImports(t, c)
	}
}

// A corporation's proposal that executes the council's drop runs it through the fenced router as well.
func TestProposal_CorporationExecutesCouncilDropAfterSeatValidates(t *testing.T) {
	c, corps := fourSeatChain(t)
	res := c.block(t, c.asCorp(t, corps[0], councilProposal(t, corps[0], dropSeat(corps[2]))))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	dropID, _ := lastProposal(t, res.TxResults[0])
	var votes [][]byte
	for _, i := range []int{0, 1, 3} {
		votes = append(votes, c.asCorp(t, corps[i], &group.MsgVote{ProposalId: dropID, Voter: corps[i].policy.String(), Option: group.VOTE_OPTION_YES}))
	}
	c.block(t, votes...)
	_, ok := lastProposal(t, c.councilVote(t, corps, []int{0, 1, 3}, addValidatorMsg(t, corps[2])))
	require.True(t, ok)

	res = c.block(t, c.asCorp(t, corps[1], &group.MsgExec{ProposalId: dropID, Executor: corps[1].policy.String()}))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	seatAndCheck(t, c, corps[2])
}

// The fenced router lets ordinary corporation and council executions through.
func TestProposal_FencedRouterKeepsOrdinaryExecutions(t *testing.T) {
	c, corps := fourSeatChain(t)
	info, err := c.app.GroupKeeper.GroupPolicyInfo(c.app.NewContext(true), &group.QueryGroupPolicyInfoRequest{Address: corps[1].policy.String()})
	require.NoError(t, err)
	dp := &group.MsgUpdateGroupPolicyDecisionPolicy{Admin: corps[1].policy.String(), GroupPolicyAddress: corps[1].policy.String()}
	require.NoError(t, dp.SetDecisionPolicy(group.NewThresholdDecisionPolicy("1", 2*time.Hour, 0)))
	for _, m := range []sdk.Msg{
		banktypes.NewMsgSend(corps[1].policy, corps[2].policy, sdk.NewCoins(sdk.NewInt64Coin(sdk.DefaultBondDenom, 1))),
		&group.MsgUpdateGroupMembers{Admin: corps[1].policy.String(), GroupId: info.Info.GroupId, MemberUpdates: []group.MemberRequest{{Address: sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address()).String(), Weight: "1"}}},
		dp,
	} {
		res := c.block(t, c.asCorp(t, corps[1], m))
		require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
		_, ok := lastProposal(t, res.TxResults[0])
		require.True(t, ok, sdk.MsgTypeURL(m))
	}

	seat := corps[2]
	cp := simtestutil.DefaultConsensusParams
	send := sdk.MsgTypeURL(&banktypes.MsgSend{})
	for _, msgs := range [][]sdk.Msg{
		{addValidatorMsg(t, seat)},
		{&circuittypes.MsgTripCircuitBreaker{Authority: app.CouncilAuthority, MsgTypeUrls: []string{send}}},
		{&circuittypes.MsgResetCircuitBreaker{Authority: app.CouncilAuthority, MsgTypeUrls: []string{send}}},
		{&icahosttypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: icahosttypes.Params{HostEnabled: true, AllowMessages: []string{send}}}},
		{&consensustypes.MsgUpdateParams{Authority: app.CouncilAuthority, Block: cp.Block, Evidence: cp.Evidence, Validator: cp.Validator, Auth: &cmtproto.AuthorityParams{Authority: app.CouncilAuthority}}},
		{&poatypes.MsgRemoveValidator{Authority: app.CouncilAuthority, ValidatorAddress: seat.policy.String()}, dropSeat(seat)},
	} {
		_, ok := lastProposal(t, c.councilVote(t, corps, []int{0, 1, 3}, msgs...))
		require.True(t, ok, sdk.MsgTypeURL(msgs[0]))
		c.block(t)
	}
	member, validating := seatState(t, c, seat)
	require.False(t, member)
	require.False(t, validating)
	requireExportImports(t, c)
}

// A corporation's group and policy stay administered by its policy, and it delegates no group admin act.
func TestProposal_CorporationKeepsItsAdmins(t *testing.T) {
	c, corps := seatedChain(t)
	info, err := c.app.GroupKeeper.GroupPolicyInfo(c.app.NewContext(true), &group.QueryGroupPolicyInfoRequest{Address: corps[1].policy.String()})
	require.NoError(t, err)
	key := corps[1].member()
	exp := c.now.Add(time.Hour)
	grant, err := authz.NewMsgGrant(corps[1].policy, key, authz.NewGenericAuthorization(sdk.MsgTypeURL(&group.MsgUpdateGroupMembers{})), &exp)
	require.NoError(t, err)
	for _, m := range []sdk.Msg{
		&group.MsgUpdateGroupAdmin{Admin: corps[1].policy.String(), GroupId: info.Info.GroupId, NewAdmin: key.String()},
		&group.MsgUpdateGroupPolicyAdmin{Admin: corps[1].policy.String(), GroupPolicyAddress: corps[1].policy.String(), NewAdmin: key.String()},
		grant,
	} {
		res := c.block(t, c.asCorp(t, corps[1], m))
		require.Equal(t, poatypes.ErrCorporationIntegrity.ABCICode(), res.TxResults[0].Code, res.TxResults[0].Log)
		require.Equal(t, poatypes.ModuleName, res.TxResults[0].Codespace)
	}
	ctx := c.app.NewContext(true)
	group1, err := c.app.GroupKeeper.GroupInfo(ctx, &group.QueryGroupInfoRequest{GroupId: info.Info.GroupId})
	require.NoError(t, err)
	require.Equal(t, corps[1].policy.String(), group1.Info.Admin)
	requireExportImports(t, c)
}

// A seat votes and proposes on the council only through its own proposals, not through x/authz.
func TestProposal_SeatActsOnTheCouncilOnlyThroughItsOwnProposal(t *testing.T) {
	c, corps := seatedChain(t)
	key := corps[1].member()
	exp := c.now.Add(time.Hour)
	var grants []sdk.Msg
	for _, m := range []sdk.Msg{&group.MsgVote{}, &group.MsgSubmitProposal{}} {
		g, err := authz.NewMsgGrant(corps[1].policy, key, authz.NewGenericAuthorization(sdk.MsgTypeURL(m)), &exp)
		require.NoError(t, err)
		grants = append(grants, g)
	}
	res := c.block(t, c.asCorp(t, corps[1], grants...))
	requireRefused(t, res.TxResults[0], poatypes.ErrCorporationIntegrity)

	send := banktypes.NewMsgSend(sdk.MustAccAddressFromBech32(app.CouncilAuthority), corps[0].policy, sdk.NewCoins(sdk.NewInt64Coin(sdk.DefaultBondDenom, 1)))
	res = c.block(t, c.asCorp(t, corps[0], councilProposal(t, corps[0], send)))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	id, _ := lastProposal(t, res.TxResults[0])

	vote := &group.MsgVote{ProposalId: id, Voter: corps[1].policy.String(), Option: group.VOTE_OPTION_YES}
	for _, m := range []sdk.Msg{vote, councilProposal(t, corps[1], send)} {
		exec := authz.NewMsgExec(key, []sdk.Msg{m})
		res = c.block(t, c.signed(t, corps[1].key, &exec))
		require.Equal(t, poatypes.ErrCorporationIntegrity.ABCICode(), res.TxResults[0].Code, res.TxResults[0].Log)
		require.Equal(t, poatypes.ModuleName, res.TxResults[0].Codespace)
		require.Contains(t, res.TxResults[0].Log, "must be executed through a proposal of "+corps[1].policy.String())
	}

	res = c.block(t, c.asCorp(t, corps[1], vote))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	_, ok := lastProposal(t, res.TxResults[0])
	require.True(t, ok)
}

// A seat withdraws its council proposal only through its own proposal, not through x/authz.
func TestProposal_SeatWithdrawsOnlyThroughItsOwnProposal(t *testing.T) {
	c, corps := seatedChain(t)
	key := corps[1].member()
	exp := c.now.Add(time.Hour)
	g, err := authz.NewMsgGrant(corps[1].policy, key, authz.NewGenericAuthorization(sdk.MsgTypeURL(&group.MsgWithdrawProposal{})), &exp)
	require.NoError(t, err)
	res := c.block(t, c.asCorp(t, corps[1], g))
	requireRefused(t, res.TxResults[0], poatypes.ErrCorporationIntegrity)

	send := banktypes.NewMsgSend(sdk.MustAccAddressFromBech32(app.CouncilAuthority), corps[0].policy, sdk.NewCoins(sdk.NewInt64Coin(sdk.DefaultBondDenom, 1)))
	res = c.block(t, c.asCorp(t, corps[1], councilProposal(t, corps[1], send)))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	id, _ := lastProposal(t, res.TxResults[0])
	status := func() group.ProposalStatus {
		p, err := c.app.GroupKeeper.Proposal(c.app.NewContext(true), &group.QueryProposalRequest{ProposalId: id})
		require.NoError(t, err)
		return p.Proposal.Status
	}

	withdraw := &group.MsgWithdrawProposal{ProposalId: id, Address: corps[1].policy.String()}
	exec := authz.NewMsgExec(key, []sdk.Msg{withdraw})
	res = c.block(t, c.signed(t, corps[1].key, &exec))
	require.Equal(t, poatypes.ErrCorporationIntegrity.ABCICode(), res.TxResults[0].Code, res.TxResults[0].Log)
	require.Equal(t, poatypes.ModuleName, res.TxResults[0].Codespace)
	require.Equal(t, group.PROPOSAL_STATUS_SUBMITTED, status())

	res = c.block(t, c.asCorp(t, corps[1], withdraw))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	require.Equal(t, group.PROPOSAL_STATUS_WITHDRAWN, status())
}

// A key cannot run the corporation's group admin messages through x/authz; the corporation grants it no MsgExec.
func TestProposal_CorporationGroupAdminOnlyThroughItsOwnProposal(t *testing.T) {
	c, corps := seatedChain(t)
	co := corps[1]
	info, err := c.app.GroupKeeper.GroupPolicyInfo(c.app.NewContext(true), &group.QueryGroupPolicyInfoRequest{Address: co.policy.String()})
	require.NoError(t, err)
	members := func() []string {
		res, err := c.app.GroupKeeper.GroupMembers(c.app.NewContext(true), &group.QueryGroupMembersRequest{GroupId: info.Info.GroupId})
		require.NoError(t, err)
		var out []string
		for _, m := range res.Members {
			out = append(out, m.Member.Address)
		}
		return out
	}

	k := secp256k1.GenPrivKey()
	kAddr := sdk.AccAddress(k.PubKey().Address())
	res := c.block(t, c.signed(t, co.key, banktypes.NewMsgSend(co.member(), kAddr, sdk.NewCoins(sdk.NewInt64Coin(tdtypes.BondDenom, 2_000_000)))))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	exp := c.now.Add(time.Hour)
	grant, err := authz.NewMsgGrant(co.policy, kAddr, authz.NewGenericAuthorization(sdk.MsgTypeURL(&authz.MsgExec{})), &exp)
	require.NoError(t, err)
	requireRefused(t, c.block(t, c.asCorp(t, co, grant)).TxResults[0], poatypes.ErrCorporationIntegrity)

	upd := &group.MsgUpdateGroupMembers{Admin: co.policy.String(), GroupId: info.Info.GroupId, MemberUpdates: []group.MemberRequest{
		{Address: kAddr.String(), Weight: "1"}, {Address: co.member().String(), Weight: "0"},
	}}
	inner := authz.NewMsgExec(co.policy, []sdk.Msg{upd})
	outer := authz.NewMsgExec(kAddr, []sdk.Msg{&inner})
	res = c.block(t, c.signed(t, k, &outer))
	require.Equal(t, poatypes.ErrCorporationIntegrity.ABCICode(), res.TxResults[0].Code, res.TxResults[0].Log)
	require.Equal(t, poatypes.ModuleName, res.TxResults[0].Codespace)
	require.Equal(t, []string{co.member().String()}, members())

	res = c.block(t, c.asCorp(t, co, upd))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	_, ok := lastProposal(t, res.TxResults[0])
	require.True(t, ok)
	require.Equal(t, []string{kAddr.String()}, members())
}

// The council moves its windows both ways within fixed bounds.
func TestProposal_CouncilWindowsMoveBothWays(t *testing.T) {
	c, corps := seatedChain(t)
	windows := func(voting, minExec time.Duration) *group.MsgUpdateGroupPolicyDecisionPolicy {
		m := &group.MsgUpdateGroupPolicyDecisionPolicy{Admin: app.CouncilAuthority, GroupPolicyAddress: app.CouncilAuthority}
		require.NoError(t, m.SetDecisionPolicy(group.NewPercentageDecisionPolicy(poatypes.CouncilPercentage, voting, minExec)))
		return m
	}
	// blocks are 1 s apart
	pass := func(m sdk.Msg, wait time.Duration) bool {
		res := c.block(t, c.asCorp(t, corps[0], councilProposal(t, corps[0], m)))
		require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
		id, _ := lastProposal(t, res.TxResults[0])
		for i := 0; i < int(wait/time.Second); i++ {
			c.block(t)
		}
		return c.voteAndExec(t, corps, []int{0, 1}, id)
	}
	require.True(t, pass(windows(2*time.Hour, time.Minute), 0))
	require.True(t, pass(windows(time.Hour, poatypes.MinCouncilMinExecutionPeriod), time.Minute))
	policy, err := c.app.GroupKeeper.GroupPolicyInfo(c.app.NewContext(true), &group.QueryGroupPolicyInfoRequest{Address: app.CouncilAuthority})
	require.NoError(t, err)
	dp, err := policy.Info.GetDecisionPolicy()
	require.NoError(t, err)
	require.Equal(t, time.Hour, dp.GetVotingPeriod())
	require.Equal(t, poatypes.MinCouncilMinExecutionPeriod, dp.GetMinExecutionPeriod())

	for _, m := range []sdk.Msg{windows(time.Second, poatypes.MinCouncilMinExecutionPeriod), windows(time.Hour, 0), windows(365*24*time.Hour, time.Minute)} {
		res := c.block(t, c.asCorp(t, corps[0], councilProposal(t, corps[0], m)))
		require.Equal(t, poatypes.ErrCouncilIntegrity.ABCICode(), res.TxResults[0].Code, res.TxResults[0].Log)
	}
}

// The council keeps evidence admissible only while a removed validator's record exists, and slashes nothing.
func TestProposal_CouncilKeepsValidatorParams(t *testing.T) {
	c, corps := seatedChain(t)
	ctx := c.app.NewContext(true)
	staking, err := c.app.StakingKeeper.GetParams(ctx)
	require.NoError(t, err)
	staking.UnbondingTime = time.Hour
	slashing, err := c.app.SlashingKeeper.GetParams(ctx)
	require.NoError(t, err)
	slashing.SlashFractionDowntime = math.LegacyMustNewDecFromStr("0.0001")
	cp := simtestutil.DefaultConsensusParams
	for _, m := range []sdk.Msg{
		&stakingtypes.MsgUpdateParams{Authority: app.CouncilAuthority, Params: staking},
		&slashingtypes.MsgUpdateParams{Authority: app.CouncilAuthority, Params: slashing},
		&consensustypes.MsgUpdateParams{Authority: app.CouncilAuthority, Block: cp.Block, Validator: cp.Validator,
			Evidence: &cmtproto.EvidenceParams{MaxAgeNumBlocks: cp.Evidence.MaxAgeNumBlocks, MaxAgeDuration: 30 * 24 * time.Hour, MaxBytes: cp.Evidence.MaxBytes}},
	} {
		res := c.block(t, c.asCorp(t, corps[0], councilProposal(t, corps[0], m)))
		require.Equal(t, poatypes.ErrValidatorParams.ABCICode(), res.TxResults[0].Code, res.TxResults[0].Log)
	}

	evidence := &consensustypes.MsgUpdateParams{Authority: app.CouncilAuthority, Block: cp.Block, Validator: cp.Validator,
		Evidence: &cmtproto.EvidenceParams{MaxAgeNumBlocks: poatypes.MinEvidenceMaxAgeNumBlocks, MaxAgeDuration: time.Hour, MaxBytes: cp.Evidence.MaxBytes}}
	_, ok := lastProposal(t, c.councilVote(t, corps, []int{0, 1}, evidence, &stakingtypes.MsgUpdateParams{Authority: app.CouncilAuthority, Params: staking}))
	require.True(t, ok)
	c.block(t)
	unbonding, err := c.app.StakingKeeper.UnbondingTime(c.app.NewContext(true))
	require.NoError(t, err)
	require.Equal(t, time.Hour, unbonding)
	exported, err := c.app.ExportAppStateAndValidators(false, nil, nil)
	require.NoError(t, err)
	require.Equal(t, time.Hour, exported.ConsensusParams.Evidence.MaxAgeDuration)
	_, err = newTestApp(t).InitChain(&abci.RequestInitChain{
		ChainId: "council-test", AppStateBytes: exported.AppState, InitialHeight: exported.Height, ConsensusParams: &exported.ConsensusParams, Time: c.now,
	})
	require.NoError(t, err)
}

func TestExport_ImportsAfterCircuitRevocation(t *testing.T) {
	c, corps := seatedChain(t)
	_, ok := lastProposal(t, c.councilVote(t, corps, []int{0, 1}, &circuittypes.MsgAuthorizeCircuitBreaker{
		Granter: app.CouncilAuthority, Grantee: corps[1].member().String(), Permissions: &circuittypes.Permissions{Level: circuittypes.Permissions_LEVEL_NONE_UNSPECIFIED},
	}))
	require.True(t, ok)
	exported, err := c.app.ExportAppStateAndValidators(false, nil, nil)
	require.NoError(t, err)
	require.NoError(t, importExport(t, exported))
}

// The council can shrink below the floor of a first genesis, and its export imports; an export without a council does not.
func TestExport_ImportsACouncilBelowTheFirstGenesisFloor(t *testing.T) {
	c, corps := seatedChain(t)
	for i := len(corps) - 1; i > 0; i-- {
		voters := make([]int, i+1)
		for v := range voters {
			voters[v] = v
		}
		_, ok := lastProposal(t, c.councilVote(t, corps, voters, dropSeat(corps[i])))
		require.True(t, ok)
		members, err := c.app.PoaKeeper.CouncilMembers(c.app.NewContext(true))
		require.NoError(t, err)
		require.Len(t, members, i)
		requireExportImports(t, c)
	}
	exported, err := c.app.ExportAppStateAndValidators(false, nil, nil)
	require.NoError(t, err)
	var gs map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(exported.AppState, &gs))
	dropFromCouncil(t, c.app, gs, corps[0].policy.String())
	exported.AppState, err = json.Marshal(gs)
	require.NoError(t, err)
	require.ErrorContains(t, importExport(t, exported), "council needs at least 1 member")
}

func TestSetGenesisCouncil_RejectsTwoCorporations(t *testing.T) {
	a := newTestApp(t)
	gs := a.DefaultGenesis()
	spec := app.GenesisCouncil{Percentage: poatypes.CouncilPercentage, VotingPeriod: time.Hour, MinExecutionPeriod: poatypes.MinCouncilMinExecutionPeriod, Corporations: []app.GenesisCorporation{
		{Vid: "did:example:a", Language: "en", Members: []string{sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address()).String()}, DocURL: gftypes.DefaultNGFDocURL, DocDigestSRI: gftypes.DefaultNGFDocDigestSRI},
		{Vid: "did:example:b", Language: "en", Members: []string{sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address()).String()}, DocURL: gftypes.DefaultNGFDocURL, DocDigestSRI: gftypes.DefaultNGFDocDigestSRI},
	}}
	require.ErrorContains(t, app.SetGenesisCouncil(a.AppCodec(), gs, spec, time.Unix(0, 0).UTC()), "at least 3")
}

// The genesis_time may move after add-council: version 1 of each framework is active from the genesis time.
func TestInitChain_GenesisTimeMovedAfterCouncil(t *testing.T) {
	a := newTestApp(t)
	gs, _ := councilGenesis(t, a, 3)
	app.SetGenesisExchangeRate(a.AppCodec(), gs, time.Unix(0, 0).UTC())
	launch := time.Unix(0, 0).UTC().Add(30 * 24 * time.Hour)
	require.NoError(t, initChainRequest(t, a, gs, abci.RequestInitChain{Time: launch}))
	(&liveChain{app: a, now: launch}).block(t)
	ctx := a.NewContext(true)
	for id := uint64(1); id <= 4; id++ {
		gfv, err := a.GfKeeper.GFVersion.Get(ctx, id)
		require.NoError(t, err)
		require.Equal(t, launch, *gfv.ActiveSince, "gfv %d", id)
	}
}

// [GCO] each corporation gets version 1 of its framework, active from genesis, with its document.
func TestSetGenesisCouncil_CorporationFrameworks(t *testing.T) {
	a := newTestApp(t)
	gs, _ := councilGenesis(t, a, 3)
	var gf gftypes.GenesisState
	a.AppCodec().MustUnmarshalJSON(gs[gftypes.ModuleName], &gf)
	at := time.Unix(0, 0).UTC()
	require.Len(t, gf.Versions, 4)
	require.Len(t, gf.Documents, 4)
	require.Equal(t, gftypes.GovernanceFrameworkDocument{Id: 1, GfvId: 1, Language: "en", Url: testNGFDocURL, DigestSri: testNGFDocDigestSRI}, gf.Documents[0])
	for i := 1; i <= 3; i++ {
		require.Equal(t, gftypes.GovernanceFrameworkVersion{Id: uint64(i + 1), CorporationId: uint64(i), Version: 1}, gf.Versions[i])
		require.Equal(t, gftypes.GovernanceFrameworkDocument{
			Id: uint64(i + 1), GfvId: uint64(i + 1), Language: "en", Url: gftypes.DefaultNGFDocURL, DigestSri: gftypes.DefaultNGFDocDigestSRI,
		}, gf.Documents[i])
	}
	require.EqualValues(t, 4, gf.GfvCounter)
	require.EqualValues(t, 4, gf.GfdCounter)

	spec := app.GenesisCouncil{Percentage: poatypes.CouncilPercentage, VotingPeriod: time.Hour, MinExecutionPeriod: poatypes.MinCouncilMinExecutionPeriod}
	for i := 0; i < 3; i++ {
		spec.Corporations = append(spec.Corporations, app.GenesisCorporation{
			Vid: fmt.Sprintf("did:example:corp%d", i), Language: "en", Members: []string{sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address()).String()},
			DocURL: gftypes.DefaultNGFDocURL, DocDigestSRI: gftypes.DefaultNGFDocDigestSRI,
		})
	}
	spec.Corporations[2].DocURL = ""
	require.ErrorIs(t, app.SetGenesisCouncil(a.AppCodec(), a.DefaultGenesis(), spec, at), gftypes.ErrInvalidURL)
}

func TestSetGenesisCouncil_RejectsPercentageBelowTwoThirds(t *testing.T) {
	a := newTestApp(t)
	spec := app.GenesisCouncil{Percentage: "0.5", VotingPeriod: time.Hour, MinExecutionPeriod: poatypes.MinCouncilMinExecutionPeriod}
	for i := 0; i < 3; i++ {
		spec.Corporations = append(spec.Corporations, app.GenesisCorporation{
			Vid: fmt.Sprintf("did:example:corp%d", i), Language: "en", Members: []string{sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address()).String()},
		})
	}
	require.ErrorIs(t, app.SetGenesisCouncil(a.AppCodec(), a.DefaultGenesis(), spec, time.Unix(0, 0).UTC()), poatypes.ErrCouncilIntegrity)
}

func TestSetGenesisCouncil_RejectsWindowsOutOfBounds(t *testing.T) {
	a := newTestApp(t)
	for _, windows := range [][2]time.Duration{{0, 10 * time.Second}, {time.Hour, 0}, {time.Hour, 365 * 24 * time.Hour}} {
		spec := app.GenesisCouncil{Percentage: poatypes.CouncilPercentage, VotingPeriod: windows[0], MinExecutionPeriod: windows[1]}
		for i := 0; i < 3; i++ {
			spec.Corporations = append(spec.Corporations, app.GenesisCorporation{Vid: fmt.Sprintf("did:example:corp%d", i)})
		}
		require.ErrorIs(t, app.SetGenesisCouncil(a.AppCodec(), a.DefaultGenesis(), spec, time.Unix(0, 0).UTC()), poatypes.ErrCouncilIntegrity, "%v", windows)
	}
}

func TestSetGenesisCouncil_RejectsLockedCorporation(t *testing.T) {
	a := newTestApp(t)
	for _, windows := range [][2]time.Duration{{-time.Hour, 0}, {0, 15 * 24 * time.Hour}} {
		spec := app.GenesisCouncil{Percentage: poatypes.CouncilPercentage, VotingPeriod: time.Hour, MinExecutionPeriod: poatypes.MinCouncilMinExecutionPeriod}
		for i := 0; i < 3; i++ {
			spec.Corporations = append(spec.Corporations, app.GenesisCorporation{
				Vid: fmt.Sprintf("did:example:corp%d", i), Language: "en", Members: []string{sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address()).String()},
				DocURL: gftypes.DefaultNGFDocURL, DocDigestSRI: gftypes.DefaultNGFDocDigestSRI,
			})
		}
		spec.Corporations[1].VotingPeriod, spec.Corporations[1].MinExecutionPeriod = windows[0], windows[1]
		err := app.SetGenesisCouncil(a.AppCodec(), a.DefaultGenesis(), spec, time.Unix(0, 0).UTC())
		require.ErrorIs(t, err, sdkerrors.ErrInvalidRequest, "%v", windows)
		require.ErrorContains(t, err, "corporation did:example:corp1")
	}
}

func TestSetGenesisCouncil_ChecksValidatorSet(t *testing.T) {
	a := newTestApp(t)
	spec := func(validators ...cryptotypes.PubKey) app.GenesisCouncil {
		c := app.GenesisCouncil{Percentage: poatypes.CouncilPercentage, VotingPeriod: time.Hour, MinExecutionPeriod: poatypes.MinCouncilMinExecutionPeriod, MaxValidators: 2}
		for i := 0; i < 3; i++ {
			gc := app.GenesisCorporation{Vid: fmt.Sprintf("did:example:corp%d", i), Language: "en", Members: []string{sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address()).String()},
				DocURL: gftypes.DefaultNGFDocURL, DocDigestSRI: gftypes.DefaultNGFDocDigestSRI}
			if i < len(validators) {
				gc.Validator = &app.GenesisValidator{Moniker: fmt.Sprint(i), PubKey: validators[i]}
			}
			c.Corporations = append(c.Corporations, gc)
		}
		return c
	}
	seat := func(c app.GenesisCouncil) error {
		return app.SetGenesisCouncil(a.AppCodec(), a.DefaultGenesis(), c, time.Unix(0, 0).UTC())
	}
	pk := ed25519.GenPrivKey().PubKey()
	require.ErrorContains(t, seat(spec()), "at least one validator")
	require.ErrorContains(t, seat(spec(pk, pk)), "consensus key")
	require.ErrorContains(t, seat(spec(pk, ed25519.GenPrivKey().PubKey(), ed25519.GenPrivKey().PubKey())), "max_validators")
	require.NoError(t, seat(spec(pk, ed25519.GenPrivKey().PubKey())))
}

func TestCheckGenesisEvidence_UnbondingCoversEvidence(t *testing.T) {
	a := newTestApp(t)
	gs := a.DefaultGenesis()
	c := app.GenesisCouncil{Percentage: poatypes.CouncilPercentage, VotingPeriod: time.Hour, MinExecutionPeriod: poatypes.MinCouncilMinExecutionPeriod, MaxValidators: 25, UnbondingTime: time.Minute}
	for i := 0; i < 3; i++ {
		gc := app.GenesisCorporation{Vid: fmt.Sprintf("did:example:corp%d", i), Language: "en", Members: []string{sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address()).String()},
			DocURL: gftypes.DefaultNGFDocURL, DocDigestSRI: gftypes.DefaultNGFDocDigestSRI}
		if i == 0 {
			gc.Validator = &app.GenesisValidator{Moniker: "v", PubKey: ed25519.GenPrivKey().PubKey()}
		}
		c.Corporations = append(c.Corporations, gc)
	}
	require.NoError(t, app.SetGenesisCouncil(a.AppCodec(), gs, c, time.Unix(0, 0).UTC()))
	check := func(age time.Duration, blocks int64) error {
		return app.CheckGenesisEvidence(a.AppCodec(), gs, &cmtproto.EvidenceParams{MaxAgeDuration: age, MaxAgeNumBlocks: blocks})
	}
	require.ErrorIs(t, check(48*time.Hour, 100000), poatypes.ErrValidatorParams)
	require.ErrorIs(t, check(time.Minute, poatypes.MinEvidenceMaxAgeNumBlocks-1), poatypes.ErrValidatorParams)
	require.NoError(t, check(time.Minute, poatypes.MinEvidenceMaxAgeNumBlocks))
	require.NoError(t, check(time.Second, 100000))
}

func TestSetGenesisCouncil_FundsCorporationsWithSupply(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	mutate(t, a, gs, banktypes.ModuleName, func(b *banktypes.GenesisState) {
		var total sdk.Coins
		for _, bal := range b.Balances {
			total = total.Add(bal.Coins...)
		}
		b.Supply = total
	})
	spec := app.GenesisCouncil{Percentage: poatypes.CouncilPercentage, VotingPeriod: time.Hour, MinExecutionPeriod: poatypes.MinCouncilMinExecutionPeriod}
	fresh := a.DefaultGenesis()
	fresh[banktypes.ModuleName] = gs[banktypes.ModuleName]
	extra := sdk.NewCoins(sdk.NewInt64Coin(sdk.DefaultBondDenom, 7))
	for i := 0; i < 3; i++ {
		spec.Corporations = append(spec.Corporations, app.GenesisCorporation{
			Vid: fmt.Sprintf("did:example:other%d", i), Language: "en", Members: []string{corps[i].member().String()}, Funds: extra,
			DocURL: gftypes.DefaultNGFDocURL, DocDigestSRI: gftypes.DefaultNGFDocDigestSRI,
		})
	}
	spec.Corporations[2].Validator = &app.GenesisValidator{Moniker: "v", PubKey: ed25519.GenPrivKey().PubKey()}
	require.NoError(t, app.SetGenesisCouncil(a.AppCodec(), fresh, spec, time.Unix(0, 0).UTC()))
	var bank banktypes.GenesisState
	a.AppCodec().MustUnmarshalJSON(fresh[banktypes.ModuleName], &bank)
	require.NoError(t, bank.Validate())
	for _, b := range bank.Balances {
		if b.Address == corps[0].policy.String() {
			require.True(t, b.Coins.AmountOf(sdk.DefaultBondDenom).Equal(sdk.DefaultPowerReduction.AddRaw(7)))
		}
	}
}

func TestSetGenesisCouncil_CorporationWindows(t *testing.T) {
	a := newTestApp(t)
	gs := a.DefaultGenesis()
	spec := app.GenesisCouncil{Percentage: poatypes.CouncilPercentage, VotingPeriod: time.Hour, MinExecutionPeriod: 48 * time.Hour}
	for i := 0; i < 3; i++ {
		spec.Corporations = append(spec.Corporations, app.GenesisCorporation{
			Vid: fmt.Sprintf("did:example:corp%d", i), Language: "en", Members: []string{sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address()).String()},
			DocURL: gftypes.DefaultNGFDocURL, DocDigestSRI: gftypes.DefaultNGFDocDigestSRI,
		})
	}
	spec.Corporations[0].VotingPeriod = 2 * time.Hour
	spec.Corporations[0].MinExecutionPeriod = 30 * time.Minute
	spec.Corporations[2].Validator = &app.GenesisValidator{Moniker: "v", PubKey: ed25519.GenPrivKey().PubKey()}
	require.NoError(t, app.SetGenesisCouncil(a.AppCodec(), gs, spec, time.Unix(0, 0).UTC()))

	var gg group.GenesisState
	a.AppCodec().MustUnmarshalJSON(gs[group.ModuleName], &gg)
	windows := map[string][2]time.Duration{}
	for _, p := range gg.GroupPolicies {
		dp, err := p.GetDecisionPolicy()
		require.NoError(t, err)
		windows[p.Address] = [2]time.Duration{dp.GetVotingPeriod(), dp.GetMinExecutionPeriod()}
	}
	require.Equal(t, [2]time.Duration{2 * time.Hour, 30 * time.Minute}, windows[poatypes.GroupPolicyAddress(2).String()])
	require.Equal(t, [2]time.Duration{time.Hour, 0}, windows[poatypes.GroupPolicyAddress(3).String()])
	require.Equal(t, [2]time.Duration{time.Hour, 48 * time.Hour}, windows[app.CouncilAuthority])
}

func TestSetGenesisCouncil_AddsBondToNotBondedPool(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	var bank banktypes.GenesisState
	a.AppCodec().MustUnmarshalJSON(gs[banktypes.ModuleName], &bank)
	pool := authtypes.NewModuleAddress(stakingtypes.NotBondedPoolName).String()
	found := false
	for _, b := range bank.Balances {
		if b.Address == pool {
			found = true
			require.True(t, b.Coins.AmountOf(sdk.DefaultBondDenom).Equal(sdk.DefaultPowerReduction))
		}
	}
	require.True(t, found)

	var staking stakingtypes.GenesisState
	a.AppCodec().MustUnmarshalJSON(gs[stakingtypes.ModuleName], &staking)
	require.Len(t, staking.Validators, 1)
	require.Equal(t, sdk.ValAddress(corps[0].policy).String(), staking.Validators[0].OperatorAddress)
	require.Equal(t, math.LegacyNewDecFromInt(sdk.DefaultPowerReduction), staking.Delegations[0].Shares)
}

func TestInitChain_CreatesDistributionPoolAccount(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	require.NoError(t, initChain(t, a, gs))
	(&liveChain{app: a, now: time.Unix(0, 0).UTC()}).block(t)

	ctx := a.NewContext(true)
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	acc, ok := a.AccountKeeper.GetAccount(ctx, pool).(sdk.ModuleAccountI)
	require.True(t, ok)
	require.True(t, acc.HasPermission(authtypes.Burner))

	coins := sdk.NewCoins(sdk.NewInt64Coin(tdtypes.BondDenom, 1))
	require.NoError(t, a.BankKeeper.SendCoins(ctx, corps[0].member(), pool, coins))
	require.NoError(t, a.BankKeeper.BurnCoins(ctx, dstypes.ModuleName, coins))
}
