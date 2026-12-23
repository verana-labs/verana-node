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
	cotypes "github.com/verana-labs/verana-node/x/co/types"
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
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	fees, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}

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
	// The spec [MOD-CO-MSG-1-2-1] requires the vid to be a DID in its one spelling.
	cooluser := lib.GetAccount(client, lib.COOLUSER_NAME)
	for _, bad := range []string{"not-a-valid-vid", "https://example.com/corp", "did:web:example.com#key-1", "DID:web:example.com", "did:web:example%2ecom", "did:web:a%2fb"} {
		_, _, _, err = lib.CreateCorporation(
			client, ctx, cooluser,
			[]string{adminAddr, member1Addr, member2Addr},
			"2", 300*time.Second,
			bad,
			"en",
			"https://example.com/corp-a-cgf-v1.pdf",
			"sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2",
		)
		if !lib.ErrIs(err, vstypes.ErrInvalidVid, "is not a DID") {
			return fmt.Errorf("step 2: expected the malformed VID %q to be refused, got %v", bad, err)
		}
		fmt.Printf("✅ Step 2: Correctly rejected malformed VID %q\n", bad)
	}

	// =========================================================================
	// Step 3: CreateCorporation (Corp A) — group + policy + MOD-CO registration
	// =========================================================================
	fmt.Println("\n--- Step 3: CreateCorporation (Corp A) ---")

	corpVid := fmt.Sprintf("did:example:corp-a-%d", time.Now().UnixNano())
	adminBefore, err := lib.BalanceOf(client, ctx, adminAddr, "uvna")
	if err != nil {
		return err
	}
	corpID, policyAddr, created, err := lib.CreateCorporation(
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

	// The signer pays corporation_creation_fee, gf_document_creation_fee and vs_creation_fee.
	fee := fees.Corporation.Add(fees.GfDocument).Add(fees.Service)
	adminAfter, err := lib.BalanceOf(client, ctx, adminAddr, "uvna")
	if err != nil {
		return err
	}
	if created["creation_fee"] != fee.String() || (fee.IsPositive() && created["funding_account"] != adminAddr) || adminBefore.Sub(adminAfter).LT(fee) {
		return fmt.Errorf("step 3: expected the signer to pay %s, event %v, balance %s -> %s", fee, created, adminBefore, adminAfter)
	}
	fmt.Printf("✅ Step 3: the signer paid the creation fees %s uvna\n", fee)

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
	// Step 6: a corporation without a vid [MOD-CO-MSG-1, MOD-CO-MSG-2]
	// =========================================================================
	fmt.Println("\n--- Step 6: a corporation without a vid, then its entry ---")
	members := []string{adminAddr, member1Addr, member2Addr}
	msg, err := lib.CreateCorporationMsg(client, ctx, adminAddr, members, "2", 300*time.Second, "",
		"en", "https://example.com/corp-b-cgf-v1.pdf", "sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2")
	if err != nil {
		return fmt.Errorf("step 6: %w", err)
	}
	msg.VsAccount = delegateAddr
	if _, err := lib.Send(client, ctx, adminAccount, msg); !lib.ErrIs(err, vstypes.ErrInvalidRequest, "require vid") {
		return fmt.Errorf("step 6: expected a vs_account without a vid to be refused, got %v", err)
	}
	fmt.Println("✅ Step 6: a vs_account without a vid is refused")

	adminBefore, err = lib.BalanceOf(client, ctx, adminAddr, "uvna")
	if err != nil {
		return err
	}
	bID, bPolicy, bCreated, err := lib.CreateCorporation(client, ctx, adminAccount, members, "2", 300*time.Second, "",
		"en", "https://example.com/corp-b-cgf-v1.pdf", "sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2")
	if err != nil {
		return fmt.Errorf("step 6 failed: %w", err)
	}
	// The signer pays corporation_creation_fee and gf_document_creation_fee, and no vs_creation_fee.
	fee = fees.Corporation.Add(fees.GfDocument)
	adminAfter, err = lib.BalanceOf(client, ctx, adminAddr, "uvna")
	if err != nil {
		return err
	}
	paid := adminBefore.Sub(adminAfter)
	if bCreated["creation_fee"] != fee.String() || paid.LT(fee) || (fees.Service.IsPositive() && paid.GTE(fee.Add(fees.Service))) {
		return fmt.Errorf("step 6: expected the signer to pay %s without the identifier fee %s, event %v, paid %s", fee, fees.Service, bCreated, paid)
	}
	if _, ok := bCreated["vs_id"]; ok {
		return fmt.Errorf("step 6: the event carries a vs_id: %v", bCreated)
	}
	if _, ok := bCreated["vid"]; ok {
		return fmt.Errorf("step 6: the event carries a vid: %v", bCreated)
	}
	bResp, err := lib.QueryCorporation(client, ctx, bID)
	if err != nil {
		return fmt.Errorf("step 6 query failed: %w", err)
	}
	if bResp.Corporation.VsId != 0 {
		return fmt.Errorf("step 6: expected vs_id 0, got %d", bResp.Corporation.VsId)
	}
	fmt.Printf("✅ Step 6: Corp B created without a vid — ID=%d, the signer paid %s uvna\n", bID, fee)

	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, bPolicy, lib.Uvna(math.NewInt(50000000))); err != nil {
		return err
	}
	corpB := &lib.Corporation{ID: bID, Policy: bPolicy, Admin: adminAccount, Member: member1Account, Delegate: delegateAccount, DelegateAddr: delegateAddr}
	policyBefore, err := lib.BalanceOf(client, ctx, bPolicy, "uvna")
	if err != nil {
		return err
	}
	bVid := fmt.Sprintf("did:example:corp-b-%d", time.Now().UnixNano())
	evs, err := corpB.Propose(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: bPolicy, Signer: bPolicy, Vid: bVid})
	if err != nil {
		return fmt.Errorf("step 6 register failed: %w", err)
	}
	bVsID, err := evs.First("register_verifiable_service").ID("vs_id")
	if err != nil {
		return fmt.Errorf("step 6 register: %w", err)
	}
	policyAfter, err := lib.BalanceOf(client, ctx, bPolicy, "uvna")
	if err != nil {
		return err
	}
	if !policyBefore.Sub(policyAfter).Equal(fees.Service) {
		return fmt.Errorf("step 6: expected the corporation to pay %s for the entry, paid %s", fees.Service, policyBefore.Sub(policyAfter))
	}
	evs, err = corpB.Propose(client, ctx, &cotypes.MsgUpdateCorporation{Corporation: bPolicy, Signer: bPolicy, VsId: bVsID})
	if err != nil {
		return fmt.Errorf("step 6 update failed: %w", err)
	}
	if upd := evs.First("update_corporation"); upd["vs_id"] != strconv.FormatUint(bVsID, 10) || upd["former_vs_id"] != "" {
		return fmt.Errorf("step 6: expected an update to vs_id %d with no former_vs_id, got %v", bVsID, upd)
	}
	bResp, err = lib.QueryCorporation(client, ctx, bID)
	if err != nil {
		return fmt.Errorf("step 6 query failed: %w", err)
	}
	if bResp.Corporation.VsId != bVsID {
		return fmt.Errorf("step 6: expected vs_id %d, got %d", bVsID, bResp.Corporation.VsId)
	}
	fmt.Printf("✅ Step 6: Corp B registered entry %d (%s) and Update Corporation named it\n", bVsID, bVid)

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
