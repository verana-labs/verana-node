package journeys

import (
	"context"
	"fmt"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

// RunEcGFAddGFDJourney implements Journey 021: AddGovernanceFrameworkDocument for ec-alpha.
// [MOD-GF-MSG-1] — ecosystemID=ec-alpha, various language + version combos, relative to its active version.
// Depends on Journey 020.
func RunEcGFAddGFDJourney(ctx context.Context, client cosmosclient.Client) error {
	fmt.Println("Starting Journey 021: AddGFD for ec-alpha")
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	fees, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}

	setup001 := lib.LoadJourneyResult("journey001")
	setup020 := lib.LoadJourneyResult("journey020")
	var corpID, ecID uint64
	fmt.Sscanf(setup001.EcosystemID, "%d", &corpID)
	fmt.Sscanf(setup020.EcosystemID, "%d", &ecID)
	corpA := &lib.Corporation{ID: corpID, Policy: setup001.GroupPolicyAddr, Delegate: lib.GetAccount(client, corpADelegate), DelegateAddr: setup001.DelegateAddr}
	fmt.Printf("  ec-alpha ID: %d\n", ecID)
	fmt.Printf("  Policy:      %s\n", corpA.Policy)

	eco, err := lib.QueryEcosystem(client, ctx, ecID)
	if err != nil {
		return err
	}
	active := eco.Ecosystem.ActiveVersion
	v2, v3 := active+1, active+2
	sri := "sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2"
	add := func(lang string, v uint32) (uint64, error) {
		evs, _, err := gfAddDoc(client, ctx, corpA, ecID, lang, fmt.Sprintf("https://example.com/ec-alpha-gf-v%d-%s.pdf", v, lang), sri, v)
		return evs.First(gftypes.EventTypeAddGovernanceFrameworkDocument).Uint(gftypes.AttributeKeyGFVersionID), err
	}

	// Step 1: AddGFD of the next version (English) for ec-alpha [MOD-GF-MSG-1]
	fmt.Printf("\n--- Step 1: AddGFD v%d English for ec-alpha ---\n", v2)
	policyBefore := c.Balance(client, ctx, corpA.Policy)
	gfv2, err := add("en", v2)
	if err != nil {
		return fmt.Errorf("step 1 failed: %w", err)
	}
	// A new document pays gf_document_creation_fee; the delegate pays the transaction fee.
	policyAfter := c.Balance(client, ctx, corpA.Policy)
	c.Check("Step 1: the corporation paid gf_document_creation_fee", policyBefore.Sub(policyAfter).Equal(fees.GfDocument), policyBefore, " -> ", policyAfter)
	v, err := gfGetVersion(client, ctx, gfv2, "")
	c.Check(fmt.Sprintf("Step 1: ec-alpha draft v%d, not active, with its English document", v2), err == nil && v.EcosystemId == ecID && v.CorporationId == 0 &&
		v.Version == v2 && v.ActiveSince == nil && gfDoc(v, "en") != nil, err, v)

	// Step 1a: a document that replaces the existing one pays no creation fee
	fmt.Println("\n--- Step 1a: replace the English document (no creation fee) ---")
	_, _, err = gfAddDoc(client, ctx, corpA, ecID, "en", fmt.Sprintf("https://example.com/ec-alpha-gf-v%d-en-bis.pdf", v2), sri, v2)
	c.Check("Step 1a: the replaced document cost the corporation nothing", err == nil && c.Balance(client, ctx, corpA.Policy).Equal(policyAfter), err)

	// Step 1b: a version that skips ahead must abort
	fmt.Println("\n--- Step 1b: AddGFD skipping a version (expect failure) ---")
	_, err = add("en", v2+2)
	c.Check("Step 1b: version skip rejected", lib.ErrIs(err, gftypes.ErrInvalidVersion, fmt.Sprintf("version must be %d", v2+1)), err)

	// Step 2: additional languages of the draft
	fmt.Printf("\n--- Step 2: AddGFD v%d French + Spanish translations ---\n", v2)
	for _, lang := range []string{"fr", "es"} {
		_, err = add(lang, v2)
		c.Check(fmt.Sprintf("Step 2: added ec-alpha GFD v%d (language=%s)", v2, lang), err == nil, err)
	}
	v, _ = gfGetVersion(client, ctx, gfv2, "")
	c.Check(fmt.Sprintf("Step 2: ec-alpha v%d has its three documents", v2), v != nil && len(v.Documents) == 3 && gfDoc(v, "fr") != nil && gfDoc(v, "es") != nil, v)

	// Step 3: the following version (for Journey 022)
	fmt.Printf("\n--- Step 3: AddGFD v%d English (for use in Journey 022) ---\n", v3)
	gfv3, err := add("en", v3)
	if err != nil {
		return fmt.Errorf("step 3 AddGFD failed: %w", err)
	}
	c.Check(fmt.Sprintf("Step 3: ec-alpha draft v%d ready for IncreaseGFV", v3), gfv3 > 0 && gfv3 != gfv2)

	// Step 4: ec-alpha's versions
	fmt.Println("\n--- Step 4: ListGFVs for ec-alpha ---")
	versions, err := lib.ListGFVs(client, ctx, 0, ecID, false)
	for _, gfv := range versions {
		fmt.Printf("  GFV ID=%d version=%d active=%v\n", gfv.Id, gfv.Version, gfv.ActiveSince != nil)
	}
	eco, _ = lib.QueryEcosystem(client, ctx, ecID)
	c.Check(fmt.Sprintf("Step 4: ec-alpha lists versions 1 to %d, active version unchanged", v3), err == nil && uint32(len(versions)) == v3 &&
		gfTopVersion(versions) == v3 && eco != nil && eco.Ecosystem.ActiveVersion == active, err, versions)

	if err := c.Err(); err != nil {
		return err
	}
	fmt.Println("\n========================================")
	fmt.Println("Journey 021 completed successfully!")
	fmt.Println("ec-alpha GFDs of the next two versions added, version-skip rejection verified.")
	fmt.Println("========================================")
	return nil
}
