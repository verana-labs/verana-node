package keeper_test

import (
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/vs/keeper"
	"github.com/verana-labs/verana-node/x/vs/types"
)

func TestGenesis(t *testing.T) {
	f := initFixture(t)
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	period := 2 * time.Hour
	cycleEnd := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	account := addr(3, false).String()
	gs := types.GenesisState{
		Params: types.NewParams(1, time.Hour, 2, 3),
		VerifiableServices: []types.VerifiableService{
			{Id: 2, CorporationId: 7, Vid: vid1, VsAccount: account, Created: created,
				MsgTypes:      []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST},
				Period:        &period,
				FeeSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 3))},
			{Id: 5, CorporationId: 8, Vid: "did:web:b.example", ReservedVid: "did:web:b-next.example", Created: created},
		},
		NextVerifiableServiceId: 6,
		VsAccountBudgets: []types.VsAccountBudget{
			{VsId: 2, SpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 10)), RemainingSpend: sdk.NewCoins(sdk.NewInt64Coin("uvna", 4)), Expiration: &cycleEnd},
		},
	}
	require.NoError(t, gs.Validate())
	f.de.allowances[delegateKey{7, account}] = sdk.NewCoins(sdk.NewInt64Coin("uvna", 3))
	require.NoError(t, f.keeper.InitGenesis(f.ctx, gs))

	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, &gs, got)

	// Indexes are rebuilt and the next registration continues the ids.
	qs := keeper.NewQueryServerImpl(f.keeper)
	resp, err := qs.GetVerifiableService(f.ctx, &types.QueryGetVerifiableServiceRequest{Vid: "did:web:b.example"})
	require.NoError(t, err)
	require.Equal(t, uint64(5), resp.VerifiableService.Id)
	require.Equal(t, "did:web:b-next.example", resp.VerifiableService.ReservedVid)
	require.Nil(t, resp.Budget)
	f.requireHeldBy(t, "did:web:b-next.example", 5)
	_, err = qs.GetVerifiableService(f.ctx, &types.QueryGetVerifiableServiceRequest{Vid: "did:web:b-next.example"})
	require.Equal(t, codes.NotFound, status.Code(err))
	require.ErrorIs(t, f.registerErr(9, "did:web:b-next.example"), types.ErrVidTaken)
	resp, err = qs.GetVerifiableService(f.ctx, &types.QueryGetVerifiableServiceRequest{Id: 2})
	require.NoError(t, err)
	require.Equal(t, &gs.VsAccountBudgets[0], resp.Budget)
	list, err := qs.ListVerifiableServices(f.ctx, &types.QueryListVerifiableServicesRequest{VsAccount: account})
	require.NoError(t, err)
	require.Len(t, list.VerifiableServices, 1)
	require.Equal(t, uint64(6), f.register(t, 7, "did:web:new.example", ""))
}

func TestGenesis_Default(t *testing.T) {
	f := initFixture(t)
	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Empty(t, got.VerifiableServices)
	require.Equal(t, uint64(1), got.NextVerifiableServiceId)
}

// The imported VS accounts must agree with x/de: their fee allowance totals the
// contributions of their entries, and none of them is a delegate.
func TestGenesis_VsAccountsAgreeWithDelegation(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	account := addr(3, false).String()
	uvna := func(n int64) sdk.Coins { return sdk.NewCoins(sdk.NewInt64Coin("uvna", n)) }
	entry := func(id uint64, vid string, fee sdk.Coins) types.VerifiableService {
		return types.VerifiableService{Id: id, CorporationId: 7, Vid: vid, VsAccount: account, Created: created,
			MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, FeeSpendLimit: fee}
	}
	unconfigured := func(vs types.VerifiableService) types.VerifiableService {
		vs.MsgTypes, vs.FeeSpendLimit = nil, nil
		return vs
	}
	unconfiguredOnly := []types.VerifiableService{unconfigured(entry(1, vid1, nil))}
	key := delegateKey{7, account}
	testCases := []struct {
		name      string
		entries   []types.VerifiableService
		allowance sdk.Coins
		setup     func(m *mockDelegation)
		err       error
	}{
		{"allowance totals the contributions", nil, uvna(5), nil, nil},
		{"allowance differs", nil, uvna(7), nil, types.ErrInvalidVerifiableService},
		{"no allowance", nil, nil, nil, types.ErrInvalidVerifiableService},
		{"VS account is a delegate", nil, uvna(5), func(m *mockDelegation) { m.authz[key] = true }, types.ErrInvalidVerifiableService},
		{"VS account holds the slot of a sponsorship", nil, uvna(5), func(m *mockDelegation) { m.slotTaken[key] = true }, detypes.ErrSponsorshipSlotTaken},
		{"an unconfigured VS account holds an allowance", unconfiguredOnly, uvna(5), nil, types.ErrInvalidVerifiableService},
		{"an unconfigured VS account is still not a delegate", unconfiguredOnly, nil, func(m *mockDelegation) { m.authz[key] = true }, types.ErrInvalidVerifiableService},
		{"an unconfigured VS account may be the policy of a sponsored corporation", unconfiguredOnly, nil, func(m *mockDelegation) { m.slotTaken[key] = true }, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			gs := types.DefaultGenesis()
			gs.VerifiableServices = []types.VerifiableService{entry(1, vid1, uvna(2)), entry(2, "did:web:b.example", uvna(3))}
			if tc.entries != nil {
				gs.VerifiableServices = tc.entries
			}
			gs.NextVerifiableServiceId = 3
			require.NoError(t, gs.Validate())
			f.de.allowances[key] = tc.allowance
			if tc.setup != nil {
				tc.setup(f.de)
			}
			err := f.keeper.InitGenesis(f.ctx, *gs)
			if tc.err == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tc.err)
			}
		})
	}
}

func TestInitGenesis_RefusesWhatValidateRefuses(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	entry := func(id, corp uint64, vid string) types.VerifiableService {
		return types.VerifiableService{Id: id, CorporationId: corp, Vid: vid, Created: created}
	}
	period, limit := time.Hour, sdk.NewCoins(sdk.NewInt64Coin("uvna", 5))
	configured := types.VerifiableService{Id: 1, CorporationId: 7, Vid: vid1, VsAccount: addr(3, false).String(), Created: created,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}}
	withPeriod := configured
	withPeriod.Period = &period
	for name, gs := range map[string]types.GenesisState{
		"id not below next":         {Params: types.DefaultParams(), VerifiableServices: []types.VerifiableService{entry(1, 8, vid1)}},
		"duplicate vid":             {Params: types.DefaultParams(), VerifiableServices: []types.VerifiableService{entry(1, 8, vid1), entry(2, 9, vid1)}, NextVerifiableServiceId: 3},
		"invalid vid":               {Params: types.DefaultParams(), VerifiableServices: []types.VerifiableService{entry(1, 8, "not a uri")}, NextVerifiableServiceId: 2},
		"invalid parameters":        {Params: types.Params{}, NextVerifiableServiceId: 1},
		"a period without a budget": {Params: types.DefaultParams(), VerifiableServices: []types.VerifiableService{withPeriod}, NextVerifiableServiceId: 2},
		"a budget without an entry": {Params: types.DefaultParams(), VerifiableServices: []types.VerifiableService{configured},
			VsAccountBudgets: []types.VsAccountBudget{{VsId: 2, SpendLimit: limit, RemainingSpend: limit}}, NextVerifiableServiceId: 2},
	} {
		t.Run(name, func(t *testing.T) {
			f := initFixture(t)
			want := gs.Validate()
			require.Error(t, want)
			require.EqualError(t, f.keeper.InitGenesis(f.ctx, gs), want.Error())
		})
	}
}

func TestInitGenesis_RefusesInvalidParams(t *testing.T) {
	f := initFixture(t)
	gs := *types.DefaultGenesis()
	gs.Params.VidRotationMaxTransition = 0
	require.ErrorIs(t, f.keeper.InitGenesis(f.ctx, gs), types.ErrInvalidParams)
}
