package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 33, Area: "vs", Name: "VS account budget: spend within the cycle, refusal beyond it, reset; fee allowance", Run: RunVsAccountBudgetJourney})
}

// RunVsAccountBudgetJourney covers the VsAccountBudget of AUTHZ-CHECK-3 steps 5 and 6: a VS account spends
// within its cycle's spend limit, is refused beyond it and spends again once the cycle has ended; a total
// budget never resets; the balance kept or restarted by Update Verifiable Service; and AUTHZ-CHECK-4, the
// corporation-paid fees of a VS account within its periodic allowance.
func RunVsAccountBudgetJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	fee := math.NewInt(1_000_000)
	nf, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
	e, err := lib.NewEcosystem(client, ctx, "vb_e", nil, &actypes.MsgCreateRootAccreditation{IssuanceFees: fee.Uint64()})
	if err != nil {
		return err
	}
	i, err := lib.NewParticipant(client, ctx, "vb_i", e.ID, detypes.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	tdParams, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	bound := math.LegacyNewDecFromInt(fee).Mul(tdParams.TrustDepositRate).TruncateInt()
	debit := fee.Add(bound)
	times := func(n int64) sdk.Coins { return lib.Uvna(debit.MulRaw(n)) }
	// The first budget holds two issuances and the digest creation fee of one Store Digest.
	twoAndDigest := lib.Uvna(debit.MulRaw(2).Add(nf.Digest))
	oneAndDigest := lib.Uvna(debit.Add(nf.Digest))
	issuanceType := []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE}
	balance := func(addr string) math.Int { return c.Balance(client, ctx, addr) }
	budget := func(id uint64) *vstypes.VsAccountBudget {
		if r := lib.VsService(client, ctx, id); r != nil {
			return r.Budget
		}
		return nil
	}
	remaining := func(id uint64) sdk.Coins {
		if b := budget(id); b != nil {
			return b.RemainingSpend
		}
		return nil
	}
	issue := func(signer cosmosaccount.Account, addr string, vsID uint64) (lib.Events, error) {
		return lib.Send(client, ctx, signer, &actypes.MsgRecordCredentialIssuance{Corporation: i.Policy, Signer: addr, ExchangeId: lib.ExchangeID(),
			SchemaId: e.SchemaID, IssuerVsId: vsID, CredentialDigest: lib.Digest(lib.Unique("vb"))})
	}
	newAccount := func(name string) (cosmosaccount.Account, string, error) {
		return lib.Account(client, ctx, lib.Unique(name))
	}
	registerEntry := func(m *vstypes.MsgRegisterVerifiableService) (uint64, time.Time, error) {
		m.Corporation, m.Signer, m.Vid = i.Policy, i.DelegateAddr, lib.GenerateUniqueDID(client, ctx)
		evs, err := i.Send(client, ctx, m)
		if err != nil {
			return 0, time.Time{}, err
		}
		reg := evs.First(vstypes.EventTypeRegisterVerifiableService)
		id, err := reg.ID(vstypes.AttributeKeyVsID)
		return id, lib.VsEventTime(reg, vstypes.AttributeKeyNow), err
	}
	update := func(m *vstypes.MsgUpdateVerifiableService) (lib.Events, error) {
		m.Corporation, m.Signer = i.Policy, i.DelegateAddr
		return i.Send(client, ctx, m)
	}

	// Periodic budget of two operations: spent, then refused within the cycle.
	period := time.Minute
	a, aAddr, err := newAccount("vb_a")
	if err != nil {
		return err
	}
	aID, t0, err := registerEntry(&vstypes.MsgRegisterVerifiableService{VsAccount: aAddr, VsAccountPeriod: &period, VsAccountSpendLimit: twoAndDigest,
		VsAccountMsgTypes: append(issuanceType, detypes.MsgType_MSG_TYPE_STORE_DIGEST)})
	if err != nil {
		return err
	}
	b := budget(aID)
	cycleEnd := t0.Add(period)
	c.Check("budget starts at the spend limit, its cycle ending now + period", b != nil && b.RemainingSpend.Equal(twoAndDigest) && b.Expiration != nil && b.Expiration.Equal(cycleEnd), b)
	payerBefore, rootBefore := balance(i.Policy), balance(e.Policy)
	_, err = issue(a, aAddr, aID)
	c.Check("VS account records an issuance within its budget", err == nil, err)
	c.Check("budget debited the consumed amount: the fee and the payer's deposit", remaining(aID).Equal(oneAndDigest), remaining(aID))
	c.Check("corporation debited the same amount, the root credited the fee net of its deposit",
		payerBefore.Sub(balance(i.Policy)).Equal(debit) && balance(e.Policy).Sub(rootBefore).Equal(fee.Sub(bound)),
		payerBefore.Sub(balance(i.Policy)), " ", balance(e.Policy).Sub(rootBefore))
	_, err = lib.Send(client, ctx, a, &ditypes.MsgStoreDigest{Corporation: i.Policy, Signer: aAddr, Digest: lib.Digest(lib.Unique("vb-store")), VsId: aID})
	c.Check("a message that debits only its creation fee consumes exactly that fee", err == nil && remaining(aID).Equal(times(1)), err, remaining(aID))
	_, err = issue(a, aAddr, aID)
	c.Check("second issuance spends the rest of the cycle's budget", err == nil && remaining(aID).IsZero(), err, remaining(aID))
	payerBefore = balance(i.Policy)
	_, err = issue(a, aAddr, aID)
	refusedAt, _ := lib.VsBlockTime(client, ctx, 0)
	c.Check("issuance beyond the remaining spend refused within the cycle", lib.ErrIs(err, detypes.ErrAuthzSpendLimitExceeded) && refusedAt.Before(cycleEnd), err, refusedAt)
	c.Check("refused issuance moved nothing", remaining(aID).IsZero() && balance(i.Policy).Equal(payerBefore), remaining(aID))

	// A budget without period is a total: spent once, never reset.
	bAcct, bAddr, err := newAccount("vb_b")
	if err != nil {
		return err
	}
	bID, _, err := registerEntry(&vstypes.MsgRegisterVerifiableService{VsAccount: bAddr, VsAccountMsgTypes: issuanceType, VsAccountSpendLimit: times(1)})
	if err != nil {
		return err
	}
	c.Check("a budget without period has no expiration", budget(bID) != nil && budget(bID).Expiration == nil, budget(bID))
	_, err = issue(bAcct, bAddr, bID)
	c.Check("total budget spent by one issuance", err == nil && remaining(bID).IsZero(), err, remaining(bID))
	_, err = issue(bAcct, bAddr, bID)
	c.Check("total budget exhausted", lib.ErrIs(err, detypes.ErrAuthzSpendLimitExceeded), err)

	// Update keeps the balance while the spend limit is unchanged, restarts it when it changes.
	hour, twoHours := time.Hour, 2*time.Hour
	cAcct, cAddr, err := newAccount("vb_c")
	if err != nil {
		return err
	}
	yAcct, yAddr, err := newAccount("vb_y")
	if err != nil {
		return err
	}
	cID, _, err := registerEntry(&vstypes.MsgRegisterVerifiableService{VsAccount: cAddr, VsAccountMsgTypes: issuanceType, VsAccountSpendLimit: times(3), VsAccountPeriod: &hour})
	if err != nil {
		return err
	}
	_, err = issue(cAcct, cAddr, cID)
	c.Check("issuance on a three-operation budget", err == nil && remaining(cID).Equal(times(2)), err, remaining(cID))
	evs, err := update(&vstypes.MsgUpdateVerifiableService{VsId: cID, VsAccount: cAddr, VsAccountMsgTypes: issuanceType, VsAccountSpendLimit: times(3), VsAccountPeriod: &twoHours})
	now := lib.VsEventTime(evs.First(vstypes.EventTypeUpdateVerifiableService), vstypes.AttributeKeyNow)
	c.Check("new period: cycle restarts at now + period, the balance is kept", err == nil && remaining(cID).Equal(times(2)) &&
		budget(cID).Expiration != nil && budget(cID).Expiration.Equal(now.Add(twoHours)), err, budget(cID))
	kept := budget(cID)
	_, err = update(&vstypes.MsgUpdateVerifiableService{VsId: cID, VsAccount: yAddr, VsAccountMsgTypes: issuanceType, VsAccountSpendLimit: times(3), VsAccountPeriod: &twoHours})
	c.Check("moving the configuration keeps the balance and the cycle", err == nil && kept != nil && remaining(cID).Equal(times(2)) &&
		budget(cID).Expiration.Equal(*kept.Expiration), err, budget(cID))
	_, err = issue(cAcct, cAddr, cID)
	c.Check("former VS account refused", lib.ErrIs(err, detypes.ErrVSAccountNotAuthorized), err)
	_, err = issue(yAcct, yAddr, cID)
	c.Check("new VS account spends the kept balance", err == nil && remaining(cID).Equal(times(1)), err, remaining(cID))
	_, err = update(&vstypes.MsgUpdateVerifiableService{VsId: cID, VsAccount: yAddr, VsAccountMsgTypes: issuanceType, VsAccountSpendLimit: times(5), VsAccountPeriod: &twoHours})
	c.Check("new spend limit restarts the balance", err == nil && remaining(cID).Equal(times(5)) && budget(cID).SpendLimit.Equal(times(5)), err, budget(cID))
	_, err = update(&vstypes.MsgUpdateVerifiableService{VsId: cID, VsAccount: yAddr, VsAccountMsgTypes: issuanceType, VsAccountSpendLimit: times(5)})
	c.Check("period removed: balance kept, no expiration", err == nil && remaining(cID).Equal(times(5)) && budget(cID).Expiration == nil, err, budget(cID))
	evs, err = update(&vstypes.MsgUpdateVerifiableService{VsId: cID, VsAccount: yAddr})
	c.Check("cleared configuration deletes the budget", err == nil && budget(cID) == nil &&
		evs.First(detypes.EventTypeRevokeVSAccountAuthorization)["budget_deleted"] == "true", err, evs)

	// AUTHZ-CHECK-4: corporation-paid fees only for entries with a contribution, within the periodic allowance.
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	w, wAddr, err := newAccount("vb_w")
	if err != nil {
		return err
	}
	store := func(vsID uint64) *ditypes.MsgStoreDigest {
		return &ditypes.MsgStoreDigest{Corporation: i.Policy, Signer: wAddr, Digest: lib.Digest(lib.Unique("vb-fee")), VsId: vsID}
	}
	capGas := lib.GasCap(gp, store(0))
	capFee := lib.RequiredFee(gp.NetworkGasPriceNative, capGas)
	granted := lib.TxFee{Gas: capGas, Fee: lib.Uvna(capFee), Granter: i.Policy}
	digestType := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	dID, _, err := registerEntry(&vstypes.MsgRegisterVerifiableService{VsAccount: wAddr, VsAccountMsgTypes: digestType, VsAccountFeeSpendLimit: lib.Uvna(capFee.MulRaw(2))})
	if err != nil {
		return err
	}
	eID, _, err := registerEntry(&vstypes.MsgRegisterVerifiableService{VsAccount: wAddr, VsAccountMsgTypes: digestType})
	if err != nil {
		return err
	}
	corpBefore, wBefore := balance(i.Policy), balance(wAddr)
	resp, err := lib.BroadcastWithFee(client, ctx, w, granted, store(eID))
	c.Check("corporation-paid fee refused for an entry without contribution (AUTHZ-CHECK-4)", err == nil && lib.CodeIs(resp, detypes.ErrVSAccountFeeGrantNotEnabled), lib.VsOutcome(resp, err))
	c.Check("the refused transaction's fee was still paid by the allowance", corpBefore.Sub(balance(i.Policy)).Equal(capFee) && balance(wAddr).Equal(wBefore),
		corpBefore.Sub(balance(i.Policy)), " ", balance(wAddr).Sub(wBefore))
	resp, err = lib.BroadcastWithFee(client, ctx, w, granted, store(dID))
	c.Check("corporation-paid fee for an entry with a contribution", err == nil && resp != nil && resp.Code == 0, lib.VsOutcome(resp, err))
	c.Check("corporation paid the required fee and the digest creation fee, the VS account nothing", corpBefore.Sub(balance(i.Policy)).Equal(capFee.MulRaw(2).Add(nf.Digest)) && balance(wAddr).Equal(wBefore),
		corpBefore.Sub(balance(i.Policy)))
	resp, err = lib.BroadcastWithFee(client, ctx, w, granted, store(dID))
	c.Check("fee beyond the period's allowance refused at admission", err == nil && lib.CodeIs(resp, feegrant.ErrFeeLimitExceeded), lib.VsOutcome(resp, err))
	_, err = lib.Send(client, ctx, w, store(dID))
	c.Check("the VS account can still pay its own fee, the corporation the digest creation fee", err == nil && corpBefore.Sub(balance(i.Policy)).Equal(capFee.MulRaw(2).Add(nf.Digest.MulRaw(2))), err)
	_, err = update(&vstypes.MsgUpdateVerifiableService{VsId: eID, VsAccount: wAddr, VsAccountMsgTypes: digestType, VsAccountFeeSpendLimit: lib.Uvna(capFee)})
	fa, _, errFa := lib.VsFeeAllowance(client, ctx, i.Policy, wAddr)
	c.Check("a new contribution re-grants the allowance with a fresh period budget (accepted slack)", err == nil && errFa == nil &&
		fa.PeriodSpendLimit.Equal(lib.Uvna(capFee.MulRaw(3))) && fa.PeriodCanSpend.Equal(lib.Uvna(capFee.MulRaw(3))), err, errFa, fa)

	// The cycle ends: the next operation finds the budget reset (AUTHZ-CHECK-3 step 5).
	if err := lib.WaitForBlockTime(client, ctx, cycleEnd); err != nil {
		return err
	}
	h, err := lib.VsLatestHeight(client, ctx)
	if err != nil {
		return err
	}
	at, err := lib.VsBlockTime(client, ctx, h)
	if err != nil {
		return err
	}
	// MOD-VS-QRY-1-3 returns the budget as the next operation would leave it: reset, ending one period after the query's block.
	r, err := vstypes.NewQueryClient(client.Context()).GetVerifiableService(lib.VsAtHeight(ctx, h), &vstypes.QueryGetVerifiableServiceRequest{Id: aID})
	if c.Check("after the cycle the query returns the budget", err == nil && r.Budget != nil, err, r) {
		c.Check("after the cycle the query returns it reset, ending one period after the block of the query",
			r.Budget.RemainingSpend.Equal(twoAndDigest) && r.Budget.Expiration != nil && r.Budget.Expiration.Equal(at.Add(period).Truncate(time.Second)),
			r.Budget, " at ", at)
	}
	evs, err = issue(a, aAddr, aID)
	now = lib.VsEventTime(evs.First(actypes.EventTypeCredentialIssuance), "now")
	b = budget(aID)
	c.Check("issuance in the new cycle", err == nil, err)
	c.Check("new cycle: balance reset then debited, expiration = now + period", b != nil && b.RemainingSpend.Equal(oneAndDigest) &&
		b.Expiration != nil && b.Expiration.Equal(now.Add(period)), b, " now ", now)
	_, err = issue(bAcct, bAddr, bID)
	c.Check("a total budget does not reset", lib.ErrIs(err, detypes.ErrAuthzSpendLimitExceeded), err)
	fmt.Printf("budget cycle %s, debit per issuance %s\n", period, debit)
	return c.Err()
}
