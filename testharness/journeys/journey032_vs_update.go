package journeys

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 32, Area: "vs", Name: "Update Verifiable Service: set, adjust, move and clear the VS account configuration", Run: RunVsUpdateJourney})
}

// RunVsUpdateJourney covers Update Verifiable Service with Set and Revoke VS Account Authorization: the
// incremental fee allowance shared by the entries of one VS account, the budget kept, restarted or deleted,
// the move of the configuration, its clearing, the VS account index and the refusals.
func RunVsUpdateJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	vsQ := vstypes.NewQueryClient(client.Context())
	params, err := detypes.NewQueryClient(client.Context()).Params(ctx, &detypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	feePeriod := params.Params.VsAccountFeePeriod
	nf, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
	types := []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE}
	co, err := lib.NewCorporation(client, ctx, "vu_c", types...)
	if err != nil {
		return err
	}
	o, err := lib.NewCorporation(client, ctx, "vu_o", types...)
	if err != nil {
		return err
	}
	x, xAddr, err := lib.Account(client, ctx, lib.Unique("vu_x"))
	if err != nil {
		return err
	}
	y, yAddr, err := lib.Account(client, ctx, lib.Unique("vu_y"))
	if err != nil {
		return err
	}
	digest := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	coins := func(s string) sdk.Coins {
		v, _ := sdk.ParseCoinsNormalized(s)
		return v
	}
	f1, f2, f1b := coins("4000000uvna"), coins("3000000uvna"), coins("50ufoo,2000000uvna")
	l1, l2 := coins("10000000uvna"), coins("7000000uvna")
	hour, twoHours := time.Hour, 2*time.Hour
	entry := func(id uint64) vstypes.QueryGetVerifiableServiceResponse {
		if r := lib.VsService(client, ctx, id); r != nil {
			return *r
		}
		return vstypes.QueryGetVerifiableServiceResponse{}
	}
	allowance := func(grantee string) *feegrant.PeriodicAllowance {
		a, _, err := lib.VsFeeAllowance(client, ctx, co.Policy, grantee)
		if err != nil {
			return nil
		}
		return a
	}
	limitOf := func(grantee string) sdk.Coins {
		if a := allowance(grantee); a != nil {
			return a.PeriodSpendLimit
		}
		return nil
	}
	resetOf := func(grantee string) time.Time {
		if a := allowance(grantee); a != nil {
			return a.PeriodReset
		}
		return time.Time{}
	}
	list := func(account string) string {
		r, err := vsQ.ListVerifiableServices(ctx, &vstypes.QueryListVerifiableServicesRequest{VsAccount: account})
		if err != nil {
			return "error: " + err.Error()
		}
		var ids []string
		for _, v := range r.VerifiableServices {
			ids = append(ids, strconv.FormatUint(v.Id, 10))
		}
		return strings.Join(ids, ",")
	}
	store := func(signer cosmosaccount.Account, addr string, vsID uint64) error {
		_, err := lib.Send(client, ctx, signer, &ditypes.MsgStoreDigest{Corporation: co.Policy, Signer: addr, Digest: lib.Digest(lib.Unique("vu")), VsId: vsID})
		return err
	}
	update := func(m *vstypes.MsgUpdateVerifiableService) (lib.Events, error) {
		m.Corporation, m.Signer = co.Policy, co.DelegateAddr
		return co.Send(client, ctx, m)
	}
	seconds := func(d time.Duration) string { return strconv.FormatInt(int64(d/time.Second), 10) }

	// Set a configuration on an entry registered without a VS account.
	e1, err := co.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	if err != nil {
		return err
	}
	evs, err := update(&vstypes.MsgUpdateVerifiableService{VsId: e1, VsAccount: xAddr, VsAccountMsgTypes: digest,
		VsAccountSpendLimit: l1, VsAccountPeriod: &hour, VsAccountFeeSpendLimit: f1})
	upd, set := evs.First(vstypes.EventTypeUpdateVerifiableService), evs.First(detypes.EventTypeSetVSAccountAuthorization)
	now := lib.VsEventTime(upd, vstypes.AttributeKeyNow)
	c.Check("set a VS account configuration through Update", err == nil && upd.Uint(vstypes.AttributeKeyVsID) == e1 && upd[vstypes.AttributeKeyVsAccount] == xAddr &&
		!now.IsZero() && upd["msg"] == "", err, upd)
	c.Check("Set VS Account Authorization event: budget, allowance total and period", set.Uint("vs_id") == e1 && set["vs_account"] == xAddr &&
		set["spend_limit"] == l1.String() && set["remaining_spend"] == l1.String() && lib.VsEventTime(set, "expiration").Equal(now.Add(hour)) &&
		set["fee_allowance_total"] == f1.String() && set["fee_allowance_period"] == seconds(feePeriod), set)
	got := entry(e1)
	c.Check("entry holds the configuration", got.VerifiableService.VsAccount == xAddr && slices.Equal(got.VerifiableService.MsgTypes, digest) &&
		got.VerifiableService.Period != nil && *got.VerifiableService.Period == hour && got.VerifiableService.FeeSpendLimit.Equal(f1), got.VerifiableService)
	c.Check("budget created with remaining = spend limit, expiring now + period", got.Budget != nil && got.Budget.VsId == e1 && got.Budget.SpendLimit.Equal(l1) &&
		got.Budget.RemainingSpend.Equal(l1) && got.Budget.Expiration != nil && got.Budget.Expiration.Equal(now.Add(hour)), got.Budget)
	a, allowed, err := lib.VsFeeAllowance(client, ctx, co.Policy, xAddr)
	c.Check("periodic fee allowance of the contribution, on vs_account_fee_period", err == nil && a.PeriodSpendLimit.Equal(f1) && a.PeriodCanSpend.Equal(f1) &&
		a.Period == feePeriod && a.PeriodReset.Unix() == now.Add(feePeriod).Unix(), err, a)
	c.Check("allowance covers every message type", slices.Contains(allowed, sdk.MsgTypeURL(&ditypes.MsgStoreDigest{})) &&
		slices.Contains(allowed, "/verana.ac.v1.MsgRecordCredentialIssuance") && slices.Contains(allowed, "/verana.vs.v1.MsgRegisterVerifiableService"), allowed)
	c.Check("VS account acts for the entry", store(x, xAddr, e1) == nil)
	// The digest creation fee it caused counts as spent from the budget.
	spent := l1
	if nf.Digest.IsPositive() {
		spent = l1.Sub(lib.Uvna(nf.Digest)...)
	}

	// A second entry of the same VS account adds its contribution to the one allowance.
	e2, err := co.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{VsAccount: xAddr, VsAccountMsgTypes: digest, VsAccountFeeSpendLimit: f2})
	if err != nil {
		return err
	}
	c.Check("an entry without spend limit has no budget", entry(e2).Budget == nil && entry(e2).VerifiableService.Period == nil, entry(e2))
	c.Check("allowance total is the sum of the contributions", limitOf(xAddr).Equal(f1.Add(f2...)), limitOf(xAddr))
	c.Check("one VS account lists both entries, by id", list(xAddr) == fmt.Sprintf("%d,%d", e1, e2), list(xAddr))

	// An update that changes nothing touches neither the budget nor the allowance.
	budget, reset := entry(e1).Budget, resetOf(xAddr)
	if budget == nil || budget.Expiration == nil {
		return fmt.Errorf("entry %d has no budget: %v", e1, entry(e1))
	}
	evs, err = update(&vstypes.MsgUpdateVerifiableService{VsId: e1, VsAccount: xAddr, VsAccountMsgTypes: digest,
		VsAccountSpendLimit: l1, VsAccountPeriod: &hour, VsAccountFeeSpendLimit: f1})
	c.Check("unchanged update accepted without Set VS Account Authorization or fee grant", err == nil &&
		len(evs.Of(detypes.EventTypeSetVSAccountAuthorization)) == 0 && len(evs.Of(detypes.EventTypeGrantFeeAllowance)) == 0, err, evs)
	c.Check("unchanged update keeps budget and allowance", entry(e1).Budget != nil && entry(e1).Budget.Expiration.Equal(*budget.Expiration) &&
		!reset.IsZero() && resetOf(xAddr).Equal(reset), entry(e1).Budget, allowance(xAddr))

	// Changing the contribution adjusts the allowance per denom by the difference only.
	evs, err = update(&vstypes.MsgUpdateVerifiableService{VsId: e1, VsAccount: xAddr, VsAccountMsgTypes: digest,
		VsAccountSpendLimit: l1, VsAccountPeriod: &hour, VsAccountFeeSpendLimit: f1b})
	set = evs.First(detypes.EventTypeSetVSAccountAuthorization)
	want := f1b.Add(f2...)
	c.Check("contribution change of mixed signs across denoms", err == nil && set["fee_allowance_total"] == want.String() && set["spend_limit"] == "", err, set)
	c.Check("allowance = new contribution + the other entry's", limitOf(xAddr).Equal(want), limitOf(xAddr), " != ", want)
	c.Check("budget untouched by a fee change", entry(e1).Budget != nil && entry(e1).Budget.Expiration.Equal(*budget.Expiration) && entry(e1).Budget.RemainingSpend.Equal(spent), entry(e1).Budget)

	// A new period moves the cycle end; a new spend limit restarts the budget; no spend limit deletes it.
	evs, err = update(&vstypes.MsgUpdateVerifiableService{VsId: e1, VsAccount: xAddr, VsAccountMsgTypes: digest,
		VsAccountSpendLimit: l1, VsAccountPeriod: &twoHours, VsAccountFeeSpendLimit: f1b})
	now = lib.VsEventTime(evs.First(vstypes.EventTypeUpdateVerifiableService), vstypes.AttributeKeyNow)
	got = entry(e1)
	c.Check("period change: expiration = now + new period, remaining kept", err == nil && got.Budget != nil && got.Budget.Expiration.Equal(now.Add(twoHours)) &&
		got.Budget.RemainingSpend.Equal(spent) && *got.VerifiableService.Period == twoHours, err, got.Budget)
	c.Check("period change leaves the allowance", len(evs.Of(detypes.EventTypeGrantFeeAllowance)) == 0, evs)
	evs, err = update(&vstypes.MsgUpdateVerifiableService{VsId: e1, VsAccount: xAddr, VsAccountMsgTypes: digest,
		VsAccountSpendLimit: l2, VsAccountPeriod: &twoHours, VsAccountFeeSpendLimit: f1b})
	now = lib.VsEventTime(evs.First(vstypes.EventTypeUpdateVerifiableService), vstypes.AttributeKeyNow)
	got = entry(e1)
	c.Check("spend limit change restarts the budget", err == nil && got.Budget != nil && got.Budget.SpendLimit.Equal(l2) && got.Budget.RemainingSpend.Equal(l2) &&
		got.Budget.Expiration.Equal(now.Add(twoHours)) && evs.First(detypes.EventTypeSetVSAccountAuthorization)["remaining_spend"] == l2.String(), err, got.Budget)
	evs, err = update(&vstypes.MsgUpdateVerifiableService{VsId: e1, VsAccount: xAddr, VsAccountMsgTypes: digest, VsAccountFeeSpendLimit: f1b})
	got = entry(e1)
	c.Check("removing the spend limit deletes the budget", err == nil && got.Budget == nil && got.VerifiableService.Period == nil &&
		evs.First(detypes.EventTypeSetVSAccountAuthorization)["budget_deleted"] == "true", err, got)

	// Refusals.
	raw := func(m *vstypes.MsgUpdateVerifiableService) (*sdk.TxResponse, error) {
		m.Corporation, m.Signer = co.Policy, co.DelegateAddr
		return lib.VsBroadcast(client, ctx, co.Delegate, 800_000, m)
	}
	for _, r := range []struct {
		name  string
		msg   *vstypes.MsgUpdateVerifiableService
		want  *errorsmod.Error
		parts string
	}{
		{"vs_id 0 refused", &vstypes.MsgUpdateVerifiableService{VsAccount: yAddr}, vstypes.ErrInvalidRequest, "vs_id is required"},
		{"configuration parameters without message types refused", &vstypes.MsgUpdateVerifiableService{VsId: e1, VsAccount: yAddr, VsAccountFeeSpendLimit: f1},
			vstypes.ErrInvalidRequest, "require vs_account_msg_types"},
		{"message types without a VS account refused", &vstypes.MsgUpdateVerifiableService{VsId: e1, VsAccountMsgTypes: digest}, vstypes.ErrInvalidRequest, "require vs_account"},
	} {
		resp, err := raw(r.msg)
		c.Check(r.name, lib.VsRefused(resp, err, r.want, r.parts), lib.VsOutcome(resp, err))
	}
	_, err = update(&vstypes.MsgUpdateVerifiableService{VsId: 1 << 62})
	c.Check("unknown entry refused", lib.ErrIs(err, vstypes.ErrVerifiableServiceNotFound), err)
	_, err = update(&vstypes.MsgUpdateVerifiableService{VsId: o.VsID, VsAccount: yAddr})
	c.Check("entry of another corporation refused", lib.ErrIs(err, vstypes.ErrNotOwner), err)
	_, err = update(&vstypes.MsgUpdateVerifiableService{VsId: e1, VsAccount: co.Policy, VsAccountMsgTypes: digest})
	c.Check("the corporation's policy address refused as VS account", lib.ErrIs(err, vstypes.ErrInvalidVsAccount, "policy_address"), err)
	_, err = update(&vstypes.MsgUpdateVerifiableService{VsId: e1, VsAccount: co.DelegateAddr, VsAccountMsgTypes: digest})
	c.Check("a delegate of the corporation refused as VS account", lib.ErrIs(err, vstypes.ErrInvalidVsAccount, "holds a delegate authorization"), err)
	_, err = lib.Send(client, ctx, y, &vstypes.MsgUpdateVerifiableService{Corporation: co.Policy, Signer: yAddr, VsId: e1, VsAccount: yAddr})
	c.Check("a signer without delegate authorization refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	_, err = o.Send(client, ctx, &vstypes.MsgUpdateVerifiableService{Corporation: o.Policy, Signer: o.DelegateAddr, VsId: o.VsID, VsAccount: xAddr, VsAccountMsgTypes: digest})
	c.Check("the VS account of another corporation refused", lib.ErrIs(err, vstypes.ErrInvalidVsAccount, "is the VS account of corporation"), err)

	// Moving the configuration to another account moves the contribution, keeps the other entry's.
	evs, err = update(&vstypes.MsgUpdateVerifiableService{VsId: e1, VsAccount: yAddr, VsAccountMsgTypes: digest, VsAccountFeeSpendLimit: f1b})
	set = evs.First(detypes.EventTypeSetVSAccountAuthorization)
	c.Check("move the configuration", err == nil && set["vs_account"] == yAddr && set["former_vs_account"] == xAddr &&
		set["former_fee_allowance_total"] == f2.String() && set["fee_allowance_total"] == f1b.String(), err, set)
	c.Check("former account keeps the other entry's contribution, new account gets this one",
		limitOf(xAddr).Equal(f2) && limitOf(yAddr).Equal(f1b), limitOf(xAddr), " / ", limitOf(yAddr))
	c.Check("index follows the move", list(xAddr) == fmt.Sprint(e2) && list(yAddr) == fmt.Sprint(e1), list(xAddr), " / ", list(yAddr))
	err = store(x, xAddr, e1)
	c.Check("former account no longer acts for the entry", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	c.Check("former account still acts for its other entry", store(x, xAddr, e2) == nil)
	c.Check("new account acts for the entry", store(y, yAddr, e1) == nil)

	// Without message types the configuration is cleared; the VS account stays until it is cleared too.
	evs, err = update(&vstypes.MsgUpdateVerifiableService{VsId: e1, VsAccount: yAddr})
	rev := evs.First(detypes.EventTypeRevokeVSAccountAuthorization)
	got = entry(e1)
	c.Check("clear the configuration, keep the VS account", err == nil && rev.Uint("vs_id") == e1 && rev["vs_account"] == yAddr && rev["fee_allowance_total"] == "0" &&
		got.VerifiableService.VsAccount == yAddr && len(got.VerifiableService.MsgTypes) == 0 && got.VerifiableService.FeeSpendLimit.Empty() && got.Budget == nil, err, rev, got)
	c.Check("allowance of the account revoked when its total reaches zero", allowance(yAddr) == nil && len(evs.Of(detypes.EventTypeRevokeFeeAllowance)) == 1, evs)
	err = store(y, yAddr, e1)
	c.Check("a VS account without message types acts for nothing (AUTHZ-CHECK-3 step 3)", lib.ErrIs(err, detypes.ErrVSAccountNotAuthorized, "authorizes no message type"), err)
	c.Check("the entry stays listed under its VS account", list(yAddr) == fmt.Sprint(e1), list(yAddr))
	evs, err = update(&vstypes.MsgUpdateVerifiableService{VsId: e1, ClearVsAccount: true})
	c.Check("clear the VS account: no configuration left to revoke", err == nil && entry(e1).VerifiableService.VsAccount == "" &&
		len(evs.Of(detypes.EventTypeRevokeVSAccountAuthorization)) == 0, err, evs)
	c.Check("index entry removed", list(yAddr) == "", list(yAddr))

	// Group-proposal path: clearing the last entry of an account revokes its allowance; the account is free again.
	evs, err = co.Propose(client, ctx, &vstypes.MsgUpdateVerifiableService{Corporation: co.Policy, Signer: co.Policy, VsId: e2, ClearVsAccount: true})
	upd, rev = evs.First(vstypes.EventTypeUpdateVerifiableService), evs.First(detypes.EventTypeRevokeVSAccountAuthorization)
	c.Check("clear through a group proposal, event carries the message", err == nil && strings.Contains(upd["msg"], strconv.FormatUint(e2, 10)) &&
		rev["fee_allowance_total"] == "0" && allowance(xAddr) == nil && list(xAddr) == "", err, upd, rev)
	_, err = o.Send(client, ctx, &vstypes.MsgUpdateVerifiableService{Corporation: o.Policy, Signer: o.DelegateAddr, VsId: o.VsID, VsAccount: xAddr, VsAccountMsgTypes: digest})
	c.Check("an account released by one corporation can serve another", err == nil && entry(o.VsID).VerifiableService.VsAccount == xAddr, err)
	return c.Err()
}
