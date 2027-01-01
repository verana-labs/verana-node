package journeys

import (
	"context"
	"slices"
	"time"

	"cosmossdk.io/math"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 319, Area: "de", Name: "AUTHZ-CHECK-3 and AUTHZ-CHECK-4: VS account authorization and fee grant", Run: RunDeVSAccountChecksJourney})
}

// RunDeVSAccountChecksJourney covers AUTHZ-CHECK-3 steps 2 to 6 and AUTHZ-CHECK-4 for a VS account acting on the
// entries of its corporation, with StoreDigest and RevokeDigest, which name the entry directly.
func RunDeVSAccountChecksJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	co, err := lib.NewCorporation(client, ctx, "de319_c", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	other, err := lib.NewCorporation(client, ctx, "de319_o")
	if err != nil {
		return err
	}
	v, vAddr, err := lib.Account(client, ctx, lib.Unique("de319_v"))
	if err != nil {
		return err
	}
	vsQ := vstypes.NewQueryClient(client.Context())
	fee := lib.Uvna(math.NewInt(5_000_000))
	// The budget holds two digest creation fees, one unit when the fee is 0.
	nf, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
	unit, total := nf.Digest, nf.Digest.MulRaw(2)
	if total.IsZero() {
		total = math.OneInt()
	}
	budget, afterOne := lib.Uvna(total), lib.Uvna(total.Sub(unit))
	period := lib.DeSpan(client, ctx, 20*time.Second)
	types := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST, detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER}
	withFee, err := co.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{VsAccount: vAddr, VsAccountMsgTypes: types,
		VsAccountFeeSpendLimit: fee, VsAccountSpendLimit: budget, VsAccountPeriod: &period})
	if err != nil {
		return err
	}
	noFee, err := co.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{VsAccount: vAddr, VsAccountMsgTypes: types[:1]})
	if err != nil {
		return err
	}
	noTypes, err := co.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{VsAccount: vAddr})
	if err != nil {
		return err
	}
	store := func(corporation string, vsID uint64) *ditypes.MsgStoreDigest {
		return &ditypes.MsgStoreDigest{Corporation: corporation, Signer: vAddr, Digest: lib.Digest(lib.Unique("de319")), VsId: vsID}
	}

	// The VS account's fee allowance: every message type, cycling over vs_account_fee_period, the sum of the
	// non-empty fee_spend_limit of its entries.
	params, err := detypes.NewQueryClient(client.Context()).Params(ctx, &detypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	a, err := lib.DeAllowance(client, ctx, co.Policy, vAddr)
	allowed, _ := a.(*feegrant.AllowedMsgAllowance)
	var periodic *feegrant.PeriodicAllowance
	if allowed != nil {
		inner, _ := allowed.GetAllowance()
		periodic, _ = inner.(*feegrant.PeriodicAllowance)
	}
	c.Check("VS account fee allowance over every message type", err == nil && allowed != nil && len(allowed.AllowedMessages) == len(detypes.FeeAllowanceMsgTypes()) &&
		slices.Contains(allowed.AllowedMessages, "/verana.di.v1.MsgStoreDigest") && slices.Contains(allowed.AllowedMessages, "/verana.ac.v1.MsgRecordCredentialPresentation"), err, a)
	c.Check("periodic over vs_account_fee_period, capped at the sum of the entries' fee_spend_limit", periodic != nil &&
		periodic.Period == params.Params.VsAccountFeePeriod && periodic.PeriodSpendLimit.Equal(fee), periodic)

	// AUTHZ-CHECK-3: the entry's VS account, for its corporation, for a type the entry lists.
	m := store(co.Policy, withFee)
	_, err = lib.Send(client, ctx, v, m)
	c.Check("VS account stores a digest under its entry", err == nil, err)
	_, err = lib.Send(client, ctx, v, &ditypes.MsgRevokeDigest{Corporation: co.Policy, Signer: vAddr, Digest: m.Digest})
	c.Check("a type the entry does not list refused (step 4)", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound, "MSG_TYPE_REVOKE_DIGEST"), err)
	_, err = lib.Send(client, ctx, v, store(co.Policy, co.VsID))
	c.Check("an entry it is not the VS account of refused (step 2)", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	_, err = lib.Send(client, ctx, v, store(other.Policy, withFee))
	c.Check("the entry for another corporation refused (step 2)", lib.ErrIs(err, ditypes.ErrNotEntryOwner) || lib.ErrIs(err, detypes.ErrVSAccountNotAuthorized), err)
	_, err = lib.Send(client, ctx, v, store(co.Policy, noTypes))
	c.Check("an entry that names it with no message type refused (step 3)", lib.ErrIs(err, detypes.ErrVSAccountNotAuthorized, "authorizes no message type"), err)
	_, err = lib.DeAuthorization(client, ctx, co.ID, vAddr)
	c.Check("the VS account holds no delegate authorization and accepted no framework (no GF-CHECK-2)", c.Absent(err), err)

	// AUTHZ-CHECK-3 steps 5 and 6: a Store Digest consumes its creation fee only; the budget cycle resets at use.
	got, err := vsQ.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: withFee})
	if err != nil || got.Budget == nil || got.Budget.Expiration == nil {
		return c.Err()
	}
	c.Check("a Store Digest consumed its digest creation fee and nothing else", got.Budget.RemainingSpend.Equal(afterOne), got.Budget)
	if err := lib.WaitForBlockTime(client, ctx, got.Budget.Expiration.Add(3*time.Second)); err != nil {
		return err
	}
	evs, err := lib.Send(client, ctx, v, store(co.Policy, withFee))
	now, perr := time.Parse(time.RFC3339, evs.First(ditypes.EventTypeStoreDigest)["now"])
	got, gerr := vsQ.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: withFee})
	c.Check("the first use after the cycle end resets the budget to now + period", err == nil && perr == nil && gerr == nil && got.Budget != nil &&
		got.Budget.Expiration != nil && got.Budget.Expiration.Truncate(time.Second).Equal(now.Add(period)) && got.Budget.RemainingSpend.Equal(afterOne), err, perr, gerr, got)

	// AUTHZ-CHECK-4: the corporation pays only for entries with a fee_spend_limit; the fee is drawn before the method runs.
	c0, v0 := c.Balance(client, ctx, co.Policy), c.Balance(client, ctx, vAddr)
	resp, paid, err := lib.DeSendGranted(client, ctx, v, co.Policy, store(co.Policy, withFee))
	_, payer := lib.DeFeePaid(lib.TxEvents(resp))
	c1, v1 := c.Balance(client, ctx, co.Policy), c.Balance(client, ctx, vAddr)
	c.Check("the corporation pays the VS account's fee on an entry with a fee_spend_limit, and the digest creation fee", lib.DeTxErr(resp, err) == nil && payer == co.Policy &&
		c0.Sub(c1).Equal(paid.Add(unit)) && v0.Equal(v1), err, resp, c0.Sub(c1), " ", paid)
	resp, paid, err = lib.DeSendGranted(client, ctx, v, co.Policy, store(co.Policy, noFee))
	c2, v2 := c.Balance(client, ctx, co.Policy), c.Balance(client, ctx, vAddr)
	c.Check("an entry without fee_spend_limit refused, the fee already drawn from the corporation", err == nil && lib.CodeIs(resp, detypes.ErrVSAccountFeeGrantNotEnabled) &&
		c1.Sub(c2).Equal(paid) && v1.Equal(v2), err, resp, c1.Sub(c2))
	_, err = lib.Send(client, ctx, v, store(co.Policy, noFee))
	c.Check("the same message paid by the VS account itself accepted", err == nil, err)
	return c.Err()
}
