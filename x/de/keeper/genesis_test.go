package keeper_test

import (
	"strings"
	"testing"
	"time"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/de/types"

	"github.com/stretchr/testify/require"
)

func TestGenesis_Sponsorships(t *testing.T) {
	exp := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	genesisState := types.GenesisState{
		Params: types.DefaultParams(),
		Sponsorships: []types.Sponsorship{
			{SponsorCorporationId: 1, SponsoredCorporationId: 2, CoversFees: true, Expiration: &exp, Created: exp.AddDate(-1, 0, 0)},
			{SponsorCorporationId: 3, SponsoredCorporationId: 1, SpendLimit: uvna(10), RemainingSpend: uvna(4), Created: exp.AddDate(-2, 0, 0)},
		},
	}

	f := initFixture(t)
	require.NoError(t, f.keeper.InitGenesis(f.ctx, genesisState))
	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, genesisState.Sponsorships, got.Sponsorships)
}

// InitChain does not run ValidateGenesis: InitGenesis refuses a sponsorship the runtime cannot hold.
func TestGenesis_InvalidSponsorship(t *testing.T) {
	zero, exp := time.Duration(0), time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	f := initFixture(t)
	err := f.keeper.InitGenesis(f.ctx, types.GenesisState{Params: types.DefaultParams(), Sponsorships: []types.Sponsorship{
		{SponsorCorporationId: 1, SponsoredCorporationId: 2, SpendLimit: uvna(10), RemainingSpend: uvna(10), Period: &zero, Expiration: &exp},
	}})
	require.ErrorContains(t, err, "period")
}

// Genesis import keys fee grants by the canonical spelling.
func TestGenesis_CanonicalAccounts(t *testing.T) {
	grantee := acc("grantee_genesis_____")
	f := initFixture(t)
	require.NoError(t, f.keeper.InitGenesis(f.ctx, types.GenesisState{
		Params:    types.DefaultParams(),
		FeeGrants: []types.FeeGrant{{GrantorCorporationId: 1, Grantee: strings.ToUpper(grantee), MsgTypes: []types.MsgType{mtEcosystem}}},
	}))

	has, err := f.keeper.FeeGrants.Has(f.ctx, collections.Join(uint64(1), grantee))
	require.NoError(t, err)
	require.True(t, has)

	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, grantee, got.FeeGrants[0].Grantee)
}

func TestGenesis_DelegateAuthorizations(t *testing.T) {
	exp := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	period := time.Hour
	das := []types.DelegateAuthorization{
		{CorporationId: 1, Delegate: acc("delegate_b__________"), MsgTypes: []types.MsgType{mtEcosystem}, AcceptedCgfVersion: 2},
		{CorporationId: 2, Delegate: acc("delegate_a__________"), MsgTypes: []types.MsgType{mtSchema},
			SpendLimit: uvna(5), RemainingSpend: uvna(3), Expiration: &exp, Period: &period},
	}

	f := initFixture(t)
	require.NoError(t, f.keeper.InitGenesis(f.ctx, types.GenesisState{Params: types.DefaultParams(), DelegateAuthorizations: das}))
	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, das, got.DelegateAuthorizations)
}

// A FeeGrant entry that ended by expiry is carried: only its x/feegrant allowance is dropped.
func TestGenesis_KeepsEndedFeeGrants(t *testing.T) {
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	before, after, period := now.Add(-time.Second), now.Add(time.Second), time.Hour
	grant := func(grantee string, exp *time.Time, period *time.Duration) types.FeeGrant {
		fg := types.FeeGrant{GrantorCorporationId: 1, Grantee: acc(grantee), MsgTypes: []types.MsgType{mtEcosystem}, Expiration: exp, Period: period}
		if period != nil {
			fg.SpendLimit, fg.RemainingSpend = uvna(10), uvna(10)
		}
		return fg
	}
	ended, atGenesis := grant("ended_______________", &before, nil), grant("at_genesis__________", &now, nil)
	periodic, live, open := grant("periodic____________", &before, &period), grant("live________________", &after, nil), grant("open________________", nil, nil)

	f := initFixture(t)
	ctx := sdk.UnwrapSDKContext(f.ctx).WithBlockTime(now)
	require.NoError(t, f.keeper.InitGenesis(ctx, types.GenesisState{Params: types.DefaultParams(), FeeGrants: []types.FeeGrant{ended, atGenesis, periodic, live, open}}))
	for fg, kept := range map[string]bool{ended.Grantee: true, atGenesis.Grantee: true, periodic.Grantee: true, live.Grantee: true, open.Grantee: true} {
		has, err := f.keeper.FeeGrants.Has(ctx, collections.Join(uint64(1), fg))
		require.NoError(t, err)
		require.Equal(t, kept, has, fg)
	}
}
