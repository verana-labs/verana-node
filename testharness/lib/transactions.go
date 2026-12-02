package lib

import (
	"context"
	"fmt"
	"log"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	cschema "github.com/verana-labs/verana-node/x/cs/types"
)

// SendBankTransaction sends tokens from one account to another
func SendBankTransaction(client cosmosclient.Client, ctx context.Context, fromAddress, toAddress string, amount math.Int) error {
	account, err := client.Account(fromAddress)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("amount...", amount)
	msg := banktypes.NewMsgSend(sdk.MustAccAddressFromBech32(fromAddress), sdk.MustAccAddressFromBech32(toAddress), sdk.NewCoins(sdk.NewCoin("uvna", amount)))

	txResp, err := client.BroadcastTx(ctx, account, msg)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Print("SendBankTransaction:\n\n")
	fmt.Println(txResp)

	return nil
}

// setServiceDeclarations declares a SERVICE schema, presented on request, in W3C JSON-LD anchored by digest.
func setServiceDeclarations(msg *cschema.MsgCreateCredentialSchema) {
	msg.SubjectKind = uint32(cschema.SubjectKind_SUBJECT_KIND_SERVICE)
	msg.PresentationMode = uint32(cschema.PresentationMode_PRESENTATION_MODE_ON_REQUEST)
	msg.CredentialFormat = uint32(cschema.CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD)
	msg.CredentialAnchoring = uint32(cschema.CredentialAnchoring_CREDENTIAL_ANCHORING_DIGEST)
}

// CreateCredentialSchema creates a new credential schema
func CreateCredentialSchema(client cosmosclient.Client, ctx context.Context, creator cosmosaccount.Account, override cschema.MsgCreateCredentialSchema) (string, error) {
	creatorAddr, err := creator.Address(addressPrefix)
	if err != nil {
		log.Fatal(err)
	}

	msg := &cschema.MsgCreateCredentialSchema{
		Corporation: creatorAddr,
		Signer:      creatorAddr,
		EcosystemId: override.EcosystemId,
		JsonSchema:  override.JsonSchema,
	}

	var issuerGrantorValidity uint32 = 0
	var verifierGrantorValidity uint32 = 0
	var issuerValidity uint32 = 0
	var verifierValidity uint32 = 0
	var holderValidity uint32 = 0

	if override.IssuerGrantorAccreditationValidityPeriod != nil {
		issuerGrantorValidity = override.IssuerGrantorAccreditationValidityPeriod.Value
	}
	if override.VerifierGrantorAccreditationValidityPeriod != nil {
		verifierGrantorValidity = override.VerifierGrantorAccreditationValidityPeriod.Value
	}
	if override.IssuerAccreditationValidityPeriod != nil {
		issuerValidity = override.IssuerAccreditationValidityPeriod.Value
	}
	if override.VerifierAccreditationValidityPeriod != nil {
		verifierValidity = override.VerifierAccreditationValidityPeriod.Value
	}
	if override.HolderAccreditationValidityPeriod != nil {
		holderValidity = override.HolderAccreditationValidityPeriod.Value
	}

	msg.IssuerGrantorAccreditationValidityPeriod = &cschema.OptionalUInt32{Value: issuerGrantorValidity}
	msg.VerifierGrantorAccreditationValidityPeriod = &cschema.OptionalUInt32{Value: verifierGrantorValidity}
	msg.IssuerAccreditationValidityPeriod = &cschema.OptionalUInt32{Value: issuerValidity}
	msg.VerifierAccreditationValidityPeriod = &cschema.OptionalUInt32{Value: verifierValidity}
	msg.HolderAccreditationValidityPeriod = &cschema.OptionalUInt32{Value: holderValidity}

	msg.IssuerOnboardingMode = override.IssuerOnboardingMode
	msg.VerifierOnboardingMode = override.VerifierOnboardingMode
	msg.HolderOnboardingMode = override.HolderOnboardingMode

	msg.VerifierCredentialSchemaIds = override.VerifierCredentialSchemaIds
	msg.SubjectKind = override.SubjectKind
	msg.PresentationMode = override.PresentationMode
	msg.CredentialFormat = override.CredentialFormat
	msg.CredentialAnchoring = override.CredentialAnchoring
	msg.PresentationValidityPeriod = override.PresentationValidityPeriod
	if msg.SubjectKind == 0 {
		setServiceDeclarations(msg)
	}

	msg.PricingAssetType = override.PricingAssetType
	msg.PricingAsset = override.PricingAsset
	msg.DigestAlgorithm = override.DigestAlgorithm

	txResp, err := client.BroadcastTx(ctx, creator, msg)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Print("CreateCredentialSchema:\n\n")
	fmt.Println(txResp)

	var txResponse sdk.TxResponse
	txResponseBytes, err := client.Context().Codec.MarshalJSON(txResp.TxResponse)
	if err != nil {
		log.Fatal(err)
	}
	err = client.Context().Codec.UnmarshalJSON(txResponseBytes, &txResponse)
	if err != nil {
		log.Fatal(err)
	}

	for _, event := range txResponse.Events {
		if event.Type == "create_credential_schema" {
			for _, attribute := range event.Attributes {
				if attribute.Key == "schema_id" {
					fmt.Println("Created CredentialSchema ID:", attribute.Value)
					return attribute.Value, nil
				}
			}
		}
	}
	return "no attribute found", fmt.Errorf("no attribute found")
}
