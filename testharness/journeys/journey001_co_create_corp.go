package journeys

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

const (
	corpAAdminName   = "corp_a_admin"
	corpAMember1Name = "corp_a_member1"
	corpAMember2Name = "corp_a_member2"
	corpADelegate    = "corp_a_delegate"
)

func getOrCreateCorpAAccount(client cosmosclient.Client, name string) cosmosaccount.Account {
	account, err := client.Account(name)
	if err == nil {
		return account
	}
	account, _, err = client.AccountRegistry.Create(name)
	if err != nil {
		panic(fmt.Sprintf("failed to create account %s: %v", name, err))
	}
	fmt.Printf("  Created new account %s\n", name)
	return account
}

// RunCorpCreateJourney implements Journey 001: Create Corporation A and bootstrap delegate authorization.
// [MOD-CO-MSG-1] CreateCorporation + [MOD-DE-MSG-1] GrantDelegateAuthorization (bootstrap path).
func RunCorpCreateJourney(ctx context.Context, client cosmosclient.Client) error {
	fmt.Println("Starting Journey 001: CreateCorporation (Corp A) + Bootstrap Delegate Authz")

	// =========================================================================
	// Step 1: Create and fund accounts
	// =========================================================================
	fmt.Println("\n--- Step 1: Create and fund accounts ---")

	adminAccount := getOrCreateCorpAAccount(client, corpAAdminName)
	member1Account := getOrCreateCorpAAccount(client, corpAMember1Name)
	member2Account := getOrCreateCorpAAccount(client, corpAMember2Name)
	delegateAccount := getOrCreateCorpAAccount(client, corpADelegate)

	adminAddr, _ := adminAccount.Address(lib.GetAddressPrefix())
	member1Addr, _ := member1Account.Address(lib.GetAddressPrefix())
	member2Addr, _ := member2Account.Address(lib.GetAddressPrefix())
	delegateAddr, _ := delegateAccount.Address(lib.GetAddressPrefix())

	fmt.Printf("  Admin:    %s\n", adminAddr)
	fmt.Printf("  Member1:  %s\n", member1Addr)
	fmt.Printf("  Member2:  %s\n", member2Addr)
	fmt.Printf("  Delegate: %s\n", delegateAddr)

	fundAmount := math.NewInt(50000000) // 50 VNA each
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, adminAddr, lib.Uvna(fundAmount)); err != nil {
		return err
	}
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, member1Addr, lib.Uvna(fundAmount)); err != nil {
		return err
	}
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, member2Addr, lib.Uvna(fundAmount)); err != nil {
		return err
	}
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, delegateAddr, lib.Uvna(fundAmount)); err != nil {
		return err
	}
	fmt.Println("✅ Step 1: All accounts funded with 50 VNA")

	// =========================================================================
	// Step 2: Negative test — malformed VID
	// =========================================================================
	fmt.Println("\n--- Step 2: Negative test — malformed VID (expect failure) ---")
	// The spec [MOD-CO-MSG-1-2-1] requires the vid to be an RFC 3986 URI.
	cooluser := lib.GetAccount(client, lib.COOLUSER_NAME)
	_, _, err := lib.CreateCorporation(
		client, ctx, cooluser,
		[]string{adminAddr, member1Addr, member2Addr},
		"2", 300*time.Second,
		"not-a-valid-vid",
		"en",
		"https://example.com/corp-a-cgf-v1.pdf",
		"sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2",
	)
	if !lib.ErrIs(err, vstypes.ErrInvalidVid, "is not an RFC 3986 URI") {
		return fmt.Errorf("step 2: expected the malformed VID to be refused, got %v", err)
	}
	fmt.Printf("✅ Step 2: Correctly rejected malformed VID: %v\n", err)

	// =========================================================================
	// Step 3: CreateCorporation (Corp A) — group + policy + MOD-CO registration
	// =========================================================================
	fmt.Println("\n--- Step 3: CreateCorporation (Corp A) ---")

	corpVid := fmt.Sprintf("did:example:corp-a-%d", time.Now().UnixNano())
	corpID, policyAddr, err := lib.CreateCorporation(
		client, ctx, adminAccount,
		[]string{adminAddr, member1Addr, member2Addr},
		"2", 300*time.Second,
		corpVid,
		"en",
		"https://example.com/corp-a-cgf-v1.pdf",
		"sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2",
	)
	if err != nil {
		return fmt.Errorf("step 3 failed: %w", err)
	}
	fmt.Printf("✅ Step 3: Corp A created — ID=%d policy=%s VID=%s\n", corpID, policyAddr, corpVid)

	// Fund the group policy address so it can pay for future transactions.
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, policyAddr, lib.Uvna(math.NewInt(50000000))); err != nil {
		return err
	}
	fmt.Printf("✅ Step 3: Funded policy address %s with 50 VNA\n", policyAddr)

	// =========================================================================
	// Step 4: Verify corporation exists via query [MOD-CO-QUERY-1]
	// =========================================================================
	fmt.Println("\n--- Step 4: Verify corporation via query ---")
	corpResp, err := lib.QueryCorporation(client, ctx, corpID)
	if err != nil {
		return fmt.Errorf("step 4 query failed: %w", err)
	}
	vsResp, err := lib.QueryVerifiableService(client, ctx, corpResp.Corporation.VsId)
	if err != nil {
		return fmt.Errorf("step 4 service entry query failed: %w", err)
	}
	if vsResp.VerifiableService.Vid != corpVid || vsResp.VerifiableService.CorporationId != corpID {
		return fmt.Errorf("step 4 verification failed: expected entry %s of corporation %d, got %s of %d",
			corpVid, corpID, vsResp.VerifiableService.Vid, vsResp.VerifiableService.CorporationId)
	}
	fmt.Printf("✅ Step 4: Verified Corp A ID=%d vs_id=%d vid=%s language=%s\n",
		corpID, corpResp.Corporation.VsId, vsResp.VerifiableService.Vid, corpResp.Corporation.Language)

	// Step 4b: the entry, its acceptance of the network framework in force and its first framework version.
	ngf, err := coNgfVersion(client, ctx)
	if err != nil {
		return err
	}
	co := corpResp.Corporation
	if co.PolicyAddress != policyAddr || co.Language != "en" || co.ActiveVersion != 1 || co.AcceptedNgfVersion != ngf ||
		co.SponsorCorporationId != 0 || co.AcceptanceDeadline != nil {
		return fmt.Errorf("step 4b failed: unexpected corporation entry %+v", co)
	}
	if len(co.Versions) != 1 || co.Versions[0].Version != 1 || co.Versions[0].ActiveSince == nil || len(co.Versions[0].Documents) != 1 ||
		co.Versions[0].Documents[0].Url != "https://example.com/corp-a-cgf-v1.pdf" || co.Versions[0].Documents[0].Language != "en" {
		return fmt.Errorf("step 4b failed: unexpected governance framework %+v", co.Versions)
	}
	fmt.Printf("✅ Step 4b: Corp A accepted NGF version %d, active CGF version 1 with its document\n", ngf)

	// =========================================================================
	// Step 5: Bootstrap delegate authorization [MOD-DE-MSG-1] — Delegate="" path
	// =========================================================================
	fmt.Println("\n--- Step 5: Bootstrap delegate authz (Delegate=empty → bypass AUTHZ-CHECK) ---")
	err = lib.GrantDelegateAuthorizationViaGroup(
		client, ctx, adminAccount, member1Account,
		policyAddr, delegateAddr, delegateAddr,
		[]detypes.MsgType{
			detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM,
			detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE,
			detypes.MsgType_MSG_TYPE_UPDATE_ECOSYSTEM,
			detypes.MsgType_MSG_TYPE_ARCHIVE_ECOSYSTEM,
			detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT,
			detypes.MsgType_MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION,
			detypes.MsgType_MSG_TYPE_UPDATE_CORPORATION,
		},
	)
	if err != nil {
		return fmt.Errorf("step 5 failed: %w", err)
	}
	fmt.Printf("✅ Step 5: Bootstrapped delegate authz for %s\n", delegateAddr)

	// =========================================================================
	// Save results for downstream journeys (002, 003, 020-025)
	// =========================================================================
	result := lib.JourneyResult{
		EcosystemID:     strconv.FormatUint(corpID, 10),
		DID:             corpVid,
		GroupPolicyAddr: policyAddr,
		DelegateAddr:    delegateAddr,
		AdminAddr:       adminAddr,
		Member1Addr:     member1Addr,
		Member2Addr:     member2Addr,
	}
	lib.SaveJourneyResult("journey001", result)

	fmt.Println("\n========================================")
	fmt.Println("Journey 001 completed successfully!")
	fmt.Println("Corp A created. Delegate authz bootstrapped.")
	fmt.Println("========================================")

	return nil
}
