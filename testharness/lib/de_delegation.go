package lib

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	detypes "github.com/verana-labs/verana-node/x/de/types"
)

// DeDelegableMsgTypes returns, in enum order, every MsgType a delegate authorization may list: all
// values but RecordCredentialIssuance, RecordCredentialPresentation and AcceptCorporationGovernanceFramework.
func DeDelegableMsgTypes() []detypes.MsgType {
	var out []detypes.MsgType
	for n := range detypes.MsgType_name {
		switch mt := detypes.MsgType(n); mt {
		case detypes.MsgType_MSG_TYPE_UNSPECIFIED, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE,
			detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION, detypes.MsgType_MSG_TYPE_ACCEPT_CORPORATION_GOVERNANCE_FRAMEWORK:
		default:
			out = append(out, mt)
		}
	}
	slices.Sort(out)
	return out
}

// DeFeePaid returns the uvna fee the fee decorator deducted in evs and its payer.
func DeFeePaid(evs Events) (math.Int, string) {
	for _, e := range evs.Of("tx") {
		if fee, ok := e["fee"]; ok {
			coins, err := sdk.ParseCoinsNormalized(fee)
			if err != nil {
				return math.ZeroInt(), e["fee_payer"]
			}
			return coins.AmountOf("uvna"), e["fee_payer"]
		}
	}
	return math.ZeroInt(), ""
}

// DeTxErr returns err, or the failure of resp when its code is not 0.
func DeTxErr(resp *sdk.TxResponse, err error) error {
	if err != nil {
		return err
	}
	if resp == nil {
		return fmt.Errorf("no response")
	}
	if resp.Code != 0 {
		return fmt.Errorf("code %d (%s): %s", resp.Code, resp.Codespace, resp.RawLog)
	}
	return nil
}

// DeAuthorization returns the delegate authorization corporation corpID granted to delegate.
func DeAuthorization(client cosmosclient.Client, ctx context.Context, corpID uint64, delegate string) (*detypes.DelegateAuthorization, error) {
	r, err := detypes.NewQueryClient(client.Context()).GetDelegateAuthorization(ctx, &detypes.QueryGetDelegateAuthorizationRequest{CorporationId: corpID, Delegate: delegate})
	if err != nil {
		return nil, err
	}
	return &r.DelegateAuthorization, nil
}

var deFeegrantTypes sync.Once

// DeAllowance returns the x/feegrant allowance granter gave grantee.
func DeAllowance(client cosmosclient.Client, ctx context.Context, granter, grantee string) (feegrant.FeeAllowanceI, error) {
	r, err := feegrant.NewQueryClient(client.Context()).Allowance(ctx, &feegrant.QueryAllowanceRequest{Granter: granter, Grantee: grantee})
	if err != nil {
		return nil, err
	}
	registry := client.Context().InterfaceRegistry
	deFeegrantTypes.Do(func() { feegrant.RegisterInterfaces(registry) })
	var a feegrant.FeeAllowanceI
	if err := registry.UnpackAny(r.Allowance.Allowance, &a); err != nil {
		return nil, err
	}
	return a, nil
}

// DeNoAllowance reports whether err is the failure of an allowance query for an empty slot.
func DeNoAllowance(err error) bool {
	return err != nil && (status.Code(err) == codes.NotFound || strings.Contains(err.Error(), "not found"))
}

// DeGrant has corporation c grant msg through its proposal; corporation and signer are its policy.
func DeGrant(client cosmosclient.Client, ctx context.Context, c *Corporation, msg *detypes.MsgGrantDelegateAuthorization) (Events, error) {
	msg.Corporation, msg.Signer = c.Policy, c.Policy
	return c.Propose(client, ctx, msg)
}

// DeNewDelegate returns account name, funded, authorized by c for msgTypes and accepting c's framework.
func DeNewDelegate(client cosmosclient.Client, ctx context.Context, c *Corporation, name string, msgTypes ...detypes.MsgType) (cosmosaccount.Account, string, error) {
	acc, addr, err := Account(client, ctx, name)
	if err != nil {
		return acc, addr, err
	}
	if _, err := DeGrant(client, ctx, c, &detypes.MsgGrantDelegateAuthorization{Grantee: addr, MsgTypes: msgTypes}); err != nil {
		return acc, addr, fmt.Errorf("authorize %s: %w", name, err)
	}
	return acc, addr, AcceptCorporationGovernanceFramework(client, ctx, c.ID, addr)
}

// DeSendGranted broadcasts msgs signed by account with granter paying the fee, at the gas cap of msgs.
func DeSendGranted(client cosmosclient.Client, ctx context.Context, account cosmosaccount.Account, granter string, msgs ...sdk.Msg) (*sdk.TxResponse, math.Int, error) {
	gp, err := NetworkGasPrice(client, ctx)
	if err != nil {
		return nil, math.Int{}, err
	}
	gas := GasCap(gp, msgs...)
	fee := RequiredFee(gp.NetworkGasPriceNative, gas)
	resp, err := BroadcastWithFee(client, ctx, account, TxFee{Gas: gas, Fee: Uvna(fee), Granter: granter}, msgs...)
	return resp, fee, err
}

// DeSpan returns min, or twelve blocks of the network when longer, for windows a journey must act within.
func DeSpan(client cosmosclient.Client, ctx context.Context, min time.Duration) time.Duration {
	h, err := client.LatestBlockHeight(ctx)
	if err != nil || h <= 11 {
		return min
	}
	first, h1 := h-10, h
	b0, err0 := client.RPC.Block(ctx, &first)
	b1, err1 := client.RPC.Block(ctx, &h1)
	if err0 != nil || err1 != nil {
		return min
	}
	if span := b1.Block.Time.Sub(b0.Block.Time) * 12 / 10; span > min {
		return span.Round(time.Second)
	}
	return min
}

// DeShortErr returns the node's message in err, without the gRPC and simulation wrapping.
func DeShortErr(err error) string {
	if err == nil {
		return "no error"
	}
	s := err.Error()
	if i := strings.LastIndex(s, "message index: 0: "); i >= 0 {
		s = s[i+len("message index: 0: "):]
	}
	if i := strings.Index(s, " ["); i >= 0 {
		s = s[:i]
	}
	return s
}

// DeTime returns a pointer to t.
func DeTime(t time.Time) *time.Time { return &t }
