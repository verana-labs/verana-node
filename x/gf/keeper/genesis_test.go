package keeper_test

import (
	"sort"
	"strings"
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/gf/keeper"
	"github.com/verana-labs/verana-node/x/gf/types"
)

func TestKeeperGenesis_InitExportRoundTrip(t *testing.T) {
	k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})

	t0 := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	ctx = ctx.WithBlockTime(t0)

	original := types.GenesisState{
		Params: types.DefaultParams(),
		Versions: []types.GovernanceFrameworkVersion{
			{Id: 1, EcosystemId: 7, Version: 1, Created: t0},
			{Id: 2, EcosystemId: 7, Version: 2, Created: t0.Add(time.Hour)},
			{Id: 3, CorporationId: 9, Version: 1, Created: t0, ActiveSince: &t0},
			{Id: 4, Version: 1, Created: t0, ActiveSince: &t0},
		},
		Documents: []types.GovernanceFrameworkDocument{
			{Id: 1, GfvId: 1, Language: "en", Url: "https://example.com/v1-en.html", DigestSri: testDigest, Created: t0},
			{Id: 2, GfvId: 1, Language: "fr", Url: "https://example.com/v1-fr.html", DigestSri: testDigest, Created: t0},
			{Id: 3, GfvId: 3, Language: "en", Url: "https://example.com/corp-v1-en.html", DigestSri: testDigest, Created: t0},
			{Id: 4, GfvId: 4, Language: "en", Url: "https://example.com/ngf-v1-en.html", DigestSri: testDigest, Created: t0},
		},
		GfvCounter:        4,
		GfdCounter:        4,
		NetworkGovernance: types.NetworkGovernance{NetworkGovernanceFrameworkVersions: []uint64{4}},
	}

	require.NoError(t, k.InitGenesis(ctx, original))

	exported := k.ExportGenesis(ctx)
	require.NotNil(t, exported)

	require.Equal(t, original.Params, exported.Params)

	// Sort both sides by id for deterministic comparison.
	sortVersions := func(vs []types.GovernanceFrameworkVersion) {
		sort.Slice(vs, func(i, j int) bool { return vs[i].Id < vs[j].Id })
	}
	sortDocs := func(ds []types.GovernanceFrameworkDocument) {
		sort.Slice(ds, func(i, j int) bool { return ds[i].Id < ds[j].Id })
	}
	sortVersions(original.Versions)
	sortVersions(exported.Versions)
	sortDocs(original.Documents)
	sortDocs(exported.Documents)
	require.Equal(t, original.Versions, exported.Versions)
	require.Equal(t, original.Documents, exported.Documents)

	// Counter restoration: next ids must be > max(observed id).
	nextGFV, err := k.GetNextID(ctx, "gfv")
	require.NoError(t, err)
	require.Equal(t, uint64(5), nextGFV, "next gfv id must continue past the highest imported id (4)")

	nextGFD, err := k.GetNextID(ctx, "gfd")
	require.NoError(t, err)
	require.Equal(t, uint64(5), nextGFD, "next gfd id must continue past the highest imported id (4)")
}

// [NGG] the default genesis holds network version 1, created and active at
// genesis time, with its document.
func TestKeeperGenesis_Default(t *testing.T) {
	k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
	genesis := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ctx = ctx.WithBlockTime(genesis)

	require.NoError(t, k.InitGenesis(ctx, *types.DefaultGenesis()))

	exported := k.ExportGenesis(ctx)
	require.NotNil(t, exported)
	require.Equal(t, types.DefaultParams(), exported.Params)
	require.Equal(t, []types.GovernanceFrameworkVersion{{Id: 1, Created: genesis, Version: 1, ActiveSince: &genesis}}, exported.Versions)
	require.Len(t, exported.Documents, 1)
	require.Equal(t, genesis, exported.Documents[0].Created)
	require.Equal(t, types.NetworkGovernance{NetworkGovernanceFrameworkVersions: []uint64{1}, VprId: "vna-test"}, exported.NetworkGovernance)
	require.NoError(t, exported.Validate())

	v, err := k.NetworkGFVersionInForce(ctx)
	require.NoError(t, err)
	require.Equal(t, uint32(1), v)
}

// [NGG] only version 1 takes the genesis time; a listed draft stays a draft.
func TestKeeperGenesis_NetworkDraftStaysDraft(t *testing.T) {
	k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
	ctx = ctx.WithBlockTime(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	gs := types.DefaultGenesis()
	gs.Versions = append(gs.Versions, types.GovernanceFrameworkVersion{Id: 2, Version: 2})
	gs.NetworkGovernance.NetworkGovernanceFrameworkVersions = []uint64{1, 2}
	gs.GfvCounter = 2
	require.NoError(t, gs.Validate())

	require.NoError(t, k.InitGenesis(ctx, *gs))
	v, err := k.NetworkGFVersionInForce(ctx)
	require.NoError(t, err)
	require.Equal(t, uint32(1), v)
	draft, err := k.GFVersion.Get(ctx, 2)
	require.NoError(t, err)
	require.Nil(t, draft.ActiveSince)
}

// [GCO] version 1 of a corporation's framework takes the genesis time; its later versions keep theirs.
func TestKeeperGenesis_CorporationVersion1TakesGenesisTime(t *testing.T) {
	k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
	genesis := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ctx = ctx.WithBlockTime(genesis)
	gs := types.DefaultGenesis()
	gs.Versions = append(gs.Versions,
		types.GovernanceFrameworkVersion{Id: 2, CorporationId: 7, Version: 1},
		types.GovernanceFrameworkVersion{Id: 3, CorporationId: 7, Version: 2})
	gs.Documents = append(gs.Documents, types.GovernanceFrameworkDocument{Id: 2, GfvId: 2, Language: "en", Url: "https://example.org/cgf.pdf", DigestSri: types.DefaultNGFDocDigestSRI})
	gs.GfvCounter, gs.GfdCounter = 3, 2
	require.NoError(t, gs.Validate())

	require.NoError(t, k.InitGenesis(ctx, *gs))
	v1, err := k.GFVersion.Get(ctx, 2)
	require.NoError(t, err)
	require.Equal(t, genesis, v1.Created)
	require.Equal(t, &genesis, v1.ActiveSince)
	doc, err := k.GFDocument.Get(ctx, 2)
	require.NoError(t, err)
	require.Equal(t, genesis, doc.Created)
	v2, err := k.GFVersion.Get(ctx, 3)
	require.NoError(t, err)
	require.Nil(t, v2.ActiveSince)
}

func TestKeeperGenesis_TimestampsAreWholeSeconds(t *testing.T) {
	k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
	ctx = ctx.WithBlockTime(time.Date(2026, 1, 1, 0, 0, 0, 604667968, time.UTC))
	want := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	gs := types.DefaultGenesis()
	gs.Versions = append(gs.Versions, types.GovernanceFrameworkVersion{Id: 2, CorporationId: 7, Version: 1})
	gs.Documents = append(gs.Documents, types.GovernanceFrameworkDocument{Id: 2, GfvId: 2, Language: "en", Url: "https://example.org/cgf.pdf", DigestSri: types.DefaultNGFDocDigestSRI})
	gs.GfvCounter, gs.GfdCounter = 2, 2

	require.NoError(t, k.InitGenesis(ctx, *gs))
	for _, id := range []uint64{1, 2} {
		v, err := k.GFVersion.Get(ctx, id)
		require.NoError(t, err)
		require.Equal(t, want, v.Created)
		require.Equal(t, &want, v.ActiveSince)
		d, err := k.GFDocument.Get(ctx, id)
		require.NoError(t, err)
		require.Equal(t, want, d.Created)
	}
	require.NoError(t, k.ExportGenesis(ctx).Validate())
}

func TestKeeperGenesis_TimestampsMayBeTheGenesisTime(t *testing.T) {
	genesis := time.Date(2026, 1, 1, 0, 0, 0, 604667968, time.UTC)
	want := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	withTimes := func(at time.Time) *types.GenesisState {
		gs := types.DefaultGenesis()
		gs.Versions[0].Created, gs.Versions[0].ActiveSince, gs.Documents[0].Created = at, &at, at
		gs.Versions = append(gs.Versions, types.GovernanceFrameworkVersion{Id: 2, CorporationId: 7, Version: 1, Created: at, ActiveSince: &at})
		gs.Documents = append(gs.Documents, types.GovernanceFrameworkDocument{Id: 2, GfvId: 2, Created: at, Language: "en", Url: "https://example.org/cgf.pdf", DigestSri: types.DefaultNGFDocDigestSRI})
		gs.GfvCounter, gs.GfdCounter = 2, 2
		return gs
	}

	k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
	ctx = ctx.WithBlockTime(genesis)
	require.NoError(t, k.InitGenesis(ctx, *withTimes(genesis)))
	for _, id := range []uint64{1, 2} {
		v, err := k.GFVersion.Get(ctx, id)
		require.NoError(t, err)
		require.Equal(t, want, v.Created)
		require.Equal(t, &want, v.ActiveSince)
		d, err := k.GFDocument.Get(ctx, id)
		require.NoError(t, err)
		require.Equal(t, want, d.Created)
	}
	require.NoError(t, k.ExportGenesis(ctx).Validate())

	k, ctx = keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
	ctx = ctx.WithBlockTime(genesis)
	require.ErrorIs(t, k.InitGenesis(ctx, *withTimes(genesis.Add(-time.Millisecond))), types.ErrInvalidVersion)
}

func TestKeeperGenesis_DocumentLanguageInAnotherCase(t *testing.T) {
	corp := &mockCorporation{
		view:  types.CorporationView{Id: 7, PolicyAddress: testCorp, Language: "en", ActiveVersion: 1},
		found: true,
	}
	k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, corp)
	gs := types.DefaultGenesis()
	gs.Versions = append(gs.Versions,
		types.GovernanceFrameworkVersion{Id: 2, CorporationId: 7, Version: 1},
		types.GovernanceFrameworkVersion{Id: 3, CorporationId: 7, Version: 2})
	gs.Documents = append(gs.Documents,
		types.GovernanceFrameworkDocument{Id: 2, GfvId: 2, Language: "en", Url: "https://example.org/cgf.pdf", DigestSri: types.DefaultNGFDocDigestSRI},
		types.GovernanceFrameworkDocument{Id: 3, GfvId: 3, Language: "EN", Url: "https://example.org/cgf2.pdf", DigestSri: types.DefaultNGFDocDigestSRI})
	gs.GfvCounter, gs.GfdCounter = 3, 3
	require.NoError(t, k.InitGenesis(ctx, *gs))

	_, err := keeper.NewMsgServerImpl(k).IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
		AcceptanceGrace: types.DefaultGfAcceptanceGraceMin,
		Corporation:     testCorp,
		Signer:          testDelegate,
	})
	require.NoError(t, err)
}

func TestKeeperGenesis_NetworkAndAcceptancesRoundTrip(t *testing.T) {
	k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
	at := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	ctx = ctx.WithBlockTime(at)
	gs := types.DefaultGenesis()
	gs.Versions[0].Created, gs.Versions[0].ActiveSince = at, &at
	gs.Documents[0].Created = at
	gs.NetworkGovernance.NgfAcceptanceDeadline = &at
	gs.EcosystemAcceptances = []types.EcosystemAcceptance{{EcosystemId: 7, CorporationId: 1, Version: 2, Accepted: at}}

	require.NoError(t, k.InitGenesis(ctx, *gs))
	exported := k.ExportGenesis(ctx)
	require.Equal(t, gs.Versions, exported.Versions)
	require.Equal(t, gs.Documents, exported.Documents)
	require.Equal(t, "vna-test", exported.NetworkGovernance.VprId)
	gs.NetworkGovernance.VprId = "vna-test"
	require.Equal(t, gs.NetworkGovernance, exported.NetworkGovernance)
	require.Equal(t, gs.EcosystemAcceptances, exported.EcosystemAcceptances)
}

// The first genesis leaves vpr_id empty and takes the chain id without its -<n> ending; an export carries it whatever
// chain id the new genesis has.
func TestKeeperGenesis_VprID(t *testing.T) {
	start := func(t *testing.T, chainID, vprID string) (keeper.Keeper, sdk.Context, error) {
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
		ctx = ctx.WithChainID(chainID).WithBlockTime(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
		gs := types.DefaultGenesis()
		gs.NetworkGovernance.VprId = vprID
		return k, ctx, k.InitGenesis(ctx, *gs)
	}

	t.Run("derived at the first genesis", func(t *testing.T) {
		for chainID, want := range map[string]string{"vna-mainnet-1": "vna-mainnet", "vna-mainnet": "vna-mainnet", "vna-01": "vna-01", "x-0": "x-0", "a-12": "a"} {
			k, ctx, err := start(t, chainID, "")
			require.NoError(t, err, chainID)
			got, err := k.VprID(ctx)
			require.NoError(t, err)
			require.Equal(t, want, got, chainID)
		}
	})

	t.Run("a chain id that gives no vpr_id is refused", func(t *testing.T) {
		for _, chainID := range []string{"Verana-1", "vna_main-1", "1vna-1", "-1", "", strings.Repeat("a", 33) + "-1"} {
			_, _, err := start(t, chainID, "")
			require.ErrorIs(t, err, types.ErrInvalidVprID, chainID)
		}
	})

	t.Run("an export keeps it under another chain id", func(t *testing.T) {
		k, ctx, err := start(t, "vna-mainnet-1", "")
		require.NoError(t, err)
		exported := k.ExportGenesis(ctx)
		require.Equal(t, "vna-mainnet", exported.NetworkGovernance.VprId)

		k2, ctx2 := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
		ctx2 = ctx2.WithChainID("renamed-chain-7").WithBlockTime(ctx.BlockTime())
		require.NoError(t, k2.InitGenesis(ctx2, *exported))
		got, err := k2.VprID(ctx2)
		require.NoError(t, err)
		require.Equal(t, "vna-mainnet", got)
		require.Equal(t, "vna-mainnet", k2.ExportGenesis(ctx2).NetworkGovernance.VprId)
	})

	t.Run("an invalid vpr_id is refused", func(t *testing.T) {
		for _, id := range []string{"Vna", "1vna", "vna_x", strings.Repeat("a", 33)} {
			_, _, err := start(t, "vna-mainnet-1", id)
			require.ErrorIs(t, err, types.ErrInvalidVprID, id)
		}
	})
}

// InitChain does not run ValidateGenesis, so InitGenesis refuses what Validate refuses.
func TestKeeperGenesis_RefusesInvalidState(t *testing.T) {
	k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
	at := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	gs := types.DefaultGenesis()
	gs.Versions = append(gs.Versions, types.GovernanceFrameworkVersion{Id: 2, Version: 2, Created: at, ActiveSince: &at})
	gs.NetworkGovernance.NetworkGovernanceFrameworkVersions = []uint64{1, 2}
	gs.GfvCounter = 2
	require.ErrorIs(t, k.InitGenesis(ctx, *gs), types.ErrMissingDocument)
}

// [NGG] version 1 is active from the first genesis time, which an export keeps.
func TestKeeperGenesis_RefusesVersion1ActiveAfterGenesisTime(t *testing.T) {
	k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
	genesis := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ctx = ctx.WithBlockTime(genesis)
	later := genesis.Add(time.Nanosecond)
	gs := types.DefaultGenesis()
	gs.Versions[0].ActiveSince = &later
	require.ErrorIs(t, k.InitGenesis(ctx, *gs), types.ErrInvalidVersion)

	gs.Versions[0].ActiveSince = &genesis
	require.NoError(t, k.InitGenesis(ctx, *gs))
}
