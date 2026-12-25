package journeys

import (
	"context"
	"fmt"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
)

// RunEcosystemQueriesJourney implements Journey 025: Comprehensive EC + GF query coverage.
// [MOD-EC-QUERY-1] GetEcosystem,
// [MOD-GF-QUERY-1] GetGFV, versions nested in Get Ecosystem / Get Corporation.
// Depends on Journey 020-022 (ec-alpha created, GFD added, GFV increased).
func RunEcosystemQueriesJourney(ctx context.Context, client cosmosclient.Client) error {
	fmt.Println("Starting Journey 025: EC + GF Query Coverage")

	setup001 := lib.LoadJourneyResult("journey001")
	setup020 := lib.LoadJourneyResult("journey020")

	var ecID uint64
	fmt.Sscanf(setup020.EcosystemID, "%d", &ecID)

	var corpID uint64
	fmt.Sscanf(setup001.EcosystemID, "%d", &corpID)

	fmt.Printf("  Corp ID:     %d\n", corpID)
	fmt.Printf("  ec-alpha ID: %d\n", ecID)

	// =========================================================================
	// Step 1: GetEcosystem — happy path and not-found [MOD-EC-QUERY-1]
	// =========================================================================
	fmt.Println("\n--- Step 1: GetEcosystem ---")
	ecResp, err := lib.QueryEcosystem(client, ctx, ecID)
	if err != nil {
		return fmt.Errorf("step 1 GetEcosystem failed: %w", err)
	}
	fmt.Printf("✅ Step 1: ID=%d vs_id=%d language=%s active_version=%d archived=%v\n",
		ecID,
		ecResp.Ecosystem.VsId,
		ecResp.Ecosystem.Language,
		ecResp.Ecosystem.ActiveVersion,
		ecResp.Ecosystem.Archived,
	)

	_, err = lib.QueryEcosystem(client, ctx, 999999)
	if err := expectNotFound("step 1b", err); err != nil {
		return err
	}
	fmt.Printf("✅ Step 1b: Non-existent ecosystem returned error: %v\n", err)

	// =========================================================================
	// Step 3: ListCredentialSchemas — cross-module sanity
	// =========================================================================
	fmt.Println("\n--- Step 3: ListCredentialSchemas ---")
	csResp, err := lib.ListCredentialSchemas(client, ctx, 100)
	if err != nil {
		return fmt.Errorf("step 3 ListCredentialSchemas failed: %w", err)
	}
	fmt.Printf("✅ Step 3: ListCredentialSchemas returned %d schema(s)\n", len(csResp.Schemas))

	// =========================================================================
	// Step 4: ListGFVs for ec-alpha [MOD-GF-QUERY-2]
	// =========================================================================
	fmt.Println("\n--- Step 4: ListGFVs for ec-alpha (all) ---")
	gfvResp, err := lib.ListGFVs(client, ctx, 0, ecID, false)
	if err != nil {
		return fmt.Errorf("step 4 ListGFVs failed: %w", err)
	}
	fmt.Printf("✅ Step 4: ListGFVs returned %d GFV(s) for ec-alpha\n", len(gfvResp))
	for _, gfv := range gfvResp {
		isActive := gfv.ActiveSince != nil
		fmt.Printf("  GFV ID=%d version=%d active=%v\n", gfv.Id, gfv.Version, isActive)
	}

	fmt.Println("\n--- Step 4b: ListGFVs for ec-alpha (activeOnly=true) ---")
	activeResp, err := lib.ListGFVs(client, ctx, 0, ecID, true)
	if err != nil {
		return fmt.Errorf("step 4b ListGFVs(activeOnly) failed: %w", err)
	}
	for _, gfv := range activeResp {
		if gfv.ActiveSince == nil {
			return fmt.Errorf("step 4b failed: inactive GFV returned with activeOnly=true")
		}
	}
	if len(activeResp) != 1 || activeResp[0].Version != ecResp.Ecosystem.ActiveVersion {
		return fmt.Errorf("step 4b failed: [MOD-ES-QRY-1-3] active_gf_only must return the active version only, got %d version(s)", len(activeResp))
	}
	fmt.Printf("✅ Step 4b: activeOnly=true returned %d GFV(s), all active\n", len(activeResp))

	// Step 4c: ListGFVs for Corp A CGF
	fmt.Printf("\n--- Step 4c: ListGFVs for Corp A CGF (corp_id=%d, ecosystem_id=0) ---\n", corpID)
	corpGFVResp, err := lib.ListGFVs(client, ctx, corpID, 0, false)
	if err != nil {
		return fmt.Errorf("step 4c ListGFVs(corp) failed: %w", err)
	}
	fmt.Printf("✅ Step 4c: Corp A CGF has %d GFV(s)\n", len(corpGFVResp))

	// =========================================================================
	// Step 5: GetGovernanceFrameworkVersion [MOD-GF-QUERY-1]
	// =========================================================================
	fmt.Println("\n--- Step 5: GetGovernanceFrameworkVersion (active GFV of ec-alpha) ---")
	if len(activeResp) > 0 {
		gfvID := activeResp[0].Id
		singleGFVResp, err := lib.QueryGFV(client, ctx, gfvID)
		if err != nil {
			return fmt.Errorf("step 5 GetGFV failed: %w", err)
		}
		isActive := singleGFVResp.Version.ActiveSince != nil
		fmt.Printf("✅ Step 5: GFV ID=%d version=%d active=%v docs=%d\n",
			singleGFVResp.Version.Id,
			singleGFVResp.Version.Version,
			isActive,
			len(singleGFVResp.Version.Documents),
		)
	}

	// Step 5b: GetGFV with non-existent ID
	fmt.Println("\n--- Step 5b: GetGFV with non-existent ID (expect error) ---")
	_, err = lib.QueryGFV(client, ctx, 999999)
	if err := expectNotFound("step 5b", err); err != nil {
		return err
	}
	fmt.Printf("✅ Step 5b: Non-existent GFV returned error: %v\n", err)

	fmt.Println("\n========================================")
	fmt.Println("Journey 025 completed successfully!")
	fmt.Println("Full EC + GF query coverage: GetEcosystem, GetGFV, ListGFVs all verified.")
	fmt.Println("========================================")

	return nil
}
