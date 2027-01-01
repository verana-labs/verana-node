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
)

const (
	groupAdminName   = "group_admin"
	groupMember1Name = "group_member1"
	groupMember2Name = "group_member2"
	ecDelegateName   = "ec_delegate"
)

// getOrCreateAccount returns the keyring account name, created with a new key when absent: a key of this
// keyring only, so that nobody else holds the coins the journey sends it.
func getOrCreateAccount(client cosmosclient.Client, name string) cosmosaccount.Account {
	account, err := client.Account(name)
	if err == nil {
		return account
	}
	account, _, err = client.AccountRegistry.Create(name)
	if err != nil {
		panic(fmt.Sprintf("Failed to create account %s: %v", name, err))
	}
	fmt.Printf("  Created new account %s\n", name)
	return account
}

// RunEcosystemAuthzSetupJourney implements Journey 101: Setup group and fund accounts
// Creates group with 3 members, threshold=2, 60s voting period. Funds all accounts.
// Does NOT grant any delegate authorizations — that's tested in Journey 102.
func RunEcosystemAuthzSetupJourney(ctx context.Context, client cosmosclient.Client) error {
	fmt.Println("Starting Journey 101: EC Delegate Authorization Setup")

	// =========================================================================
	// Step 1: Create accounts and fund them
	// =========================================================================
	fmt.Println("\n--- Step 1: Fund accounts ---")

	adminAccount := getOrCreateAccount(client, groupAdminName)
	member1Account := getOrCreateAccount(client, groupMember1Name)
	member2Account := getOrCreateAccount(client, groupMember2Name)
	delegateAccount := getOrCreateAccount(client, ecDelegateName)

	adminAddr, _ := adminAccount.Address(lib.GetAddressPrefix())
	member1Addr, _ := member1Account.Address(lib.GetAddressPrefix())
	member2Addr, _ := member2Account.Address(lib.GetAddressPrefix())
	delegateAddr, _ := delegateAccount.Address(lib.GetAddressPrefix())

	fmt.Printf("  Admin:    %s\n", adminAddr)
	fmt.Printf("  Member1:  %s\n", member1Addr)
	fmt.Printf("  Member2:  %s\n", member2Addr)
	fmt.Printf("  Delegate: %s\n", delegateAddr)

	// Fund all accounts from cooluser (sequential sends from same account need waits)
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
	fmt.Println("✅ Step 1: Funded all accounts with 50 VNA each")

	// =========================================================================
	// Step 2: Create Corporation (atomic group + group_policy + MOD-CO
	// registration). The resulting policy_address is what AUTHZ-CHECK-5
	// resolves to a Corporation row — required by MOD-ES MSG-1/2/3 per
	// spec v4-rc2.
	// =========================================================================
	fmt.Println("\n--- Step 2: Create Corporation (group + policy + MOD-CO registration) ---")

	memberAddresses := []string{adminAddr, member1Addr, member2Addr}
	corporationDID := fmt.Sprintf("did:example:corp-%d", time.Now().UnixNano())
	_, policyAddr, _, err := lib.CreateCorporation(
		client, ctx, adminAccount, memberAddresses,
		"2",             // threshold
		300*time.Second, // voting period
		corporationDID,
		"en",
		"https://example.com/corporation-cgf.pdf",
		"sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2",
	)
	if err != nil {
		return fmt.Errorf("step 2 failed: %w", err)
	}
	groupID := uint64(0)
	fmt.Printf("✅ Step 2: Registered Corporation with policy address %s\n", policyAddr)

	// =========================================================================
	// Step 3: Fund the group policy address (for trust deposits)
	// =========================================================================
	fmt.Println("\n--- Step 3: Fund group policy address ---")

	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, policyAddr, lib.Uvna(math.NewInt(50000000))); err != nil { // 50 VNA
		return err
	}
	fmt.Printf("✅ Step 3: Funded group policy address %s with 50 VNA\n", policyAddr)

	// =========================================================================
	// Save results for Journey 102
	// =========================================================================
	result := lib.JourneyResult{
		GroupID:         strconv.FormatUint(groupID, 10),
		GroupPolicyAddr: policyAddr,
		DelegateAddr:    delegateAddr,
		AdminAddr:       adminAddr,
		Member1Addr:     member1Addr,
		Member2Addr:     member2Addr,
	}
	lib.SaveJourneyResult("journey101", result)

	fmt.Println("\n========================================")
	fmt.Println("Journey 101 completed successfully! ✨")
	fmt.Println("Group created, all accounts funded.")
	fmt.Println("========================================")

	return nil
}
