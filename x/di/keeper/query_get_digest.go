package keeper

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/x/di/types"
)

// GetDigest implements [MOD-DI-QRY-1] Get Digest.
func (q queryServer) GetDigest(ctx context.Context, req *types.QueryGetDigestRequest) (*types.QueryGetDigestResponse, error) {
	if req == nil || len(req.Digest) == 0 {
		return nil, status.Error(codes.InvalidArgument, "digest must not be empty")
	}
	r, err := q.k.getDigest(ctx, req.Digest)
	if errors.Is(err, types.ErrDigestNotFound) {
		return nil, status.Error(codes.NotFound, "digest not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	d := r.Digest(req.Digest)
	return &types.QueryGetDigestResponse{Digest: &d}, nil
}
