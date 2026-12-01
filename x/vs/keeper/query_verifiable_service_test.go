package keeper_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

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
