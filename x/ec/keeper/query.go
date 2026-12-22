package keeper

import (
	"context"

	"cosmossdk.io/collections"
	"cosmossdk.io/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/util/validation"
	"github.com/verana-labs/verana-node/x/ec/types"
)

var _ types.QueryServer = queryServer{}

type queryServer struct{ k Keeper }

func NewQueryServerImpl(k Keeper) types.QueryServer { return queryServer{k: k} }

// GetEcosystem implements MOD-ES-QRY-1.
func (qs queryServer) GetEcosystem(ctx context.Context, req *types.QueryGetEcosystemRequest) (*types.QueryGetEcosystemResponse, error) {
	if req == nil || req.Id == 0 {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}
	if len(req.PreferredLanguage) > validation.MaxLanguageTagLength {
		return nil, status.Errorf(codes.InvalidArgument, "preferred_language must be at most %d characters", validation.MaxLanguageTagLength)
	}
	ec, err := qs.k.GetEcosystem(ctx, req.Id)
	if err != nil {
		if errors.IsOf(err, types.ErrEcosystemNotFound) {
			return nil, status.Error(codes.NotFound, "ecosystem not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	out, err := qs.buildWithVersions(ctx, ec, req.ActiveGfOnly, req.PreferredLanguage)
	if err != nil {
		return nil, err
	}
	return &types.QueryGetEcosystemResponse{Ecosystem: *out}, nil
}

// Params implements MOD-ES-QRY-3.
func (qs queryServer) Params(ctx context.Context, _ *types.QueryParamsRequest) (*types.QueryParamsResponse, error) {
	params, err := qs.k.Params.Get(ctx)
	if err != nil {
		if errors.IsOf(err, collections.ErrNotFound) {
			return &types.QueryParamsResponse{Params: types.Params{}}, nil
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &types.QueryParamsResponse{Params: params}, nil
}

// buildWithVersions assembles the EcosystemWithVersions response shape.
// Nested GFV+GFD come from x/gf via gfKeeper.ListVersionsByEcosystem.
func (qs queryServer) buildWithVersions(ctx context.Context, ec types.Ecosystem, activeOnly bool, preferredLang string) (*types.EcosystemWithVersions, error) {
	versions, err := qs.k.gfKeeper.ListVersionsByEcosystem(ctx, ec.Id, ec.Language, ec.ActiveVersion, activeOnly, preferredLang)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &types.EcosystemWithVersions{
		Id:                 ec.Id,
		VsId:               ec.VsId,
		Created:            ec.Created,
		Archived:           ec.Archived,
		Language:           ec.Language,
		ActiveVersion:      ec.ActiveVersion,
		AcceptanceDeadline: ec.AcceptanceDeadline,
		Versions:           versions,
	}, nil
}
