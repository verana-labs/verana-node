package keeper

import (
	"context"
	"errors"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/x/vs/types"
)

const (
	defaultResponseMaxSize = 64
	maxResponseMaxSize     = 1024
)

// GetVerifiableService implements [MOD-VS-QRY-1] Get Verifiable Service.
func (q queryServer) GetVerifiableService(ctx context.Context, req *types.QueryGetVerifiableServiceRequest) (*types.QueryGetVerifiableServiceResponse, error) {
	if req == nil || (req.Id == 0) == (req.Vid == "") {
		return nil, status.Error(codes.InvalidArgument, "exactly one of id and vid must be provided")
	}
	id := req.Id
	if req.Vid != "" {
		var err error
		id, err = q.k.ByVid.Get(ctx, vidKey(req.Vid))
		if errors.Is(err, collections.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "no verifiable service has vid %q", req.Vid)
		}
		if err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
	}
	vs, err := q.k.GetVerifiableService(ctx, id)
	if errors.Is(err, types.ErrVerifiableServiceNotFound) {
		return nil, status.Error(codes.NotFound, err.Error())
	}
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if req.Vid != "" && vs.Vid != req.Vid {
		return nil, status.Errorf(codes.NotFound, "no verifiable service has vid %q", req.Vid)
	}
	resp := &types.QueryGetVerifiableServiceResponse{VerifiableService: vs}
	b, found, err := q.k.GetVsAccountBudget(ctx, id)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if found {
		// The values AUTHZ-CHECK-3 step 5 would find, in their stored precision.
		b.ResetCycle(sdk.UnwrapSDKContext(ctx).BlockTime(), vs.Period)
		r := types.BudgetRecord(b)
		budget := r.VsAccountBudget(id)
		resp.Budget = &budget
	}
	return resp, nil
}

// ListVerifiableServices implements [MOD-VS-QRY-2] List Verifiable Services.
func (q queryServer) ListVerifiableServices(ctx context.Context, req *types.QueryListVerifiableServicesRequest) (*types.QueryListVerifiableServicesResponse, error) {
	if req == nil || req.VsAccount == "" {
		return nil, status.Error(codes.InvalidArgument, "vs_account must be provided")
	}
	account, err := q.k.addressCodec.StringToBytes(req.VsAccount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid vs_account: %s", err)
	}
	size := req.ResponseMaxSize
	if size == 0 {
		size = defaultResponseMaxSize
	}
	if size > maxResponseMaxSize {
		return nil, status.Errorf(codes.InvalidArgument, "response_max_size must be between 1 and %d", maxResponseMaxSize)
	}

	iter, err := q.k.ByVsAccount.Iterate(ctx, collections.NewPrefixedPairRange[sdk.AccAddress, uint64](account))
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	defer iter.Close()
	var list []types.VerifiableService
	for ; iter.Valid() && uint32(len(list)) < size; iter.Next() {
		key, err := iter.Key()
		if err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
		vs, err := q.k.GetVerifiableService(ctx, key.K2())
		if err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
		list = append(list, vs)
	}
	return &types.QueryListVerifiableServicesResponse{VerifiableServices: list}, nil
}
