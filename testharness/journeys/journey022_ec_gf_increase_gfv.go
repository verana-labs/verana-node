package journeys

import (
	"context"
	"fmt"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

// RunEcGFIncreaseGFVJourney implements Journey 022: IncreaseActiveGovernanceFrameworkVersion for ec-alpha.
// [MOD-GF-MSG-2] — increases to the two drafts Journey 021 added, then to a third one.
// Depends on Journey 021.
func RunEcGFIncreaseGFVJourney(ctx context.Context, client cosmosclient.Client) error {
	fmt.Println("Starting Journey 022: IncreaseActiveGFVersion for ec-alpha")
	var c lib.Checks

	setup001 := lib.LoadJourneyResult("journey001")
	setup020 := lib.LoadJourneyResult("journey020")
	var corpID, ecID uint64
	fmt.Sscanf(setup001.EcosystemID, "%d", &corpID)
	fmt.Sscanf(setup020.EcosystemID, "%d", &ecID)
	corpA := &lib.Corporation{ID: corpID, Policy: setup001.GroupPolicyAddr, Delegate: lib.GetAccount(client, corpADelegate), DelegateAddr: setup001.DelegateAddr}
	fmt.Printf("  ec-alpha ID: %d\n", ecID)
	fmt.Printf("  Policy:      %s\n", corpA.Policy)

	params, err := lib.GfParams(client, ctx)
	if err != nil {
		return err
	}
	grace := params.Params.GfAcceptanceGraceMin
	eco, err := lib.QueryEcosystem(client, ctx, ecID)
	if err != nil {
		return err
	}
	start := eco.Ecosystem.ActiveVersion
	sri := "sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2"
	// increase activates the next version and checks the ecosystem, its deadline and the version entry.
	increase := func(step string, want uint32) error {
		evs, at, err := gfIncrease(client, ctx, corpA, ecID, grace)
		if err != nil {
			return err
		}
		ev := evs.First(gftypes.EventTypeIncreaseActiveGovernanceFrameworkVersion)
		eco, qerr := lib.QueryEcosystem(client, ctx, ecID)
		v, verr := gfGetVersion(client, ctx, ev.Uint(gftypes.AttributeKeyGFVersionID), "")
		c.Check(fmt.Sprintf("%s: ec-alpha active version %d, deadline = activation + grace", step, want), qerr == nil && verr == nil &&
			eco.Ecosystem.ActiveVersion == want && eco.Ecosystem.AcceptanceDeadline != nil && eco.Ecosystem.AcceptanceDeadline.Equal(gfDeadline(at, grace)) &&
			v.Version == want && v.EcosystemId == ecID && v.ActiveSince != nil && v.ActiveSince.Equal(at.Truncate(time.Second)) && ev.Uint("ecosystem_id") == ecID, qerr, verr, ev)
		return nil
	}

	// Step 1: IncreaseActiveGFVersion to the first draft [MOD-GF-MSG-2]
	fmt.Printf("\n--- Step 1: IncreaseActiveGFVersion v%d → v%d ---\n", start, start+1)
	if err := increase("Step 1", start+1); err != nil {
		return fmt.Errorf("step 1 failed: %w", err)
	}

	// Step 2: IncreaseActiveGFVersion to the second draft [MOD-GF-MSG-2]
	fmt.Printf("\n--- Step 2: IncreaseActiveGFVersion v%d → v%d ---\n", start+1, start+2)
	if err := increase("Step 2", start+2); err != nil {
		return fmt.Errorf("step 2 failed: %w", err)
	}

	// Step 3: IncreaseGFV without a next document must abort [MOD-GF-MSG-2]
	fmt.Println("\n--- Step 3: IncreaseGFV with no next doc (expect failure) ---")
	_, _, err = gfIncrease(client, ctx, corpA, ecID, grace)
	c.Check("Step 3: IncreaseGFV without next doc rejected", lib.ErrIs(err, gftypes.ErrNoActivatableVersion, fmt.Sprintf("no GFV for next version %d", start+3)), err)

	// Step 4: AddGFD of a third version (en + fr), then IncreaseGFV
	v4 := start + 3
	for _, lang := range []string{"en", "fr"} {
		fmt.Printf("\n--- Step 4a: AddGFD v%d %s ---\n", v4, lang)
		_, _, err = gfAddDoc(client, ctx, corpA, ecID, lang, fmt.Sprintf("https://example.com/ec-alpha-gf-v%d-%s.pdf", v4, lang), sri, v4)
		c.Check(fmt.Sprintf("Step 4a: added ec-alpha GFD v%d (language=%s)", v4, lang), err == nil, err)
	}
	fmt.Printf("\n--- Step 4b: IncreaseGFV v%d → v%d ---\n", start+2, v4)
	if err := increase("Step 4b", v4); err != nil {
		return fmt.Errorf("step 4b IncreaseGFV failed: %w", err)
	}

	// Step 5: GetGovernanceFrameworkVersion for the active GFV [MOD-GF-QRY-1]
	fmt.Println("\n--- Step 5: GetGFV — list and fetch active one ---")
	listResp, err := lib.ListGFVs(client, ctx, 0, ecID, true)
	if err != nil || len(listResp) != 1 {
		return fmt.Errorf("step 5: active GFV of ec-alpha: %v %v", err, listResp)
	}
	gfvResp, err := lib.QueryGFV(client, ctx, listResp[0].Id)
	c.Check(fmt.Sprintf("Step 5: active GFV is v%d with its two documents", v4), err == nil && gfvResp.Version.Version == v4 && gfvResp.Version.ActiveSince != nil &&
		len(gfvResp.Version.Documents) == 2, err)

	if err := c.Err(); err != nil {
		return err
	}
	fmt.Println("\n========================================")
	fmt.Println("Journey 022 completed successfully!")
	fmt.Println("ec-alpha GF version increased three times; no-doc rejection verified.")
	fmt.Println("========================================")
	return nil
}
