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
	"github.com/cosmos/cosmos-sdk/types/grpc"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// Checks records a journey's expectations and fails it when any does not hold.
type Checks struct {
	failed []string
	known  []string
}

// Check records the expectation name; detail explains a failure.
func (c *Checks) Check(name string, ok bool, detail ...any) bool {
	if ok {
		fmt.Printf("✅ %s\n", name)
		return true
	}
	fmt.Printf("❌ %s: %s\n", name, fmt.Sprint(detail...))
	c.failed = append(c.failed, name)
	return false
}

// Err reports the failed expectations.
func (c *Checks) Err() error {
	if len(c.failed) == 0 {
		return nil
	}
	return fmt.Errorf("%d expectation(s) failed: %s", len(c.failed), strings.Join(c.failed, "; "))
}

// Event holds the attributes of an event, its type under "@type".
type Event map[string]string

// Events are the events of a transaction or a block.
type Events []Event

// TxEvents returns the events of resp, with JSON-quoted values unquoted.
func TxEvents(resp *sdk.TxResponse) Events {
	if resp == nil {
		return nil
	}
	evs := make(Events, 0, len(resp.Events))
	for _, e := range resp.Events {
		ev := Event{"@type": e.Type}
		for _, a := range e.Attributes {
			ev[a.Key] = strings.Trim(a.Value, `"`)
		}
		evs = append(evs, ev)
	}
	return evs
}

// Of returns the events of type typ.
func (es Events) Of(typ string) []Event {
	var out []Event
	for _, e := range es {
		if e["@type"] == typ {
			out = append(out, e)
		}
	}
	return out
}

// First returns the first event of type typ, or an empty event.
func (es Events) First(typ string) Event {
	if of := es.Of(typ); len(of) > 0 {
		return of[0]
	}
	return Event{}
}

// Uint returns the uint64 value of key.
func (e Event) Uint(key string) uint64 {
	v, _ := strconv.ParseUint(e[key], 10, 64)
	return v
}

// ID returns the id under key, or an error when the event does not carry one.
func (e Event) ID(key string) (uint64, error) {
	v, err := strconv.ParseUint(e[key], 10, 64)
	if err != nil || v == 0 {
		return 0, fmt.Errorf("no %s in event %q", key, e["@type"])
	}
	return v, nil
}

// ErrHas reports whether err mentions every one of parts.
func ErrHas(err error, parts ...string) bool {
	if err == nil {
		return false
	}
	for _, p := range parts {
		if !strings.Contains(err.Error(), p) {
			return false
		}
	}
	return true
}

// ErrIs reports whether err mentions the description of the registered error want and every one of parts.
// A refusal in simulation carries the text only, so two errors registered with the same description match alike.
func ErrIs(err error, want *errorsmod.Error, parts ...string) bool {
	return ErrHas(err, append([]string{want.Error()}, parts...)...)
}

// CodeIs reports whether resp failed with the registered error want.
func CodeIs(resp *sdk.TxResponse, want *errorsmod.Error) bool {
	return resp != nil && resp.Codespace == want.Codespace() && resp.Code == want.ABCICode()
}

// BalanceOf returns the denom balance of addr, at height when it is positive.
func BalanceOf(client cosmosclient.Client, ctx context.Context, addr, denom string, height ...int64) (math.Int, error) {
	if len(height) > 0 && height[0] > 0 {
		ctx = metadata.AppendToOutgoingContext(ctx, grpc.GRPCBlockHeightHeader, strconv.FormatInt(height[0], 10))
	}
	resp, err := banktypes.NewQueryClient(client.Context()).Balance(ctx, &banktypes.QueryBalanceRequest{Address: addr, Denom: denom})
	if err != nil {
		return math.ZeroInt(), fmt.Errorf("balance of %s: %w", addr, err)
	}
	return resp.Balance.Amount, nil
}

// Absent reports whether err is the NotFound of a query; any other error fails the journey.
func (c *Checks) Absent(err error) bool {
	if err == nil || status.Code(err) == codes.NotFound {
		return err != nil
	}
	c.Check("query fails with NotFound only", false, err)
	return false
}

// Balance returns the uvna balance of addr, at height when it is positive; a failed query fails the journey.
func (c *Checks) Balance(client cosmosclient.Client, ctx context.Context, addr string, height ...int64) math.Int {
	return c.BalanceOf(client, ctx, addr, "uvna", height...)
}

// BalanceOf returns the denom balance of addr, at height when it is positive; a failed query fails the journey.
func (c *Checks) BalanceOf(client cosmosclient.Client, ctx context.Context, addr, denom string, height ...int64) math.Int {
	b, err := BalanceOf(client, ctx, addr, denom, height...)
	if err != nil {
		c.Check("query a balance", false, err)
	}
	return b
}

// BlockTime returns the time of the latest block.
func BlockTime(client cosmosclient.Client, ctx context.Context) (time.Time, error) {
	b, err := client.RPC.Block(ctx, nil)
	if err != nil {
		return time.Time{}, err
	}
	return b.Block.Time, nil
}

// ChainNow is the time of the latest block, the host's time when the node cannot tell: chain timestamps
// follow the chain's clock, not the host's.
func ChainNow(client cosmosclient.Client, ctx context.Context) time.Time {
	now, err := BlockTime(client, ctx)
	if err != nil {
		return time.Now().UTC()
	}
	return now.UTC()
}

// BlockTimeIn is the time of the latest block plus d, d widened to the time a dozen blocks take: windows set on
// chain timestamps follow the chain's clock and pace, not the host's.
func BlockTimeIn(client cosmosclient.Client, ctx context.Context, d time.Duration) time.Time {
	return ChainNow(client, ctx).Add(DeSpan(client, ctx, d))
}

// CleanupContext is ctx without its cancellation, for at most five minutes: a deferred restore still runs after
// the runner cancelled a journey that ran past its timeout.
func CleanupContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
}

// WaitForBlockTime waits until a block at or after t is committed.
func WaitForBlockTime(client cosmosclient.Client, ctx context.Context, t time.Time) error {
	for {
		now, err := BlockTime(client, ctx)
		if err != nil {
			return err
		}
		if !now.Before(t) {
			return nil
		}
		time.Sleep(time.Second)
	}
}

// BlockEvents returns the events emitted outside transactions by the block at height.
func BlockEvents(client cosmosclient.Client, ctx context.Context, height int64) (Events, error) {
	res, err := client.RPC.BlockResults(ctx, &height)
	if err != nil {
		return nil, err
	}
	return TxEvents(&sdk.TxResponse{Events: res.FinalizeBlockEvents}), nil
}
