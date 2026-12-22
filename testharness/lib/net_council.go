package lib

import (
	"context"
	"fmt"
	"strings"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"
)

// NetCouncilResult is the outcome of one council proposal.
type NetCouncilResult struct {
	ID     uint64 // 0 when the submission itself was refused
	Events Events // events of the executing transaction
	Logs   string // why the submission or the execution failed; empty on success
}

// OK reports a successful execution.
func (r NetCouncilResult) OK() bool { return r.Logs == "" && r.ID > 0 }

// Refused reports a refusal whose reason mentions every one of parts.
func (r NetCouncilResult) Refused(parts ...string) bool {
	return !r.OK() && ErrHas(fmt.Errorf("%s", r.Logs), parts...)
}

// NetCouncil passes one council proposal of msgs and executes it; a refusal is returned in Logs.
func NetCouncil(client cosmosclient.Client, ctx context.Context, title string, msgs ...sdk.Msg) (NetCouncilResult, error) {
	res, err := NetCouncilBatch(client, ctx, title, msgs)
	if err != nil {
		return NetCouncilResult{}, err
	}
	return res[0], nil
}

// NetCouncilBatch submits one council proposal per message list, votes yes on each with every seat the
// keyring controls and executes each once its minimum execution period has passed.
func NetCouncilBatch(client cosmosclient.Client, ctx context.Context, title string, proposals ...[]sdk.Msg) ([]NetCouncilResult, error) {
	results := make([]NetCouncilResult, len(proposals))
	// each proposal is voted at once, within its voting period
	for i, msgs := range proposals {
		r, err := NetCouncilSubmit(client, ctx, title, msgs...)
		if err != nil {
			return nil, err
		}
		results[i] = r
	}
	for i := range results {
		if results[i].ID == 0 {
			continue
		}
		r, err := NetCouncilExec(client, ctx, results[i].ID)
		if err != nil {
			return nil, err
		}
		results[i] = r
	}
	return results, nil
}

// NetCouncilSubmit submits a council proposal of msgs and votes yes with every seat the keyring controls;
// a submission refused by the council is returned in Logs.
func NetCouncilSubmit(client cosmosclient.Client, ctx context.Context, title string, msgs ...sdk.Msg) (NetCouncilResult, error) {
	voters, err := CouncilVoters(client, ctx)
	if err != nil {
		return NetCouncilResult{}, err
	}
	id, err := SubmitCouncilProposal(client, ctx, voters[0], title, title, msgs...)
	switch {
	case err != nil && strings.Contains(err.Error(), "could not execute"):
		return NetCouncilResult{Logs: netUnescape(err.Error())}, nil
	case err != nil:
		return NetCouncilResult{}, err
	}
	for _, v := range voters {
		if err := VoteCouncilProposal(client, ctx, v, id, false); err != nil {
			return NetCouncilResult{}, err
		}
	}
	return NetCouncilResult{ID: id}, nil
}

// NetCouncilExec executes the voted council proposal id once its minimum execution period has passed.
func NetCouncilExec(client cosmosclient.Client, ctx context.Context, id uint64) (NetCouncilResult, error) {
	voters, err := CouncilVoters(client, ctx)
	if err != nil {
		return NetCouncilResult{}, err
	}
	minExec, err := netCouncilMinExecution(client, ctx)
	if err != nil {
		return NetCouncilResult{}, err
	}
	executor := voters[0]
	p, err := QueryCouncilProposal(client, ctx, id)
	if err != nil || p == nil {
		return NetCouncilResult{}, fmt.Errorf("council proposal %d: %v", id, err)
	}
	if err := WaitForBlockTime(client, ctx, p.SubmitTime.Add(minExec+time.Second)); err != nil {
		return NetCouncilResult{}, err
	}
	evs, _, err := CouncilExecReady(client, ctx, executor, id)
	if err != nil {
		return NetCouncilResult{}, err
	}
	exec := evs.First("cosmos.group.v1.EventExec")
	if exec["result"] == group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String() {
		fmt.Printf("✅ Council proposal %d executed\n", id)
		return NetCouncilResult{ID: id, Events: evs}, nil
	}
	logs := netUnescape(exec["logs"])
	fmt.Printf("council proposal %d not executed: %s\n", id, logs)
	return NetCouncilResult{ID: id, Events: evs, Logs: logs}, nil
}

// netCouncilMinExecution is the minimum execution period of the council's decision policy.
func netCouncilMinExecution(client cosmosclient.Client, ctx context.Context) (time.Duration, error) {
	info, err := group.NewQueryClient(client.Context()).GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: CouncilAuthority()})
	if err != nil {
		return 0, err
	}
	var policy interface {
		GetWindows() *group.DecisionPolicyWindows
	}
	switch any := info.Info.DecisionPolicy; any.TypeUrl {
	case "/" + proto.MessageName(&group.PercentageDecisionPolicy{}):
		p := &group.PercentageDecisionPolicy{}
		err, policy = proto.Unmarshal(any.Value, p), p
	case "/" + proto.MessageName(&group.ThresholdDecisionPolicy{}):
		p := &group.ThresholdDecisionPolicy{}
		err, policy = proto.Unmarshal(any.Value, p), p
	default:
		return 0, fmt.Errorf("council decision policy %s", any.TypeUrl)
	}
	if err != nil || policy.GetWindows() == nil {
		return 0, err
	}
	return policy.GetWindows().MinExecutionPeriod, nil
}

// NetSeatPropose has the council seat whose group has the keyring account member submit msgs through its own
// proposal, executed at once; it returns the proposal id and the error its execution logged.
func NetSeatPropose(client cosmosclient.Client, ctx context.Context, member string, msgs ...sdk.Msg) (uint64, string, error) {
	account, err := client.Account(member)
	if err != nil {
		return 0, "", err
	}
	seat, err := corporationOf(client, ctx, account)
	if err != nil {
		return 0, "", err
	}
	addr, err := account.Address(addressPrefix)
	if err != nil {
		return 0, "", err
	}
	submit := &group.MsgSubmitProposal{GroupPolicyAddress: seat, Proposers: []string{addr}, Exec: group.Exec_EXEC_TRY, Title: "harness", Summary: "harness"}
	if err := submit.SetMsgs(msgs); err != nil {
		return 0, "", err
	}
	evs, err := Send(client, ctx, account, submit)
	if err != nil {
		return 0, "", err
	}
	id, err := evs.First("cosmos.group.v1.EventSubmitProposal").ID("proposal_id")
	if err != nil {
		return 0, "", err
	}
	if exec := evs.First("cosmos.group.v1.EventExec"); exec["result"] != group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String() {
		return id, netUnescape(exec["logs"]), nil
	}
	return id, "", nil
}

// netUnescape undoes the JSON escapes of an event value.
func netUnescape(v string) string {
	return strings.NewReplacer(`\"`, `"`, `\u003c`, "<", `\u003e`, ">", `\u0026`, "&", `\\`, `\`).Replace(v)
}
