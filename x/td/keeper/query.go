package keeper

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/x/td/types"
)

var _ types.QueryServer = Keeper{}

// GetTrustDeposit is [MOD-TD-QRY-1].
func (k Keeper) GetTrustDeposit(ctx context.Context, req *types.QueryGetTrustDepositRequest) (*types.QueryGetTrustDepositResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "empty request")
	}
	td, found, err := k.getTrustDeposit(ctx, req.CorporationId)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !found {
		return nil, status.Errorf(codes.NotFound, "trust deposit not found for corporation_id %d", req.CorporationId)
	}
	peg, err := k.TuPegValue.Get(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &types.QueryGetTrustDepositResponse{TrustDeposit: td, TuPegValue: peg}, nil
}

// GetParticipationTrustDeposit is [MOD-TD-QRY-4].
func (k Keeper) GetParticipationTrustDeposit(ctx context.Context, req *types.QueryGetParticipationTrustDepositRequest) (*types.QueryGetParticipationTrustDepositResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "empty request")
	}
	p := types.Participation{VsId: req.VsId, SchemaId: req.SchemaId, Role: req.Role}
	if err := p.Validate(); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	d, found, err := k.getParticipation(ctx, p)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !found {
		return nil, status.Errorf(codes.NotFound, "participation trust deposit not found for %s", p.String())
	}
	peg, err := k.TuPegValue.Get(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &types.QueryGetParticipationTrustDepositResponse{ParticipationTrustDeposit: d, TuPegValue: peg}, nil
}

// GetEcosystemBar is [MOD-TD-QRY-5].
func (k Keeper) GetEcosystemBar(ctx context.Context, req *types.QueryGetEcosystemBarRequest) (*types.QueryGetEcosystemBarResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "empty request")
	}
	bar, found, err := k.getEcosystemBar(ctx, req.EcosystemId, req.CorporationId)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !found {
		return nil, status.Errorf(codes.NotFound, "no ecosystem bar for ecosystem %d and corporation %d", req.EcosystemId, req.CorporationId)
	}
	return &types.QueryGetEcosystemBarResponse{EcosystemBar: bar}, nil
}
