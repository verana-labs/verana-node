package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/verana-labs/verana-node/testharness/journeys"
	"github.com/verana-labs/verana-node/testharness/lib"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	ctx := context.Background()

	// Initialize client
	config := lib.DefaultConfig()
	client, err := lib.NewClient(ctx, config)
	if err != nil {
		log.Fatalf("Failed to create client: %v", err)
	}

	journeyID, err := strconv.Atoi(os.Args[1])
	if err != nil {
		log.Fatalf("Invalid journey ID: %v", err)
	}

	// Run the specified journey
	err = runJourney(ctx, client, journeyID)
	if err != nil {
		log.Fatalf("Journey %d failed: %v", journeyID, err)
	}
}

func runJourney(ctx context.Context, client cosmosclient.Client, journeyID int) error {
	switch journeyID {
	case 1:
		// CreateCorporation (Corp A) + bootstrap delegate authz
		return journeys.RunCorpCreateJourney(ctx, client)
	case 2:
		// UpdateCorporation + CO queries
		return journeys.RunCorpQueriesJourney(ctx, client)
	case 3:
		// Corp CGF AddGFD + IncreaseGFV + GF queries
		return journeys.RunCorpCGFJourney(ctx, client)
	case 20:
		// CreateEcosystem (ec-alpha) + EC queries
		return journeys.RunEcosystemCreateJourney(ctx, client)
	case 21:
		// EC AddGovernanceFrameworkDocument for ec-alpha
		return journeys.RunEcGFAddGFDJourney(ctx, client)
	case 22:
		// EC IncreaseActiveGovernanceFrameworkVersion for ec-alpha
		return journeys.RunEcGFIncreaseGFVJourney(ctx, client)
	case 23:
		// UpdateEcosystem for ec-alpha
		return journeys.RunEcosystemUpdateJourney(ctx, client)
	case 24:
		// ArchiveEcosystem for ec-alpha (archive + unarchive)
		return journeys.RunEcosystemArchiveJourney(ctx, client)
	case 25:
		// EC + GF query coverage
		return journeys.RunEcosystemQueriesJourney(ctx, client)
	case 101:
		// Ecosystem Delegate Authorization Setup (Group + Fund)
		return journeys.RunEcosystemAuthzSetupJourney(ctx, client)
	case 102:
		// Ecosystem Operations with Delegate Authorization (fail-then-pass)
		return journeys.RunEcosystemAuthzOperationsJourney(ctx, client)
	case 110:
		// AUTHZ-CHECK-5 negative: delegable Msg from an unregistered corporation
		return journeys.RunAuthzCheck5UnregisteredJourney(ctx, client)
	case 201:
		// Credential Schema Delegate Authorization Setup (Group + Fund)
		return journeys.RunCredentialSchemaAuthzSetupJourney(ctx, client)
	case 202:
		// Credential Schema Operations with Delegate Authorization (fail-then-pass)
		return journeys.RunCredentialSchemaAuthzOperationsJourney(ctx, client)
	case 301:
		// Permission Delegate Authorization Setup (Group + Fund)
		return journeys.RunPermissionAuthzSetupJourney(ctx, client)
	case 313:
		// DE fee grant -> x/feegrant allowance create/revoke (AUTHZ-CHECK-2, #324)
		return journeys.RunDeFeegrantAllowanceJourney(ctx, client)
	case 501:
		// DI Store Digest with Delegate Authorization
		return journeys.RunDiStoreDigestJourney(ctx, client)
	case 601:
		// XR Create Exchange Rate via Governance
		return journeys.RunXrCreateExchangeRateJourney(ctx, client)
	case 602:
		// XR Update Exchange Rate with Delegate Authorization
		return journeys.RunXrUpdateExchangeRateJourney(ctx, client)
	case 603:
		// XR Get Price Query
		return journeys.RunXrGetPriceJourney(ctx, client)
	case 604:
		// XR Grant Exchange Rate Authorization via Governance
		return journeys.RunXrGrantExchangeRateAuthzJourney(ctx, client)
	case 605:
		// XR Revoke Exchange Rate Authorization via Governance
		return journeys.RunXrRevokeExchangeRateAuthzJourney(ctx, client)
	default:
		return fmt.Errorf("unknown journey ID: %d", journeyID)
	}
}

func printUsage() {
	fmt.Println("Usage: verana-test-harness JOURNEY_ID")
	fmt.Println("Available journeys:")
	fmt.Println("\n  Corporation (CO) Journeys:")
	fmt.Println("  1  - CreateCorporation (Corp A) + bootstrap delegate authz")
	fmt.Println("  2  - UpdateCorporation + CO queries")
	fmt.Println("  3  - Corp CGF AddGFD + IncreaseGFV + GF queries")
	fmt.Println("\n  Ecosystem (EC) Journeys:")
	fmt.Println("  20 - CreateEcosystem (ec-alpha) + EC queries")
	fmt.Println("  21 - EC AddGovernanceFrameworkDocument for ec-alpha")
	fmt.Println("  22 - EC IncreaseActiveGovernanceFrameworkVersion for ec-alpha")
	fmt.Println("  23 - UpdateEcosystem for ec-alpha")
	fmt.Println("  24 - ArchiveEcosystem for ec-alpha (archive + unarchive)")
	fmt.Println("  25 - EC + GF query coverage")
	fmt.Println("\n  Ecosystem Authorization Journeys (legacy):")
	fmt.Println("  101 - EC Delegate Authorization Setup (Group + Fund)")
	fmt.Println("  102 - EC Operations with Delegate Authorization (fail-then-pass)")
	fmt.Println("\n  Credential Schema Authorization Journeys:")
	fmt.Println("  201 - CS Delegate Authorization Setup (Group + Fund)")
	fmt.Println("  202 - CS Operations with Delegate Authorization (fail-then-pass)")
	fmt.Println("\n  Permission Authorization Journeys:")
	fmt.Println("  301 - Perm Delegate Authorization Setup (Group + Fund)")
	fmt.Println("\n  Trust Deposit Authorization Journeys:")
	fmt.Println("\n  Digest (DI) Journeys:")
	fmt.Println("  501 - DI Store Digest with Delegate Authorization")
	fmt.Println("\n  Exchange Rate (XR) Journeys:")
	fmt.Println("  601 - XR Create Exchange Rate via Council")
	fmt.Println("  602 - XR Update Exchange Rate with Delegate Authorization")
	fmt.Println("  603 - XR Get Price Query")
}
