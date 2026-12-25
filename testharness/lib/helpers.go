package lib

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	group "github.com/verana-labs/cosmos-group"
	"github.com/verana-labs/verana-node/util/events"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cschema "github.com/verana-labs/verana-node/x/cs/types"
)

// The local genesis account. SendFunds from COOLUSER_ADDRESS draws on the faucet (PlatformFaucet);
// on a keyring without cooluser, NewClient names the faucet, or a signer it funds, cooluser.
const (
	COOLUSER_ADDRESS = "verana16mzeyu9l6kua2cdg9x0jk5g6e7h0kk8q6uadu4"
	COOLUSER_NAME    = "cooluser"
)

// GenerateUniqueDID generates a unique DID
// GenerateUniqueDID generates a unique DID with proper randomness
func GenerateUniqueDID(client cosmosclient.Client, ctx context.Context) string {
	// Create a more random base by including timestamp and random bytes
	baseDid := "did:example:"

	// Add current timestamp to make it more unique
	timestamp := time.Now().UnixNano()

	// Generate 8 random bytes
	randomBytes := make([]byte, 8)
	_, err := rand.Read(randomBytes)
	if err != nil {
		panic(fmt.Sprintf("Failed to generate random bytes: %v", err))
	}

	// Create a unique identifier by combining timestamp and random bytes
	uniqueID := fmt.Sprintf("%x%x", timestamp, randomBytes)

	return baseDid + uniqueID
}

// SaveJourneyResult saves a journey result for later use
func SaveJourneyResult(journeyName string, result interface{}) error {
	// Create a directory for results if it doesn't exist
	err := os.MkdirAll("journey_results", 0755)
	if err != nil {
		return fmt.Errorf("failed to create journey_results directory: %v", err)
	}

	// Marshal the result to JSON
	resultJSON, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("failed to marshal result: %v", err)
	}

	// Write the result to a file
	filename := fmt.Sprintf("journey_results/%s.json", journeyName)
	err = os.WriteFile(filename, resultJSON, 0644)
	if err != nil {
		return fmt.Errorf("failed to write result to file: %v", err)
	}

	return nil
}

// GetJourneyResult retrieves a journey result
func GetJourneyResult(journeyName string) (JourneyResult, error) {
	var result JourneyResult

	// Read the result from the file
	filename := fmt.Sprintf("journey_results/%s.json", journeyName)
	resultJSON, err := os.ReadFile(filename)
	if err != nil {
		return result, fmt.Errorf("failed to read result from file: %v", err)
	}

	// Unmarshal the result from JSON
	err = json.Unmarshal(resultJSON, &result)
	if err != nil {
		return result, fmt.Errorf("failed to unmarshal result: %v", err)
	}

	return result, nil
}

// GetAccount gets an account by name, panicking on error
func GetAccount(client cosmosclient.Client, name string) cosmosaccount.Account {
	account, err := client.Account(name)
	if err != nil {
		panic(fmt.Sprintf("Failed to get account %s: %v", name, err))
	}
	return account
}

// LoadJourneyResult loads a journey result, panicking on error
func LoadJourneyResult(journeyName string) JourneyResult {
	result, err := GetJourneyResult(journeyName)
	if err != nil {
		panic(fmt.Sprintf("Failed to load %s results: %v", journeyName, err))
	}
	return result
}

// GetAddressPrefix Get address prefix
func GetAddressPrefix() string {
	return addressPrefix
}

// GetTrustDepositParams gets the trust deposit module parameters
func GetTrustDepositParams(client cosmosclient.Client, ctx context.Context) (*tdtypes.Params, error) {
	resp, err := tdtypes.NewQueryClient(client.Context()).Params(ctx, &tdtypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	return &resp.Params, nil
}

// VerifyGovernanceFrameworkUpdate verifies that an ecosystem's governance framework was updated correctly
func VerifyGovernanceFrameworkUpdate(
	client cosmosclient.Client,
	ctx context.Context,
	ecosystemID uint64,
	expectedActiveVersion uint32,
) bool {
	ecosystem, err := QueryEcosystem(client, ctx, ecosystemID)
	if err != nil {
		fmt.Printf("❌ Governance framework update verification failed: %v\n", err)
		return false
	}

	if ecosystem.Ecosystem.ActiveVersion != uint32(expectedActiveVersion) {
		fmt.Printf("❌ Governance framework update verification failed: Expected active version %d, got %d\n",
			expectedActiveVersion, ecosystem.Ecosystem.ActiveVersion)
		return false
	}

	// Verify that versions array includes the new version
	versionFound := false
	for _, version := range ecosystem.Ecosystem.Versions {
		if version.Version == uint32(expectedActiveVersion) {
			versionFound = true
			break
		}
	}

	if !versionFound {
		fmt.Printf("❌ Governance framework update verification failed: Version %d not found in versions list\n",
			expectedActiveVersion)
		return false
	}

	fmt.Printf("✅ Verified governance framework updated to version %d\n", expectedActiveVersion)
	return true
}

// =============================================================================
// GROUP + DELEGATE AUTHORIZATION HELPERS
// =============================================================================

// ExecGroupProposal executes a group proposal.
func ExecGroupProposal(
	client cosmosclient.Client,
	ctx context.Context,
	executor cosmosaccount.Account,
	proposalID uint64,
) error {
	executorAddr, err := executor.Address(addressPrefix)
	if err != nil {
		return fmt.Errorf("failed to get executor address: %w", err)
	}

	msg := &group.MsgExec{
		ProposalId: proposalID,
		Executor:   executorAddr,
	}

	txResp, err := client.BroadcastTx(ctx, executor, msg)
	if err != nil {
		return fmt.Errorf("failed to broadcast ExecGroupProposal: %w", err)
	}

	fmt.Printf("ExecGroupProposal: tx %s code %d\n", txResp.TxResponse.TxHash, txResp.TxResponse.Code)

	if txResp.TxResponse.Code != 0 {
		return fmt.Errorf("ExecGroupProposal failed with code %d: %s",
			txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}

	fmt.Printf("✅ Executed group proposal %d\n", proposalID)
	return nil
}

// GrantDelegateAuthorizationViaGroup grants delegate authorization via a group proposal.
// Submits a proposal containing MsgGrantDelegateAuthorization, votes from admin and voter2, auto-executes.
func GrantDelegateAuthorizationViaGroup(
	client cosmosclient.Client,
	ctx context.Context,
	admin cosmosaccount.Account,
	voter2 cosmosaccount.Account,
	policyAddr string,
	delegateAddr string,
	granteeAddr string,
	msgTypes []detypes.MsgType,
) error {
	return GrantDelegateAuthorizationWithSpendViaGroup(
		client, ctx, admin, voter2, policyAddr, delegateAddr, granteeAddr, msgTypes, nil, nil,
	)
}

// GrantDelegateAuthorizationWithSpendViaGroup is like GrantDelegateAuthorizationViaGroup
// but also sets the delegate authorization's authz_spend_limit (+ optional period),
// so spend-enforcement journeys can exercise AUTHZ-CHECK-1 step 3.
func GrantDelegateAuthorizationWithSpendViaGroup(
	client cosmosclient.Client,
	ctx context.Context,
	admin cosmosaccount.Account,
	voter2 cosmosaccount.Account,
	policyAddr string,
	delegateAddr string,
	granteeAddr string,
	msgTypes []detypes.MsgType,
	authzSpendLimit sdk.Coins,
	authzSpendLimitPeriod *time.Duration,
) error {
	return submitGrantDelegateAuthorizationViaGroup(client, ctx, admin, voter2, policyAddr, &detypes.MsgGrantDelegateAuthorization{
		Corporation:           policyAddr,
		Signer:                policyAddr, // group-proposal path: signer == corporation policy_address
		Grantee:               granteeAddr,
		MsgTypes:              msgTypes,
		AuthzSpendLimit:       authzSpendLimit,
		AuthzSpendLimitPeriod: authzSpendLimitPeriod,
	})
}

// GrantDelegateAuthorizationWithFeegrantViaGroup grants delegate authz with a corporation fee grant.
func GrantDelegateAuthorizationWithFeegrantViaGroup(
	client cosmosclient.Client,
	ctx context.Context,
	admin cosmosaccount.Account,
	voter2 cosmosaccount.Account,
	policyAddr string,
	granteeAddr string,
	msgTypes []detypes.MsgType,
	feegrantSpendLimit sdk.Coins,
	expiration *time.Time,
) error {
	return submitGrantDelegateAuthorizationViaGroup(client, ctx, admin, voter2, policyAddr, &detypes.MsgGrantDelegateAuthorization{
		Corporation:        policyAddr,
		Signer:             policyAddr, // group-proposal path: signer == corporation policy_address
		Grantee:            granteeAddr,
		MsgTypes:           msgTypes,
		FeegrantSpendLimit: feegrantSpendLimit,
		Expiration:         expiration,
	})
}

// submitGrantDelegateAuthorizationViaGroup executes the grant through a group proposal.
func submitGrantDelegateAuthorizationViaGroup(
	client cosmosclient.Client,
	ctx context.Context,
	admin cosmosaccount.Account,
	voter2 cosmosaccount.Account,
	policyAddr string,
	grantMsg *detypes.MsgGrantDelegateAuthorization,
) error {
	evs, err := propose(client, ctx, admin, voter2, policyAddr, grantMsg)
	if err != nil {
		return fmt.Errorf("grant delegate authorization: %w", err)
	}
	fmt.Printf("✅ Granted delegate authorization for %s via group proposal\n", grantMsg.Grantee)
	corpID, err := evs.First(detypes.EventTypeGrantDelegateAuthorization).ID(events.AttrCorporationID)
	if err != nil {
		return err
	}
	return AcceptCorporationGovernanceFramework(client, ctx, corpID, grantMsg.Grantee)
}

// AcceptCorporationGovernanceFramework has a delegate accept the version in
// force of the governance framework of corporation corpID, without
// which GF-CHECK-2 refuses its authorization. A re-grant keeps the acceptance,
// so a delegate that already accepted that version sends nothing; a delegate
// not in the keyring cannot sign and is skipped.
func AcceptCorporationGovernanceFramework(client cosmosclient.Client, ctx context.Context, corpID uint64, delegateAddr string) error {
	delegate, err := client.AccountRegistry.GetByAddress(delegateAddr)
	if err != nil {
		fmt.Printf("    - %s is not in the keyring, skipping its governance framework acceptance\n", delegateAddr)
		return nil
	}
	co, err := QueryCorporation(client, ctx, corpID)
	if err != nil {
		return err
	}
	authz, err := detypes.NewQueryClient(client.Context()).GetDelegateAuthorization(ctx, &detypes.QueryGetDelegateAuthorizationRequest{
		CorporationId: corpID, Delegate: delegateAddr,
	})
	if err != nil && status.Code(err) != codes.NotFound {
		return err
	}
	if err == nil && authz.DelegateAuthorization.AcceptedCgfVersion == co.Corporation.ActiveVersion {
		return nil
	}
	txResp, err := client.BroadcastTx(ctx, delegate, &gftypes.MsgAcceptCorporationGovernanceFramework{
		Signer:        delegateAddr,
		CorporationId: corpID,
		Version:       co.Corporation.ActiveVersion,
	})
	if err != nil {
		return fmt.Errorf("failed to accept the governance framework of corporation %d: %w", corpID, err)
	}
	if txResp.TxResponse.Code != 0 {
		return fmt.Errorf("accepting the governance framework of corporation %d failed with code %d: %s", corpID, txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}
	fmt.Printf("✅ %s accepted version %d of the governance framework of corporation %d\n", delegateAddr, co.Corporation.ActiveVersion, corpID)
	return nil
}

// CreateEcosystemWithAuthority creates an ecosystem identified by vid, registering its service entry when needed.
func CreateEcosystemWithAuthority(
	client cosmosclient.Client,
	ctx context.Context,
	delegateAccount cosmosaccount.Account,
	authority string,
	vid string,
	docURL string,
	docHash string,
	language string,
) (string, error) {
	delegateAddr, err := delegateAccount.Address(addressPrefix)
	if err != nil {
		return "", fmt.Errorf("failed to get delegate address: %w", err)
	}

	vsID, err := EnsureVerifiableService(client, ctx, delegateAccount, authority, vid)
	if err != nil {
		return "", err
	}
	msg := &ectypes.MsgCreateEcosystem{
		Corporation:  authority,
		Signer:       delegateAddr,
		VsId:         vsID,
		Language:     language,
		DocUrl:       docURL,
		DocDigestSri: docHash,
	}

	txResp, err := client.BroadcastTx(ctx, delegateAccount, msg)
	if err != nil {
		return "", fmt.Errorf("failed to broadcast CreateEcosystem: %w", err)
	}

	fmt.Printf("CreateEcosystemWithAuthority: tx %s code %d\n", txResp.TxResponse.TxHash, txResp.TxResponse.Code)

	if txResp.TxResponse.Code != 0 {
		return "", fmt.Errorf("CreateEcosystem failed with code %d: %s",
			txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}

	var txResponse sdk.TxResponse
	txResponseBytes, err := client.Context().Codec.MarshalJSON(txResp.TxResponse)
	if err != nil {
		return "", fmt.Errorf("failed to marshal tx response: %w", err)
	}
	err = client.Context().Codec.UnmarshalJSON(txResponseBytes, &txResponse)
	if err != nil {
		return "", fmt.Errorf("failed to unmarshal tx response: %w", err)
	}

	for _, event := range txResponse.Events {
		if event.Type == "create_ecosystem" {
			for _, attr := range event.Attributes {
				if attr.Key == "ecosystem_id" {
					return attr.Value, nil
				}
			}
		}
	}
	return "", fmt.Errorf("ecosystem_id not found in events")
}

// AddGFDWithAuthority adds a governance framework document with separate authority/delegate.
func AddGFDWithAuthority(
	client cosmosclient.Client,
	ctx context.Context,
	delegateAccount cosmosaccount.Account,
	authority string,
	ecosystemID uint64,
	docLanguage string,
	docURL string,
	docHash string,
	version uint32,
) error {
	delegateAddr, err := delegateAccount.Address(addressPrefix)
	if err != nil {
		return fmt.Errorf("failed to get delegate address: %w", err)
	}

	msg := &gftypes.MsgAddGovernanceFrameworkDocument{
		Corporation:  authority,
		Signer:       delegateAddr,
		EcosystemId:  ecosystemID,
		DocLanguage:  docLanguage,
		DocUrl:       docURL,
		DocDigestSri: docHash,
		Version:      version,
	}

	txResp, err := client.BroadcastTx(ctx, delegateAccount, msg)
	if err != nil {
		return fmt.Errorf("failed to broadcast AddGFD: %w", err)
	}

	fmt.Printf("AddGFDWithAuthority: tx %s code %d\n", txResp.TxResponse.TxHash, txResp.TxResponse.Code)

	if txResp.TxResponse.Code != 0 {
		return fmt.Errorf("AddGFD failed with code %d: %s",
			txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}

	return nil
}

// IncreaseActiveGFVersionWithAuthority increases the active GF version with separate authority/delegate.
func IncreaseActiveGFVersionWithAuthority(
	client cosmosclient.Client,
	ctx context.Context,
	delegateAccount cosmosaccount.Account,
	authority string,
	ecosystemID uint64,
) error {
	delegateAddr, err := delegateAccount.Address(addressPrefix)
	if err != nil {
		return fmt.Errorf("failed to get delegate address: %w", err)
	}

	msg := &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{
		Corporation:     authority,
		Signer:          delegateAddr,
		EcosystemId:     ecosystemID,
		AcceptanceGrace: gftypes.DefaultGfAcceptanceGraceMin,
	}

	txResp, err := client.BroadcastTx(ctx, delegateAccount, msg)
	if err != nil {
		return fmt.Errorf("failed to broadcast IncreaseActiveGFVersion: %w", err)
	}

	fmt.Printf("IncreaseActiveGFVersionWithAuthority: tx %s code %d\n", txResp.TxResponse.TxHash, txResp.TxResponse.Code)

	if txResp.TxResponse.Code != 0 {
		return fmt.Errorf("IncreaseActiveGFVersion failed with code %d: %s",
			txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}

	return nil
}

// UpdateEcosystemWithAuthority moves an ecosystem to the service entry of vid, registering it when needed.
func UpdateEcosystemWithAuthority(
	client cosmosclient.Client,
	ctx context.Context,
	delegateAccount cosmosaccount.Account,
	authority string,
	ecosystemID uint64,
	vid string,
) error {
	delegateAddr, err := delegateAccount.Address(addressPrefix)
	if err != nil {
		return fmt.Errorf("failed to get delegate address: %w", err)
	}

	vsID, err := EnsureVerifiableService(client, ctx, delegateAccount, authority, vid)
	if err != nil {
		return err
	}
	msg := &ectypes.MsgUpdateEcosystem{
		Corporation: authority,
		Signer:      delegateAddr,
		Id:          ecosystemID,
		VsId:        vsID,
	}

	txResp, err := client.BroadcastTx(ctx, delegateAccount, msg)
	if err != nil {
		return fmt.Errorf("failed to broadcast UpdateEcosystem: %w", err)
	}

	fmt.Printf("UpdateEcosystemWithAuthority: tx %s code %d\n", txResp.TxResponse.TxHash, txResp.TxResponse.Code)

	if txResp.TxResponse.Code != 0 {
		return fmt.Errorf("UpdateEcosystem failed with code %d: %s",
			txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}

	return nil
}

// ArchiveEcosystemWithAuthority archives/unarchives an ecosystem with separate authority/delegate.
func ArchiveEcosystemWithAuthority(
	client cosmosclient.Client,
	ctx context.Context,
	delegateAccount cosmosaccount.Account,
	authority string,
	ecosystemID uint64,
	archive bool,
) error {
	delegateAddr, err := delegateAccount.Address(addressPrefix)
	if err != nil {
		return fmt.Errorf("failed to get delegate address: %w", err)
	}

	msg := &ectypes.MsgArchiveEcosystem{
		Corporation: authority,
		Signer:      delegateAddr,
		Id:          ecosystemID,
		Archive:     archive,
	}

	txResp, err := client.BroadcastTx(ctx, delegateAccount, msg)
	if err != nil {
		return fmt.Errorf("failed to broadcast ArchiveEcosystem: %w", err)
	}

	fmt.Printf("ArchiveEcosystemWithAuthority: tx %s code %d\n", txResp.TxResponse.TxHash, txResp.TxResponse.Code)

	if txResp.TxResponse.Code != 0 {
		return fmt.Errorf("ArchiveEcosystem failed with code %d: %s",
			txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}

	return nil
}

// UpdateCorporationWithAuthority points a corporation at one of its
// VerifiableService entries.
func UpdateCorporationWithAuthority(
	client cosmosclient.Client,
	ctx context.Context,
	delegateAccount cosmosaccount.Account,
	authority string,
	vsID uint64,
) error {
	delegateAddr, err := delegateAccount.Address(addressPrefix)
	if err != nil {
		return fmt.Errorf("failed to get delegate address: %w", err)
	}

	msg := &cotypes.MsgUpdateCorporation{
		Corporation: authority,
		Signer:      delegateAddr,
		VsId:        vsID,
	}

	txResp, err := client.BroadcastTx(ctx, delegateAccount, msg)
	if err != nil {
		return fmt.Errorf("failed to broadcast UpdateCorporation: %w", err)
	}

	fmt.Printf("UpdateCorporationWithAuthority: tx %s code %d\n", txResp.TxResponse.TxHash, txResp.TxResponse.Code)

	if txResp.TxResponse.Code != 0 {
		return fmt.Errorf("UpdateCorporation failed with code %d: %s",
			txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}

	return nil
}

// CreateCredentialSchemaWithAuthority creates a credential schema with separate authority/delegate.
func CreateCredentialSchemaWithAuthority(
	client cosmosclient.Client,
	ctx context.Context,
	delegateAccount cosmosaccount.Account,
	authority string,
	ecosystemID uint64,
	schemaData string,
	issuerMode cschema.IssuerOnboardingMode,
	verifierMode cschema.VerifierOnboardingMode,
) (string, error) {
	delegateAddr, err := delegateAccount.Address(addressPrefix)
	if err != nil {
		return "", fmt.Errorf("failed to get delegate address: %w", err)
	}

	msg := &cschema.MsgCreateCredentialSchema{
		Corporation:                              authority,
		Signer:                                   delegateAddr,
		EcosystemId:                              ecosystemID,
		JsonSchema:                               schemaData,
		IssuerOnboardingMode:                     uint32(issuerMode),
		VerifierOnboardingMode:                   uint32(verifierMode),
		HolderOnboardingMode:                     uint32(cschema.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS),
		PricingAssetType:                         uint32(cschema.PricingAssetType_FIAT),
		PricingAsset:                             "USD",
		DigestAlgorithm:                          "sha384",
		IssuerGrantorAccreditationValidityPeriod: &cschema.OptionalUInt32{Value: 0},
		VerifierGrantorAccreditationValidityPeriod: &cschema.OptionalUInt32{Value: 0},
		IssuerAccreditationValidityPeriod:          &cschema.OptionalUInt32{Value: 0},
		VerifierAccreditationValidityPeriod:        &cschema.OptionalUInt32{Value: 0},
		HolderAccreditationValidityPeriod:          &cschema.OptionalUInt32{Value: 0},
	}
	setServiceDeclarations(msg)

	txResp, err := client.BroadcastTx(ctx, delegateAccount, msg)
	if err != nil {
		return "", fmt.Errorf("failed to broadcast CreateCredentialSchema: %w", err)
	}

	fmt.Printf("CreateCredentialSchemaWithAuthority: tx %s code %d\n", txResp.TxResponse.TxHash, txResp.TxResponse.Code)

	if txResp.TxResponse.Code != 0 {
		return "", fmt.Errorf("CreateCredentialSchema failed with code %d: %s",
			txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}

	var txResponse sdk.TxResponse
	txResponseBytes, err := client.Context().Codec.MarshalJSON(txResp.TxResponse)
	if err != nil {
		return "", fmt.Errorf("failed to marshal tx response: %w", err)
	}
	err = client.Context().Codec.UnmarshalJSON(txResponseBytes, &txResponse)
	if err != nil {
		return "", fmt.Errorf("failed to unmarshal tx response: %w", err)
	}

	for _, event := range txResponse.Events {
		if event.Type == "create_credential_schema" {
			for _, attr := range event.Attributes {
				if attr.Key == "schema_id" {
					return attr.Value, nil
				}
			}
		}
	}
	return "", fmt.Errorf("schema_id not found in events")
}

// UpdateCredentialSchemaWithAuthority updates a credential schema with separate authority/delegate.
func UpdateCredentialSchemaWithAuthority(
	client cosmosclient.Client,
	ctx context.Context,
	delegateAccount cosmosaccount.Account,
	authority string,
	csID uint64,
	issuerGrantorValidityPeriod uint32,
	verifierGrantorValidityPeriod uint32,
	issuerValidityPeriod uint32,
	verifierValidityPeriod uint32,
	holderValidityPeriod uint32,
) error {
	delegateAddr, err := delegateAccount.Address(addressPrefix)
	if err != nil {
		return fmt.Errorf("failed to get delegate address: %w", err)
	}

	msg := &cschema.MsgUpdateCredentialSchema{
		Corporation:                              authority,
		Signer:                                   delegateAddr,
		Id:                                       csID,
		IssuerGrantorAccreditationValidityPeriod: &cschema.OptionalUInt32{Value: issuerGrantorValidityPeriod},
		VerifierGrantorAccreditationValidityPeriod: &cschema.OptionalUInt32{Value: verifierGrantorValidityPeriod},
		IssuerAccreditationValidityPeriod:          &cschema.OptionalUInt32{Value: issuerValidityPeriod},
		VerifierAccreditationValidityPeriod:        &cschema.OptionalUInt32{Value: verifierValidityPeriod},
		HolderAccreditationValidityPeriod:          &cschema.OptionalUInt32{Value: holderValidityPeriod},
	}

	txResp, err := client.BroadcastTx(ctx, delegateAccount, msg)
	if err != nil {
		return fmt.Errorf("failed to broadcast UpdateCredentialSchema: %w", err)
	}

	fmt.Printf("UpdateCredentialSchemaWithAuthority: tx %s code %d\n", txResp.TxResponse.TxHash, txResp.TxResponse.Code)

	if txResp.TxResponse.Code != 0 {
		return fmt.Errorf("UpdateCredentialSchema failed with code %d: %s",
			txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}

	return nil
}

// ArchiveCredentialSchemaWithAuthority archives/unarchives a credential schema with separate authority/delegate.
func ArchiveCredentialSchemaWithAuthority(
	client cosmosclient.Client,
	ctx context.Context,
	delegateAccount cosmosaccount.Account,
	authority string,
	csID uint64,
	archive bool,
) error {
	delegateAddr, err := delegateAccount.Address(addressPrefix)
	if err != nil {
		return fmt.Errorf("failed to get delegate address: %w", err)
	}

	msg := &cschema.MsgArchiveCredentialSchema{
		Corporation: authority,
		Signer:      delegateAddr,
		Id:          csID,
		Archive:     archive,
	}

	txResp, err := client.BroadcastTx(ctx, delegateAccount, msg)
	if err != nil {
		return fmt.Errorf("failed to broadcast ArchiveCredentialSchema: %w", err)
	}

	fmt.Printf("ArchiveCredentialSchemaWithAuthority: tx %s code %d\n", txResp.TxResponse.TxHash, txResp.TxResponse.Code)

	if txResp.TxResponse.Code != 0 {
		return fmt.Errorf("ArchiveCredentialSchema failed with code %d: %s",
			txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}

	return nil
}

// EnsureVerifiableService returns the id of the service entry of vid, registering it for authority through the delegate when none exists.
func EnsureVerifiableService(client cosmosclient.Client, ctx context.Context, delegateAccount cosmosaccount.Account, authority, vid string) (uint64, error) {
	if resp, err := vstypes.NewQueryClient(client.Context()).GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Vid: vid}); err == nil {
		return resp.VerifiableService.Id, nil
	}
	delegateAddr, err := delegateAccount.Address(addressPrefix)
	if err != nil {
		return 0, fmt.Errorf("failed to get delegate address: %w", err)
	}
	txResp, err := client.BroadcastTx(ctx, delegateAccount, &vstypes.MsgRegisterVerifiableService{
		Corporation: authority,
		Signer:      delegateAddr,
		Vid:         vid,
	})
	if err != nil {
		return 0, fmt.Errorf("failed to broadcast RegisterVerifiableService: %w", err)
	}
	if txResp.TxResponse.Code != 0 {
		return 0, fmt.Errorf("RegisterVerifiableService failed with code %d: %s", txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}
	for _, event := range txResp.TxResponse.Events {
		if event.Type != "register_verifiable_service" {
			continue
		}
		for _, attr := range event.Attributes {
			if attr.Key == "vs_id" {
				return strconv.ParseUint(attr.Value, 10, 64)
			}
		}
	}
	return 0, fmt.Errorf("vs_id not found in RegisterVerifiableService events")
}
