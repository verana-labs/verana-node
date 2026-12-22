package journeys

import (
	"context"
	"fmt"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// RunCorpQueriesJourney implements Journey 002: UpdateCorporation + CO query coverage.
// [MOD-CO-MSG-2] UpdateCorporation (fail-then-pass) and [MOD-CO-QUERY-1/2] queries.
// Depends on Journey 001.
func RunCorpQueriesJourney(ctx context.Context, client cosmosclient.Client) error {
	fmt.Println("Starting Journey 002: UpdateCorporation + CO Queries")

	setup := lib.LoadJourneyResult("journey001")
	policyAddr := setup.GroupPolicyAddr
	delegateAccount := lib.GetAccount(client, corpADelegate)
	delegateAddr := setup.DelegateAddr

	corpIDStr := setup.EcosystemID // reused field: stores the corporation ID for J001
	var corpID uint64
	fmt.Sscanf(corpIDStr, "%d", &corpID)

	fmt.Printf("  Corp ID:     %d\n", corpID)
	fmt.Printf("  Policy Addr: %s\n", policyAddr)
	fmt.Printf("  Delegate:    %s\n", delegateAddr)

	// =========================================================================
	// Step 1: GetCorporation [MOD-CO-QUERY-1]
	// =========================================================================
	fmt.Println("\n--- Step 1: GetCorporation ---")
	corpResp, err := lib.QueryCorporation(client, ctx, corpID)
	if err != nil {
		return fmt.Errorf("step 1 failed: %w", err)
	}
	fmt.Printf("✅ Step 1: Corp ID=%d vs_id=%d language=%s active_version=%d\n",
		corpID, corpResp.Corporation.VsId, corpResp.Corporation.Language, corpResp.Corporation.ActiveVersion)

	// Step 1b: GetCorporation with non-existent ID (expect error)
	fmt.Println("\n--- Step 1b: GetCorporation with non-existent ID (expect error) ---")
	_, err = lib.QueryCorporation(client, ctx, 999999)
	if err := expectNotFound("step 1b", err); err != nil {
		return err
	}
	fmt.Printf("✅ Step 1b: Correctly returned error for non-existent corp: %v\n", err)

	// =========================================================================
	// Step 3: UpdateCorporation fail-then-pass [MOD-CO-MSG-2]
	// =========================================================================
	fmt.Println("\n--- Step 3a: Delegate tries UpdateCorporation without UpdateCorporation authz (expect failure) ---")
	// Delegate has all authz except UpdateCorporation (bootstrapped in J001 for other msgs).
	// Actually J001 bootstrapped UpdateCorporation too — so here we test with a fresh account
	// that has no authz at all.
	cooluser := lib.GetAccount(client, lib.COOLUSER_NAME)
	vsID := corpResp.Corporation.VsId
	err = lib.UpdateCorporationWithAuthority(
		client, ctx, cooluser, policyAddr,
		vsID,
	)
	if err := expectAuthorizationError("step 3a", err, detypes.ErrAuthzNotFound); err != nil {
		return err
	}
	fmt.Printf("✅ Step 3a: Correctly rejected unauthorized UpdateCorporation: %v\n", err)

	// Step 3b: UpdateCorporation authz was bootstrapped in J001 — no re-grant needed.
	fmt.Println("\n--- Step 3b: UpdateCorporation authz already granted in Journey 001 ---")
	fmt.Println("✅ Step 3b: Skipping re-grant; delegate authz set in Journey 001")

	// Step 3c: a service entry the corporation does not own is refused
	fmt.Println("\n--- Step 3c: Authorized delegate names an entry the corporation does not own (expect failure) ---")
	err = lib.UpdateCorporationWithAuthority(client, ctx, delegateAccount, policyAddr, 999999)
	if !lib.ErrIs(err, cotypes.ErrVerifiableServiceNotOwned) && !lib.ErrIs(err, vstypes.ErrVerifiableServiceNotFound) {
		return fmt.Errorf("step 3c failed: expected rejection for an unknown verifiable service entry: %v", err)
	}
	fmt.Printf("✅ Step 3c: Correctly rejected an entry of no corporation: %v\n", err)

	// Step 3d: the corporation's own entry is accepted (no change, no event)
	fmt.Println("\n--- Step 3d: Authorized delegate names the corporation's own entry ---")
	if err := lib.UpdateCorporationWithAuthority(client, ctx, delegateAccount, policyAddr, vsID); err != nil {
		return fmt.Errorf("step 3d failed: %w", err)
	}
	corpResp2, err := lib.QueryCorporation(client, ctx, corpID)
	if err != nil {
		return fmt.Errorf("step 3d query failed: %w", err)
	}
	if corpResp2.Corporation.VsId != vsID {
		return fmt.Errorf("step 3d failed: expected vs_id %d, got %d", vsID, corpResp2.Corporation.VsId)
	}
	fmt.Printf("✅ Step 3d: UpdateCorporation succeeded, vs_id=%d\n", corpResp2.Corporation.VsId)

	// Step 3e: point Corp A at a second entry and back; each change emits the former and the new entry.
	fmt.Println("\n--- Step 3e: UpdateCorporation to a second entry and back ---")
	deposit, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return err
	}
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, policyAddr, lib.Uvna(deposit.AddRaw(1_000_000))); err != nil {
		return err
	}
	_, evs, err := lib.CoSend(client, ctx, delegateAccount, &vstypes.MsgRegisterVerifiableService{Corporation: policyAddr, Signer: delegateAddr, Vid: lib.GenerateUniqueDID(client, ctx)})
	if err != nil {
		return fmt.Errorf("step 3e register failed: %w", err)
	}
	second := evs.First("register_verifiable_service").Uint("vs_id")
	for _, step := range []struct{ from, to uint64 }{{vsID, second}, {second, vsID}} {
		_, evs, err = lib.CoSend(client, ctx, delegateAccount, &cotypes.MsgUpdateCorporation{Corporation: policyAddr, Signer: delegateAddr, VsId: step.to})
		if err != nil {
			return fmt.Errorf("step 3e failed: %w", err)
		}
		ev := evs.First(cotypes.EventTypeUpdateCorporation)
		co, err := lib.QueryCorporation(client, ctx, corpID)
		if err != nil {
			return err
		}
		if ev.Uint("corporation_id") != corpID || ev.Uint("former_vs_id") != step.from || ev.Uint("vs_id") != step.to || co.Corporation.VsId != step.to {
			return fmt.Errorf("step 3e failed: event %v, vs_id %d", ev, co.Corporation.VsId)
		}
	}
	fmt.Printf("✅ Step 3e: Corp A moved to entry %d and back to %d, with update_corporation events\n", second, vsID)

	// Step 3f: active_gf_only returns the active version only.
	only, err := lib.ListGFVs(client, ctx, corpID, 0, true)
	if err != nil || len(only) != 1 || only[0].Version != corpResp2.Corporation.ActiveVersion {
		return fmt.Errorf("step 3f failed: %v %v", err, only)
	}
	fmt.Printf("✅ Step 3f: active_gf_only returns version %d only\n", only[0].Version)

	fmt.Println("\n========================================")
	fmt.Println("Journey 002 completed successfully!")
	fmt.Println("UpdateCorporation tested. CO query coverage done.")
	fmt.Println("========================================")

	return nil
}
