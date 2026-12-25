package lib

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"cosmossdk.io/math"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
)

// CoSend broadcasts msgs signed by account and returns the included transaction and its events;
// a transaction that fails in execution returns an error too.
func CoSend(client cosmosclient.Client, ctx context.Context, account cosmosaccount.Account, msgs ...sdk.Msg) (*sdk.TxResponse, Events, error) {
	resp, err := client.BroadcastTx(ctx, account, msgs...)
	if err != nil {
		return resp.TxResponse, TxEvents(resp.TxResponse), err
	}
	if resp.TxResponse != nil && resp.TxResponse.Code != 0 {
		return resp.TxResponse, TxEvents(resp.TxResponse), fmt.Errorf("code %d: %s", resp.TxResponse.Code, resp.TxResponse.RawLog)
	}
	return resp.TxResponse, TxEvents(resp.TxResponse), nil
}

// CoPropose executes msgs through a proposal of corp, as Propose does, and returns the vote that executed it.
func CoPropose(client cosmosclient.Client, ctx context.Context, corp *Corporation, msgs ...sdk.Msg) (*sdk.TxResponse, Events, error) {
	adminAddr, err := corp.Admin.Address(addressPrefix)
	if err != nil {
		return nil, nil, err
	}
	memberAddr, err := corp.Member.Address(addressPrefix)
	if err != nil {
		return nil, nil, err
	}
	submit := &group.MsgSubmitProposal{GroupPolicyAddress: corp.Policy, Proposers: []string{adminAddr}, Exec: group.Exec_EXEC_TRY, Title: "harness", Summary: "harness"}
	if err := submit.SetMsgs(msgs); err != nil {
		return nil, nil, err
	}
	_, evs, err := CoSend(client, ctx, corp.Admin, submit)
	if err != nil {
		return nil, evs, fmt.Errorf("submit proposal: %w", err)
	}
	id, err := evs.First("cosmos.group.v1.EventSubmitProposal").ID("proposal_id")
	if err != nil {
		return nil, evs, err
	}
	resp, evs, err := CoSend(client, ctx, corp.Member, &group.MsgVote{ProposalId: id, Voter: memberAddr, Option: group.VOTE_OPTION_YES, Exec: group.Exec_EXEC_TRY})
	if err != nil {
		return resp, evs, fmt.Errorf("vote on proposal %d: %w", id, err)
	}
	if exec := evs.First("cosmos.group.v1.EventExec"); exec["result"] != group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String() {
		return resp, evs, fmt.Errorf("proposal %d not executed: %s", id, exec["logs"])
	}
	return resp, evs, nil
}

// CoMsgResponse decodes the response of the first message of resp into out.
func CoMsgResponse(resp *sdk.TxResponse, out proto.Message) error {
	if resp == nil {
		return fmt.Errorf("no transaction response")
	}
	bz, err := hex.DecodeString(resp.Data)
	if err != nil {
		return err
	}
	var data sdk.TxMsgData
	if err := data.Unmarshal(bz); err != nil {
		return err
	}
	if len(data.MsgResponses) == 0 {
		return fmt.Errorf("no message response")
	}
	return proto.Unmarshal(data.MsgResponses[0].Value, out)
}

// CoBlockTime returns the time of the block at height.
func CoBlockTime(client cosmosclient.Client, ctx context.Context, height int64) (time.Time, error) {
	b, err := client.RPC.Block(ctx, &height)
	if err != nil {
		return time.Time{}, err
	}
	return b.Block.Time, nil
}

// CoFeePaid returns the fee and the fee payer the fee decorator reported.
func CoFeePaid(evs Events) (sdk.Coins, string) {
	for _, e := range evs.Of("tx") {
		if fee, ok := e["fee"]; ok {
			coins, _ := sdk.ParseCoinsNormalized(fee)
			return coins, e["fee_payer"]
		}
	}
	return nil, ""
}

// CoTransferred reports whether evs hold a bank transfer of amount from sender to recipient.
func CoTransferred(evs Events, sender, recipient string, amount sdk.Coins) bool {
	for _, e := range evs.Of("transfer") {
		if e["sender"] == sender && e["recipient"] == recipient && e["amount"] == amount.String() {
			return true
		}
	}
	return false
}

// CoRandomAddress returns a fresh account address no key of the keyring holds.
func CoRandomAddress() string {
	addr, _ := sdk.Bech32ifyAddressBytes(addressPrefix, secp256k1.GenPrivKey().PubKey().Address())
	return addr
}

// CoDistributionPool returns the account of the distribution pool.
func CoDistributionPool() string {
	addr, _ := sdk.Bech32ifyAddressBytes(addressPrefix, authtypes.NewModuleAddress(dstypes.ModuleName))
	return addr
}

// CoCorporation returns corporation id with all its governance framework versions.
func CoCorporation(client cosmosclient.Client, ctx context.Context, id uint64) (cotypes.CorporationWithGF, error) {
	r, err := cotypes.NewQueryClient(client.Context()).GetCorporation(ctx, &cotypes.QueryGetCorporationRequest{CorporationId: id})
	if err != nil {
		return cotypes.CorporationWithGF{}, err
	}
	return r.Corporation, nil
}

// CoSponsorship returns the sponsorship of sponsor to sponsored.
func CoSponsorship(client cosmosclient.Client, ctx context.Context, sponsor, sponsored uint64) (*detypes.Sponsorship, error) {
	r, err := detypes.NewQueryClient(client.Context()).GetSponsorship(ctx, &detypes.QueryGetSponsorshipRequest{SponsorCorporationId: sponsor, SponsoredCorporationId: sponsored})
	if err != nil {
		return nil, err
	}
	return &r.Sponsorship, nil
}

// CoListed returns the entry for sponsored in the sponsorships of sponsor, and whether it is listed.
func CoListed(client cosmosclient.Client, ctx context.Context, sponsor, sponsored uint64) (detypes.ListedSponsorship, bool, error) {
	r, err := detypes.NewQueryClient(client.Context()).ListSponsorships(ctx, &detypes.QueryListSponsorshipsRequest{SponsorCorporationId: sponsor, ResponseMaxSize: 1024})
	if err != nil {
		return detypes.ListedSponsorship{}, false, err
	}
	for _, l := range r.Sponsorships {
		if l.Sponsorship.SponsoredCorporationId == sponsored {
			return l, true, nil
		}
	}
	return detypes.ListedSponsorship{}, false, nil
}

// CoPlainGroup creates a 2-of-2 x/group group administered by its own policy that is not a corporation.
// The returned fixture has no corporation id, entry or delegate.
func CoPlainGroup(client cosmosclient.Client, ctx context.Context, name string) (*Corporation, error) {
	admin, adminAddr, err := Account(client, ctx, name+"_admin")
	if err != nil {
		return nil, err
	}
	member, memberAddr, err := Account(client, ctx, name+"_member")
	if err != nil {
		return nil, err
	}
	policy, err := codectypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{Threshold: "2", Windows: &group.DecisionPolicyWindows{VotingPeriod: 5 * time.Minute}})
	if err != nil {
		return nil, err
	}
	_, evs, err := CoSend(client, ctx, admin, &group.MsgCreateGroupWithPolicy{
		Admin:              adminAddr,
		Members:            []group.MemberRequest{{Address: adminAddr, Weight: "1"}, {Address: memberAddr, Weight: "1"}},
		GroupPolicyAsAdmin: true,
		DecisionPolicy:     policy,
	})
	if err != nil {
		return nil, fmt.Errorf("create plain group: %w", err)
	}
	addr := evs.First("cosmos.group.v1.EventCreateGroupPolicy")["address"]
	if addr == "" {
		return nil, fmt.Errorf("no group policy in the events of the plain group")
	}
	return &Corporation{Policy: addr, Admin: admin, Member: member}, nil
}

// coPolicyAddress is the account x/group derives for the n-th group policy.
func coPolicyAddress(n uint64) (string, error) {
	key := make([]byte, 8)
	binary.BigEndian.PutUint64(key, n)
	cred, err := authtypes.NewModuleCredential(group.ModuleName, []byte{0x20}, key)
	if err != nil {
		return "", err
	}
	return sdk.Bech32ifyAddressBytes(addressPrefix, cred.Address())
}

// CoNextPolicyAddress predicts the account of the next group policy: the first derivation with no account.
func CoNextPolicyAddress(client cosmosclient.Client, ctx context.Context) (string, error) {
	aq := authtypes.NewQueryClient(client.Context())
	used := func(n uint64) (bool, error) {
		addr, err := coPolicyAddress(n)
		if err != nil {
			return false, err
		}
		_, err = aq.Account(ctx, &authtypes.QueryAccountRequest{Address: addr})
		if status.Code(err) == codes.NotFound {
			return false, nil
		}
		return err == nil, err
	}
	hi := uint64(1)
	for {
		u, err := used(hi)
		if err != nil {
			return "", err
		}
		if !u {
			break
		}
		hi *= 2
	}
	lo := hi / 2
	for lo+1 < hi {
		mid := (lo + hi) / 2
		u, err := used(mid)
		if err != nil {
			return "", err
		}
		if u {
			lo = mid
		} else {
			hi = mid
		}
	}
	return coPolicyAddress(hi)
}

// CoDrain has corp's group send its policy balance above keep to the faucet.
func CoDrain(client cosmosclient.Client, ctx context.Context, corp *Corporation, keep math.Int) error {
	balance, err := BalanceOf(client, ctx, corp.Policy, "uvna")
	if err != nil {
		return err
	}
	if !balance.GT(keep) {
		return nil
	}
	_, err = corp.Propose(client, ctx, &banktypes.MsgSend{FromAddress: corp.Policy, ToAddress: PlatformFaucetAddress(client), Amount: Uvna(balance.Sub(keep))})
	return err
}

// CoFeeAllowance returns the x/feegrant allowance of granter to grantee: its message filter and the allowance it wraps.
func CoFeeAllowance(client cosmosclient.Client, ctx context.Context, granter, grantee string) ([]string, proto.Message, error) {
	r, err := feegrant.NewQueryClient(client.Context()).Allowance(ctx, &feegrant.QueryAllowanceRequest{Granter: granter, Grantee: grantee})
	if err != nil {
		return nil, nil, err
	}
	outer := r.Allowance.Allowance
	if outer == nil || outer.TypeUrl != "/cosmos.feegrant.v1beta1.AllowedMsgAllowance" {
		return nil, nil, fmt.Errorf("allowance %v is not an AllowedMsgAllowance", outer)
	}
	var allowed feegrant.AllowedMsgAllowance
	if err := allowed.Unmarshal(outer.Value); err != nil {
		return nil, nil, err
	}
	var inner proto.Message
	switch allowed.Allowance.TypeUrl {
	case "/cosmos.feegrant.v1beta1.BasicAllowance":
		inner = &feegrant.BasicAllowance{}
	case "/cosmos.feegrant.v1beta1.PeriodicAllowance":
		inner = &feegrant.PeriodicAllowance{}
	default:
		return allowed.AllowedMessages, nil, fmt.Errorf("unexpected inner allowance %s", allowed.Allowance.TypeUrl)
	}
	if err := proto.Unmarshal(allowed.Allowance.Value, inner); err != nil {
		return nil, nil, err
	}
	return allowed.AllowedMessages, inner, nil
}

// CoNoAllowance reports whether granter has no x/feegrant allowance to grantee; x/feegrant reports a missing
// grant as an internal "not found" error.
func CoNoAllowance(client cosmosclient.Client, ctx context.Context, granter, grantee string) (bool, error) {
	_, err := feegrant.NewQueryClient(client.Context()).Allowance(ctx, &feegrant.QueryAllowanceRequest{Granter: granter, Grantee: grantee})
	if err == nil {
		return false, nil
	}
	if status.Code(err) == codes.NotFound || strings.Contains(err.Error(), "not found") {
		return true, nil
	}
	return false, err
}

// CoCouncilExec submits msgs to the council, votes yes with every seat of the keyring and executes the
// proposal once its minimum execution period has passed. It returns the events of that execution,
// whose EventExec carries the result and, on failure, the error.
func CoCouncilExec(client cosmosclient.Client, ctx context.Context, title string, msgs ...sdk.Msg) (Events, error) {
	_, evs, _, err := CouncilDecide(client, ctx, title, msgs...)
	return evs, err
}
