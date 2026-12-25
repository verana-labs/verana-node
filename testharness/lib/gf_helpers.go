package lib

import (
	"context"
	"fmt"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

// GfSend broadcasts msgs signed by account and returns their events and the time of their block.
func GfSend(client cosmosclient.Client, ctx context.Context, account cosmosaccount.Account, msgs ...sdk.Msg) (Events, time.Time, error) {
	resp, err := client.BroadcastTx(ctx, account, msgs...)
	if err != nil {
		return TxEvents(resp.TxResponse), time.Time{}, err
	}
	b, err := client.RPC.Block(ctx, &resp.TxResponse.Height)
	if err != nil {
		return TxEvents(resp.TxResponse), time.Time{}, err
	}
	return TxEvents(resp.TxResponse), b.Block.Time, nil
}

// GfCouncilExec has the council pass one proposal of msgs and execute it; it returns the events and block
// time of the execution, and the logs of a failed execution as the error.
func GfCouncilExec(client cosmosclient.Client, ctx context.Context, title string, msgs ...sdk.Msg) (Events, time.Time, error) {
	id, evs, height, err := CouncilDecide(client, ctx, title, msgs...)
	if err != nil {
		return evs, time.Time{}, err
	}
	b, err := client.RPC.Block(ctx, &height)
	if err != nil {
		return evs, time.Time{}, err
	}
	if exec := evs.First("cosmos.group.v1.EventExec"); exec["result"] != group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String() {
		return evs, b.Block.Time, fmt.Errorf("council proposal %d not executed: %s", id, exec["logs"])
	}
	return evs, b.Block.Time, nil
}

// GfParams returns the gf parameters with the network governance group.
func GfParams(client cosmosclient.Client, ctx context.Context) (*gftypes.QueryParamsResponse, error) {
	return gftypes.NewQueryClient(client.Context()).Params(ctx, &gftypes.QueryParamsRequest{})
}

// GfSetGraceMin has the council set gf_acceptance_grace_min.
func GfSetGraceMin(client cosmosclient.Client, ctx context.Context, grace time.Duration) error {
	_, _, err := GfCouncilExec(client, ctx, "set gf_acceptance_grace_min", &gftypes.MsgUpdateParams{Signer: CouncilAuthority(), Params: gftypes.NewParams(grace), Keys: []string{"gf_acceptance_grace_min"}})
	return err
}

// GfReopenNetworkGrace has the council activate a new network framework version with a long grace, so that every
// corporation acts again whatever version it accepted.
func GfReopenNetworkGrace(client cosmosclient.Client, ctx context.Context, grace time.Duration) error {
	p, err := GfParams(client, ctx)
	if err != nil {
		return err
	}
	next := p.NgfVersion + 1
	if last := len(p.NetworkGovernanceFrameworkVersions); last > 0 {
		gfv, err := QueryGFV(client, ctx, p.NetworkGovernanceFrameworkVersions[last-1])
		if err != nil {
			return err
		}
		if gfv.Version.ActiveSince == nil {
			next = gfv.Version.Version
		}
	}
	council := CouncilAuthority()
	_, _, err = GfCouncilExec(client, ctx, "reopen the network framework grace",
		&gftypes.MsgAddGovernanceFrameworkDocument{Signer: council, Network: true, DocLanguage: "en",
			DocUrl: fmt.Sprintf("%s?ngf=%d", FixtureDocURL, next), DocDigestSri: FixtureDocSRI, Version: next},
		&gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Signer: council, Network: true, AcceptanceGrace: grace})
	return err
}
