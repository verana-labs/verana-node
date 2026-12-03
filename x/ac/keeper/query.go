package keeper

import (
	"context"
	"errors"
	"slices"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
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

// FindBeneficiaries implements [MOD-AC-QRY-4].
func (q queryServer) FindBeneficiaries(goCtx context.Context, req *types.QueryFindBeneficiariesRequest) (*types.QueryFindBeneficiariesResponse, error) {
	if req == nil || (req.IssuerAccreditationId == 0) == (req.IssuerVsId == 0) {
		return nil, status.Error(codes.InvalidArgument, "exactly one of issuer_accreditation_id and issuer_vs_id is required")
	}
	if (req.VerifierAccreditationId != 0 && req.VerifierVsId != 0) || (!req.Verification && (req.VerifierAccreditationId != 0 || req.VerifierVsId != 0)) {
		return nil, status.Error(codes.InvalidArgument, "a presentation names at most one verifier reference, an issuance none")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()
	cs, err := q.k.cs.GetCredentialSchemaById(ctx, req.SchemaId)
	if err != nil {
		return nil, queryError(err)
	}
	var issuer, verifier *entry
	if req.IssuerAccreditationId != 0 {
		if issuer, err = q.k.referencedEntry(ctx, req.IssuerAccreditationId, cs.Id, tdtypes.AccreditationRole_ISSUER, now); err != nil {
			return nil, queryError(err)
		}
	} else if err := q.k.checkServiceReference(ctx, req.IssuerVsId, cs.Id, tdtypes.AccreditationRole_ISSUER, now); err != nil {
		return nil, queryError(err)
	}
	if req.VerifierVsId != 0 {
		if err := q.k.checkServiceReference(ctx, req.VerifierVsId, cs.Id, tdtypes.AccreditationRole_VERIFIER, now); err != nil {
			return nil, queryError(err)
		}
	}
	if req.VerifierAccreditationId != 0 {
		if verifier, err = q.k.referencedEntry(ctx, req.VerifierAccreditationId, cs.Id, tdtypes.AccreditationRole_VERIFIER, now); err != nil {
			return nil, queryError(err)
		}
		active, err := q.k.IsActive(ctx, &verifier.r, now)
		if err != nil {
			return nil, queryError(err)
		}
		if !active {
			return nil, status.Errorf(codes.InvalidArgument, "verifier accreditation %d is not active", req.VerifierAccreditationId)
		}
	}
	set, err := q.k.findBeneficiaries(ctx, &cs, req.Verification, issuer, verifier, now)
	if err != nil {
		return nil, queryError(err)
	}
	out := make([]types.Accreditation, len(set))
	for i := range set {
		if out[i], err = q.k.view(ctx, set[i].id, &set[i].r); err != nil {
			return nil, queryError(err)
		}
	}
	return &types.QueryFindBeneficiariesResponse{Accreditations: out}, nil
}

func queryError(err error) error {
	switch {
	case errors.Is(err, collections.ErrNotFound), errors.Is(err, cstypes.ErrCredentialSchemaNotFound), errors.Is(err, types.ErrAccreditationNotFound),
		errors.Is(err, vstypes.ErrVerifiableServiceNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errorsmod.IsOf(err, types.ErrInvalidAccreditation, types.ErrInvalidExchange):
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return status.Error(codes.Internal, err.Error())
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
