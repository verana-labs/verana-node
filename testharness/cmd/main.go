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
	case 4:
		// Create Corporation with a VS account, sponsorship and Set Sponsor
		return journeys.RunCorpSponsorshipJourney(ctx, client)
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
	case 26:
		// Governance framework acceptance by corporations and delegates
		return journeys.RunGFAcceptanceJourney(ctx, client)
	case 30:
		// Verifiable services and VS account authorization
		return journeys.RunVerifiableServicesJourney(ctx, client)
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
	case 313:
		// Delegate authorizations: spend limit, fee allowance, revoke
		return journeys.RunDelegateGrantsJourney(ctx, client)
	case 401:
		// Network slash, repayment and exclusion of a trust deposit
		return journeys.RunTrustDepositSlashJourney(ctx, client)
	case 501:
		// Store and Revoke Digest, digest expiry
		return journeys.RunDigestsJourney(ctx, client)
	case 601:
		// Exchange rates: council, feeder, Get Price
		return journeys.RunExchangeRatesJourney(ctx, client)
	case 701:
		// Root accreditations, self-created entries, expiry and revocation
		return journeys.RunAccreditationsJourney(ctx, client)
	case 702:
		// Onboarding: start, withdraw, validate, renew
		return journeys.RunOnboardingJourney(ctx, client)
	case 703:
		// Trigger Resolver, participation slash and exclusion
		return journeys.RunParticipationSlashJourney(ctx, client)
	case 704:
		// Credential issuance and presentation settlement
		return journeys.RunExchangesJourney(ctx, client)
	case 801:
		// Network fees: required fee, fee grants, gas cap, sponsor
		return journeys.RunNetworkFeesJourney(ctx, client)
	case 901:
		// Distribution pool payout at an epoch boundary
		return journeys.RunDsEpochPayoutJourney(ctx, client)
	default:
		return fmt.Errorf("unknown journey ID: %d", journeyID)
	}
}

func printUsage() {
	fmt.Println("Usage: verana-test-harness JOURNEY_ID")
	fmt.Println("Available journeys:")
	fmt.Println("\n  Corporation (CO) Journeys:")
	fmt.Println("  1   - CreateCorporation (Corp A) + bootstrap delegate authz")
	fmt.Println("  2   - UpdateCorporation + CO queries")
	fmt.Println("  3   - Corp CGF AddGFD + IncreaseGFV + GF queries")
	fmt.Println("  4   - Create Corporation with a VS account, sponsorship and Set Sponsor")
	fmt.Println("\n  Ecosystem (EC) and Governance Framework (GF) Journeys:")
	fmt.Println("  20  - CreateEcosystem (ec-alpha) + EC queries")
	fmt.Println("  21  - EC AddGovernanceFrameworkDocument for ec-alpha")
	fmt.Println("  22  - EC IncreaseActiveGovernanceFrameworkVersion for ec-alpha")
	fmt.Println("  23  - UpdateEcosystem for ec-alpha")
	fmt.Println("  24  - ArchiveEcosystem for ec-alpha (archive + unarchive)")
	fmt.Println("  25  - EC + GF query coverage")
	fmt.Println("  26  - Governance framework acceptance by corporations and delegates")
	fmt.Println("\n  Verifiable Service (VS) Journeys:")
	fmt.Println("  30  - Verifiable services and VS account authorization")
	fmt.Println("\n  Ecosystem Authorization Journeys:")
	fmt.Println("  101 - EC Delegate Authorization Setup (Group + Fund)")
	fmt.Println("  102 - EC Operations with Delegate Authorization (fail-then-pass)")
	fmt.Println("  110 - AUTHZ-CHECK-5 negative path (unregistered corporation)")
	fmt.Println("\n  Credential Schema Authorization Journeys:")
	fmt.Println("  201 - CS Delegate Authorization Setup (Group + Fund)")
	fmt.Println("  202 - CS Operations with Delegate Authorization (fail-then-pass)")
	fmt.Println("\n  Delegation (DE) Journeys:")
	fmt.Println("  313 - Delegate authorizations: spend limit, fee allowance, revoke")
	fmt.Println("\n  Trust Deposit (TD) Journeys:")
	fmt.Println("  401 - Network slash, repayment and exclusion of a trust deposit")
	fmt.Println("\n  Digest (DI) Journeys:")
	fmt.Println("  501 - Store and Revoke Digest, digest expiry")
	fmt.Println("\n  Exchange Rate (XR) Journeys:")
	fmt.Println("  601 - Exchange rates: council, feeder, Get Price")
	fmt.Println("\n  Accreditation (AC) Journeys:")
	fmt.Println("  701 - Root accreditations, self-created entries, expiry and revocation")
	fmt.Println("  702 - Onboarding: start, withdraw, validate, renew")
	fmt.Println("  703 - Trigger Resolver, participation slash and exclusion")
	fmt.Println("  704 - Credential issuance and presentation settlement")
	fmt.Println("\n  Network Fee and Distribution (DS) Journeys:")
	fmt.Println("  801 - Network fees: required fee, fee grants, gas cap, sponsor")
	fmt.Println("  901 - Distribution pool payout at an epoch boundary")
}
