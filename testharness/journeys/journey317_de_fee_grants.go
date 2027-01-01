package journeys

import (
	"context"
	"fmt"
	"slices"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 317, Area: "de", Name: "Fee allowances of delegate authorizations: shape, payment, limits, periods, expiry, slot ownership", Run: RunDeFeeGrantsJourney})
}

// RunDeFeeGrantsJourney covers MOD-DE-MSG-1 and MOD-DE-MSG-2 as Grant and Revoke Delegate Authorization call them,
// and AUTHZ-CHECK-2 as the x/feegrant allowance realizes it: the allowance's shape, the corporation paying the
// required fee once, the message filter, the spend limit, the period, the expiration and the slot ownership.
func RunDeFeeGrantsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	co, err := lib.NewCorporation(client, ctx, "de317_c")
	if err != nil {
		return err
	}
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	price := gp.NetworkGasPriceNative
	nf, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
	storeTypes := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	store := func(signer string) sdk.Msg {
		return &ditypes.MsgStoreDigest{Corporation: co.Policy, Signer: signer, Digest: lib.Digest(lib.Unique("de317")), VsId: co.VsID}
	}
	accept := func(signer string) sdk.Msg {
		return &gftypes.MsgAcceptCorporationGovernanceFramework{Signer: signer, CorporationId: co.ID, Version: 1}
	}
	storeFee := lib.RequiredFee(price, lib.GasCap(gp, store(co.DelegateAddr)))
	acceptFee := lib.RequiredFee(price, lib.GasCap(gp, accept(co.DelegateAddr)))
	// granted sends msgs paid by the corporation and reports the draw.
	type draw struct {
		err             error
		fee, corp, self math.Int
		payer           string
	}
	granted := func(acc cosmosaccount.Account, addr string, msgs ...sdk.Msg) draw {
		c0, s0 := c.Balance(client, ctx, co.Policy), c.Balance(client, ctx, addr)
		resp, fee, err := lib.DeSendGranted(client, ctx, acc, co.Policy, msgs...)
		d := draw{err: lib.DeTxErr(resp, err), fee: fee}
		d.corp, d.self = c0.Sub(c.Balance(client, ctx, co.Policy)), s0.Sub(c.Balance(client, ctx, addr))
		for _, m := range msgs {
			if _, ok := m.(*ditypes.MsgStoreDigest); ok && d.err == nil {
				// the digest creation fee is the corporation's own, apart from the fee its allowance pays
				d.corp = d.corp.Sub(nf.Digest)
			}
		}
		if resp != nil {
			_, d.payer = lib.DeFeePaid(lib.TxEvents(resp))
		}
		return d
	}
	paidByCorporation := func(d draw) bool {
		return d.err == nil && d.payer == co.Policy && d.corp.Equal(d.fee) && d.self.IsZero()
	}
	chargedNobody := func(d draw) bool { return d.err != nil && d.corp.IsZero() && d.self.IsZero() }
	basic := func(addr string) (*feegrant.AllowedMsgAllowance, *feegrant.BasicAllowance, error) {
		a, err := lib.DeAllowance(client, ctx, co.Policy, addr)
		if err != nil {
			return nil, nil, err
		}
		allowed, ok := a.(*feegrant.AllowedMsgAllowance)
		if !ok {
			return nil, nil, fmt.Errorf("allowance %T", a)
		}
		inner, err := allowed.GetAllowance()
		if err != nil {
			return allowed, nil, err
		}
		b, _ := inner.(*feegrant.BasicAllowance)
		return allowed, b, nil
	}

	// A fee spend limit is realized as an AllowedMsgAllowance over msg_types and the CGF acceptance, wrapping a BasicAllowance.
	d, dAddr, err := lib.Account(client, ctx, "de317_d")
	if err != nil {
		return err
	}
	limit := acceptFee.Add(storeFee.MulRaw(2))
	expiration := lib.ChainNow(client, ctx).Add(time.Hour).Truncate(time.Second)
	evs, err := lib.DeGrant(client, ctx, co, &detypes.MsgGrantDelegateAuthorization{Grantee: dAddr, MsgTypes: storeTypes,
		FeegrantSpendLimit: lib.Uvna(limit), Expiration: &expiration})
	fg := evs.First(detypes.EventTypeGrantFeeAllowance)
	c.Check("grant with a fee spend limit emits grant_fee_allowance", err == nil && fg.Uint(detypes.AttributeKeyGrantorCorporationID) == co.ID &&
		fg[detypes.AttributeKeyGrantee] == dAddr && fg[detypes.AttributeKeyMsgTypes] == "MSG_TYPE_STORE_DIGEST,MSG_TYPE_ACCEPT_CORPORATION_GOVERNANCE_FRAMEWORK" &&
		fg[detypes.AttributeKeyExpiration] == expiration.Format(time.RFC3339) && fg[detypes.AttributeKeySpendLimit] == lib.Uvna(limit).String() &&
		fg[detypes.AttributeKeyPeriod] == "", err, fg)
	allowed, b, err := basic(dAddr)
	c.Check("allowance filters msg_types plus the CGF acceptance", err == nil && slices.Equal(allowed.AllowedMessages,
		[]string{"/verana.di.v1.MsgStoreDigest", "/verana.gf.v1.MsgAcceptCorporationGovernanceFramework"}), err, allowed)
	c.Check("inner BasicAllowance carries the spend limit and the expiration", b != nil && b.SpendLimit.Equal(lib.Uvna(limit)) &&
		b.Expiration != nil && b.Expiration.Equal(expiration), b)

	// The corporation pays the delegate's acceptance and its messages, exactly the required fee, once.
	r := granted(d, dAddr, accept(dAddr))
	c.Check("the corporation pays the delegate's CGF acceptance", paidByCorporation(r), r)
	r = granted(d, dAddr, store(dAddr))
	c.Check("the corporation pays the required fee of an authorized message, the delegate nothing", paidByCorporation(r), r)
	_, b, err = basic(dAddr)
	c.Check("the allowance's spend limit decreases by the fees drawn", err == nil && b != nil && b.SpendLimit.Equal(lib.Uvna(storeFee)), err, b)
	r = granted(d, dAddr, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: dAddr, Vid: lib.GenerateUniqueDID(client, ctx)})
	c.Check("a message outside the allowance refused at fee processing, charging nobody", chargedNobody(r) && lib.ErrHas(r.err, "does not allow to pay fees"), r)
	r = granted(d, dAddr, store(dAddr))
	c.Check("the last fee the limit covers is paid", paidByCorporation(r), r)
	_, err = lib.DeAllowance(client, ctx, co.Policy, dAddr)
	c.Check("x/feegrant removes the spent allowance", lib.DeNoAllowance(err), err)
	r = granted(d, dAddr, store(dAddr))
	c.Check("a draw on the spent allowance refused, charging nobody", chargedNobody(r), r)
	_, err = lib.DeGrant(client, ctx, co, &detypes.MsgGrantDelegateAuthorization{Grantee: dAddr, MsgTypes: storeTypes,
		FeegrantSpendLimit: lib.Uvna(limit), Expiration: &expiration})
	_, b, aerr := basic(dAddr)
	c.Check("a re-grant creates the allowance again", err == nil && aerr == nil && b != nil && b.SpendLimit.Equal(lib.Uvna(limit)), err, aerr)

	// The allowance ends with the expiration of the authorization.
	d2, d2Addr, err := lib.Account(client, ctx, "de317_d2")
	if err != nil {
		return err
	}
	t0, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	window := lib.DeSpan(client, ctx, 20*time.Second)
	soon := t0.Add(window).UTC().Truncate(time.Second)
	_, err = lib.DeGrant(client, ctx, co, &detypes.MsgGrantDelegateAuthorization{Grantee: d2Addr, MsgTypes: storeTypes,
		FeegrantSpendLimit: lib.Uvna(limit), Expiration: &soon})
	c.Check("grant a fee allowance expiring shortly", err == nil, err)
	r = granted(d2, d2Addr, accept(d2Addr))
	c.Check("the corporation pays before the expiration", paidByCorporation(r), r)
	if err := lib.WaitForBlockTime(client, ctx, soon.Add(time.Second)); err != nil {
		return err
	}
	r = granted(d2, d2Addr, store(d2Addr))
	c.Check("a draw after the expiration refused, charging nobody", chargedNobody(r), r)

	// A fee period makes it a PeriodicAllowance that resets itself at period_reset, with no absolute expiration.
	d3, d3Addr, err := lib.Account(client, ctx, "de317_d3")
	if err != nil {
		return err
	}
	period := window
	t0, err = lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	reset := t0.Add(period).UTC().Truncate(time.Second)
	evs, err = lib.DeGrant(client, ctx, co, &detypes.MsgGrantDelegateAuthorization{Grantee: d3Addr, MsgTypes: storeTypes,
		AuthzSpendLimit: lib.Uvna(nf.Digest.MulRaw(10).AddRaw(1)), AuthzSpendLimitPeriod: &period, FeegrantSpendLimit: lib.Uvna(storeFee), FeegrantSpendLimitPeriod: &period, Expiration: &reset})
	c.Check("grant a fee allowance of one store per period", err == nil && evs.First(detypes.EventTypeGrantFeeAllowance)[detypes.AttributeKeyPeriod] == fmt.Sprint(int64(period.Seconds())), err,
		evs.First(detypes.EventTypeGrantFeeAllowance))
	a, err := lib.DeAllowance(client, ctx, co.Policy, d3Addr)
	var periodic *feegrant.PeriodicAllowance
	if allowed, ok := a.(*feegrant.AllowedMsgAllowance); ok {
		inner, _ := allowed.GetAllowance()
		periodic, _ = inner.(*feegrant.PeriodicAllowance)
	}
	c.Check("inner PeriodicAllowance: period, per-period limit, first reset at the expiration, no absolute end", err == nil && periodic != nil &&
		periodic.Period == period && periodic.PeriodSpendLimit.Equal(lib.Uvna(storeFee)) && periodic.PeriodCanSpend.Equal(lib.Uvna(storeFee)) &&
		periodic.PeriodReset.Equal(reset) && periodic.Basic.Expiration == nil && periodic.Basic.SpendLimit.IsZero(), err, a)
	if err := lib.AcceptCorporationGovernanceFramework(client, ctx, co.ID, d3Addr); err != nil {
		return err
	}
	r = granted(d3, d3Addr, store(d3Addr))
	c.Check("the corporation pays within the period", paidByCorporation(r), r)
	r = granted(d3, d3Addr, store(d3Addr))
	c.Check("a second draw in the period refused, charging nobody", chargedNobody(r), r)
	if err := lib.WaitForBlockTime(client, ctx, reset.Add(2*time.Second)); err != nil {
		return err
	}
	r = granted(d3, d3Addr, store(d3Addr))
	c.Check("the allowance pays again after its period reset", paidByCorporation(r), r)

	// The module never overwrites an allowance it did not create, and its revocation leaves it in place.
	_, wAddr, err := lib.Account(client, ctx, "de317_w")
	if err != nil {
		return err
	}
	plain := func(grantee string) error {
		m, err := feegrant.NewMsgGrantAllowance(&feegrant.BasicAllowance{SpendLimit: lib.Uvna(math.NewInt(1_000_000))}, sdk.MustAccAddressFromBech32(co.Policy),
			sdk.MustAccAddressFromBech32(grantee))
		if err != nil {
			return err
		}
		_, err = co.Propose(client, ctx, m)
		return err
	}
	isPlain := func(addr string) bool {
		a, err := lib.DeAllowance(client, ctx, co.Policy, addr)
		b, ok := a.(*feegrant.BasicAllowance)
		return err == nil && ok && b.SpendLimit.Equal(lib.Uvna(math.NewInt(1_000_000)))
	}
	c.Check("the corporation grants a plain allowance through its proposal", plain(wAddr) == nil && isPlain(wAddr))
	_, err = lib.DeGrant(client, ctx, co, &detypes.MsgGrantDelegateAuthorization{Grantee: wAddr, MsgTypes: storeTypes, FeegrantSpendLimit: lib.Uvna(limit)})
	c.Check("a fee spend limit refused over an allowance the module did not create", lib.ErrIs(err, detypes.ErrFeeAllowanceNotOwned), err)
	evs, err = lib.DeGrant(client, ctx, co, &detypes.MsgGrantDelegateAuthorization{Grantee: wAddr, MsgTypes: storeTypes})
	c.Check("a grant without fee spend limit leaves it untouched", err == nil && len(evs.Of(detypes.EventTypeRevokeFeeAllowance)) == 0 && isPlain(wAddr), err)
	if err := lib.AcceptCorporationGovernanceFramework(client, ctx, co.ID, wAddr); err != nil {
		return err
	}
	_, err = co.Propose(client, ctx, &detypes.MsgRevokeDelegateAuthorization{Corporation: co.Policy, Signer: co.Policy, Grantee: wAddr})
	c.Check("revoking the authorization leaves it untouched", err == nil && isPlain(wAddr), err)

	// An entry ended by expiry does not own a live allowance found later in the slot.
	v, vAddr, err := lib.Account(client, ctx, "de317_v")
	if err != nil {
		return err
	}
	t0, err = lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	soon = t0.Add(window).UTC().Truncate(time.Second)
	_, err = lib.DeGrant(client, ctx, co, &detypes.MsgGrantDelegateAuthorization{Grantee: vAddr, MsgTypes: storeTypes,
		FeegrantSpendLimit: lib.Uvna(limit), Expiration: &soon})
	c.Check("grant an allowance expiring shortly", err == nil, err)
	if err := lib.WaitForBlockTime(client, ctx, soon.Add(2*time.Second)); err != nil {
		return err
	}
	r = granted(v, vAddr, accept(vAddr))
	c.Check("the expired allowance pays nothing", chargedNobody(r), r)
	_, err = lib.DeAllowance(client, ctx, co.Policy, vAddr)
	c.Check("x/feegrant removed the expired allowance", lib.DeNoAllowance(err), err)
	c.Check("the corporation grants a plain allowance in the slot", plain(vAddr) == nil && isPlain(vAddr))
	_, err = lib.DeGrant(client, ctx, co, &detypes.MsgGrantDelegateAuthorization{Grantee: vAddr, MsgTypes: storeTypes, FeegrantSpendLimit: lib.Uvna(limit)})
	c.Check("a fee spend limit refused over it, the module's entry having ended by expiry", lib.ErrIs(err, detypes.ErrFeeAllowanceNotOwned), err)
	evs, err = co.Propose(client, ctx, &detypes.MsgRevokeDelegateAuthorization{Corporation: co.Policy, Signer: co.Policy, Grantee: vAddr})
	c.Check("revoking deletes the ended entry and leaves the plain allowance", err == nil && len(evs.Of(detypes.EventTypeRevokeFeeAllowance)) == 1 && isPlain(vAddr), err)

	// AUTHZ-CHECK-2 step 1: the fee grant must be the one of the corporation the message acts for.
	b2, err := lib.NewCorporation(client, ctx, "de317_b", detypes.MsgType_MSG_TYPE_STORE_DIGEST)
	if err != nil {
		return err
	}
	if _, err := lib.DeGrant(client, ctx, co, &detypes.MsgGrantDelegateAuthorization{Grantee: b2.DelegateAddr, MsgTypes: storeTypes,
		FeegrantSpendLimit: lib.Uvna(limit)}); err != nil {
		return err
	}
	if err := lib.AcceptCorporationGovernanceFramework(client, ctx, co.ID, b2.DelegateAddr); err != nil {
		return err
	}
	c0 := c.Balance(client, ctx, co.Policy)
	resp, _, err := lib.DeSendGranted(client, ctx, b2.Delegate, co.Policy, &ditypes.MsgStoreDigest{Corporation: b2.Policy, Signer: b2.DelegateAddr,
		Digest: lib.Digest(lib.Unique("de317-b")), VsId: b2.VsID})
	err = lib.DeTxErr(resp, err)
	drawn := c0.Sub(c.Balance(client, ctx, co.Policy))
	c.Check("a corporation's fee grant does not pay for a message of another corporation", lib.ErrIs(err, detypes.ErrFeeMsgNotForCorporation) && drawn.IsZero(), err, drawn)
	return c.Err()
}
