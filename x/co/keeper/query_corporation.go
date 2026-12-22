package keeper

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/util/validation"
	"github.com/verana-labs/verana-node/x/co/types"
)

// GetCorporation implements MOD-CO-QRY-1.
func (q querier) GetCorporation(goCtx context.Context, req *types.QueryGetCorporationRequest) (*types.QueryGetCorporationResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "empty request")
	}
	if req.CorporationId == 0 {
		return nil, status.Error(codes.InvalidArgument, "corporation_id must be > 0")
	}
	if len(req.PreferredLanguage) > validation.MaxLanguageTagLength {
		return nil, status.Errorf(codes.InvalidArgument, "preferred_language must be at most %d characters", validation.MaxLanguageTagLength)
	}
	co, err := q.Keeper.GetCorporation(goCtx, req.CorporationId)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "corporation %d not found", req.CorporationId)
	}
	versions, err := q.gfKeeper.ListVersionsByCorporation(goCtx, co.Id, co.Language, co.ActiveVersion, req.ActiveGfOnly, req.PreferredLanguage)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list gf versions: %v", err)
	}
	return &types.QueryGetCorporationResponse{
		Corporation: types.CorporationWithGF{
			Id:                   co.Id,
			PolicyAddress:        co.PolicyAddress,
			VsId:                 co.VsId,
			Created:              co.Created,
			Language:             co.Language,
			ActiveVersion:        co.ActiveVersion,
			Versions:             versions,
			SponsorCorporationId: co.SponsorCorporationId,
			AcceptedNgfVersion:   co.AcceptedNgfVersion,
			AcceptanceDeadline:   co.AcceptanceDeadline,
		},
	}, nil
}
