package keeper

import (
	"context"
	"fmt"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/verana-labs/verana-node/x/cs/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var _ types.QueryServer = Keeper{}

func (k Keeper) ListCredentialSchemas(goCtx context.Context, req *types.QueryListCredentialSchemasRequest) (*types.QueryListCredentialSchemasResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request")
	}

	ctx := sdk.UnwrapSDKContext(goCtx)

	// Validate response_max_size
	if req.ResponseMaxSize == 0 {
		req.ResponseMaxSize = 64
	}
	if req.ResponseMaxSize > 1024 {
		return nil, status.Error(codes.InvalidArgument, "response_max_size must be between 1 and 1024")
	}

	// [MOD-CS-QRY-1-3] ordered by id: the key order of the store
	var schemas []types.CredentialSchema
	err := k.CredentialSchema.Walk(ctx, nil, func(id uint64, r types.CredentialSchemaRecord) (bool, error) {
		if req.EcosystemId != 0 && r.EcosystemId != req.EcosystemId {
			return false, nil
		}
		if req.OnlyActive && r.Archived {
			return false, nil
		}
		schemas = append(schemas, r.CredentialSchema(id))
		return len(schemas) == int(req.ResponseMaxSize), nil
	})
	if err != nil {
		return nil, err
	}

	// Ensure canonical $id only on the returned page, not every matched schema.
	for i := range schemas {
		schemaWithCanonicalID, err := types.EnsureCanonicalID(schemas[i].JsonSchema, ctx.ChainID(), schemas[i].Id)
		if err != nil {
			return nil, status.Error(codes.Internal, fmt.Sprintf("failed to ensure canonical ID: %v", err))
		}
		schemas[i].JsonSchema = schemaWithCanonicalID
	}

	return &types.QueryListCredentialSchemasResponse{
		Schemas: schemas,
	}, nil
}

func (k Keeper) GetCredentialSchema(goCtx context.Context, req *types.QueryGetCredentialSchemaRequest) (*types.QueryGetCredentialSchemaResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request")
	}

	ctx := sdk.UnwrapSDKContext(goCtx)

	schema, err := k.GetCredentialSchemaById(ctx, req.Id)
	if err != nil {
		return nil, status.Error(codes.NotFound, "credential schema not found")
	}

	// Ensure canonical $id is present in the JSON schema
	schemaWithCanonicalID, err := types.EnsureCanonicalID(schema.JsonSchema, ctx.ChainID(), schema.Id)
	if err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to ensure canonical ID: %v", err))
	}
	schema.JsonSchema = schemaWithCanonicalID

	return &types.QueryGetCredentialSchemaResponse{
		Schema: schema,
	}, nil
}

func (k Keeper) RenderJsonSchema(goCtx context.Context, req *types.QueryRenderJsonSchemaRequest) (*types.QueryRenderJsonSchemaResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request")
	}

	ctx := sdk.UnwrapSDKContext(goCtx)

	schema, err := k.CredentialSchema.Get(ctx, req.Id)
	if err != nil {
		return nil, status.Error(codes.NotFound, "credential schema not found")
	}

	// Ensure canonical $id is present in the JSON schema
	schemaWithCanonicalID, err := types.EnsureCanonicalID(schema.JsonSchema, ctx.ChainID(), req.Id)
	if err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to ensure canonical ID: %v", err))
	}

	// Apply full JCS canonicalization (RFC 8785): sorted keys, no insignificant whitespace
	canonicalized, err := types.CanonicalizeJCS(schemaWithCanonicalID)
	if err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to JCS-canonicalize schema: %v", err))
	}

	return &types.QueryRenderJsonSchemaResponse{
		Schema: canonicalized,
	}, nil
}
