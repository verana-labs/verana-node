package lib

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"cosmossdk.io/math"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func CouncilAuthority() string { return poatypes.CouncilAuthorityBech32(addressPrefix) }

// corporationOf returns the council seat whose corporation group has account as a member.
func corporationOf(client cosmosclient.Client, ctx context.Context, account cosmosaccount.Account) (string, error) {
	addr, err := account.Address(addressPrefix)
	if err != nil {
		return "", err
	}
	council, err := poatypes.NewQueryClient(client.Context()).Council(ctx, &poatypes.QueryCouncilRequest{})
	if err != nil {
		return "", err
	}
	seats := map[string]bool{}
	for _, m := range council.Members {
		seats[m] = true
	}
	gq := group.NewQueryClient(client.Context())
	groups, err := gq.GroupsByMember(ctx, &group.QueryGroupsByMemberRequest{Address: addr})
	if err != nil {
		return "", err
	}
	// a corporation's group is administered by its own policy
	for _, g := range groups.Groups {
		if seats[g.Admin] {
			return g.Admin, nil
		}
	}
	return "", fmt.Errorf("%s is a member of no council corporation", addr)
}

// asCorporation has account's corporation execute msgs at once through its threshold-1 group.
// It returns the proposal ids submitted in the tx, the corporation's own first.
func asCorporation(client cosmosclient.Client, ctx context.Context, account cosmosaccount.Account, msgs ...sdk.Msg) ([]uint64, error) {
	corp, err := corporationOf(client, ctx, account)
	if err != nil {
		return nil, err
	}
	addr, err := account.Address(addressPrefix)
	if err != nil {
		return nil, err
	}
	anyMsgs := make([]*codectypes.Any, len(msgs))
	for i, m := range msgs {
		if anyMsgs[i], err = codectypes.NewAnyWithValue(m); err != nil {
			return nil, err
		}
	}
	txResp, err := client.BroadcastTx(ctx, account, &group.MsgSubmitProposal{
		GroupPolicyAddress: corp, Proposers: []string{addr}, Messages: anyMsgs,
		Exec: group.Exec_EXEC_TRY, Title: "council act", Summary: "executed by the corporation",
	})
	if err != nil {
		return nil, fmt.Errorf("corporation proposal: %w", err)
	}
	if txResp.TxResponse.Code != 0 {
		return nil, fmt.Errorf("corporation proposal failed with code %d: %s", txResp.TxResponse.Code, txResp.TxResponse.RawLog)
	}
	var ids []uint64
	for _, ev := range txResp.TxResponse.Events {
		attrs := map[string]string{}
		for _, a := range ev.Attributes {
			attrs[a.Key] = strings.Trim(a.Value, "\"")
		}
		switch ev.Type {
		case "cosmos.group.v1.EventSubmitProposal":
			id, err := strconv.ParseUint(attrs["proposal_id"], 10, 64)
			if err != nil {
				return nil, err
			}
			ids = append(ids, id)
		case "cosmos.group.v1.EventExec":
			if len(ids) > 0 && attrs["proposal_id"] == strconv.FormatUint(ids[0], 10) && attrs["result"] != group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String() {
				return nil, fmt.Errorf("corporation %s could not execute: %s", corp, attrs["logs"])
			}
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("corporation proposal id not found in events")
	}
	return ids, nil
}

// SubmitCouncilProposal submits msgs to the council on behalf of proposer's corporation.
func SubmitCouncilProposal(client cosmosclient.Client, ctx context.Context, proposer cosmosaccount.Account, title, summary string, msgs ...sdk.Msg) (uint64, error) {
	corp, err := corporationOf(client, ctx, proposer)
	if err != nil {
		return 0, err
	}
	submit := &group.MsgSubmitProposal{GroupPolicyAddress: CouncilAuthority(), Proposers: []string{corp}, Title: title, Summary: summary}
	if err := submit.SetMsgs(msgs); err != nil {
		return 0, err
	}
	ids, err := asCorporation(client, ctx, proposer, submit)
	if err != nil {
		return 0, err
	}
	if len(ids) < 2 {
		return 0, fmt.Errorf("council proposal id not found in events")
	}
	fmt.Printf("✅ Submitted council proposal %d\n", ids[len(ids)-1])
	return ids[len(ids)-1], nil
}

// VoteCouncilProposal votes yes on behalf of voter's corporation.
func VoteCouncilProposal(client cosmosclient.Client, ctx context.Context, voter cosmosaccount.Account, id uint64, tryExec bool) error {
	corp, err := corporationOf(client, ctx, voter)
	if err != nil {
		return err
	}
	vote := &group.MsgVote{ProposalId: id, Voter: corp, Option: group.VOTE_OPTION_YES}
	if tryExec {
		vote.Exec = group.Exec_EXEC_TRY
	}
	if _, err := asCorporation(client, ctx, voter, vote); err != nil {
		return err
	}
	fmt.Printf("✅ %s voted YES on council proposal %d\n", corp, id)
	return nil
}

func ExecCouncilProposal(client cosmosclient.Client, ctx context.Context, executor cosmosaccount.Account, id uint64) error {
	return ExecGroupProposal(client, ctx, executor, id)
}

// nil means the proposal was pruned after a successful execution.
func QueryCouncilProposal(client cosmosclient.Client, ctx context.Context, id uint64) (*group.Proposal, error) {
	res, err := group.NewQueryClient(client.Context()).Proposal(ctx, &group.QueryProposalRequest{ProposalId: id})
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return nil, nil
		}
		return nil, err
	}
	return res.Proposal, nil
}

// CouncilVoters returns, for each council seat, a member of its group held in the keyring.
func CouncilVoters(client cosmosclient.Client, ctx context.Context) ([]cosmosaccount.Account, error) {
	council, err := poatypes.NewQueryClient(client.Context()).Council(ctx, &poatypes.QueryCouncilRequest{})
	if err != nil {
		return nil, err
	}
	gq := group.NewQueryClient(client.Context())
	var voters []cosmosaccount.Account
	for _, seat := range council.Members {
		info, err := gq.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: seat})
		if err != nil {
			return nil, err
		}
		members, err := gq.GroupMembers(ctx, &group.QueryGroupMembersRequest{GroupId: info.Info.GroupId})
		if err != nil {
			return nil, err
		}
		for _, m := range members.Members {
			if acc, err := client.AccountRegistry.GetByAddress(m.Member.Address); err == nil {
				voters = append(voters, acc)
				break
			}
		}
	}
	if len(voters) == 0 {
		return nil, fmt.Errorf("no council seat has a member in the keyring")
	}
	return voters, nil
}

// CouncilExecReady executes the voted council proposal id with executor, again while the council's minimum
// execution period has not passed. It returns the events of the execution that ran, whose EventExec carries the
// result and the logs of a failure, and the height of its block.
func CouncilExecReady(client cosmosclient.Client, ctx context.Context, executor cosmosaccount.Account, id uint64) (Events, int64, error) {
	addr, err := executor.Address(addressPrefix)
	if err != nil {
		return nil, 0, err
	}
	for attempt := 0; attempt < 60; attempt++ {
		resp, err := client.BroadcastTx(ctx, executor, &group.MsgExec{ProposalId: id, Executor: addr})
		switch {
		case err != nil && attempt >= 2:
			return TxEvents(resp.TxResponse), 0, fmt.Errorf("execute council proposal %d: %w", id, err)
		case err == nil:
			evs := TxEvents(resp.TxResponse)
			if !strings.Contains(evs.First("cosmos.group.v1.EventExec")["logs"], "must wait") {
				return evs, resp.TxResponse.Height, nil
			}
		}
		select {
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return nil, 0, fmt.Errorf("council proposal %d never reached its execution period", id)
}

// councilPass votes yes on proposal id with every seat the keyring controls, then executes it once it may. It
// returns the events of the execution, whose EventExec carries the result and the logs of a failure, and its height.
func councilPass(client cosmosclient.Client, ctx context.Context, voters []cosmosaccount.Account, id uint64) (Events, int64, error) {
	for _, v := range voters {
		if err := VoteCouncilProposal(client, ctx, v, id, false); err != nil {
			return nil, 0, err
		}
	}
	return CouncilExecReady(client, ctx, voters[0], id)
}

// CouncilDecide submits msgs to the council, votes yes with every seat the keyring controls and executes the
// proposal once it may. It returns the proposal id, the events of the execution and its height; a failed
// execution is reported in the EventExec, not as an error.
func CouncilDecide(client cosmosclient.Client, ctx context.Context, title string, msgs ...sdk.Msg) (uint64, Events, int64, error) {
	voters, err := CouncilVoters(client, ctx)
	if err != nil {
		return 0, nil, 0, err
	}
	id, err := SubmitCouncilProposal(client, ctx, voters[0], title, title, msgs...)
	if err != nil {
		return 0, nil, 0, err
	}
	evs, height, err := councilPass(client, ctx, voters, id)
	return id, evs, height, err
}

// councilExecuted returns an error unless evs carry the successful execution of proposal id.
func councilExecuted(id uint64, evs Events) error {
	if exec := evs.First("cosmos.group.v1.EventExec"); exec["result"] != group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String() {
		return fmt.Errorf("council proposal %d not executed: %s %s", id, exec["result"], exec["logs"])
	}
	fmt.Printf("✅ Council proposal %d executed\n", id)
	return nil
}

// PassCouncilProposal votes yes on proposal id with every seat the keyring controls, then executes it.
func PassCouncilProposal(client cosmosclient.Client, ctx context.Context, id uint64) error {
	voters, err := CouncilVoters(client, ctx)
	if err != nil {
		return err
	}
	evs, _, err := councilPass(client, ctx, voters, id)
	if err != nil {
		return err
	}
	return councilExecuted(id, evs)
}

// CouncilAct has the council execute msgs through a passed proposal.
func CouncilAct(client cosmosclient.Client, ctx context.Context, title string, msgs ...sdk.Msg) error {
	id, evs, _, err := CouncilDecide(client, ctx, title, msgs...)
	if err != nil {
		return err
	}
	return councilExecuted(id, evs)
}

// RegistrationDeposit is the service registration deposit the harness runs with, in main fiat minor units.
const RegistrationDeposit = 5

// registrationDeposit is the vs_registration_deposit EnsureRegistrationDeposit replaced in this run.
var registrationDeposit struct {
	sync.Mutex
	changed bool
	was     uint64
}

// EnsureRegistrationDeposit has the council set a positive service registration deposit;
// RestoreRegistrationDeposit puts the former value back at the end of the run.
func EnsureRegistrationDeposit(client cosmosclient.Client, ctx context.Context) error {
	p, err := vstypes.NewQueryClient(client.Context()).Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil || p.Params.VsRegistrationDeposit > 0 {
		return err
	}
	was := p.Params.VsRegistrationDeposit
	p.Params.VsRegistrationDeposit = RegistrationDeposit
	if err := CouncilAct(client, ctx, "set the service registration deposit", &vstypes.MsgUpdateParams{Signer: CouncilAuthority(), Params: p.Params, Keys: []string{"vs_registration_deposit"}}); err != nil {
		return err
	}
	registrationDeposit.Lock()
	defer registrationDeposit.Unlock()
	if !registrationDeposit.changed {
		registrationDeposit.changed, registrationDeposit.was = true, was
	}
	return nil
}

// RestoreRegistrationDeposit has the council restore the vs_registration_deposit EnsureRegistrationDeposit
// replaced, unless something else changed it since.
func RestoreRegistrationDeposit(client cosmosclient.Client, ctx context.Context) error {
	registrationDeposit.Lock()
	changed, was := registrationDeposit.changed, registrationDeposit.was
	registrationDeposit.Unlock()
	if !changed {
		return nil
	}
	p, err := vstypes.NewQueryClient(client.Context()).Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil || p.Params.VsRegistrationDeposit != RegistrationDeposit {
		return err
	}
	p.Params.VsRegistrationDeposit = was
	if err := CouncilAct(client, ctx, "restore the service registration deposit", &vstypes.MsgUpdateParams{Signer: CouncilAuthority(), Params: p.Params, Keys: []string{"vs_registration_deposit"}}); err != nil {
		return err
	}
	registrationDeposit.Lock()
	registrationDeposit.changed = false
	registrationDeposit.Unlock()
	fmt.Printf("restored vs_registration_deposit to %d\n", was)
	return nil
}

// NativeRegistrationDeposit is vs_registration_deposit priced in the native denom at the block rate.
func NativeRegistrationDeposit(client cosmosclient.Client, ctx context.Context) (math.Int, error) {
	p, err := vstypes.NewQueryClient(client.Context()).Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil {
		return math.Int{}, err
	}
	fiat, err := MainFiatCurrency(client, ctx)
	if err != nil {
		return math.Int{}, err
	}
	return NativePrice(client, ctx, cstypes.PricingAssetType_FIAT, fiat, math.NewIntFromUint64(p.Params.VsRegistrationDeposit))
}
