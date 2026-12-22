package lib

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	"github.com/cosmos/cosmos-sdk/types/grpc"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"
	"google.golang.org/grpc/metadata"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// VsTx broadcasts msgs signed by account and returns the response, nil when refused in simulation, and its events.
func VsTx(client cosmosclient.Client, ctx context.Context, account cosmosaccount.Account, msgs ...sdk.Msg) (*sdk.TxResponse, Events, error) {
	resp, err := client.BroadcastTx(ctx, account, msgs...)
	return resp.TxResponse, TxEvents(resp.TxResponse), err
}

// VsAtHeight returns ctx querying the state at height.
func VsAtHeight(ctx context.Context, height int64) context.Context {
	return metadata.AppendToOutgoingContext(ctx, grpc.GRPCBlockHeightHeader, strconv.FormatInt(height, 10))
}

// VsBlockTime returns the time of the block at height, the latest when height is 0.
func VsBlockTime(client cosmosclient.Client, ctx context.Context, height int64) (time.Time, error) {
	var h *int64
	if height > 0 {
		h = &height
	}
	b, err := client.RPC.Block(ctx, h)
	if err != nil {
		return time.Time{}, err
	}
	return b.Block.Time, nil
}

// VsLatestHeight returns the latest block height.
func VsLatestHeight(client cosmosclient.Client, ctx context.Context) (int64, error) {
	s, err := client.RPC.Status(ctx)
	if err != nil {
		return 0, err
	}
	return s.SyncInfo.LatestBlockHeight, nil
}

// VsEventTime parses the RFC 3339 time attribute key of e.
func VsEventTime(e Event, key string) time.Time {
	t, _ := time.Parse(time.RFC3339, e[key])
	return t
}

// VsPoolAddress is the distribution pool account.
func VsPoolAddress() string {
	addr, _ := bech32.ConvertAndEncode(addressPrefix, authtypes.NewModuleAddress(dstypes.ModuleName))
	return addr
}

// VsTransferred sums the coins evs transfer from sender to recipient.
func VsTransferred(evs Events, sender, recipient string) sdk.Coins {
	total := sdk.NewCoins()
	for _, e := range evs.Of("transfer") {
		if e["sender"] != sender || e["recipient"] != recipient {
			continue
		}
		if coins, err := sdk.ParseCoinsNormalized(e["amount"]); err == nil {
			total = total.Add(coins...)
		}
	}
	return total
}

// VsService returns entry id, nil when the query fails.
func VsService(client cosmosclient.Client, ctx context.Context, id uint64) *vstypes.QueryGetVerifiableServiceResponse {
	r, err := vstypes.NewQueryClient(client.Context()).GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: id})
	if err != nil {
		return nil
	}
	return r
}

// VsFeeAllowance returns the periodic allowance granter grants grantee and the messages it allows.
func VsFeeAllowance(client cosmosclient.Client, ctx context.Context, granter, grantee string) (*feegrant.PeriodicAllowance, []string, error) {
	r, err := feegrant.NewQueryClient(client.Context()).Allowance(ctx, &feegrant.QueryAllowanceRequest{Granter: granter, Grantee: grantee})
	if err != nil {
		return nil, nil, err
	}
	outer := r.Allowance.Allowance
	if outer == nil || outer.TypeUrl != "/cosmos.feegrant.v1beta1.AllowedMsgAllowance" {
		return nil, nil, fmt.Errorf("allowance of %s to %s is not an AllowedMsgAllowance: %v", granter, grantee, outer)
	}
	var allowed feegrant.AllowedMsgAllowance
	if err := allowed.Unmarshal(outer.Value); err != nil {
		return nil, nil, err
	}
	if allowed.Allowance == nil || allowed.Allowance.TypeUrl != "/cosmos.feegrant.v1beta1.PeriodicAllowance" {
		return nil, nil, fmt.Errorf("allowance of %s to %s does not wrap a PeriodicAllowance: %v", granter, grantee, allowed.Allowance)
	}
	var periodic feegrant.PeriodicAllowance
	if err := periodic.Unmarshal(allowed.Allowance.Value); err != nil {
		return nil, nil, err
	}
	return &periodic, allowed.AllowedMessages, nil
}

// VsCouncilResult is the outcome of a council proposal: the events of the transaction that executed it, or
// the log of its failed execution.
type VsCouncilResult struct {
	ID     uint64
	OK     bool
	Log    string
	Events Events
}

// VsCouncilDecide submits one council proposal per message set, votes yes with every seat the keyring
// controls, and executes each once its voting window allows. A failed execution is reported, not returned.
func VsCouncilDecide(client cosmosclient.Client, ctx context.Context, title string, proposals ...[]sdk.Msg) ([]VsCouncilResult, error) {
	voters, err := CouncilVoters(client, ctx)
	if err != nil {
		return nil, err
	}
	results := make([]VsCouncilResult, len(proposals))
	for i, msgs := range proposals {
		id, err := SubmitCouncilProposal(client, ctx, voters[0], fmt.Sprintf("%s %d", title, i+1), title, msgs...)
		if err != nil {
			return nil, err
		}
		results[i].ID = id
		for _, v := range voters {
			if err := VoteCouncilProposal(client, ctx, v, id, false); err != nil {
				return nil, err
			}
		}
	}
	for i := range results {
		evs, _, err := CouncilExecReady(client, ctx, voters[0], results[i].ID)
		if err != nil {
			return nil, err
		}
		if exec := evs.First("cosmos.group.v1.EventExec"); exec["result"] == group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String() {
			results[i].OK, results[i].Events = true, evs
		} else {
			results[i].Log = exec["logs"]
		}
	}
	return results, nil
}

// VsNativeDeposit prices fiat main-currency minor units in the native denom at the block rate.
func VsNativeDeposit(client cosmosclient.Client, ctx context.Context, fiat uint64) (math.Int, error) {
	if fiat == 0 {
		return math.ZeroInt(), nil
	}
	currency, err := MainFiatCurrency(client, ctx)
	if err != nil {
		return math.Int{}, err
	}
	return NativePrice(client, ctx, cstypes.PricingAssetType_FIAT, currency, math.NewIntFromUint64(fiat))
}

// VsBroadcast signs msgs with gas and its required fee, skipping simulation and client-side checks, so the node
// alone decides; a refusal at admission returns its check response.
func VsBroadcast(client cosmosclient.Client, ctx context.Context, account cosmosaccount.Account, gas uint64, msgs ...sdk.Msg) (*sdk.TxResponse, error) {
	gp, err := NetworkGasPrice(client, ctx)
	if err != nil {
		return nil, err
	}
	return BroadcastWithFee(client, ctx, account, TxFee{Gas: gas, Fee: Uvna(RequiredFee(gp.NetworkGasPriceNative, gas))}, msgs...)
}

// VsRefused reports whether resp failed with the registered error want and its log mentions every one of parts.
func VsRefused(resp *sdk.TxResponse, err error, want *errorsmod.Error, parts ...string) bool {
	if err != nil || !CodeIs(resp, want) {
		return false
	}
	for _, p := range parts {
		if !strings.Contains(resp.RawLog, p) {
			return false
		}
	}
	return true
}

// VsOutcome describes resp and err for a failed expectation.
func VsOutcome(resp *sdk.TxResponse, err error) string {
	if err != nil {
		return err.Error()
	}
	if resp == nil {
		return "no response"
	}
	return fmt.Sprintf("code %d/%s: %s", resp.Code, resp.Codespace, resp.RawLog)
}
