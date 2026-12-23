package lib

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cosmossdk.io/math"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/util/events"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

const (
	FixtureDocURL = "https://example.com/governance-framework.pdf"
	FixtureDocSRI = "sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2"
)

// funds is the uvna the harness gives an account or a policy address: deposits registration fees
// and gas units of fees at the block prices, and at least floor.
func funds(client cosmosclient.Client, ctx context.Context, floor int64, deposits int64, gas uint64) (math.Int, error) {
	deposit, err := NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return math.Int{}, err
	}
	gp, err := NetworkGasPrice(client, ctx)
	if err != nil {
		return math.Int{}, err
	}
	return math.MaxInt(math.NewInt(floor), deposit.MulRaw(deposits).Add(RequiredFee(gp.NetworkGasPriceNative, gas))), nil
}

// Unique returns name suffixed for this run, for an account that must be new.
func Unique(name string) string {
	return fmt.Sprintf("%s_%d", name, time.Now().UnixNano())
}

// Uvna returns amount in the native denom.
func Uvna(amount math.Int) sdk.Coins {
	return sdk.NewCoins(sdk.NewCoin("uvna", amount))
}

// SendFunds sends amount from the keyring account at from to to; from COOLUSER_ADDRESS, the faucet pays.
func SendFunds(client cosmosclient.Client, ctx context.Context, from, to string, amount sdk.Coins) error {
	if from == COOLUSER_ADDRESS {
		return PlatformFund(client, ctx, to, amount)
	}
	sender, err := client.Account(from)
	if err != nil {
		return err
	}
	_, err = Send(client, ctx, sender, &banktypes.MsgSend{FromAddress: from, ToAddress: to, Amount: amount})
	return err
}

// Account returns the keyring account name, created when new and funded from the faucet.
func Account(client cosmosclient.Client, ctx context.Context, name string) (cosmosaccount.Account, string, error) {
	acc, err := client.Account(name)
	if err != nil {
		if acc, _, err = NewKey(client, name); err != nil {
			return acc, "", err
		}
	}
	addr, err := acc.Address(addressPrefix)
	if err != nil {
		return acc, "", err
	}
	amount, err := funds(client, ctx, 100_000_000, 2, 400_000_000)
	if err != nil {
		return acc, addr, err
	}
	balance, err := BalanceOf(client, ctx, addr, "uvna")
	if err != nil {
		return acc, addr, err
	}
	if balance.LT(amount) {
		err = PlatformFund(client, ctx, addr, Uvna(amount))
	}
	return acc, addr, err
}

// Send broadcasts msgs signed by account and returns their events.
func Send(client cosmosclient.Client, ctx context.Context, account cosmosaccount.Account, msgs ...sdk.Msg) (Events, error) {
	resp, err := client.BroadcastTx(ctx, account, msgs...)
	if err != nil {
		return TxEvents(resp.TxResponse), err
	}
	return TxEvents(resp.TxResponse), nil
}

// CreateCorporationMsg builds a MsgCreateCorporation of a threshold group of weight-1 members, under the
// network governance framework version in force; an empty vid registers no entry.
func CreateCorporationMsg(
	client cosmosclient.Client,
	ctx context.Context,
	signerAddr string,
	memberAddresses []string,
	threshold string,
	votingPeriod time.Duration,
	vid, language, docURL, docDigestSRI string,
) (*cotypes.MsgCreateCorporation, error) {
	gfParams, err := gftypes.NewQueryClient(client.Context()).Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return nil, fmt.Errorf("query gf params: %w", err)
	}

	members := make([]cotypes.Member, len(memberAddresses))
	for i, addr := range memberAddresses {
		members[i] = cotypes.Member{
			Address:  addr,
			Weight:   "1",
			Metadata: fmt.Sprintf("member_%d", i+1),
		}
	}

	decisionPolicy := &group.ThresholdDecisionPolicy{
		Threshold: threshold,
		Windows:   &group.DecisionPolicyWindows{VotingPeriod: votingPeriod},
	}
	decisionPolicyAny, err := codectypes.NewAnyWithValue(decisionPolicy)
	if err != nil {
		return nil, fmt.Errorf("failed to wrap decision policy: %w", err)
	}

	return &cotypes.MsgCreateCorporation{
		Signer:              signerAddr,
		Members:             members,
		GroupMetadata:       "testharness corporation",
		GroupPolicyMetadata: "testharness threshold policy",
		DecisionPolicy:      decisionPolicyAny,
		Vid:                 vid,
		Language:            language,
		DocUrl:              docURL,
		DocDigestSri:        docDigestSRI,
		NgfVersion:          gfParams.NgfVersion,
	}, nil
}

// CreateCorporation atomically creates a group + group policy AND registers
// the resulting policy_address as a MOD-CO Corporation. The resulting
// policy_address is what MOD-ES AUTHZ-CHECK-5 accepts as a valid signing
// `corporation` for downstream Msgs (MsgCreateEcosystem etc.).
//
// Returns (corporation_id, policy_address). corporation_id is the uint64 id
// assigned to the new Corporation row (used for `ec.corporation_id` queries).
func CreateCorporation(
	client cosmosclient.Client,
	ctx context.Context,
	signer cosmosaccount.Account,
	memberAddresses []string,
	threshold string,
	votingPeriod time.Duration,
	vid, language, docURL, docDigestSRI string,
) (uint64, string, Event, error) {
	signerAddr, err := signer.Address(addressPrefix)
	if err != nil {
		return 0, "", nil, fmt.Errorf("failed to get signer address: %w", err)
	}
	msg, err := CreateCorporationMsg(client, ctx, signerAddr, memberAddresses, threshold, votingPeriod, vid, language, docURL, docDigestSRI)
	if err != nil {
		return 0, "", nil, err
	}

	txResp, err := client.BroadcastTx(ctx, signer, msg)
	if err != nil {
		return 0, "", nil, fmt.Errorf("failed to broadcast CreateCorporation: %w", err)
	}
	if txResp.TxResponse.Code != 0 {
		return 0, "", nil, fmt.Errorf("CreateCorporation failed with code %d: %s",
			txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}

	// Extract corporation_id + policy_address from events.
	var txResponse sdk.TxResponse
	txResponseBytes, err := client.Context().Codec.MarshalJSON(txResp.TxResponse)
	if err != nil {
		return 0, "", nil, fmt.Errorf("marshal tx response: %w", err)
	}
	if err := client.Context().Codec.UnmarshalJSON(txResponseBytes, &txResponse); err != nil {
		return 0, "", nil, fmt.Errorf("unmarshal tx response: %w", err)
	}

	created := TxEvents(&txResponse).First(cotypes.EventTypeCreateCorporation)
	corpID, policyAddr := created.Uint(events.AttrCorporationID), created[cotypes.AttributeKeyPolicyAddress]
	if corpID == 0 || policyAddr == "" {
		return 0, "", nil, fmt.Errorf("failed to extract corporation_id or policy_address from events")
	}

	fmt.Printf("✅ Created Corporation id=%d, policy=%s\n", corpID, policyAddr)
	return corpID, policyAddr, created, nil
}

// propose executes msgs through a proposal of the group policy at policy: admin submits and votes
// yes, member votes yes and executes. It returns the events of the execution.
func propose(client cosmosclient.Client, ctx context.Context, admin, member cosmosaccount.Account, policy string, msgs ...sdk.Msg) (Events, error) {
	adminAddr, err := admin.Address(addressPrefix)
	if err != nil {
		return nil, err
	}
	memberAddr, err := member.Address(addressPrefix)
	if err != nil {
		return nil, err
	}
	submit := &group.MsgSubmitProposal{GroupPolicyAddress: policy, Proposers: []string{adminAddr}, Exec: group.Exec_EXEC_TRY, Title: "harness", Summary: "harness"}
	if err := submit.SetMsgs(msgs); err != nil {
		return nil, err
	}
	evs, err := Send(client, ctx, admin, submit)
	if err != nil {
		return evs, fmt.Errorf("submit proposal: %w", err)
	}
	id, err := evs.First("cosmos.group.v1.EventSubmitProposal").ID("proposal_id")
	if err != nil {
		return evs, err
	}
	evs, err = Send(client, ctx, member, &group.MsgVote{ProposalId: id, Voter: memberAddr, Option: group.VOTE_OPTION_YES, Exec: group.Exec_EXEC_TRY})
	if err != nil {
		return evs, fmt.Errorf("vote on proposal %d: %w", id, err)
	}
	if exec := evs.First("cosmos.group.v1.EventExec"); exec["result"] != group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String() {
		return evs, fmt.Errorf("proposal %d not executed: %s", id, exec["logs"])
	}
	return evs, nil
}

// Corporation is a corporation of a 2-of-2 group (Admin, Member) with a funded policy address and a delegate.
type Corporation struct {
	ID           uint64
	Policy       string
	VsID         uint64
	Admin        cosmosaccount.Account
	Member       cosmosaccount.Account
	Delegate     cosmosaccount.Account
	DelegateAddr string
}

// NewCorporation creates corporation name with its service entry and authorizes its delegate for msgTypes.
func NewCorporation(client cosmosclient.Client, ctx context.Context, name string, msgTypes ...detypes.MsgType) (*Corporation, error) {
	admin, adminAddr, err := Account(client, ctx, name+"_admin")
	if err != nil {
		return nil, err
	}
	member, memberAddr, err := Account(client, ctx, name+"_member")
	if err != nil {
		return nil, err
	}
	delegate, delegateAddr, err := Account(client, ctx, name+"_delegate")
	if err != nil {
		return nil, err
	}
	id, policy, _, err := CreateCorporation(client, ctx, admin, []string{adminAddr, memberAddr}, "2", 5*time.Minute,
		GenerateUniqueDID(client, ctx), "en", FixtureDocURL, FixtureDocSRI)
	if err != nil {
		return nil, err
	}
	amount, err := funds(client, ctx, 1_000_000_000, 20, 4_000_000_000)
	if err != nil {
		return nil, err
	}
	if err := PlatformFund(client, ctx, policy, Uvna(amount)); err != nil {
		return nil, err
	}
	co, err := QueryCorporation(client, ctx, id)
	if err != nil {
		return nil, err
	}
	c := &Corporation{ID: id, Policy: policy, VsID: co.Corporation.VsId, Admin: admin, Member: member, Delegate: delegate, DelegateAddr: delegateAddr}
	if len(msgTypes) > 0 {
		if err := GrantDelegateAuthorizationViaGroup(client, ctx, admin, member, policy, delegateAddr, delegateAddr, msgTypes); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// Propose executes msgs through a corporation proposal and returns the events of its execution.
func (c *Corporation) Propose(client cosmosclient.Client, ctx context.Context, msgs ...sdk.Msg) (Events, error) {
	return propose(client, ctx, c.Admin, c.Member, c.Policy, msgs...)
}

// Send broadcasts msgs signed by the delegate.
func (c *Corporation) Send(client cosmosclient.Client, ctx context.Context, msgs ...sdk.Msg) (Events, error) {
	return Send(client, ctx, c.Delegate, msgs...)
}

// CreateEcosystem creates an ecosystem on the corporation's service entry.
func (c *Corporation) CreateEcosystem(client cosmosclient.Client, ctx context.Context) (uint64, error) {
	evs, err := c.Send(client, ctx, &ectypes.MsgCreateEcosystem{
		Corporation: c.Policy, Signer: c.DelegateAddr, VsId: c.VsID, Language: "en", DocUrl: FixtureDocURL, DocDigestSri: FixtureDocSRI,
	})
	if err != nil {
		return 0, fmt.Errorf("create ecosystem: %w", err)
	}
	id, err := evs.First("create_ecosystem").ID("ecosystem_id")
	if err != nil {
		return 0, fmt.Errorf("create ecosystem: %w", err)
	}
	return id, nil
}

// AcceptEcosystem accepts the active governance framework version of ecosystem ecoID.
func (c *Corporation) AcceptEcosystem(client cosmosclient.Client, ctx context.Context, ecoID uint64) error {
	eco, err := QueryEcosystem(client, ctx, ecoID)
	if err != nil {
		return err
	}
	_, err = c.Send(client, ctx, &gftypes.MsgAcceptGovernanceFrameworkVersion{
		Corporation: c.Policy, Signer: c.DelegateAddr, EcosystemId: ecoID, Version: eco.Ecosystem.ActiveVersion,
	})
	return err
}

// setServiceDeclarations declares a SERVICE schema, presented on request, in W3C JSON-LD anchored by digest.
func setServiceDeclarations(msg *cstypes.MsgCreateCredentialSchema) {
	msg.SubjectKind = uint32(cstypes.SubjectKind_SUBJECT_KIND_SERVICE)
	msg.PresentationMode = uint32(cstypes.PresentationMode_PRESENTATION_MODE_ON_REQUEST)
	msg.CredentialFormat = uint32(cstypes.CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD)
	msg.CredentialAnchoring = uint32(cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_DIGEST)
}

// CreateSchema creates a schema of ecosystem ecoID: open onboarding, priced in uvna, with the
// four declarations, then adjusted by set.
func (c *Corporation) CreateSchema(client cosmosclient.Client, ctx context.Context, ecoID uint64, set func(*cstypes.MsgCreateCredentialSchema)) (uint64, error) {
	none := &cstypes.OptionalUInt32{Value: 0}
	msg := &cstypes.MsgCreateCredentialSchema{
		Corporation: c.Policy, Signer: c.DelegateAddr, EcosystemId: ecoID,
		JsonSchema:                                 strings.ReplaceAll(GenerateSimpleSchema(""), "ExampleCredential", fmt.Sprintf("Credential%d", time.Now().UnixNano())),
		IssuerGrantorAccreditationValidityPeriod:   none,
		VerifierGrantorAccreditationValidityPeriod: none,
		IssuerAccreditationValidityPeriod:          none,
		VerifierAccreditationValidityPeriod:        none,
		HolderAccreditationValidityPeriod:          none,
		IssuerOnboardingMode:                       uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN),
		VerifierOnboardingMode:                     uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN),
		HolderOnboardingMode:                       uint32(cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS),
		PricingAssetType:                           uint32(cstypes.PricingAssetType_COIN),
		PricingAsset:                               "uvna",
		DigestAlgorithm:                            "sha384",
	}
	setServiceDeclarations(msg)
	if set != nil {
		set(msg)
	}
	evs, err := c.Send(client, ctx, msg)
	if err != nil {
		return 0, fmt.Errorf("create schema: %w", err)
	}
	id, err := evs.First("create_credential_schema").ID("schema_id")
	if err != nil {
		return 0, fmt.Errorf("create schema: %w", err)
	}
	return id, nil
}

// CreateRoot creates the root accreditation msg describes, on the corporation's service entry unless it names one.
func (c *Corporation) CreateRoot(client cosmosclient.Client, ctx context.Context, msg *actypes.MsgCreateRootAccreditation) (uint64, error) {
	msg.Corporation, msg.Signer = c.Policy, c.DelegateAddr
	if msg.VsId == 0 {
		msg.VsId = c.VsID
	}
	evs, err := c.Send(client, ctx, msg)
	if err != nil {
		return 0, fmt.Errorf("create root accreditation: %w", err)
	}
	id, err := evs.First(actypes.EventTypeCreateRootAccreditation).ID("accreditation_id")
	if err != nil {
		return 0, fmt.Errorf("create root accreditation: %w", err)
	}
	return id, nil
}

// RegisterService registers the service msg describes, under a fresh VID unless it names one.
func (c *Corporation) RegisterService(client cosmosclient.Client, ctx context.Context, msg *vstypes.MsgRegisterVerifiableService) (uint64, error) {
	msg.Corporation, msg.Signer = c.Policy, c.DelegateAddr
	if msg.Vid == "" {
		msg.Vid = GenerateUniqueDID(client, ctx)
	}
	evs, err := c.Send(client, ctx, msg)
	if err != nil {
		return 0, fmt.Errorf("register service: %w", err)
	}
	id, err := evs.First("register_verifiable_service").ID("vs_id")
	if err != nil {
		return 0, fmt.Errorf("register service: %w", err)
	}
	return id, nil
}

// Sponsor has the corporation sponsor sponsored under grant, and sponsored elect it.
func (c *Corporation) Sponsor(client cosmosclient.Client, ctx context.Context, sponsored *Corporation, grant *detypes.MsgGrantSponsorship) error {
	grant.Signer, grant.SponsoredCorporationId = c.Policy, sponsored.ID
	if _, err := c.Propose(client, ctx, grant); err != nil {
		return fmt.Errorf("grant sponsorship: %w", err)
	}
	if _, err := sponsored.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: sponsored.Policy, SponsorCorporationId: c.ID}); err != nil {
		return fmt.Errorf("set sponsor: %w", err)
	}
	return nil
}
