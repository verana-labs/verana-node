package journeys

import (
	"context"
	"fmt"
	"strconv"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
)

// RunEcosystemCreateJourney implements Journey 020: CreateEcosystem (ec-alpha) for Corp A.
// [MOD-EC-MSG-1] CreateEcosystem — fail-then-pass pattern plus query verification.
// Depends on Journey 001 (Corp A + delegate authz).
func RunEcosystemCreateJourney(ctx context.Context, client cosmosclient.Client) error {
	fmt.Println("Starting Journey 020: CreateEcosystem (ec-alpha for Corp A)")
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	fees, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}

	setup := lib.LoadJourneyResult("journey001")
	policyAddr := setup.GroupPolicyAddr
	delegateAccount := lib.GetAccount(client, corpADelegate)
	delegateAddr := setup.DelegateAddr

	fmt.Printf("  Policy Addr: %s\n", policyAddr)
	fmt.Printf("  Delegate:    %s\n", delegateAddr)

	// =========================================================================
	// Step 1: CreateEcosystem without authorization (expect failure)
	// =========================================================================
	fmt.Println("\n--- Step 1: Unauthorized caller tries CreateEcosystem (expect failure) ---")
	cooluser := lib.GetAccount(client, lib.COOLUSER_NAME)
	unauthorizedDID := lib.GenerateUniqueDID(client, ctx)
	_, err = lib.CreateEcosystemWithAuthority(
		client, ctx, cooluser, policyAddr,
		unauthorizedDID,
		"https://example.com/ec-alpha-v1.pdf",
		"sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2",
		"en",
	)
	if err := expectAuthorizationError("step 1", err, detypes.ErrAuthzNotFound); err != nil {
		return err
	}
	fmt.Printf("✅ Step 1: Correctly rejected unauthorized CreateEcosystem: %v\n", err)

	// =========================================================================
	// Step 2: CreateEcosystem with authorized delegate [MOD-EC-MSG-1]
	// =========================================================================
	fmt.Println("\n--- Step 2: Authorized delegate creates ec-alpha ---")
	ecAlphaDID := lib.GenerateUniqueDID(client, ctx)
	policyBefore, err := lib.BalanceOf(client, ctx, policyAddr, "uvna")
	if err != nil {
		return err
	}
	ecIDStr, err := lib.CreateEcosystemWithAuthority(
		client, ctx, delegateAccount, policyAddr,
		ecAlphaDID,
		"https://example.com/ec-alpha-v1.pdf",
		"sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2",
		"en",
	)
	if err != nil {
		return fmt.Errorf("step 2 failed: %w", err)
	}
	ecID, _ := strconv.ParseUint(ecIDStr, 10, 64)
	fmt.Printf("✅ Step 2: ec-alpha created — ID=%d DID=%s\n", ecID, ecAlphaDID)

	// The helper registers the ecosystem's service entry first: the corporation pays vs_creation_fee, ecosystem_creation_fee
	// and gf_document_creation_fee, and its delegate the transaction fees.
	policyAfter, err := lib.BalanceOf(client, ctx, policyAddr, "uvna")
	if err != nil {
		return err
	}
	fee := fees.Service.Add(fees.Ecosystem).Add(fees.GfDocument)
	if !policyBefore.Sub(policyAfter).Equal(fee) {
		return fmt.Errorf("step 2: expected the corporation to pay %s, paid %s", fee, policyBefore.Sub(policyAfter))
	}
	fmt.Printf("✅ Step 2: the corporation paid the creation fees %s uvna\n", fee)

	// =========================================================================
	// Step 3: GetEcosystem [MOD-EC-QUERY-1]
	// =========================================================================
	fmt.Println("\n--- Step 3: GetEcosystem ---")
	ecResp, err := lib.QueryEcosystem(client, ctx, ecID)
	if err != nil {
		return fmt.Errorf("step 3 GetEcosystem failed: %w", err)
	}
	if !lib.VerifyEcosystem(client, ctx, ecID, ecAlphaDID) {
		return fmt.Errorf("step 3 failed: identifier mismatch")
	}
	fmt.Printf("✅ Step 3: GetEcosystem ID=%d vs_id=%d language=%s active_version=%d\n",
		ecID, ecResp.Ecosystem.VsId, ecResp.Ecosystem.Language, ecResp.Ecosystem.ActiveVersion)
	e := ecResp.Ecosystem
	if e.Archived || e.Language != "en" || e.ActiveVersion != 1 || e.AcceptanceDeadline != nil || len(e.Versions) != 1 ||
		e.Versions[0].Version != 1 || e.Versions[0].ActiveSince == nil || len(e.Versions[0].Documents) != 1 {
		return fmt.Errorf("step 3 failed: [MOD-ES-MSG-1-3] new ecosystem state: %v", e)
	}
	fmt.Println("✅ Step 3: not archived, active_version 1 active since creation, one document in its language")

	// Step 3b: GetEcosystem with non-existent ID (expect error)
	fmt.Println("\n--- Step 3b: GetEcosystem with non-existent ID (expect error) ---")
	_, err = lib.QueryEcosystem(client, ctx, 999999)
	if err := expectNotFound("step 3b", err); err != nil {
		return err
	}
	fmt.Printf("✅ Step 3b: Correctly returned error for non-existent ecosystem: %v\n", err)

	// =========================================================================
	// Save results
	// =========================================================================
	result := lib.LoadJourneyResult("journey001")
	result.EcAlphaId = strconv.FormatUint(ecID, 10)
	lib.SaveJourneyResult("journey001", result)

	lib.SaveJourneyResult("journey020", lib.JourneyResult{
		EcosystemID: strconv.FormatUint(ecID, 10),
		DID:         ecAlphaDID,
	})

	fmt.Println("\n========================================")
	fmt.Println("Journey 020 completed successfully!")
	fmt.Println("ec-alpha created and verified via GetEcosystem.")
	fmt.Println("========================================")

	return nil
}
