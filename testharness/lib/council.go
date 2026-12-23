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

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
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
		case err != nil && attempt >= 2 && !strings.Contains(err.Error(), "must wait until"):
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
		case <-time.After(3 * time.Second):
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

// RegistrationDeposit is vs_creation_fee the harness runs with, in main fiat minor units.
const RegistrationDeposit = 5

// CreationFees are the creation fees the harness runs with, in main fiat minor units.
var CreationFees = struct{ Corporation, Ecosystem, CredentialSchema, GfDocument, Digest, Service uint64 }{3, 4, 2, 1, 1, RegistrationDeposit}

// creationFees holds the value of each creation fee EnsureCreationFees replaced in this run.
var creationFees struct {
	sync.Mutex
	was map[string]uint64
}

// creationFeeMsgs returns one parameter update per creation fee for which change gives a new value.
func creationFeeMsgs(client cosmosclient.Client, ctx context.Context, change func(key string, now, harness uint64) (uint64, bool)) ([]sdk.Msg, error) {
	cc := client.Context()
	var msgs []sdk.Msg
	signer := CouncilAuthority()
	co, err := cotypes.NewQueryClient(cc).Params(ctx, &cotypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	if v, ok := change("corporation_creation_fee", co.Params.CorporationCreationFee, CreationFees.Corporation); ok {
		co.Params.CorporationCreationFee = v
		msgs = append(msgs, &cotypes.MsgUpdateParams{Signer: signer, Params: co.Params, Keys: []string{"corporation_creation_fee"}})
	}
	ec, err := ectypes.NewQueryClient(cc).Params(ctx, &ectypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	if v, ok := change("ecosystem_creation_fee", ec.Params.EcosystemCreationFee, CreationFees.Ecosystem); ok {
		ec.Params.EcosystemCreationFee = v
		msgs = append(msgs, &ectypes.MsgUpdateParams{Signer: signer, Params: ec.Params, Keys: []string{"ecosystem_creation_fee"}})
	}
	cs, err := cstypes.NewQueryClient(cc).Params(ctx, &cstypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	if v, ok := change("credential_schema_creation_fee", cs.Params.CredentialSchemaCreationFee, CreationFees.CredentialSchema); ok {
		cs.Params.CredentialSchemaCreationFee = v
		msgs = append(msgs, &cstypes.MsgUpdateParams{Signer: signer, Params: cs.Params, Keys: []string{"credential_schema_creation_fee"}})
	}
	gf, err := gftypes.NewQueryClient(cc).Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	if v, ok := change("gf_document_creation_fee", gf.Params.GfDocumentCreationFee, CreationFees.GfDocument); ok {
		gf.Params.GfDocumentCreationFee = v
		msgs = append(msgs, &gftypes.MsgUpdateParams{Signer: signer, Params: gf.Params, Keys: []string{"gf_document_creation_fee"}})
	}
	di, err := ditypes.NewQueryClient(cc).Params(ctx, &ditypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	if v, ok := change("digest_creation_fee", di.Params.DigestCreationFee, CreationFees.Digest); ok {
		di.Params.DigestCreationFee = v
		msgs = append(msgs, &ditypes.MsgUpdateParams{Signer: signer, Params: di.Params, Keys: []string{"digest_creation_fee"}})
	}
	vs, err := vstypes.NewQueryClient(cc).Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	if v, ok := change("vs_creation_fee", vs.Params.VsCreationFee, CreationFees.Service); ok {
		vs.Params.VsCreationFee = v
		msgs = append(msgs, &vstypes.MsgUpdateParams{Signer: signer, Params: vs.Params, Keys: []string{"vs_creation_fee"}})
	}
	return msgs, nil
}

// EnsureCreationFees has the council give every creation fee that is 0 the value the harness runs with, in one
// proposal; RestoreCreationFees puts the former values back at the end of the run.
func EnsureCreationFees(client cosmosclient.Client, ctx context.Context) error {
	was := map[string]uint64{}
	msgs, err := creationFeeMsgs(client, ctx, func(key string, now, harness uint64) (uint64, bool) {
		if now > 0 {
			return 0, false
		}
		was[key] = now
		return harness, true
	})
	if err != nil || len(msgs) == 0 {
		return err
	}
	if err := CouncilAct(client, ctx, "set the creation fees", msgs...); err != nil {
		return err
	}
	creationFees.Lock()
	defer creationFees.Unlock()
	if creationFees.was == nil {
		creationFees.was = map[string]uint64{}
	}
	for k, v := range was {
		if _, ok := creationFees.was[k]; !ok {
			creationFees.was[k] = v
		}
	}
	return nil
}

// RestoreCreationFees has the council restore the creation fees EnsureCreationFees replaced, unless something else
// changed them since.
func RestoreCreationFees(client cosmosclient.Client, ctx context.Context) error {
	creationFees.Lock()
	was := creationFees.was
	creationFees.Unlock()
	if len(was) == 0 {
		return nil
	}
	msgs, err := creationFeeMsgs(client, ctx, func(key string, now, harness uint64) (uint64, bool) {
		w, ok := was[key]
		return w, ok && now == harness
	})
	if err != nil {
		return err
	}
	if len(msgs) > 0 {
		if err := CouncilAct(client, ctx, "restore the creation fees", msgs...); err != nil {
			return err
		}
	}
	creationFees.Lock()
	creationFees.was = nil
	creationFees.Unlock()
	fmt.Println("restored the creation fees")
	return nil
}

// NativeCreationFee prices a creation fee, in main fiat minor units, in the native denom at the block rate.
func NativeCreationFee(client cosmosclient.Client, ctx context.Context, fiat uint64) (math.Int, error) {
	if fiat == 0 {
		return math.ZeroInt(), nil
	}
	main, err := MainFiatCurrency(client, ctx)
	if err != nil {
		return math.Int{}, err
	}
	return NativePrice(client, ctx, cstypes.PricingAssetType_FIAT, main, math.NewIntFromUint64(fiat))
}

// NativeRegistrationDeposit is vs_creation_fee priced in the native denom at the block rate.
func NativeRegistrationDeposit(client cosmosclient.Client, ctx context.Context) (math.Int, error) {
	p, err := vstypes.NewQueryClient(client.Context()).Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil {
		return math.Int{}, err
	}
	return NativeCreationFee(client, ctx, p.Params.VsCreationFee)
}

// NativeFees are the creation fees priced in the native denom at the block rate.
type NativeFees struct{ Corporation, Ecosystem, CredentialSchema, GfDocument, Digest, Service math.Int }

// QueryNativeFees prices the creation fees now in force.
func QueryNativeFees(client cosmosclient.Client, ctx context.Context) (NativeFees, error) {
	cc := client.Context()
	var f NativeFees
	price := func(fiat uint64, err error) (math.Int, error) {
		if err != nil {
			return math.Int{}, err
		}
		return NativeCreationFee(client, ctx, fiat)
	}
	co, err := cotypes.NewQueryClient(cc).Params(ctx, &cotypes.QueryParamsRequest{})
	if f.Corporation, err = price(co.GetParams().CorporationCreationFee, err); err != nil {
		return f, err
	}
	ec, err := ectypes.NewQueryClient(cc).Params(ctx, &ectypes.QueryParamsRequest{})
	if f.Ecosystem, err = price(ec.GetParams().EcosystemCreationFee, err); err != nil {
		return f, err
	}
	cs, err := cstypes.NewQueryClient(cc).Params(ctx, &cstypes.QueryParamsRequest{})
	if f.CredentialSchema, err = price(cs.GetParams().CredentialSchemaCreationFee, err); err != nil {
		return f, err
	}
	gf, err := gftypes.NewQueryClient(cc).Params(ctx, &gftypes.QueryParamsRequest{})
	if f.GfDocument, err = price(gf.GetParams().GfDocumentCreationFee, err); err != nil {
		return f, err
	}
	di, err := ditypes.NewQueryClient(cc).Params(ctx, &ditypes.QueryParamsRequest{})
	if f.Digest, err = price(di.GetParams().DigestCreationFee, err); err != nil {
		return f, err
	}
	f.Service, err = NativeRegistrationDeposit(client, ctx)
	return f, err
}
