package journeys

import (
	"context"
	"fmt"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 35, Area: "vs", Name: "VS queries: Params, Get Verifiable Service, List Verifiable Services", Run: RunVsQueriesJourney})
}

// RunVsQueriesJourney covers the queries of the Verifiable Service module: List Module Parameters, Get
// Verifiable Service by id or VID, and List Verifiable Services of a VS account with its size bounds,
// order and the index kept by Update Verifiable Service.
func RunVsQueriesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	vsQ := vstypes.NewQueryClient(client.Context())

	p, err := vsQ.Params(ctx, &vstypes.QueryParamsRequest{})
	c.Check("module parameters listed", err == nil && p.Params.VidRotationMaxTransition > 0 && p.Params.VsAccountFeePeriod > 0, err, p)

	co, err := lib.NewCorporation(client, ctx, "vq_c", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	_, xAddr, err := lib.Account(client, ctx, lib.Unique("vq_x"))
	if err != nil {
		return err
	}
	_, yAddr, err := lib.Account(client, ctx, lib.Unique("vq_y"))
	if err != nil {
		return err
	}
	_, unused, err := lib.Account(client, ctx, lib.Unique("vq_unused"))
	if err != nil {
		return err
	}

	// 3 entries, then 62 more in one transaction, all run by one VS account.
	var msgs []sdk.Msg
	for n := 0; n < 65; n++ {
		msgs = append(msgs, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, Vid: lib.GenerateUniqueDID(client, ctx), VsAccount: xAddr})
	}
	type registered struct {
		id  uint64
		vid string
		now time.Time
	}
	var regs []registered
	for _, batch := range [][]sdk.Msg{msgs[:1], msgs[1:2], msgs[2:3], msgs[3:]} {
		evs, err := co.Send(client, ctx, batch...)
		if err != nil {
			return fmt.Errorf("register %d entries: %w", len(batch), err)
		}
		for _, reg := range evs.Of(vstypes.EventTypeRegisterVerifiableService) {
			regs = append(regs, registered{reg.Uint(vstypes.AttributeKeyVsID), reg[vstypes.AttributeKeyVid], lib.VsEventTime(reg, vstypes.AttributeKeyNow)})
		}
	}
	c.Check("65 entries registered, 62 of them in one transaction", len(regs) == 65, len(regs))
	if len(regs) != 65 {
		return c.Err()
	}
	a, b, last := regs[0], regs[1], regs[64]

	list := func(account string, size uint32) ([]vstypes.VerifiableService, error) {
		r, err := vsQ.ListVerifiableServices(ctx, &vstypes.QueryListVerifiableServicesRequest{VsAccount: account, ResponseMaxSize: size})
		if err != nil {
			return nil, err
		}
		return r.VerifiableServices, nil
	}
	ordered := func(l []vstypes.VerifiableService, n int) bool {
		if len(l) != n {
			return false
		}
		for k := range l {
			if l[k].Id != regs[k].id || l[k].Vid != regs[k].vid || l[k].VsAccount != xAddr || l[k].CorporationId != co.ID || !l[k].Created.Equal(regs[k].now) {
				return false
			}
		}
		return true
	}
	got, err := list(xAddr, 0)
	c.Check("default response size 64, ordered by id", err == nil && ordered(got, 64), err, len(got))
	got, err = list(xAddr, 1024)
	c.Check("response_max_size 1024 lists every entry", err == nil && ordered(got, 65), err, len(got))
	got, err = list(xAddr, 2)
	c.Check("response_max_size 2 lists the first two", err == nil && ordered(got, 2), err, got)
	got, err = list(xAddr, 1)
	c.Check("response_max_size 1 lists the first", err == nil && ordered(got, 1), err, got)
	_, err = list(xAddr, 1025)
	c.Check("response_max_size 1025 refused", status.Code(err) == codes.InvalidArgument, err)
	_, err = list("", 0)
	c.Check("missing vs_account refused", status.Code(err) == codes.InvalidArgument, err)
	_, err = list("verana1notanaddress", 0)
	c.Check("vs_account that is no account refused", status.Code(err) == codes.InvalidArgument, err)
	got, err = list(unused, 0)
	c.Check("an account serving no entry lists nothing", err == nil && len(got) == 0, err, got)

	// Get Verifiable Service: exactly one of id and vid.
	get := func(req *vstypes.QueryGetVerifiableServiceRequest) (*vstypes.QueryGetVerifiableServiceResponse, error) {
		return vsQ.GetVerifiableService(ctx, req)
	}
	r, err := get(&vstypes.QueryGetVerifiableServiceRequest{Id: a.id})
	c.Check("get by id", err == nil && r.VerifiableService.Id == a.id && r.VerifiableService.Vid == a.vid && r.VerifiableService.CorporationId == co.ID &&
		r.VerifiableService.VsAccount == xAddr && r.VerifiableService.Created.Equal(a.now) && r.Budget == nil, err, r)
	r, err = get(&vstypes.QueryGetVerifiableServiceRequest{Vid: last.vid})
	c.Check("get by current VID", err == nil && r.VerifiableService.Id == last.id, err, r)
	_, err = get(&vstypes.QueryGetVerifiableServiceRequest{})
	c.Check("neither id nor vid refused", status.Code(err) == codes.InvalidArgument, err)
	_, err = get(&vstypes.QueryGetVerifiableServiceRequest{Id: a.id, Vid: a.vid})
	c.Check("both id and vid refused", status.Code(err) == codes.InvalidArgument, err)
	_, err = get(&vstypes.QueryGetVerifiableServiceRequest{Id: 1 << 62})
	c.Check("unknown id not found", status.Code(err) == codes.NotFound, err)
	_, err = get(&vstypes.QueryGetVerifiableServiceRequest{Vid: lib.GenerateUniqueDID(client, ctx)})
	c.Check("unknown VID not found", status.Code(err) == codes.NotFound, err)
	hour := time.Hour
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 2_000_000))
	evs, err := co.Send(client, ctx, &vstypes.MsgUpdateVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, VsId: a.id, VsAccount: xAddr,
		VsAccountMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, VsAccountSpendLimit: limit, VsAccountPeriod: &hour})
	now := lib.VsEventTime(evs.First(vstypes.EventTypeUpdateVerifiableService), vstypes.AttributeKeyNow)
	r, errGet := get(&vstypes.QueryGetVerifiableServiceRequest{Vid: a.vid})
	c.Check("get returns the entry with its budget", err == nil && errGet == nil && r.Budget != nil && r.Budget.VsId == a.id && r.Budget.SpendLimit.Equal(limit) &&
		r.Budget.RemainingSpend.Equal(limit) && r.Budget.Expiration.Equal(now.Add(hour)), err, errGet, r)

	// The VS account index follows Update Verifiable Service.
	_, err = co.Send(client, ctx, &vstypes.MsgUpdateVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, VsId: last.id, VsAccount: yAddr})
	moved, errY := list(yAddr, 0)
	got, errX := list(xAddr, 1024)
	c.Check("a moved entry is listed under its new account only", err == nil && errY == nil && errX == nil && len(moved) == 1 && moved[0].Id == last.id &&
		ordered(got, 64), err, errY, errX, len(got))
	_, err = co.Send(client, ctx, &vstypes.MsgUpdateVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, VsId: b.id})
	got, errX = list(xAddr, 2)
	c.Check("an entry whose VS account is cleared is no longer listed", err == nil && errX == nil && len(got) == 2 && got[0].Id == a.id && got[1].Id == regs[2].id,
		err, errX, got)
	return c.Err()
}
