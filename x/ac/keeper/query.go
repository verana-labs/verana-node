package keeper

import (
	"context"
	"errors"
	"slices"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/x/ac/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

const (
	defaultResponseMaxSize = 64
	maxResponseMaxSize     = 1024
)

type queryServer struct {
	k Keeper
}

var _ types.QueryServer = queryServer{}

// NewQueryServerImpl returns an implementation of the QueryServer interface
// for the provided Keeper.
func NewQueryServerImpl(k Keeper) types.QueryServer {
	return queryServer{k: k}
}

// Params implements [MOD-AC-QRY-6].
func (q queryServer) Params(ctx context.Context, req *types.QueryParamsRequest) (*types.QueryParamsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request")
	}
	params, err := q.k.Params.Get(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &types.QueryParamsResponse{Params: params}, nil
}

// GetAccreditation implements [MOD-AC-QRY-2]; a due entry is absent.
func (q queryServer) GetAccreditation(ctx context.Context, req *types.QueryGetAccreditationRequest) (*types.QueryGetAccreditationResponse, error) {
	if req == nil || req.Id == 0 {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}
	r, err := q.k.GetCurrentAccreditation(ctx, req.Id)
	if errors.Is(err, types.ErrAccreditationNotFound) {
		return nil, status.Error(codes.NotFound, err.Error())
	}
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	a, err := q.k.view(ctx, req.Id, &r)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &types.QueryGetAccreditationResponse{Accreditation: a}, nil
}

// ListAccreditations implements [MOD-AC-QRY-1]: the entries of the deposits whose
// key starts with vs_id, or with vs_id and schema_id, filtered, ordered by id.
// A due entry is not current.
func (q queryServer) ListAccreditations(ctx context.Context, req *types.QueryListAccreditationsRequest) (*types.QueryListAccreditationsResponse, error) {
	if req == nil || req.VsId == 0 {
		return nil, status.Error(codes.InvalidArgument, "vs_id is required")
	}
	size := req.ResponseMaxSize
	if size == 0 {
		size = defaultResponseMaxSize
	}
	if size > maxResponseMaxSize {
		return nil, status.Errorf(codes.InvalidArgument, "response_max_size must be between 1 and %d", maxResponseMaxSize)
	}
	if _, ok := tdtypes.AccreditationRole_name[int32(req.Role)]; !ok {
		return nil, status.Errorf(codes.InvalidArgument, "invalid role %d", req.Role)
	}

	var ids []uint64
	err := q.k.td.WalkServiceParticipations(ctx, req.VsId, req.SchemaId, func(d tdtypes.ParticipationTrustDeposit) (bool, error) {
		if req.Role == tdtypes.AccreditationRole_UNSPECIFIED || d.Role == req.Role {
			ids = append(ids, d.AccreditationIds...)
		}
		return false, nil
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	slices.Sort(ids)

	now := sdk.UnwrapSDKContext(ctx).BlockTime()
	out := make([]types.Accreditation, 0, min(len(ids), int(size)))
	for _, id := range ids {
		if len(out) == int(size) {
			break
		}
		r, err := q.k.GetCurrentAccreditation(ctx, id)
		if errors.Is(err, types.ErrAccreditationNotFound) {
			continue
		}
		if err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
		if req.OnlyValid {
			active, err := q.k.IsActive(ctx, &r, now)
			if err != nil {
				return nil, status.Error(codes.Internal, err.Error())
			}
			if !active {
				continue
			}
		}
		a, err := q.k.view(ctx, id, &r)
		if err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
		out = append(out, a)
	}
	return &types.QueryListAccreditationsResponse{Accreditations: out}, nil
}

// view renders the stored entry in its API form; the summary digest takes the
// digest algorithm of its schema.
func (k Keeper) view(ctx context.Context, id uint64, r *types.AccreditationRecord) (types.Accreditation, error) {
	alg, err := k.digestAlgorithm(ctx, r.SchemaId, len(r.OnboardingSummaryDigest) > 0)
	if err != nil {
		return types.Accreditation{}, err
	}
	return r.Accreditation(k.addressCodec, id, alg)
}

// digestAlgorithm returns the digest algorithm of schemaID when the entry has a summary digest.
func (k Keeper) digestAlgorithm(ctx context.Context, schemaID uint64, hasDigest bool) (string, error) {
	if !hasDigest {
		return "", nil
	}
	cs, err := k.cs.GetCredentialSchemaById(sdk.UnwrapSDKContext(ctx), schemaID)
	if err != nil {
		return "", err
	}
	return cs.DigestAlgorithm, nil
}
