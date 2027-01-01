package journeys

import (
	"context"
	"fmt"
	"strconv"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

// RunCorpCGFJourney implements Journey 003: Corp CGF lifecycle (AddGFD + IncreaseGFV + GF queries).
// ecosystemID=0 targets the corporation's own CGF (Corp A from Journey 001).
// [MOD-GF-MSG-1] AddGovernanceFrameworkDocument, [MOD-GF-MSG-2] IncreaseActiveGovernanceFrameworkVersion,
// [MOD-GF-QRY-1] GetGovernanceFrameworkVersion; versions nested in Get Corporation.
// Versions are relative to Corp A's active version, so the journey runs again on the same chain.
// Depends on Journey 001.
func RunCorpCGFJourney(ctx context.Context, client cosmosclient.Client) error {
	fmt.Println("Starting Journey 003: Corp A CGF — AddGFD + IncreaseGFV + GF Queries")
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	fees, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}

	setup := lib.LoadJourneyResult("journey001")
	var corpID uint64
	fmt.Sscanf(setup.EcosystemID, "%d", &corpID)
	corpA := &lib.Corporation{ID: corpID, Policy: setup.GroupPolicyAddr, Delegate: lib.GetAccount(client, corpADelegate), DelegateAddr: setup.DelegateAddr}
	fmt.Printf("  Corp ID:  %d\n", corpID)
	fmt.Printf("  Policy:   %s\n", corpA.Policy)
	fmt.Printf("  Delegate: %s\n", corpA.DelegateAddr)

	params, err := lib.GfParams(client, ctx)
	if err != nil {
		return err
	}
	grace := params.Params.GfAcceptanceGraceMin
	co, err := lib.QueryCorporation(client, ctx, corpID)
	if err != nil {
		return err
	}
	active := co.Corporation.ActiveVersion
	v2, v3 := active+1, active+2
	sri := "sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2"
	add := func(lang string, v uint32) (uint64, error) {
		evs, _, err := gfAddDoc(client, ctx, corpA, 0, lang, fmt.Sprintf("https://example.com/corp-a-cgf-v%d-%s.pdf", v, lang), sri, v)
		return evs.First(gftypes.EventTypeAddGovernanceFrameworkDocument).Uint(gftypes.AttributeKeyGFVersionID), err
	}
	increase := func() (uint64, error) {
		evs, _, err := gfIncrease(client, ctx, corpA, 0, grace)
		return evs.First(gftypes.EventTypeIncreaseActiveGovernanceFrameworkVersion).Uint(gftypes.AttributeKeyGFVersionID), err
	}

	// Step 1: AddGFD of the next version for Corp CGF (ecosystemID=0) [MOD-GF-MSG-1]
	fmt.Printf("\n--- Step 1: AddGFD v%d for Corp CGF (ecosystemID=0) ---\n", v2)
	policyBefore := c.Balance(client, ctx, corpA.Policy)
	gfv2, err := add("en", v2)
	if err != nil {
		return fmt.Errorf("step 1 failed: %w", err)
	}
	c.Check("Step 1: the corporation paid gf_document_creation_fee", policyBefore.Sub(c.Balance(client, ctx, corpA.Policy)).Equal(fees.GfDocument), policyBefore, fees.GfDocument)
	v, err := gfGetVersion(client, ctx, gfv2, "")
	c.Check(fmt.Sprintf("Step 1: CGF draft v%d of Corp A, not active, with its document", v2), err == nil && v.CorporationId == corpID && v.EcosystemId == 0 &&
		v.Version == v2 && v.ActiveSince == nil && gfDoc(v, "en") != nil, err, v)

	// Step 1b: skipping a version must abort [MOD-GF-MSG-1]
	fmt.Println("\n--- Step 1b: AddGFD skipping a version (expect failure) ---")
	_, err = add("en", v2+2)
	c.Check("Step 1b: version skip rejected", lib.ErrIs(err, gftypes.ErrInvalidVersion, fmt.Sprintf("version must be %d", v2+1)), err)

	// Step 1c: French translation of the draft
	fmt.Println("\n--- Step 1c: AddGFD French translation ---")
	_, err = add("fr", v2)
	v, _ = gfGetVersion(client, ctx, gfv2, "")
	c.Check(fmt.Sprintf("Step 1c: CGF v%d has its English and French documents", v2), err == nil && v != nil && len(v.Documents) == 2 && gfDoc(v, "fr") != nil, err, v)

	// Step 2: IncreaseActiveGovernanceFrameworkVersion [MOD-GF-MSG-2]
	fmt.Printf("\n--- Step 2: IncreaseActiveGFVersion → v%d ---\n", v2)
	activated, err := increase()
	if err != nil {
		return fmt.Errorf("step 2 failed: %w", err)
	}
	co, _ = lib.QueryCorporation(client, ctx, corpID)
	v, _ = gfGetVersion(client, ctx, gfv2, "")
	c.Check(fmt.Sprintf("Step 2: Corp A active version %d with an acceptance deadline", v2), activated == gfv2 && co != nil && co.Corporation.ActiveVersion == v2 &&
		co.Corporation.AcceptanceDeadline != nil && v != nil && v.ActiveSince != nil, co, v)

	// Step 2b: IncreaseGFV again without a next document must abort [MOD-GF-MSG-2]
	fmt.Println("\n--- Step 2b: IncreaseGFV without a next doc (expect failure) ---")
	_, err = increase()
	c.Check("Step 2b: IncreaseGFV without next doc rejected", lib.ErrIs(err, gftypes.ErrNoActivatableVersion, fmt.Sprintf("no GFV for next version %d", v3)), err)

	// Step 3: add the following version and increase to it
	fmt.Printf("\n--- Step 3: AddGFD v%d + IncreaseGFV → v%d ---\n", v3, v3)
	gfv3, err := add("en", v3)
	if err != nil {
		return fmt.Errorf("step 3 AddGFD failed: %w", err)
	}
	if _, err := increase(); err != nil {
		return fmt.Errorf("step 3 IncreaseGFV failed: %w", err)
	}
	co, _ = lib.QueryCorporation(client, ctx, corpID)
	c.Check(fmt.Sprintf("Step 3: CGF active version now %d", v3), co != nil && co.Corporation.ActiveVersion == v3, co)

	// Step 4: Corp A's versions, nested in Get Corporation [MOD-CO-QRY-1]
	fmt.Println("\n--- Step 4: GFVs of Corp A ---")
	versions, err := lib.ListGFVs(client, ctx, corpID, 0, false)
	if err != nil {
		return fmt.Errorf("step 4 ListGFVs failed: %w", err)
	}
	allActive := true
	for _, gfv := range versions {
		fmt.Printf("  GFV ID=%d version=%d active=%v\n", gfv.Id, gfv.Version, gfv.ActiveSince != nil)
		allActive = allActive && gfv.ActiveSince != nil && gfv.CorporationId == corpID
	}
	c.Check(fmt.Sprintf("Step 4: Corp A lists versions 1 to %d, all activated", v3), uint32(len(versions)) == v3 && gfTopVersion(versions) == v3 && allActive, versions)

	// Step 4b: active_gf_only=true — only the active version
	fmt.Println("\n--- Step 4b: GFVs of Corp A, active only ---")
	activeVersions, err := lib.ListGFVs(client, ctx, corpID, 0, true)
	c.Check("Step 4b: activeOnly=true returns the active version alone", err == nil && len(activeVersions) == 1 && activeVersions[0].Version == v3 &&
		activeVersions[0].Id == gfv3, err, activeVersions)

	// Step 5: GetGovernanceFrameworkVersion [MOD-GF-QRY-1]
	fmt.Println("\n--- Step 5: GetGovernanceFrameworkVersion ---")
	if len(versions) > 0 {
		gfvResp, err := lib.QueryGFV(client, ctx, versions[0].Id)
		c.Check("Step 5: GetGFV returns the listed version with its documents", err == nil && gfvResp.Version.Id == versions[0].Id &&
			gfvResp.Version.Version == versions[0].Version && gfvResp.Version.CorporationId == corpID && len(gfvResp.Version.Documents) > 0, err)
	}

	// Save the id of the version activated last for downstream journeys
	result := lib.LoadJourneyResult("journey001")
	result.GFV2Id = strconv.FormatUint(gfv3, 10)
	lib.SaveJourneyResult("journey001", result)

	if err := c.Err(); err != nil {
		return err
	}
	fmt.Println("\n========================================")
	fmt.Println("Journey 003 completed successfully!")
	fmt.Println("Corp CGF lifecycle: AddGFD, IncreaseGFV, queries all verified.")
	fmt.Println("========================================")
	return nil
}
