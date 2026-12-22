package types_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/gf/types"
)

// withVersions returns the default genesis, which holds network version 1
// (id 1, document id 1), plus gfvs and gfds.
func withVersions(gfvs []types.GovernanceFrameworkVersion, gfds []types.GovernanceFrameworkDocument) types.GenesisState {
	gs := *types.DefaultGenesis()
	gs.Versions = append(gs.Versions, gfvs...)
	gs.Documents = append(gs.Documents, gfds...)
	gs.GfvCounter = uint64(len(gs.Versions))
	gs.GfdCounter = uint64(len(gs.Documents))
	return gs
}

func TestGenesisValidate(t *testing.T) {
	t.Run("default genesis is valid", func(t *testing.T) {
		require.NoError(t, types.DefaultGenesis().Validate())
	})

	t.Run("rejects GFV with both ecosystem_id and corporation set", func(t *testing.T) {
		gs := withVersions([]types.GovernanceFrameworkVersion{{Id: 2, EcosystemId: 1, CorporationId: 1, Version: 1}}, nil)
		require.ErrorIs(t, gs.Validate(), types.ErrInvalidSubject)
	})

	t.Run("rejects GFD with dangling gfv_id", func(t *testing.T) {
		gs := withVersions([]types.GovernanceFrameworkVersion{{Id: 2, CorporationId: 1, Version: 1}},
			[]types.GovernanceFrameworkDocument{{Id: 2, GfvId: 999, Language: "en"}})
		require.ErrorIs(t, gs.Validate(), types.ErrInvalidVersion)
	})

	t.Run("rejects GFD with invalid BCP47 language", func(t *testing.T) {
		gs := withVersions([]types.GovernanceFrameworkVersion{{Id: 2, CorporationId: 1, Version: 1}},
			[]types.GovernanceFrameworkDocument{{Id: 2, GfvId: 2, Language: "1bad"}})
		require.ErrorIs(t, gs.Validate(), types.ErrInvalidLanguage)
	})

	t.Run("rejects GFD with a language longer than 17 characters", func(t *testing.T) {
		gs := withVersions([]types.GovernanceFrameworkVersion{{Id: 2, CorporationId: 1, Version: 1}},
			[]types.GovernanceFrameworkDocument{{Id: 2, GfvId: 2, Language: "en" + strings.Repeat("-abcdefgh", 10_000), Url: "https://example.com/1", DigestSri: types.DefaultNGFDocDigestSRI}})
		require.ErrorIs(t, gs.Validate(), types.ErrInvalidLanguage)
	})

	t.Run("rejects GFD with a language using underscores", func(t *testing.T) {
		gs := withVersions([]types.GovernanceFrameworkVersion{{Id: 2, CorporationId: 1, Version: 1}},
			[]types.GovernanceFrameworkDocument{{Id: 2, GfvId: 2, Language: "en_US", Url: "https://example.com/1", DigestSri: types.DefaultNGFDocDigestSRI}})
		require.ErrorIs(t, gs.Validate(), types.ErrInvalidLanguage)
	})

	t.Run("rejects two GFDs of one GFV whose languages differ only in case", func(t *testing.T) {
		gs := withVersions([]types.GovernanceFrameworkVersion{{Id: 2, CorporationId: 1, Version: 1}},
			[]types.GovernanceFrameworkDocument{
				{Id: 2, GfvId: 2, Language: "en-US", Url: "https://example.com/1", DigestSri: types.DefaultNGFDocDigestSRI},
				{Id: 3, GfvId: 2, Language: "EN-us", Url: "https://example.com/2", DigestSri: types.DefaultNGFDocDigestSRI},
			})
		require.ErrorIs(t, gs.Validate(), types.ErrInvalidLanguage)
	})

	t.Run("rejects GFD with an invalid digest_sri", func(t *testing.T) {
		gs := withVersions([]types.GovernanceFrameworkVersion{{Id: 2, CorporationId: 1, Version: 1}},
			[]types.GovernanceFrameworkDocument{{Id: 2, GfvId: 2, Language: "en", Url: "https://example.com/1", DigestSri: "sha384-Zm9vYg=="}})
		require.ErrorIs(t, gs.Validate(), types.ErrInvalidDigestSRI)
	})

	t.Run("rejects GFD with a url holding a space", func(t *testing.T) {
		gs := withVersions([]types.GovernanceFrameworkVersion{{Id: 2, CorporationId: 1, Version: 1}},
			[]types.GovernanceFrameworkDocument{{Id: 2, GfvId: 2, Language: "en", Url: "https://example.com/a b", DigestSri: types.DefaultNGFDocDigestSRI}})
		require.ErrorIs(t, gs.Validate(), types.ErrInvalidURL)
	})

	t.Run("rejects timestamps that are not whole seconds", func(t *testing.T) {
		at := time.Date(2026, 1, 1, 0, 0, 0, 1, time.UTC)
		gs := withVersions([]types.GovernanceFrameworkVersion{{Id: 2, CorporationId: 1, Version: 2, Created: at}}, nil)
		require.ErrorIs(t, gs.Validate(), types.ErrInvalidVersion)
		gs = withVersions([]types.GovernanceFrameworkVersion{{Id: 2, CorporationId: 1, Version: 2, ActiveSince: &at}}, nil)
		require.ErrorIs(t, gs.Validate(), types.ErrInvalidVersion)
		gs = withVersions([]types.GovernanceFrameworkVersion{{Id: 2, CorporationId: 1, Version: 2}},
			[]types.GovernanceFrameworkDocument{{Id: 2, GfvId: 2, Created: at, Language: "en", Url: "https://example.com/1", DigestSri: types.DefaultNGFDocDigestSRI}})
		require.ErrorIs(t, gs.Validate(), types.ErrInvalidVersion)
	})

	t.Run("leaves the times of the versions created at genesis to InitGenesis", func(t *testing.T) {
		at := time.Date(2026, 1, 1, 0, 0, 0, 1, time.UTC)
		gs := withVersions([]types.GovernanceFrameworkVersion{{Id: 2, CorporationId: 1, Version: 1, Created: at, ActiveSince: &at}},
			[]types.GovernanceFrameworkDocument{{Id: 2, GfvId: 2, Created: at, Language: "en", Url: "https://example.com/1", DigestSri: types.DefaultNGFDocDigestSRI}})
		gs.Versions[0].Created, gs.Versions[0].ActiveSince, gs.Documents[0].Created = at, &at, at
		require.NoError(t, gs.Validate())
	})

	t.Run("rejects exhausted id counters", func(t *testing.T) {
		gs := *types.DefaultGenesis()
		gs.GfvCounter = math.MaxUint64
		require.ErrorIs(t, gs.Validate(), types.ErrIDCounterExhausted)
		gs = *types.DefaultGenesis()
		gs.GfdCounter = math.MaxUint64
		require.ErrorIs(t, gs.Validate(), types.ErrIDCounterExhausted)
	})

	t.Run("rejects GFV with version below 1", func(t *testing.T) {
		gs := withVersions([]types.GovernanceFrameworkVersion{{Id: 2, CorporationId: 1, Version: 0}}, nil)
		require.ErrorIs(t, gs.Validate(), types.ErrInvalidVersion)
	})

	t.Run("accepts valid mixed eco + corp GFVs with valid GFDs", func(t *testing.T) {
		gs := withVersions(
			[]types.GovernanceFrameworkVersion{{Id: 2, EcosystemId: 7, Version: 1}, {Id: 3, CorporationId: 9, Version: 1}},
			[]types.GovernanceFrameworkDocument{
				{Id: 2, GfvId: 2, Language: "en", Url: "https://example.com/1", DigestSri: "sha512-z4PhNX7vuL3xVChQ1m2AB9Yg5AULVxXcg/SpIdNs6c5H0NE8XYXysP+DGNKHfuwvY7kxvUdBeoGlODJ6+SfaPg=="},
				{Id: 3, GfvId: 3, Language: "fr", Url: "https://example.com/2", DigestSri: "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb"},
			})
		require.NoError(t, gs.Validate())
	})
}

// [NGG]
func TestGenesisValidateNetworkGovernance(t *testing.T) {
	active := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	draft := types.GovernanceFrameworkVersion{Id: 2, Version: 2}
	activeV2 := types.GovernanceFrameworkVersion{Id: 2, Version: 2, ActiveSince: &active}
	tests := []struct {
		name   string
		mutate func(gs *types.GenesisState)
		err    error
	}{
		{"accepts a draft after version 1", func(gs *types.GenesisState) {
			gs.Versions = append(gs.Versions, draft)
			gs.NetworkGovernance.NetworkGovernanceFrameworkVersions = []uint64{1, 2}
			gs.GfvCounter = 2
		}, nil},
		{"accepts an exported deadline", func(gs *types.GenesisState) {
			gs.NetworkGovernance.NgfAcceptanceDeadline = &active
		}, nil},
		{"rejects a sub-second deadline", func(gs *types.GenesisState) {
			d := active.Add(500 * time.Millisecond)
			gs.NetworkGovernance.NgfAcceptanceDeadline = &d
		}, types.ErrInvalidVersion},
		{"requires version 1 of the network framework", func(gs *types.GenesisState) {
			gs.NetworkGovernance.NetworkGovernanceFrameworkVersions = nil
		}, types.ErrInvalidSubject},
		{"rejects a listed id that is not a network version", func(gs *types.GenesisState) {
			gs.Versions = append(gs.Versions, types.GovernanceFrameworkVersion{Id: 2, CorporationId: 1, Version: 1})
			gs.NetworkGovernance.NetworkGovernanceFrameworkVersions = []uint64{1, 2}
			gs.GfvCounter = 2
		}, types.ErrInvalidSubject},
		{"rejects an unknown listed id", func(gs *types.GenesisState) {
			gs.NetworkGovernance.NetworkGovernanceFrameworkVersions = []uint64{1, 9}
		}, types.ErrInvalidSubject},
		{"rejects a network version that is not listed", func(gs *types.GenesisState) {
			gs.Versions = append(gs.Versions, draft)
			gs.GfvCounter = 2
		}, types.ErrInvalidSubject},
		{"rejects a duplicate listed id", func(gs *types.GenesisState) {
			gs.NetworkGovernance.NetworkGovernanceFrameworkVersions = []uint64{1, 1}
		}, types.ErrInvalidVersion},
		{"rejects versions out of order", func(gs *types.GenesisState) {
			gs.Versions[0].Version = 2
		}, types.ErrInvalidVersion},
		{"rejects an inactive version before the last", func(gs *types.GenesisState) {
			gs.Versions = append(gs.Versions, draft, types.GovernanceFrameworkVersion{Id: 3, Version: 3, ActiveSince: &active})
			gs.NetworkGovernance.NetworkGovernanceFrameworkVersions = []uint64{1, 2, 3}
			gs.GfvCounter = 3
		}, types.ErrInvalidVersion},
		{"accepts an active version after version 1", func(gs *types.GenesisState) {
			gs.Versions = append(gs.Versions, activeV2)
			gs.Documents = append(gs.Documents, types.GovernanceFrameworkDocument{Id: 2, GfvId: 2, Language: "fr", Url: types.DefaultNGFDocURL, DigestSri: types.DefaultNGFDocDigestSRI})
			gs.NetworkGovernance.NetworkGovernanceFrameworkVersions = []uint64{1, 2}
			gs.GfvCounter, gs.GfdCounter = 2, 2
		}, nil},
		{"requires a document for version 1", func(gs *types.GenesisState) {
			gs.Documents = nil
		}, types.ErrMissingDocument},
		{"requires a document for an active version", func(gs *types.GenesisState) {
			gs.Versions = append(gs.Versions, activeV2)
			gs.NetworkGovernance.NetworkGovernanceFrameworkVersions = []uint64{1, 2}
			gs.GfvCounter = 2
		}, types.ErrMissingDocument},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gs := types.DefaultGenesis()
			tc.mutate(gs)
			if tc.err == nil {
				require.NoError(t, gs.Validate())
				return
			}
			require.ErrorIs(t, gs.Validate(), tc.err)
		})
	}
}

func TestGenesisValidateEcosystemAcceptances(t *testing.T) {
	accepted := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	valid := types.EcosystemAcceptance{EcosystemId: 7, CorporationId: 1, Version: 2, Accepted: accepted}
	tests := []struct {
		name string
		accs []types.EcosystemAcceptance
		err  error
	}{
		{"accepts distinct pairs", []types.EcosystemAcceptance{valid, {EcosystemId: 7, CorporationId: 2, Version: 1, Accepted: accepted}}, nil},
		{"requires the ecosystem", []types.EcosystemAcceptance{{CorporationId: 1, Version: 1, Accepted: accepted}}, types.ErrInvalidSubject},
		{"requires the corporation", []types.EcosystemAcceptance{{EcosystemId: 7, Version: 1, Accepted: accepted}}, types.ErrInvalidSubject},
		{"requires a version", []types.EcosystemAcceptance{{EcosystemId: 7, CorporationId: 1, Accepted: accepted}}, types.ErrInvalidVersion},
		{"requires the acceptance time", []types.EcosystemAcceptance{{EcosystemId: 7, CorporationId: 1, Version: 1}}, types.ErrInvalidVersion},
		{"requires the acceptance time in whole seconds", []types.EcosystemAcceptance{{EcosystemId: 7, CorporationId: 1, Version: 1, Accepted: accepted.Add(time.Millisecond)}}, types.ErrInvalidVersion},
		{"rejects a duplicate pair", []types.EcosystemAcceptance{valid, valid}, types.ErrInvalidSubject},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gs := types.DefaultGenesis()
			gs.EcosystemAcceptances = tc.accs
			if tc.err == nil {
				require.NoError(t, gs.Validate())
				return
			}
			require.ErrorIs(t, gs.Validate(), tc.err)
		})
	}
}
