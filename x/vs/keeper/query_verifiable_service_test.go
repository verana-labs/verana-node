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

func TestGetVerifiableServiceQuery(t *testing.T) {
	f := initFixture(t)
	qs := keeper.NewQueryServerImpl(f.keeper)
	id := f.register(t, 7, vid1, "")

	byID, err := qs.GetVerifiableService(f.ctx, &types.QueryGetVerifiableServiceRequest{Id: id})
	require.NoError(t, err)
	require.Equal(t, vid1, byID.VerifiableService.Vid)
	byVid, err := qs.GetVerifiableService(f.ctx, &types.QueryGetVerifiableServiceRequest{Vid: vid1})
	require.NoError(t, err)
	require.Equal(t, byID, byVid)

	for _, req := range []*types.QueryGetVerifiableServiceRequest{nil, {}, {Id: id, Vid: vid1}} {
		_, err = qs.GetVerifiableService(f.ctx, req)
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	}
	_, err = qs.GetVerifiableService(f.ctx, &types.QueryGetVerifiableServiceRequest{Id: 9})
	require.Equal(t, codes.NotFound, status.Code(err))
	_, err = qs.GetVerifiableService(f.ctx, &types.QueryGetVerifiableServiceRequest{Vid: "did:web:unknown.example"})
	require.Equal(t, codes.NotFound, status.Code(err))
}

func TestListVerifiableServicesQuery(t *testing.T) {
	f := initFixture(t)
	qs := keeper.NewQueryServerImpl(f.keeper)
	account := addr(3, false).String()
	f.register(t, 7, "did:web:a.example", account)
	f.register(t, 7, "did:web:b.example", "")
	f.register(t, 7, "did:web:c.example", account)
	f.register(t, 8, "did:web:d.example", addr(4, false).String())

	resp, err := qs.ListVerifiableServices(f.ctx, &types.QueryListVerifiableServicesRequest{VsAccount: account})
	require.NoError(t, err)
	require.Len(t, resp.VerifiableServices, 2)
	require.Equal(t, uint64(1), resp.VerifiableServices[0].Id)
	require.Equal(t, uint64(3), resp.VerifiableServices[1].Id)

	resp, err = qs.ListVerifiableServices(f.ctx, &types.QueryListVerifiableServicesRequest{VsAccount: account, ResponseMaxSize: 1})
	require.NoError(t, err)
	require.Len(t, resp.VerifiableServices, 1)
	require.Equal(t, uint64(1), resp.VerifiableServices[0].Id)

	resp, err = qs.ListVerifiableServices(f.ctx, &types.QueryListVerifiableServicesRequest{VsAccount: addr(5, false).String()})
	require.NoError(t, err)
	require.Empty(t, resp.VerifiableServices)

	for _, req := range []*types.QueryListVerifiableServicesRequest{
		nil, {}, {VsAccount: "bad"}, {VsAccount: account, ResponseMaxSize: 1025},
	} {
		_, err = qs.ListVerifiableServices(f.ctx, req)
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	}
}

// A budget whose cycle has ended is returned as AUTHZ-CHECK-3 step 5 would
// reset it, without writing it.
func TestGetVerifiableServiceQuery_BudgetCycle(t *testing.T) {
	f := initFixture(t)
	now := f.ctx.BlockTime()
	period := 2 * time.Hour
	ended, running := now.Add(-time.Hour), now.Add(time.Hour)
	limit, spent := sdk.NewCoins(sdk.NewInt64Coin("uvna", 10)), sdk.NewCoins(sdk.NewInt64Coin("uvna", 4))
	entry := func(id uint64, vid string) types.VerifiableService {
		return types.VerifiableService{Id: id, CorporationId: 7, Vid: vid, VsAccount: addr(3, false).String(), Created: now,
			MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, Period: &period}
	}
	gs := types.DefaultGenesis()
	gs.VerifiableServices = []types.VerifiableService{entry(1, vid1), entry(2, "did:web:b.example")}
	gs.VsAccountBudgets = []types.VsAccountBudget{
		{VsId: 1, SpendLimit: limit, RemainingSpend: spent, Expiration: &ended},
		{VsId: 2, SpendLimit: limit, RemainingSpend: spent, Expiration: &running},
	}
	gs.NextVerifiableServiceId = 3
	require.NoError(t, f.keeper.InitGenesis(f.ctx, *gs))
	qs := keeper.NewQueryServerImpl(f.keeper)

	// The expiration is computed from the query's block time, in stored precision.
	q := f.ctx.WithBlockTime(now.Add(700 * time.Millisecond))
	got, err := qs.GetVerifiableService(q, &types.QueryGetVerifiableServiceRequest{Id: 1})
	require.NoError(t, err)
	next := now.Add(period)
	require.Equal(t, &types.VsAccountBudget{VsId: 1, SpendLimit: limit, RemainingSpend: limit, Expiration: &next}, got.Budget)
	stored, _, err := f.keeper.GetVsAccountBudget(f.ctx, 1)
	require.NoError(t, err)
	require.Equal(t, spent, stored.RemainingSpend)

	got, err = qs.GetVerifiableService(f.ctx, &types.QueryGetVerifiableServiceRequest{Id: 2})
	require.NoError(t, err)
	require.Equal(t, &gs.VsAccountBudgets[1], got.Budget)
}
