package journeys

import (
	"bytes"
	"context"
	"encoding/base64"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 502, Area: "ex", Name: "Store Digest: delegate, VS account and group paths, fee-granted VS account, sizes, idempotence",
		Run: RunExStoreDigestJourney})
}

// RunExStoreDigestJourney covers the authorization paths of Store Digest ([MOD-DI-MSG-1-2-1]): a delegate, the VS
// account of the entry under its msg_types, and the corporation's group; AUTHZ-CHECK-4 for a fee-granted VS account;
// the digest sizes; idempotence whoever stores again; the entry and the event ([MOD-DI-MSG-1-3]) and Get Digest.
func RunExStoreDigestJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	o, err := lib.NewCorporation(client, ctx, "x502_o", detypes.MsgType_MSG_TYPE_STORE_DIGEST, detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	p, err := lib.NewCorporation(client, ctx, "x502_p", detypes.MsgType_MSG_TYPE_STORE_DIGEST)
	if err != nil {
		return err
	}
	q, err := lib.NewCorporation(client, ctx, "x502_q", detypes.MsgType_MSG_TYPE_REVOKE_DIGEST)
	if err != nil {
		return err
	}
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	store := func(corp, signer string, vsID uint64, digest []byte, expires *time.Time) *ditypes.MsgStoreDigest {
		return &ditypes.MsgStoreDigest{Corporation: corp, Signer: signer, VsId: vsID, Digest: digest, Expires: expires}
	}
	limit := lib.GasCap(gp, store(o.Policy, o.Policy, o.VsID, lib.Digest("x"), nil))
	fee := lib.RequiredFee(gp.NetworkGasPriceNative, limit)
	acct, addr, err := lib.Account(client, ctx, lib.Unique("x502_vs"))
	if err != nil {
		return err
	}
	hour := time.Hour
	nf, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
	// the budget holds the digest creation fee of every digest the VS account stores
	budget := lib.Uvna(math.NewInt(1_000_000).Add(nf.Digest.MulRaw(10)))
	register := func(account string, msgTypes []detypes.MsgType, feeLimit sdk.Coins) (uint64, error) {
		return o.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{VsAccount: account, VsAccountMsgTypes: msgTypes, VsAccountPeriod: &hour,
			VsAccountSpendLimit: budget, VsAccountFeeSpendLimit: feeLimit})
	}
	vs1, err := register(addr, []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, lib.Uvna(fee.MulRaw(10)))
	if err != nil {
		return err
	}
	vs2, err := register(addr, []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, nil)
	if err != nil {
		return err
	}
	other, otherAddr, err := lib.Account(client, ctx, lib.Unique("x502_vs3"))
	if err != nil {
		return err
	}
	vs3, err := register(otherAddr, []detypes.MsgType{detypes.MsgType_MSG_TYPE_REVOKE_DIGEST}, nil)
	if err != nil {
		return err
	}
	get := func(d []byte) (*ditypes.Digest, error) {
		r, err := ditypes.NewQueryClient(client.Context()).GetDigest(ctx, &ditypes.QueryGetDigestRequest{Digest: d})
		if err != nil {
			return nil, err
		}
		return r.Digest, nil
	}
	stored := func(name string, evs lib.Events, err error, d []byte, vsID uint64, expires *time.Time) {
		ev := evs.First(ditypes.EventTypeStoreDigest)
		exp := ""
		if expires != nil {
			exp = expires.UTC().Format(time.RFC3339)
		}
		c.Check(name, err == nil && ev["digest"] == base64.StdEncoding.EncodeToString(d) && ev.Uint("vs_id") == vsID && ev["expires"] == exp && ev["now"] != "", err, ev)
		r, err := get(d)
		c.Check(name+": entry recorded under the service, no schema, not revoked", err == nil && bytes.Equal(r.Digest, d) && r.VsId == vsID && r.SchemaId == 0 &&
			r.Revoked == nil && !r.Created.IsZero() && ((expires == nil && r.Expires == nil) || (expires != nil && r.Expires != nil && r.Expires.Equal(*expires))), err, r)
	}

	// The VS account of an entry whose msg_types list Store Digest, paying its own fee or through the corporation.
	d1 := lib.Digest(lib.Unique("x502-1"))
	evs, err := lib.Send(client, ctx, acct, store(o.Policy, addr, vs1, d1, nil))
	stored("the VS account of the entry stores a digest", evs, err, d1, vs1, nil)
	c.Check("a signed transaction's event carries no message", evs.First(ditypes.EventTypeStoreDigest)["msg"] == "")
	d2 := lib.Digest(lib.Unique("x502-2"))
	before := c.Balance(client, ctx, o.Policy)
	resp, err := lib.BroadcastWithFee(client, ctx, acct, lib.TxFee{Gas: limit, Fee: lib.Uvna(fee), Granter: o.Policy}, store(o.Policy, addr, vs1, d2, nil))
	c.Check("the VS account stores with its fee paid by the corporation", err == nil && resp != nil && resp.Code == 0 && before.Sub(c.Balance(client, ctx, o.Policy)).Equal(fee.Add(nf.Digest)), err, resp)
	d3 := lib.Digest(lib.Unique("x502-3"))
	before = c.Balance(client, ctx, o.Policy)
	resp, err = lib.BroadcastWithFee(client, ctx, acct, lib.TxFee{Gas: limit, Fee: lib.Uvna(fee), Granter: o.Policy}, store(o.Policy, addr, vs2, d3, nil))
	c.Check("a fee-granted store under an entry with no fee_spend_limit refused", err == nil && lib.CodeIs(resp, detypes.ErrVSAccountFeeGrantNotEnabled), err, resp)
	c.Check("the refused transaction's fee is not refunded", before.Sub(c.Balance(client, ctx, o.Policy)).Equal(fee), before.Sub(c.Balance(client, ctx, o.Policy)))
	_, err = get(d3)
	c.Check("nothing stored", c.Absent(err), err)
	evs, err = lib.Send(client, ctx, acct, store(o.Policy, addr, vs2, d3, nil))
	stored("paying its own fee, the same store passes", evs, err, d3, vs2, nil)
	_, err = lib.Send(client, ctx, other, store(o.Policy, otherAddr, vs3, lib.Digest(lib.Unique("x502-4")), nil))
	c.Check("a VS account whose entry does not list Store Digest refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)
	_, err = lib.Send(client, ctx, acct, store(o.Policy, addr, vs3, lib.Digest(lib.Unique("x502-5")), nil))
	c.Check("the VS account of another entry is no delegate", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)

	// A delegate and the corporation's group.
	until := lib.ChainNow(client, ctx).Add(time.Hour).Truncate(time.Second)
	d6 := lib.Digest(lib.Unique("x502-6"))
	evs, err = o.Send(client, ctx, store(o.Policy, o.DelegateAddr, o.VsID, d6, &until))
	stored("a delegate stores a digest with an expiry", evs, err, d6, o.VsID, &until)
	d7 := lib.Digest(lib.Unique("x502-7"))
	evs, err = o.Propose(client, ctx, store(o.Policy, o.Policy, o.VsID, d7, nil))
	stored("the corporation's group stores a digest", evs, err, d7, o.VsID, nil)
	c.Check("the group-path event carries the message", evs.First(ditypes.EventTypeStoreDigest)["msg"] != "")
	_, err = q.Send(client, ctx, store(q.Policy, q.DelegateAddr, q.VsID, lib.Digest(lib.Unique("x502-8")), nil))
	c.Check("a delegate not authorized for Store Digest refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)

	// Sizes: 48 and 64 bytes only.
	d64 := bytes.Repeat([]byte{0x5a}, 64)
	copy(d64, lib.Digest(lib.Unique("x502-64")))
	evs, err = o.Send(client, ctx, store(o.Policy, o.DelegateAddr, o.VsID, d64, nil))
	stored("a 64-byte digest stored", evs, err, d64, o.VsID, nil)
	for _, n := range []int{0, 32, 47, 49, 65} {
		_, err = o.Send(client, ctx, store(o.Policy, o.DelegateAddr, o.VsID, bytes.Repeat([]byte{1}, n), nil))
		c.Check("a digest of "+map[int]string{0: "0", 32: "32", 47: "47", 49: "49", 65: "65"}[n]+" bytes refused", lib.ErrIs(err, ditypes.ErrInvalidDigest), err)
	}
	last, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	last = last.UTC().Truncate(time.Second)
	_, err = o.Send(client, ctx, store(o.Policy, o.DelegateAddr, o.VsID, lib.Digest(lib.Unique("x502-now")), &last))
	c.Check("an expiry at the last block's time, not later than the block time, refused", lib.ErrIs(err, ditypes.ErrInvalidExpires), err)

	// Storing an existing digest is a no-op, whoever stores it: the entry keeps its service, expiry and creation.
	first, err := get(d6)
	if err != nil {
		return err
	}
	evs, err = o.Send(client, ctx, store(o.Policy, o.DelegateAddr, o.VsID, d6, nil))
	again, _ := get(d6)
	c.Check("the owner storing it again changes nothing", err == nil && len(evs.Of(ditypes.EventTypeStoreDigest)) == 0 && again != nil &&
		again.Created.Equal(first.Created) && again.Expires != nil && again.Expires.Equal(*first.Expires), err, again)
	evs, err = p.Send(client, ctx, store(p.Policy, p.DelegateAddr, p.VsID, d6, nil))
	again, _ = get(d6)
	c.Check("another corporation storing it changes nothing either", err == nil && len(evs.Of(ditypes.EventTypeStoreDigest)) == 0 && again != nil &&
		again.VsId == o.VsID && again.Created.Equal(first.Created), err, again)
	_, err = ditypes.NewQueryClient(client.Context()).GetDigest(ctx, &ditypes.QueryGetDigestRequest{})
	c.Check("Get Digest refuses an empty digest", err != nil, err)
	_, err = get(lib.Digest(lib.Unique("x502-none")))
	c.Check("Get Digest of an unknown digest is not found", c.Absent(err), err)
	return c.Err()
}
