package journeys

import (
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	ditypes "github.com/verana-labs/verana-node/x/di/types"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
)

// RunDiStoreDigestJourney implements Journey 501: DI Store Digest
// Tests MsgStoreDigest under a service entry with delegate authorization (fail without auth, grant, succeed with auth).
// Depends on Journey 301 (group setup with delegate).
func RunDiStoreDigestJourney(ctx context.Context, client cosmosclient.Client) error {
	fmt.Println("Starting Journey 501: DI Store Digest with Delegate Authorization")

	// =========================================================================
	// Step 1: Load journey 301 results (group, delegate, authority)
	// =========================================================================
	fmt.Println("\n--- Step 1: Load journey 301 results ---")

	setup301 := lib.LoadJourneyResult("journey301")
	policyAddr := setup301.GroupPolicyAddr
	delegateAddr := setup301.DelegateAddr

	delegateAccount := lib.GetAccount(client, permDelegateName)
	adminAccount := lib.GetAccount(client, permGroupAdminName)
	member1Account := lib.GetAccount(client, permGroupMember1Name)

	fmt.Printf("  Group Policy:  %s\n", policyAddr)
	fmt.Printf("  Delegate:      %s\n", delegateAddr)
	fmt.Println("✅ Step 1: Loaded journey 301 results")

	// =========================================================================
	// Step 2: Register a service entry, then StoreDigest without authorization
	// =========================================================================
	fmt.Println("\n--- Step 2: Register an entry, then StoreDigest without auth (expect failure) ---")

	err := lib.GrantDelegateAuthorizationViaGroup(
		client, ctx, adminAccount, member1Account,
		policyAddr, delegateAddr, delegateAddr,
		[]detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE},
	)
	if err != nil {
		return fmt.Errorf("step 2 failed: %w", err)
	}
	waitForTx("grant register verifiable service auth")
	vsID, err := lib.EnsureVerifiableService(client, ctx, delegateAccount, policyAddr, fmt.Sprintf("did:web:di-%d.example", time.Now().UnixNano()))
	if err != nil {
		return fmt.Errorf("step 2 failed: %w", err)
	}
	waitForTx("register verifiable service")

	sum := sha512.Sum384([]byte(fmt.Sprintf("journey501-%d", time.Now().UnixNano())))
	testDigest := sum[:]
	storeMsg := &ditypes.MsgStoreDigest{
		Corporation: policyAddr,
		Signer:      delegateAddr,
		Digest:      testDigest,
		VsId:        vsID,
	}

	txResp, err := client.BroadcastTx(ctx, delegateAccount, storeMsg)
	if err == nil && txResp.TxResponse.Code != 0 {
		err = fmt.Errorf("transaction failed with code %d: %s", txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}
	if err == nil || !strings.Contains(err.Error(), "delegate authorization") {
		return fmt.Errorf("step 2: expected a delegate authorization error, got %v", err)
	}
	fmt.Println("✅ Step 2: StoreDigest correctly rejected without authorization")
	waitForTx("store digest rejection")

	// =========================================================================
	// Step 3: Grant delegate authorization for MsgStoreDigest via group proposal
	// =========================================================================
	fmt.Println("\n--- Step 3: Grant delegate auth for MsgStoreDigest ---")

	err = lib.GrantDelegateAuthorizationViaGroup(
		client, ctx, adminAccount, member1Account,
		policyAddr, delegateAddr, delegateAddr,
		[]detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_STORE_DIGEST},
	)
	if err != nil {
		return fmt.Errorf("step 3 failed: %w", err)
	}
	fmt.Println("✅ Step 3: Granted MsgStoreDigest authorization")
	waitForTx("grant store digest auth")

	// =========================================================================
	// Step 4: Test StoreDigest WITH authorization (expect success)
	// =========================================================================
	fmt.Println("\n--- Step 4: Delegate stores digest with auth ---")

	storeMsg = &ditypes.MsgStoreDigest{
		Corporation: policyAddr,
		Signer:      delegateAddr,
		Digest:      testDigest,
		VsId:        vsID,
	}

	txResp, err = client.BroadcastTx(ctx, delegateAccount, storeMsg)
	if err != nil {
		return fmt.Errorf("step 4 failed: %w", err)
	}
	if txResp.TxResponse.Code != 0 {
		return fmt.Errorf("step 4 failed with code %d: %s", txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}
	fmt.Printf("✅ Step 4: StoreDigest succeeded (digest: %s)\n", base64.StdEncoding.EncodeToString(testDigest))
	waitForTx("store digest success")

	// =========================================================================
	// Step 5: Query the digest via GetDigest to verify it was stored
	// =========================================================================
	fmt.Println("\n--- Step 5: Query stored digest ---")

	diQueryClient := ditypes.NewQueryClient(client.Context())
	digestResp, err := diQueryClient.GetDigest(ctx, &ditypes.QueryGetDigestRequest{
		Digest: testDigest,
	})
	if err != nil {
		return fmt.Errorf("step 5 failed: could not query digest: %w", err)
	}

	if digestResp.Digest == nil {
		return fmt.Errorf("step 5 failed: digest response is nil")
	}

	if !bytes.Equal(digestResp.Digest.Digest, testDigest) || digestResp.Digest.VsId != vsID || digestResp.Digest.Revoked != nil {
		return fmt.Errorf("step 5 failed: unexpected entry %+v", digestResp.Digest)
	}

	fmt.Printf("✅ Step 5: Verified stored digest:\n")
	fmt.Printf("    Digest:  %s\n", base64.StdEncoding.EncodeToString(digestResp.Digest.Digest))
	fmt.Printf("    VS id:   %d\n", digestResp.Digest.VsId)
	fmt.Printf("    Created: %s\n", digestResp.Digest.Created.Format(time.RFC3339))

	// =========================================================================
	// Save results for downstream journeys
	// =========================================================================
	result := lib.JourneyResult{
		GroupID:         setup301.GroupID,
		GroupPolicyAddr: policyAddr,
		DelegateAddr:    delegateAddr,
	}
	lib.SaveJourneyResult("journey501", result)

	fmt.Println("\n========================================")
	fmt.Println("Journey 501 completed successfully!")
	fmt.Println("DI StoreDigest tested:")
	fmt.Println("  - StoreDigest: unauthorized rejected")
	fmt.Println("  - StoreDigest: authorized succeeded")
	fmt.Println("  - GetDigest: verified stored digest")
	fmt.Println("========================================")

	return nil
}
