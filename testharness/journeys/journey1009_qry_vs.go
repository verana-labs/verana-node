package journeys

import (
	"context"
	"fmt"
	"slices"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	gogoproto "github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 1009, Area: "qry", Name: "Queries: Get and List Verifiable Services", Run: RunQryVerifiableServicesJourney})
}

// RunQryVerifiableServicesJourney covers Get Verifiable Service [MOD-VS-QRY-1] by id and by vid with the entry's
// VsAccountBudget, and List Verifiable Services [MOD-VS-QRY-2] of a VS account with its response_max_size bounds.
func RunQryVerifiableServicesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	vsQ := vstypes.NewQueryClient(client.Context())
	co, err := lib.NewCorporation(client, ctx, lib.Unique("qvs"), detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	account := lib.QryRandomAddress()
	hour, five := time.Hour, 5*time.Second
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 50_000_000))
	small := sdk.NewCoins(sdk.NewInt64Coin("uvna", 1_000_000))
	fee := sdk.NewCoins(sdk.NewInt64Coin("uvna", 5_000_000))
	digest := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	before, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	specs := []*vstypes.MsgRegisterVerifiableService{
		{VsAccount: account, VsAccountMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST, detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER},
			VsAccountSpendLimit: limit, VsAccountPeriod: &hour, VsAccountFeeSpendLimit: fee},
		{VsAccount: account, VsAccountMsgTypes: digest, VsAccountSpendLimit: small},
		{VsAccount: account, VsAccountMsgTypes: digest},
		{VsAccount: account, VsAccountMsgTypes: digest, VsAccountSpendLimit: small, VsAccountPeriod: &five},
	}
	ids := make([]uint64, len(specs))
	for i, m := range specs {
		if ids[i], err = co.RegisterService(client, ctx, m); err != nil {
			return err
		}
	}
	after, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	get := func(kv ...string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/vs/v1/get", lib.QryParams(kv...))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	list := func(kv ...string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/vs/v1/list", lib.QryParams(kv...))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	id := func(v uint64) string { return fmt.Sprint(v) }

	// Get Verifiable Service by id [MOD-VS-QRY-1].
	r := get("id", id(ids[0]))
	c.Check("Get by id: 200 JSON", r.OK(), r)
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return vsQ.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: ids[0]})
	})
	c.Check("Get by id: REST equals gRPC", err == nil, err)
	kinds := map[string]string{"verifiable_service.id": "u64", "verifiable_service.corporation_id": "u64", "verifiable_service.vid": "str",
		"verifiable_service.vs_account": "addr", "verifiable_service.msg_types.0": "enum", "verifiable_service.period": "dur?",
		"verifiable_service.fee_spend_limit": "coins", "verifiable_service.created": "time", "budget.vs_id": "u64", "budget.spend_limit": "coins",
		"budget.remaining_spend": "coins", "budget.expiration": "time?"}
	c.Check("Get by id: field encodings", len(lib.QryKinds(r.JSON, kinds)) == 0, lib.QryKinds(r.JSON, kinds))
	c.Check("Get by id: snake_case keys", len(lib.QryNonSnake(r.JSON)) == 0, lib.QryNonSnake(r.JSON))
	created := lib.QryTime(r.At("verifiable_service.created"))
	c.Check("Get by id: the entry as registered", r.U64("verifiable_service.id") == ids[0] && r.U64("verifiable_service.corporation_id") == co.ID &&
		r.Str("verifiable_service.vs_account") == account && slices.Equal(qryStrings(r.At("verifiable_service.msg_types")),
		[]string{"MSG_TYPE_STORE_DIGEST", "MSG_TYPE_TRIGGER_RESOLVER"}) && r.Str("verifiable_service.period") == "3600s" &&
		qryCoins(r.At("verifiable_service.fee_spend_limit")) == fee.String() && !created.Before(before) && !created.After(after), r)
	expiration := lib.QryTime(r.At("budget.expiration"))
	c.Check("Get by id: its budget, remaining_spend initialized to spend_limit, a cycle of one period", r.U64("budget.vs_id") == ids[0] &&
		qryCoins(r.At("budget.spend_limit")) == limit.String() && qryCoins(r.At("budget.remaining_spend")) == limit.String() &&
		expiration.Equal(created.Add(hour)), r)
	vid := r.Str("verifiable_service.vid")
	byVid := get("vid", vid)
	c.Check("Get by vid: the same answer", byVid.OK() && lib.QryDiff(byVid.JSON, r.JSON, "") == "", lib.QryDiff(byVid.JSON, r.JSON, ""))
	err = lib.QrySameAsGRPC(client, ctx, byVid, func(ctx context.Context) (gogoproto.Message, error) {
		return vsQ.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Vid: vid})
	})
	c.Check("Get by vid: REST equals gRPC", err == nil, err)
	r = get("id", id(ids[1]))
	c.Check("Get: a budget without period has no expiration [VsAccountBudget]", r.OK() && r.At("budget") != nil && r.At("budget.expiration") == nil &&
		r.At("verifiable_service.period") == nil && qryCoins(r.At("budget.remaining_spend")) == small.String(), r)
	r = get("id", id(ids[2]))
	c.Check("Get: no spend limit, no budget", r.OK() && r.At("budget") == nil && r.Len("verifiable_service.fee_spend_limit") == 0, r)
	r = get("id", id(co.VsID))
	c.Check("Get the corporation's own entry: no VS account, no message types, no budget", r.OK() && r.Str("verifiable_service.vs_account") == "" &&
		r.Len("verifiable_service.msg_types") == 0 && r.At("verifiable_service.period") == nil && r.At("budget") == nil &&
		r.U64("verifiable_service.corporation_id") == co.ID, r)
	// A cycle that has ended is shown reset from the query's block time.
	r = get("id", id(ids[3]))
	first := lib.QryTime(r.At("budget.expiration"))
	if err := lib.WaitForBlockTime(client, ctx, first.Add(2*time.Second)); err != nil {
		return err
	}
	r = get("id", id(ids[3]))
	block, err := client.RPC.Block(ctx, &r.Height)
	if err != nil {
		return err
	}
	reset := lib.QryTime(r.At("budget.expiration"))
	c.Check("Get: an ended cycle shown reset, its expiration after the block time", r.OK() && reset.After(block.Block.Time) && reset.After(first) &&
		!reset.After(block.Block.Time.Add(five)) && qryCoins(r.At("budget.remaining_spend")) == small.String(), r, " block ", block.Block.Time)

	// Not found and invalid parameters [MOD-VS-QRY-1-2].
	for _, bad := range []struct {
		name string
		kv   []string
	}{
		{"neither id nor vid", nil},
		{"both id and vid", []string{"id", id(ids[0]), "vid", vid}},
		{"id not a number", []string{"id", "x"}},
	} {
		r := get(bad.kv...)
		c.Check("Get with "+bad.name+": 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	}
	_, err = vsQ.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: ids[0], Vid: vid})
	c.Check("Get with both id and vid: gRPC InvalidArgument", qryCode(err) == codes.InvalidArgument, err)
	r = get("id", lib.QryMaxU64)
	c.Check("Get an unknown id: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	r = get("vid", "did:example:"+lib.Unique("none"))
	c.Check("Get an unknown vid: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	_, err = vsQ.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Vid: "did:example:none"})
	c.Check("Get an unknown vid: gRPC NotFound", qryCode(err) == codes.NotFound, err)

	// A reserved vid and a former vid are not resolvable [MOD-VS-QRY-1-3].
	old := get("id", id(ids[2])).Str("verifiable_service.vid")
	rotated := lib.GenerateUniqueDID(client, ctx)
	_, err = co.Send(client, ctx, &vstypes.MsgUpdateVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, VsId: ids[2], ReservedVid: rotated,
		VsAccount: account, VsAccountMsgTypes: digest})
	c.Check("the entry reserves a vid", err == nil && get("id", id(ids[2])).Str("verifiable_service.reserved_vid") == rotated, err)
	r = get("vid", rotated)
	c.Check("Get by the reserved vid: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	transition := time.Minute
	_, err = co.Propose(client, ctx, &vstypes.MsgRotateVerifiableIdentifier{Signer: co.Policy, VsId: ids[2], Vid: rotated, Transition: &transition})
	c.Check("the corporation rotates a vid", err == nil, err)
	r = get("vid", rotated)
	c.Check("Get by the new vid", r.OK() && r.U64("verifiable_service.id") == ids[2], r)
	r = get("vid", old)
	c.Check("Get by the former vid: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)

	// List Verifiable Services [MOD-VS-QRY-2].
	listIDs := func(r *lib.QryResponse) []uint64 {
		var out []uint64
		for _, s := range r.List("verifiable_services") {
			out = append(out, lib.QryU64(lib.QryAt(s, "id")))
		}
		return out
	}
	r = list("vs_account", account)
	c.Check("List: the entries of the VS account, by id", r.OK() && qryEqualIDs(listIDs(r), ids), listIDs(r))
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return vsQ.ListVerifiableServices(ctx, &vstypes.QueryListVerifiableServicesRequest{VsAccount: account})
	})
	c.Check("List: REST equals gRPC", err == nil, err)
	c.Check("List: snake_case keys", len(lib.QryNonSnake(r.JSON)) == 0, lib.QryNonSnake(r.JSON))
	g := get("id", id(ids[0]))
	c.Check("List: entries equal Get", lib.QryDiff(r.At("verifiable_services.0"), g.At("verifiable_service"), "") == "",
		lib.QryDiff(r.At("verifiable_services.0"), g.At("verifiable_service"), ""))
	r = list("vs_account", account, "response_max_size", "1")
	c.Check("List: response_max_size 1, the lowest id", r.OK() && qryEqualIDs(listIDs(r), ids[:1]), listIDs(r))
	r = list("vs_account", account, "response_max_size", "1024")
	c.Check("List: response_max_size 1024", r.OK() && qryEqualIDs(listIDs(r), ids), listIDs(r))
	r = list("vs_account", account, "response_max_size", "1025")
	c.Check("List: response_max_size 1025: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	_, err = vsQ.ListVerifiableServices(ctx, &vstypes.QueryListVerifiableServicesRequest{VsAccount: account, ResponseMaxSize: 1025})
	c.Check("List: response_max_size 1025: gRPC InvalidArgument", qryCode(err) == codes.InvalidArgument, err)
	r = list()
	c.Check("List without vs_account: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	r = list("vs_account", "verana1nope")
	c.Check("List with a vs_account that is not an address: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	r = list("vs_account", lib.QryRandomAddress())
	c.Check("List an account that runs no service: empty list", r.OK() && r.Len("verifiable_services") == 0, r)
	return c.Err()
}
