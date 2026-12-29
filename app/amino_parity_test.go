package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/api/amino"
	basev1beta1 "cosmossdk.io/api/cosmos/base/v1beta1"
	ed25519v1 "cosmossdk.io/api/cosmos/crypto/ed25519"
	"cosmossdk.io/log/v2"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/baseapp"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	txtypes "github.com/cosmos/cosmos-sdk/types/tx"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsign "github.com/cosmos/cosmos-sdk/x/auth/signing"
	gogoproto "github.com/cosmos/gogoproto/proto"
	"github.com/stretchr/testify/require"
	groupv1 "github.com/verana-labs/cosmos-group/api/cosmos/group/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	acv1 "github.com/verana-labs/verana-node/api/verana/ac/v1"
	cov1 "github.com/verana-labs/verana-node/api/verana/co/v1"
	csv1 "github.com/verana-labs/verana-node/api/verana/cs/v1"
	dev1 "github.com/verana-labs/verana-node/api/verana/de/v1"
	div1 "github.com/verana-labs/verana-node/api/verana/di/v1"
	dsv1 "github.com/verana-labs/verana-node/api/verana/ds/v1"
	ecv1 "github.com/verana-labs/verana-node/api/verana/ec/v1"
	gfv1 "github.com/verana-labs/verana-node/api/verana/gf/v1"
	poav1 "github.com/verana-labs/verana-node/api/verana/poa/v1"
	tdv1 "github.com/verana-labs/verana-node/api/verana/td/v1"
	vsv1 "github.com/verana-labs/verana-node/api/verana/vs/v1"
	xrv1 "github.com/verana-labs/verana-node/api/verana/xr/v1"
)

// The golden file is shared with ts-proto/test/scripts/checkAminoParity.ts.
// Regenerate with UPDATE_AMINO_GOLDEN=1.
const aminoParityGolden = "../ts-proto/test/fixtures/amino-parity.json"

type aminoParityCase struct {
	Name    string          `json:"name"`
	TypeURL string          `json:"type_url"`
	Proto   string          `json:"proto"`
	Amino   json.RawMessage `json:"amino"`
}

const (
	apCorp    = "verana1corporation"
	apSigner  = "verana1signer"
	apCouncil = "verana1council"
)

func apCoins(denom string, amount string) []*basev1beta1.Coin {
	return []*basev1beta1.Coin{{Denom: denom, Amount: amount}}
}

func apTime(s string) *timestamppb.Timestamp {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		panic(err)
	}
	return timestamppb.New(t)
}

func apDur(d time.Duration) *durationpb.Duration { return durationpb.New(d) }

func apAny(typeURL string, m proto.Message) *anypb.Any {
	bz, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
	if err != nil {
		panic(err)
	}
	return &anypb.Any{TypeUrl: typeURL, Value: bz}
}

func apDigest() []byte {
	b := make([]byte, 48)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}

func aminoParitySamples() []struct {
	name string
	msg  proto.Message
} {
	day := 24 * time.Hour
	tdParams := &tdv1.Params{
		TrustDepositRate: "200000000000000000", MainFiatCurrency: "USD", TuPegValueGenesis: "1000000000000000000",
		TuDecayRate: "10000000000000000", EpochLength: apDur(day), VuaRewardRate: "50000000000000000",
		VnaTotalSupply: 1_000_000_000_000_000, NetworkGasPrice: "3000000000000000",
		MaxGasPerMsgType: []*tdv1.MaxGasEntry{{MsgTypeUrl: "/verana.di.v1.MsgStoreDigest", MaxGas: 200000}, {MsgTypeUrl: "/verana.ec.v1.MsgCreateEcosystem", MaxGas: 400000}},
	}
	sponsored := []dev1.MsgType{dev1.MsgType_MSG_TYPE_STORE_DIGEST, dev1.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE}
	return []struct {
		name string
		msg  proto.Message
	}{
		{"ac/MsgUpdateParams", &acv1.MsgUpdateParams{Signer: apCouncil, Params: &acv1.Params{AccreditationMaxEntriesPerParticipation: 50}, Keys: []string{"accreditation_max_entries_per_participation"}}},
		{"ac/MsgStartOnboarding", &acv1.MsgStartOnboarding{Corporation: apCorp, Signer: apSigner, Role: tdv1.AccreditationRole_ISSUER, ValidatorAccreditationId: 3, ValidationFees: 5, IssuanceFees: 6, VerificationFees: 7, VuaRewardRate: "50000000000000000", VsId: 2}},
		{"ac/MsgRenewOnboarding", &acv1.MsgRenewOnboarding{Corporation: apCorp, Signer: apSigner, Id: 4}},
		{"ac/MsgValidateOnboarding", &acv1.MsgValidateOnboarding{Corporation: apCorp, Signer: apSigner, Id: 4, EffectiveUntil: apTime("2027-01-01T00:00:00Z"), ValidationFees: 1, IssuanceFees: 3, VerificationFees: 2, OnboardingSummaryDigest: "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb", IssuanceFeeDiscount: "500000000000000000", VerificationFeeDiscount: "250000000000000000"}},
		{"ac/MsgWithdrawOnboardingRequest", &acv1.MsgWithdrawOnboardingRequest{Corporation: apCorp, Signer: apSigner, Id: 4}},
		{"ac/MsgSlashParticipationTrustDeposit", &acv1.MsgSlashParticipationTrustDeposit{Corporation: apCorp, Signer: apSigner, VsId: 2, SchemaId: 3, Role: tdv1.AccreditationRole_VERIFIER, Percent: "100000000000000000", Exclude: true}},
		{"ac/MsgSetParticipationExclusion", &acv1.MsgSetParticipationExclusion{Corporation: apCorp, Signer: apSigner, VsId: 2, SchemaId: 3, Role: tdv1.AccreditationRole_HOLDER, Excluded: true}},
		{"ac/MsgTriggerResolver", &acv1.MsgTriggerResolver{Corporation: apCorp, Signer: apSigner, VsId: 2, Id: 9}},
		{"ac/MsgCreateRootAccreditation", &acv1.MsgCreateRootAccreditation{Corporation: apCorp, Signer: apSigner, SchemaId: 3, VsId: 2, EffectiveFrom: apTime("2026-12-01T00:00:00Z"), EffectiveUntil: apTime("2027-12-01T00:00:00.5Z"), ValidationFees: 1, IssuanceFees: 2, VerificationFees: 3}},
		{"ac/MsgCreateRootAccreditation/above-2^53", &acv1.MsgCreateRootAccreditation{Corporation: apCorp, Signer: apSigner, SchemaId: 3, VsId: 2, ValidationFees: 10_000_000_000_000_001, IssuanceFees: 18_446_744_073_709_551_615, VerificationFees: 9_007_199_254_740_993}},
		{"ac/MsgSetAccreditationEffectiveUntil", &acv1.MsgSetAccreditationEffectiveUntil{Corporation: apCorp, Signer: apSigner, Id: 5, EffectiveUntil: apTime("2028-01-01T00:00:00Z")}},
		{"ac/MsgRevokeAccreditation", &acv1.MsgRevokeAccreditation{Corporation: apCorp, Signer: apSigner, Id: 5}},
		{"ac/MsgSelfCreateAccreditation", &acv1.MsgSelfCreateAccreditation{Corporation: apCorp, Signer: apSigner, Role: tdv1.AccreditationRole_VERIFIER, ValidatorAccreditationId: 3, VsId: 2, EffectiveFrom: apTime("2026-12-01T00:00:00Z"), EffectiveUntil: apTime("2027-12-01T00:00:00Z"), VerificationFees: 4, ValidationFees: 2}},
		{"ac/MsgRecordCredentialIssuance", &acv1.MsgRecordCredentialIssuance{Corporation: apCorp, Signer: apSigner, ExchangeId: "ex-1", SchemaId: 3, IssuerAccreditationId: 5, IssuerVsId: 2, VuaIssuerAccreditationId: 6, CredentialDigest: apDigest(), CredentialValidUntil: apTime("2027-06-01T12:00:00Z"), MaxTrustFeesSet: true, MaxTrustFees: 9}},
		{"ac/MsgRecordCredentialPresentation", &acv1.MsgRecordCredentialPresentation{Corporation: apCorp, Signer: apSigner, ExchangeId: "ex-2", SchemaId: 3, VerifierAccreditationId: 7, VerifierVsId: 4, IssuerAccreditationId: 5, IssuerVsId: 2, VuaIssuerAccreditationId: 6, PresentationDigest: apDigest(), MaxTrustFeesSet: true, MaxTrustFees: 4}},
		{"ac/MsgRecordCredentialPresentation/limit-zero", &acv1.MsgRecordCredentialPresentation{Corporation: apCorp, Signer: apSigner, ExchangeId: "ex-2", SchemaId: 3, VerifierAccreditationId: 7, VerifierVsId: 4, IssuerAccreditationId: 5, IssuerVsId: 2, VuaIssuerAccreditationId: 6, PresentationDigest: apDigest(), MaxTrustFeesSet: true}},

		{"co/MsgUpdateParams", &cov1.MsgUpdateParams{Signer: apCouncil, Params: &cov1.Params{CorporationCreationFee: 5000}, Keys: []string{"corporation_creation_fee"}}},
		{"co/MsgCreateCorporation", &cov1.MsgCreateCorporation{
			Signer: apSigner, Members: []*cov1.Member{{Address: "verana1member", Weight: "1", Metadata: "m"}},
			GroupMetadata: "g", GroupPolicyMetadata: "p",
			DecisionPolicy: apAny("/cosmos.group.v1.ThresholdDecisionPolicy", &groupv1.ThresholdDecisionPolicy{Threshold: "1", Windows: &groupv1.DecisionPolicyWindows{VotingPeriod: apDur(day), MinExecutionPeriod: apDur(0)}}),
			Language:       "en", DocUrl: "https://corp.example/egf.pdf", DocDigestSri: "sha384-abc", Vid: "did:web:corp.example", VsAccount: "verana1vsaccount", NgfVersion: 2,
			VsAccountMsgTypes:   []dev1.MsgType{dev1.MsgType_MSG_TYPE_TRIGGER_RESOLVER, dev1.MsgType_MSG_TYPE_UPDATE_CORPORATION},
			VsAccountSpendLimit: apCoins("uvna", "70"), VsAccountFeeSpendLimit: apCoins("uvna", "40"), VsAccountPeriod: apDur(time.Hour + 5),
		}},
		{"co/MsgUpdateCorporation", &cov1.MsgUpdateCorporation{Corporation: apCorp, Signer: apSigner, VsId: 7}},
		{"co/MsgSetSponsor", &cov1.MsgSetSponsor{Signer: apCorp, SponsorCorporationId: 3}},
		{"co/MsgSetSponsor/clear", &cov1.MsgSetSponsor{Signer: apCorp}},

		{"cs/MsgUpdateParams", &csv1.MsgUpdateParams{Signer: apCouncil, Params: &csv1.Params{
			CredentialSchemaSchemaMaxSize: 8192, CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays: 3650,
			CredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays: 3650, CredentialSchemaIssuerAccreditationValidityPeriodMaxDays: 3650,
			CredentialSchemaVerifierAccreditationValidityPeriodMaxDays: 3650, CredentialSchemaHolderAccreditationValidityPeriodMaxDays: 3650,
			CredentialSchemaPresentationValidityPeriodMaxDays: 365, CredentialSchemaCreationFee: 3000,
		}, Keys: []string{"credential_schema_schema_max_size", "credential_schema_presentation_validity_period_max_days", "credential_schema_creation_fee"}}},
		{"cs/MsgCreateCredentialSchema", &csv1.MsgCreateCredentialSchema{
			Corporation: apCorp, Signer: apSigner, JsonSchema: `{"$id":"vpr:verana:mainnet/cs/v1/js/1","title":"A & B <c>"}`,
			IssuerOnboardingMode: 1, VerifierOnboardingMode: 2, PricingAssetType: 1, PricingAsset: "uvna", DigestAlgorithm: "sha384",
			HolderOnboardingMode: 1, EcosystemId: 7, VerifierCredentialSchemaIds: []uint64{3, 4}, SubjectKind: 1, PresentationMode: 1,
			CredentialFormat: 1, CredentialAnchoring: 1, PresentationValidityPeriod: apDur(day),
			IssuerGrantorAccreditationValidityPeriod: &csv1.OptionalUInt32{Value: 365}, VerifierGrantorAccreditationValidityPeriod: &csv1.OptionalUInt32{},
			IssuerAccreditationValidityPeriod: &csv1.OptionalUInt32{Value: 180}, VerifierAccreditationValidityPeriod: &csv1.OptionalUInt32{},
			HolderAccreditationValidityPeriod: &csv1.OptionalUInt32{Value: 30},
		}},
		{"cs/MsgUpdateCredentialSchema", &csv1.MsgUpdateCredentialSchema{Corporation: apCorp, Signer: apSigner, Id: 3, PresentationValidityPeriod: apDur(time.Hour), VerifierCredentialSchemaIds: []uint64{5},
			IssuerGrantorAccreditationValidityPeriod: &csv1.OptionalUInt32{}, VerifierGrantorAccreditationValidityPeriod: &csv1.OptionalUInt32{Value: 90},
			IssuerAccreditationValidityPeriod: &csv1.OptionalUInt32{}, HolderAccreditationValidityPeriod: &csv1.OptionalUInt32{Value: 7}}},
		{"cs/MsgCreateCredentialSchema/verifier-periods", &csv1.MsgCreateCredentialSchema{Corporation: apCorp, Signer: apSigner, EcosystemId: 7,
			VerifierGrantorAccreditationValidityPeriod: &csv1.OptionalUInt32{Value: 90}, VerifierAccreditationValidityPeriod: &csv1.OptionalUInt32{Value: 60}}},
		{"cs/MsgUpdateCredentialSchema/issuer-periods", &csv1.MsgUpdateCredentialSchema{Corporation: apCorp, Signer: apSigner, Id: 3,
			IssuerGrantorAccreditationValidityPeriod: &csv1.OptionalUInt32{Value: 200}, IssuerAccreditationValidityPeriod: &csv1.OptionalUInt32{Value: 100},
			VerifierAccreditationValidityPeriod: &csv1.OptionalUInt32{Value: 50}}},
		{"cs/MsgArchiveCredentialSchema", &csv1.MsgArchiveCredentialSchema{Corporation: apCorp, Signer: apSigner, Id: 3, Archive: true}},

		{"de/MsgUpdateParams", &dev1.MsgUpdateParams{Signer: apCouncil, Params: &dev1.Params{VsAccountFeePeriod: apDur(30 * day)}, Keys: []string{"vs_account_fee_period"}}},
		{"de/MsgGrantDelegateAuthorization", &dev1.MsgGrantDelegateAuthorization{
			Corporation: apCorp, Signer: apSigner, Grantee: "verana1grantee", MsgTypes: []dev1.MsgType{dev1.MsgType_MSG_TYPE_CREATE_ECOSYSTEM, dev1.MsgType_MSG_TYPE_STORE_DIGEST},
			Expiration: apTime("2027-01-01T00:00:00Z"), AuthzSpendLimit: apCoins("uvna", "100"), AuthzSpendLimitPeriod: apDur(time.Hour),
			FeegrantSpendLimit: apCoins("uvna", "50"), FeegrantSpendLimitPeriod: apDur(2 * time.Hour),
		}},
		{"de/MsgRevokeDelegateAuthorization", &dev1.MsgRevokeDelegateAuthorization{Corporation: apCorp, Signer: apSigner, Grantee: "verana1grantee"}},
		{"de/MsgGrantSponsorship", &dev1.MsgGrantSponsorship{
			Signer: apCorp, SponsoredCorporationId: 4, MsgTypes: sponsored, SpendLimit: apCoins("uvna", "1000"), Period: apDur(day),
			Expiration: apTime("2027-01-01T00:00:00Z"), CoversFees: true, FeeSpendLimit: apCoins("uvna", "200"),
		}},
		{"de/MsgGrantSponsorship/minimal", &dev1.MsgGrantSponsorship{Signer: apCorp, SponsoredCorporationId: 4}},
		{"de/MsgRevokeSponsorship", &dev1.MsgRevokeSponsorship{Corporation: apCorp, Signer: apSigner, SponsoredCorporationId: 4}},

		{"di/MsgUpdateParams", &div1.MsgUpdateParams{Signer: apCouncil, Params: &div1.Params{DigestCreationFee: 300}, Keys: []string{"digest_creation_fee"}}},
		{"di/MsgStoreDigest", &div1.MsgStoreDigest{Corporation: apCorp, Signer: apSigner, Digest: apDigest(), VsId: 7, Expires: apTime("2026-01-02T03:04:05Z")}},
		{"di/MsgRevokeDigest", &div1.MsgRevokeDigest{Corporation: apCorp, Signer: apSigner, Digest: apDigest(), AccreditationId: 3}},

		{"ds/MsgUpdateParams", &dsv1.MsgUpdateParams{Signer: apCouncil, Params: &dsv1.Params{
			ValidatorNodeBudget: "300000000000000000", ValidatorTargetUptime: "950000000000000000", ValidatorMinUptime: "500000000000000000",
			CouncilBudget: "100000000000000000", FoundationBudget: "100000000000000000", FoundationAccount: "verana1foundation",
			VnaHolderMaxYieldRate: "80000000000000000", UnbondingPeriod: apDur(21 * day), BondingEnabled: true,
		}, Keys: []string{"validator_node_budget", "foundation_account", "bonding_enabled"}}},

		{"ec/MsgUpdateParams", &ecv1.MsgUpdateParams{Signer: apCouncil, Params: &ecv1.Params{EcosystemCreationFee: 2000}, Keys: []string{"ecosystem_creation_fee"}}},
		{"ec/MsgCreateEcosystem", &ecv1.MsgCreateEcosystem{Corporation: apCorp, Signer: apSigner, VsId: 2, Language: "en", DocUrl: "https://eco.example/egf.pdf", DocDigestSri: "sha384-abc"}},
		{"ec/MsgUpdateEcosystem", &ecv1.MsgUpdateEcosystem{Corporation: apCorp, Signer: apSigner, Id: 7, VsId: 3, Transition: apDur(time.Hour)}},
		{"ec/MsgArchiveEcosystem", &ecv1.MsgArchiveEcosystem{Corporation: apCorp, Signer: apSigner, Id: 7, Archive: true}},

		{"gf/MsgUpdateParams", &gfv1.MsgUpdateParams{Signer: apCouncil, Params: &gfv1.Params{GfAcceptanceGraceMin: apDur(30 * day), GfDocumentCreationFee: 400}, Keys: []string{"gf_acceptance_grace_min", "gf_document_creation_fee"}}},
		{"gf/MsgAddGovernanceFrameworkDocument", &gfv1.MsgAddGovernanceFrameworkDocument{Corporation: apCorp, Signer: apSigner, EcosystemId: 7, DocLanguage: "en", DocUrl: "https://eco.example/egf-v2.pdf", DocDigestSri: "sha384-abc", Version: 2}},
		{"gf/MsgAddGovernanceFrameworkDocument/network", &gfv1.MsgAddGovernanceFrameworkDocument{Signer: apCouncil, Network: true, DocLanguage: "en", DocUrl: "https://verana.example/ngf.pdf", DocDigestSri: "sha384-abc", Version: 2}},
		{"gf/MsgIncreaseActiveGovernanceFrameworkVersion", &gfv1.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: apCorp, Signer: apSigner, EcosystemId: 7, AcceptanceGrace: apDur(30 * day)}},
		{"gf/MsgIncreaseActiveGovernanceFrameworkVersion/network", &gfv1.MsgIncreaseActiveGovernanceFrameworkVersion{Signer: apCouncil, Network: true, AcceptanceGrace: apDur(30 * day)}},
		{"gf/MsgAcceptGovernanceFrameworkVersion", &gfv1.MsgAcceptGovernanceFrameworkVersion{Corporation: apCorp, Signer: apSigner, Network: true, Version: 1}},
		{"gf/MsgAcceptGovernanceFrameworkVersion/ecosystem", &gfv1.MsgAcceptGovernanceFrameworkVersion{Corporation: apCorp, Signer: apSigner, EcosystemId: 7, Version: 3}},
		{"gf/MsgAcceptCorporationGovernanceFramework", &gfv1.MsgAcceptCorporationGovernanceFramework{Signer: apSigner, CorporationId: 1, Version: 2}},

		{"poa/MsgAddValidator", &poav1.MsgAddValidator{
			Authority: apCouncil, ValidatorAddress: "veranavaloper1validator",
			Description: &poav1.Description{Moniker: "val-1", Identity: "6A0D65E29A4CBC8E", Website: "https://val.example", SecurityContact: "ops@val.example", Details: "council validator"},
			Pubkey:      apAny("/cosmos.crypto.ed25519.PubKey", &ed25519v1.PubKey{Key: apDigest()[:32]}),
		}},
		{"poa/MsgAddValidator/empty-description", &poav1.MsgAddValidator{Authority: apCouncil, ValidatorAddress: "veranavaloper1validator", Description: &poav1.Description{}}},
		{"poa/MsgRemoveValidator", &poav1.MsgRemoveValidator{Authority: apCouncil, ValidatorAddress: "veranavaloper1validator"}},
		{"poa/MsgSelfRemoveValidator", &poav1.MsgSelfRemoveValidator{ValidatorAddress: "veranavaloper1validator"}},

		{"td/MsgUpdateParams", &tdv1.MsgUpdateParams{Signer: apCouncil, Params: tdParams, Keys: []string{"trust_deposit_rate", "network_gas_price", "max_gas_per_msg_type"}}},
		{"td/MsgUpdateParams/tu-decay-rate", &tdv1.MsgUpdateParams{Signer: apCouncil, Params: &tdv1.Params{TuDecayRate: "2000000000000000"}, Keys: []string{"tu_decay_rate"}}},
		{"td/MsgSlashTrustDeposit", &tdv1.MsgSlashTrustDeposit{Signer: apCouncil, CorporationId: 4, Percent: "250000000000000000", Exclude: true}},
		{"td/MsgRepaySlash", &tdv1.MsgRepaySlash{Corporation: apCorp, Signer: apSigner, VsId: 2, SchemaId: 3, Role: tdv1.AccreditationRole_ISSUER}},
		{"td/MsgSetCorporationExclusion", &tdv1.MsgSetCorporationExclusion{Signer: apCouncil, CorporationId: 4, Excluded: true}},

		{"vs/MsgUpdateParams", &vsv1.MsgUpdateParams{Signer: apCouncil, Params: &vsv1.Params{VsCreationFee: 1000, VidRotationMaxTransition: apDur(7 * day), VsMaxPublishedCredentials: 8, VsMaxDocumentSize: 2048}, Keys: []string{"vs_creation_fee", "vid_rotation_max_transition", "vs_max_published_credentials", "vs_max_document_size"}}},
		{"vs/MsgRegisterVerifiableService", &vsv1.MsgRegisterVerifiableService{
			Corporation: apCorp, Signer: apSigner, Vid: "did:web:vs.example", VsAccount: "verana1vsaccount", VsAccountMsgTypes: sponsored,
			VsAccountSpendLimit: apCoins("uvna", "70"), VsAccountFeeSpendLimit: apCoins("uvna", "40"), VsAccountPeriod: apDur(time.Hour),
		}},
		{"vs/MsgUpdateVerifiableService", &vsv1.MsgUpdateVerifiableService{
			Corporation: apCorp, Signer: apSigner, VsId: 2, VsAccount: "verana1vsaccount2", VsAccountMsgTypes: sponsored,
			VsAccountSpendLimit: apCoins("uvna", "80"), VsAccountFeeSpendLimit: apCoins("uvna", "30"), VsAccountPeriod: apDur(2 * time.Hour),
			ReservedVid: "did:web:reserved.example",
		}},
		{"vs/MsgUpdateVerifiableService/release-reserved", &vsv1.MsgUpdateVerifiableService{Corporation: apCorp, Signer: apSigner, VsId: 2, ReleaseReservedVid: true}},
		{"vs/MsgUpdateVerifiableService/clear-account", &vsv1.MsgUpdateVerifiableService{Corporation: apCorp, Signer: apSigner, VsId: 2, ClearVsAccount: true}},
		{"vs/MsgRotateVerifiableIdentifier", &vsv1.MsgRotateVerifiableIdentifier{Signer: apCorp, VsId: 2, Vid: "did:web:new.example", Transition: apDur(time.Hour)}},

		{"xr/MsgUpdateParams", &xrv1.MsgUpdateParams{Signer: apCouncil, Params: &xrv1.Params{TwapWindow: apDur(10 * time.Minute)}, Keys: []string{"twap_window"}}},
		{"xr/MsgCreateExchangeRate", &xrv1.MsgCreateExchangeRate{Signer: apCouncil, BaseAssetType: csv1.PricingAssetType_COIN, BaseAsset: "uvna", QuoteAssetType: csv1.PricingAssetType_FIAT, QuoteAsset: "USD", Rate: 1500, RateScale: 6, ValidityDuration: apDur(time.Hour)}},
		{"xr/MsgUpdateExchangeRate", &xrv1.MsgUpdateExchangeRate{Signer: "verana1feeder", Id: 1, Rate: 1600, RateScale: 6, RateScaleSet: true}},
		{"xr/MsgUpdateExchangeRate/scale-0", &xrv1.MsgUpdateExchangeRate{Signer: "verana1feeder", Id: 1, Rate: 1600, RateScaleSet: true}},
		{"xr/MsgUpdateExchangeRate/above-2^53", &xrv1.MsgUpdateExchangeRate{Signer: "verana1feeder", Id: 1, Rate: 9_007_199_254_740_993, RateScale: 6, RateScaleSet: true}},
		{"xr/MsgRescaleExchangeRate", &xrv1.MsgRescaleExchangeRate{Signer: apCouncil, Id: 1, RateScale: 9, RateScaleSet: true}},
		{"xr/MsgRescaleExchangeRate/scale-0", &xrv1.MsgRescaleExchangeRate{Signer: apCouncil, Id: 1, RateScaleSet: true}},
		{"xr/MsgSetExchangeRateState", &xrv1.MsgSetExchangeRateState{Signer: apCouncil, Id: 1, State: true}},
		{"xr/MsgGrantExchangeRateAuthorization", &xrv1.MsgGrantExchangeRateAuthorization{Signer: apCouncil, XrId: 1, Feeder: "verana1feeder", Expiration: apTime("2027-01-01T00:00:00Z"), MinInterval: apDur(time.Minute), MaxDeviationBps: 500}},
		{"xr/MsgRevokeExchangeRateAuthorization", &xrv1.MsgRevokeExchangeRateAuthorization{Signer: apCouncil, XrId: 1, Feeder: "verana1feeder"}},

		{"ac/MsgValidateOnboarding/minimal", &acv1.MsgValidateOnboarding{Corporation: apCorp, Signer: apSigner, Id: 4}},
		{"cs/MsgUpdateParams/empty", &csv1.MsgUpdateParams{Signer: apCouncil, Params: &csv1.Params{}}},
		{"co/MsgUpdateParams/empty", &cov1.MsgUpdateParams{Signer: apCouncil, Params: &cov1.Params{}}},
		{"de/MsgUpdateParams/empty", &dev1.MsgUpdateParams{Signer: apCouncil, Params: &dev1.Params{}}},
		{"di/MsgUpdateParams/empty", &div1.MsgUpdateParams{Signer: apCouncil, Params: &div1.Params{}}},
		{"ec/MsgUpdateParams/empty", &ecv1.MsgUpdateParams{Signer: apCouncil, Params: &ecv1.Params{}}},
		{"ds/MsgUpdateParams/empty", &dsv1.MsgUpdateParams{Signer: apCouncil, Params: &dsv1.Params{}}},
		{"gf/MsgUpdateParams/empty", &gfv1.MsgUpdateParams{Signer: apCouncil, Params: &gfv1.Params{}}},
		{"td/MsgUpdateParams/empty", &tdv1.MsgUpdateParams{Signer: apCouncil, Params: &tdv1.Params{}}},
		{"vs/MsgUpdateParams/empty", &vsv1.MsgUpdateParams{Signer: apCouncil, Params: &vsv1.Params{}}},
		{"xr/MsgUpdateParams/empty", &xrv1.MsgUpdateParams{Signer: apCouncil, Params: &xrv1.Params{}}},
		{"xr/MsgCreateExchangeRate/no-validity", &xrv1.MsgCreateExchangeRate{Signer: apCouncil, BaseAssetType: csv1.PricingAssetType_COIN, BaseAsset: "uvna", QuoteAssetType: csv1.PricingAssetType_FIAT, QuoteAsset: "USD", Rate: 1500, RateScale: 6}},
		{"ds/MsgUpdateParams/partial", &dsv1.MsgUpdateParams{Signer: apCouncil, Params: &dsv1.Params{ValidatorNodeBudget: "1000000000000000000", UnbondingPeriod: apDur(21 * day)}, Keys: []string{"validator_node_budget", "unbonding_period"}}},
		{"group/MsgSubmitProposal/no-exec", &groupv1.MsgSubmitProposal{
			GroupPolicyAddress: apCouncil, Proposers: []string{"verana1member"}, Title: "t", Summary: "s",
			Messages: []*anypb.Any{
				apAny("/verana.co.v1.MsgUpdateParams", &cov1.MsgUpdateParams{Signer: apCouncil, Params: &cov1.Params{}}),
				apAny("/verana.ds.v1.MsgUpdateParams", &dsv1.MsgUpdateParams{Signer: apCouncil, Params: &dsv1.Params{ValidatorNodeBudget: "1000000000000000000", UnbondingPeriod: apDur(21 * day)}, Keys: []string{"validator_node_budget", "unbonding_period"}}),
			},
		}},
		{"group/MsgSubmitProposal/td-params", &groupv1.MsgSubmitProposal{
			GroupPolicyAddress: apCouncil, Proposers: []string{"verana1member"}, Metadata: "ipfs://proposal", Title: "Update td params", Summary: "gas caps",
			Messages: []*anypb.Any{apAny("/verana.td.v1.MsgUpdateParams", &tdv1.MsgUpdateParams{Signer: apCouncil, Params: tdParams, Keys: []string{"max_gas_per_msg_type"}})},
			Exec:     groupv1.Exec_EXEC_TRY,
		}},
		{"group/MsgSubmitProposal/members", &groupv1.MsgSubmitProposal{
			GroupPolicyAddress: apCorp, Proposers: []string{"verana1member"}, Title: "Add a member", Summary: "s",
			Messages: []*anypb.Any{apAny("/cosmos.group.v1.MsgUpdateGroupMembers", &groupv1.MsgUpdateGroupMembers{Admin: apCorp, GroupId: 3, MemberUpdates: []*groupv1.MemberRequest{{Address: "verana1member2", Weight: "1"}}})},
		}},
		{"group/MsgVote", &groupv1.MsgVote{ProposalId: 7, Voter: "verana1member", Option: groupv1.VoteOption_VOTE_OPTION_YES, Metadata: "m", Exec: groupv1.Exec_EXEC_TRY}},
		{"group/MsgExec", &groupv1.MsgExec{ProposalId: 7, Executor: "verana1member"}},
		{"group/MsgWithdrawProposal", &groupv1.MsgWithdrawProposal{ProposalId: 7, Address: "verana1member"}},
		{"group/MsgLeaveGroup", &groupv1.MsgLeaveGroup{Address: "verana1member", GroupId: 3}},
		{"group/MsgUpdateGroupMembers", &groupv1.MsgUpdateGroupMembers{Admin: apCorp, GroupId: 3, MemberUpdates: []*groupv1.MemberRequest{
			{Address: "verana1member2", Weight: "2", Metadata: "m"}, {Address: "verana1member", Weight: "0"},
		}}},
		{"group/MsgUpdateGroupAdmin", &groupv1.MsgUpdateGroupAdmin{Admin: apCorp, GroupId: 3, NewAdmin: "verana1admin"}},
		{"group/MsgUpdateGroupMetadata", &groupv1.MsgUpdateGroupMetadata{Admin: apCorp, GroupId: 3, Metadata: "g"}},
		{"group/MsgUpdateGroupPolicyAdmin", &groupv1.MsgUpdateGroupPolicyAdmin{Admin: apCorp, GroupPolicyAddress: apCorp, NewAdmin: "verana1admin"}},
		{"group/MsgUpdateGroupPolicyMetadata", &groupv1.MsgUpdateGroupPolicyMetadata{Admin: apCorp, GroupPolicyAddress: apCorp, Metadata: "p"}},
		{"group/MsgUpdateGroupPolicyDecisionPolicy/threshold", &groupv1.MsgUpdateGroupPolicyDecisionPolicy{Admin: apCorp, GroupPolicyAddress: apCorp,
			DecisionPolicy: apAny("/cosmos.group.v1.ThresholdDecisionPolicy", &groupv1.ThresholdDecisionPolicy{Threshold: "2", Windows: &groupv1.DecisionPolicyWindows{VotingPeriod: apDur(day), MinExecutionPeriod: apDur(time.Hour)}}),
		}},
		{"group/MsgUpdateGroupPolicyDecisionPolicy/percentage", &groupv1.MsgUpdateGroupPolicyDecisionPolicy{Admin: apCouncil, GroupPolicyAddress: apCouncil,
			DecisionPolicy: apAny("/cosmos.group.v1.PercentageDecisionPolicy", &groupv1.PercentageDecisionPolicy{Percentage: "0.6666", Windows: &groupv1.DecisionPolicyWindows{VotingPeriod: apDur(day), MinExecutionPeriod: apDur(time.Minute)}}),
		}},
	}
}

// groupMsgTypes lists the x/group messages the client converts.
var groupMsgTypes = []string{
	"/cosmos.group.v1.MsgExec",
	"/cosmos.group.v1.MsgLeaveGroup",
	"/cosmos.group.v1.MsgSubmitProposal",
	"/cosmos.group.v1.MsgUpdateGroupAdmin",
	"/cosmos.group.v1.MsgUpdateGroupMembers",
	"/cosmos.group.v1.MsgUpdateGroupMetadata",
	"/cosmos.group.v1.MsgUpdateGroupPolicyAdmin",
	"/cosmos.group.v1.MsgUpdateGroupPolicyDecisionPolicy",
	"/cosmos.group.v1.MsgUpdateGroupPolicyMetadata",
	"/cosmos.group.v1.MsgVote",
	"/cosmos.group.v1.MsgWithdrawProposal",
}

// chainAmino is the message's entry in the legacy amino sign doc the chain
// verifies: the tx decoder re-encodes each message through its gogo type, so
// non-nullable decimals and durations are present even when the client left
// them out.
func chainAmino(t *testing.T, a *App, typeURL string, bz []byte) json.RawMessage {
	body, err := gogoproto.Marshal(&txtypes.TxBody{Messages: []*codectypes.Any{{TypeUrl: typeURL, Value: bz}}})
	require.NoError(t, err)
	authInfo, err := gogoproto.Marshal(&txtypes.AuthInfo{Fee: &txtypes.Fee{GasLimit: 1}})
	require.NoError(t, err)
	txBytes, err := gogoproto.Marshal(&txtypes.TxRaw{BodyBytes: body, AuthInfoBytes: authInfo, Signatures: [][]byte{{}}})
	require.NoError(t, err)
	decoded, err := a.TxConfig().TxDecoder()(txBytes)
	require.NoError(t, err)
	signBytes, err := authsign.GetSignBytesAdapter(context.Background(), a.TxConfig().SignModeHandler(),
		signing.SignMode_SIGN_MODE_LEGACY_AMINO_JSON, authsign.SignerData{Address: apCouncil, ChainID: "c"}, decoded)
	require.NoError(t, err)
	var doc struct {
		Msgs []json.RawMessage `json:"msgs"`
	}
	require.NoError(t, json.Unmarshal(signBytes, &doc))
	require.Len(t, doc.Msgs, 1)
	return doc.Msgs[0]
}

func buildAminoParityCases(t *testing.T) []aminoParityCase {
	a, err := New(log.NewNopLogger(), dbm.NewMemDB(), true, simtestutil.NewAppOptionsWithFlagHome(t.TempDir()), baseapp.SetChainID("c"))
	require.NoError(t, err)
	var out []aminoParityCase
	for _, s := range aminoParitySamples() {
		bz, err := proto.MarshalOptions{Deterministic: true}.Marshal(s.msg)
		require.NoError(t, err, s.name)
		typeURL := "/" + string(s.msg.ProtoReflect().Descriptor().FullName())
		out = append(out, aminoParityCase{Name: s.name, TypeURL: typeURL, Proto: base64.StdEncoding.EncodeToString(bz), Amino: chainAmino(t, a, typeURL, bz)})
	}
	// An empty message shows every field the chain signs even when unset.
	for _, url := range append(veranaMsgTypes(), groupMsgTypes...) {
		out = append(out, aminoParityCase{Name: "empty " + url, TypeURL: url, Proto: "", Amino: chainAmino(t, a, url, nil)})
	}
	return out
}

func TestAminoParityGolden(t *testing.T) {
	cases := buildAminoParityCases(t)
	got, err := json.MarshalIndent(cases, "", "  ")
	require.NoError(t, err)
	got = append(got, '\n')
	if os.Getenv("UPDATE_AMINO_GOLDEN") != "" {
		require.NoError(t, os.WriteFile(aminoParityGolden, got, 0o644))
		return
	}
	want, err := os.ReadFile(aminoParityGolden)
	require.NoError(t, err)
	require.Equal(t, string(want), string(got), "amino golden drifted; rerun with UPDATE_AMINO_GOLDEN=1 and rerun checkAminoParity.ts")
}

// veranaMsgTypes lists the type URL of every verana Msg service method.
func veranaMsgTypes() []string {
	var urls []string
	gogoproto.HybridResolver.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		if !strings.HasPrefix(string(fd.Package()), "verana.") {
			return true
		}
		for i := 0; i < fd.Services().Len(); i++ {
			svc := fd.Services().Get(i)
			if svc.Name() != "Msg" {
				continue
			}
			for j := 0; j < svc.Methods().Len(); j++ {
				urls = append(urls, "/"+string(svc.Methods().Get(j).Input().FullName()))
			}
		}
		return true
	})
	sort.Strings(urls)
	return urls
}

func TestAminoParityCoversEveryMsg(t *testing.T) {
	covered := map[string]bool{}
	for _, s := range aminoParitySamples() {
		covered["/"+string(s.msg.ProtoReflect().Descriptor().FullName())] = true
	}
	var missing []string
	for _, url := range append(veranaMsgTypes(), groupMsgTypes...) {
		if !covered[url] {
			missing = append(missing, url)
		}
	}
	require.Empty(t, missing)
}

// fieldPaths lists the field paths under md; Any, Timestamp and Duration are leaves.
func fieldPaths(prefix string, md protoreflect.MessageDescriptor, out map[string]bool) {
	for i := 0; i < md.Fields().Len(); i++ {
		fd := md.Fields().Get(i)
		path := prefix + "." + string(fd.Name())
		out[path] = true
		if fd.IsMap() {
			fd = fd.MapValue()
		}
		if fd.Kind() == protoreflect.MessageKind && !isLeafMessage(fd.Message()) {
			fieldPaths(path, fd.Message(), out)
		}
	}
}

func isLeafMessage(md protoreflect.MessageDescriptor) bool {
	switch md.FullName() {
	case "google.protobuf.Any", "google.protobuf.Timestamp", "google.protobuf.Duration":
		return true
	}
	return false
}

// fieldCoverage records, per message type, every field path and the paths
// some sample sets; an Any is unpacked and counted under its own type.
type fieldCoverage struct{ all, set map[string]bool }

func (c fieldCoverage) root(m protoreflect.Message) error {
	name := string(m.Descriptor().FullName())
	fieldPaths(name, m.Descriptor(), c.all)
	return c.message(name, m)
}

func (c fieldCoverage) message(prefix string, m protoreflect.Message) (err error) {
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		path := prefix + "." + string(fd.Name())
		switch {
		case fd.IsMap():
			c.set[path] = true
			if fd.MapValue().Kind() == protoreflect.MessageKind {
				v.Map().Range(func(_ protoreflect.MapKey, mv protoreflect.Value) bool {
					err = c.value(path, mv.Message())
					return err == nil
				})
			}
		case fd.IsList() && fd.Kind() == protoreflect.MessageKind:
			for i := 0; i < v.List().Len() && err == nil; i++ {
				err = c.value(path, v.List().Get(i).Message())
			}
		case fd.Kind() == protoreflect.MessageKind:
			err = c.value(path, v.Message())
		default:
			c.set[path] = true
		}
		return err == nil
	})
	return err
}

// value counts a zero Timestamp or Duration as unset: it signs like an absent one.
func (c fieldCoverage) value(path string, m protoreflect.Message) error {
	switch m.Descriptor().FullName() {
	case "google.protobuf.Any":
		c.set[path] = true
		inner, err := anypb.UnmarshalNew(m.Interface().(*anypb.Any), proto.UnmarshalOptions{})
		if err != nil {
			return err
		}
		return c.root(inner.ProtoReflect())
	case "google.protobuf.Timestamp", "google.protobuf.Duration":
		if proto.Size(m.Interface()) > 0 {
			c.set[path] = true
		}
		return nil
	}
	c.set[path] = true
	return c.message(path, m)
}

func TestAminoParityCoversEveryField(t *testing.T) {
	c := fieldCoverage{all: map[string]bool{}, set: map[string]bool{}}
	for _, s := range aminoParitySamples() {
		require.NoError(t, c.root(s.msg.ProtoReflect()), s.name)
	}
	var missing []string
	for p := range c.all {
		if !c.set[p] {
			missing = append(missing, p)
		}
	}
	sort.Strings(missing)
	require.Empty(t, missing)
}

// Ledger signs amino JSON only for type names under 40 characters.
func TestAminoNamesFitLedger(t *testing.T) {
	a, err := New(log.NewNopLogger(), dbm.NewMemDB(), true, simtestutil.NewAppOptionsWithFlagHome(t.TempDir()), baseapp.SetChainID("c"))
	require.NoError(t, err)
	for _, url := range veranaMsgTypes() {
		msg, err := a.InterfaceRegistry().Resolve(url)
		require.NoError(t, err, url)
		bz, err := a.LegacyAmino().Amino.MarshalJSON(msg)
		require.NoError(t, err, url)
		var legacy struct {
			Type string `json:"type"`
		}
		require.NoError(t, json.Unmarshal(bz, &legacy), url)
		desc, err := gogoproto.HybridResolver.FindDescriptorByName(protoreflect.FullName(url[1:]))
		require.NoError(t, err, url)
		name := proto.GetExtension(desc.Options(), amino.E_Name).(string)
		require.Equal(t, name, legacy.Type, url)
		require.LessOrEqual(t, len(name), 39, name)
	}
}
