package lib

import (
	"context"
	"fmt"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cschema "github.com/verana-labs/verana-node/x/cs/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// QueryEcosystem gets an ecosystem by ID
func QueryEcosystem(client cosmosclient.Client, ctx context.Context, trID uint64) (*ectypes.QueryGetEcosystemResponse, error) {
	queryClient := ectypes.NewQueryClient(client.Context())
	return queryClient.GetEcosystem(ctx, &ectypes.QueryGetEcosystemRequest{
		Id: trID,
	})
}

// QueryCorporation fetches a corporation by its id.
func QueryCorporation(client cosmosclient.Client, ctx context.Context, corpID uint64) (*cotypes.QueryGetCorporationResponse, error) {
	qc := cotypes.NewQueryClient(client.Context())
	return qc.GetCorporation(ctx, &cotypes.QueryGetCorporationRequest{CorporationId: corpID})
}

// ListCorporations lists corporations up to responseMaxSize results.
func ListCorporations(client cosmosclient.Client, ctx context.Context, responseMaxSize uint32) (*cotypes.QueryListCorporationsResponse, error) {
	qc := cotypes.NewQueryClient(client.Context())
	return qc.ListCorporations(ctx, &cotypes.QueryListCorporationsRequest{ResponseMaxSize: responseMaxSize})
}

// ResolveCorporationIDByAddress resolves a corporation_id from its policy_address.
func ResolveCorporationIDByAddress(client cosmosclient.Client, ctx context.Context, policyAddress string) (uint64, error) {
	resp, err := ListCorporations(client, ctx, 1000)
	if err != nil {
		return 0, err
	}
	for _, co := range resp.Corporations {
		if co.PolicyAddress == policyAddress {
			return co.Id, nil
		}
	}
	return 0, fmt.Errorf("no corporation found for policy_address %s", policyAddress)
}

// QueryGFV fetches a GovernanceFrameworkVersion by its id.
func QueryGFV(client cosmosclient.Client, ctx context.Context, gfvID uint64) (*gftypes.QueryGetGovernanceFrameworkVersionResponse, error) {
	qc := gftypes.NewQueryClient(client.Context())
	return qc.GetGovernanceFrameworkVersion(ctx, &gftypes.QueryGetGovernanceFrameworkVersionRequest{Id: gfvID})
}

// ListGFVs lists the GovernanceFrameworkVersions of a corporation or an
// ecosystem through its Get query. Exactly one of corporationID / ecosystemID
// must be non-zero.
func ListGFVs(client cosmosclient.Client, ctx context.Context, corporationID, ecosystemID uint64, activeOnly bool) ([]gftypes.GovernanceFrameworkVersionWithDocs, error) {
	if ecosystemID != 0 {
		resp, err := ectypes.NewQueryClient(client.Context()).GetEcosystem(ctx, &ectypes.QueryGetEcosystemRequest{Id: ecosystemID, ActiveGfOnly: activeOnly})
		if err != nil {
			return nil, err
		}
		return resp.Ecosystem.Versions, nil
	}
	resp, err := cotypes.NewQueryClient(client.Context()).GetCorporation(ctx, &cotypes.QueryGetCorporationRequest{CorporationId: corporationID, ActiveGfOnly: activeOnly})
	if err != nil {
		return nil, err
	}
	return resp.Corporation.Versions, nil
}

// ListCredentialSchemas lists credential schemas
func ListCredentialSchemas(client cosmosclient.Client, ctx context.Context, responseMaxSize uint32) (*cschema.QueryListCredentialSchemasResponse, error) {
	csClient := cschema.NewQueryClient(client.Context())
	return csClient.ListCredentialSchemas(ctx, &cschema.QueryListCredentialSchemasRequest{
		ResponseMaxSize: responseMaxSize,
	})
}

// QueryCredentialSchema queries for a credential schema by ID
func QueryCredentialSchema(client cosmosclient.Client, ctx context.Context, csID uint64) (*cschema.QueryGetCredentialSchemaResponse, error) {
	csQueryClient := cschema.NewQueryClient(client.Context())
	return csQueryClient.GetCredentialSchema(ctx, &cschema.QueryGetCredentialSchemaRequest{
		Id: csID,
	})
}

// VerifyEcosystem verifies an ecosystem exists with expected properties
func VerifyEcosystem(client cosmosclient.Client, ctx context.Context, trID uint64, expectedVid string) bool {
	vid, err := EcosystemVid(client, ctx, trID)
	if err != nil {
		fmt.Printf("❌ Ecosystem verification failed: %v\n", err)
		return false
	}
	if vid != expectedVid {
		fmt.Printf("❌ Ecosystem verification failed: Expected identifier %s, got %s\n", expectedVid, vid)
		return false
	}
	fmt.Printf("✅ Verified Ecosystem ID %d is identified by %s\n", trID, expectedVid)
	return true
}

// EcosystemVid returns the identifier of the service entry an ecosystem points to.
func EcosystemVid(client cosmosclient.Client, ctx context.Context, trID uint64) (string, error) {
	resp, err := QueryEcosystem(client, ctx, trID)
	if err != nil {
		return "", err
	}
	vs, err := vstypes.NewQueryClient(client.Context()).GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: resp.Ecosystem.VsId})
	if err != nil {
		return "", fmt.Errorf("service entry %d: %w", resp.Ecosystem.VsId, err)
	}
	return vs.VerifiableService.Vid, nil
}

// VerifyCredentialSchema verifies a credential schema exists with expected properties
func VerifyCredentialSchema(client cosmosclient.Client, ctx context.Context, csID uint64, expectedTrID uint64) bool {
	resp, err := QueryCredentialSchema(client, ctx, csID)
	if err != nil {
		fmt.Printf("❌ Credential Schema verification failed: %v\n", err)
		return false
	}

	// Verify Ecosystem ID matches what we expect
	if resp.Schema.EcosystemId != expectedTrID {
		fmt.Printf("❌ Credential Schema verification failed: Expected Ecosystem ID %d, got %d\n",
			expectedTrID, resp.Schema.EcosystemId)
		return false
	}

	fmt.Printf("✅ Verified Credential Schema ID %d exists with expected Ecosystem ID %d\n",
		csID, resp.Schema.EcosystemId)
	return true
}
