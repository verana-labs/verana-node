package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 43, Area: "gf", Name: "Delegate acceptance of the corporation framework: Accept Corporation Governance Framework and GF-CHECK-2", Run: RunGfDelegateAcceptanceJourney})
}

// gfAuthorization returns the delegate authorization of delegate by corporation co.
func gfAuthorization(client cosmosclient.Client, ctx context.Context, co uint64, delegate string) (*detypes.DelegateAuthorization, error) {
	r, err := detypes.NewQueryClient(client.Context()).GetDelegateAuthorization(ctx, &detypes.QueryGetDelegateAuthorizationRequest{CorporationId: co, Delegate: delegate})
	if err != nil {
		return nil, err
	}
	return &r.DelegateAuthorization, nil
}

// gfRegister has account register a service for corporation co.
func gfRegister(client cosmosclient.Client, ctx context.Context, co *lib.Corporation, account cosmosaccount.Account, addr string) error {
	_, err := lib.Send(client, ctx, account, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: addr, Vid: lib.GenerateUniqueDID(client, ctx)})
	return err
}

// gfDelegateRefused is the GF-CHECK-2 refusal of delegate of corporation co until it accepts version.
func gfDelegateRefused(err error, delegate string, co uint64, version uint32) bool {
	return lib.ErrIs(err, gftypes.ErrGFNotAccepted, fmt.Sprintf("delegate %s must accept version %d of the governance framework of corporation %d", delegate, version, co))
}

// RunGfDelegateAcceptanceJourney covers Accept Corporation Governance Framework: its refusals, the accepted version on
// the authorization, the fee allowance that pays it, an expired authorization; and GF-CHECK-2: a new delegate refused
// before it accepts, grace or not, a former acceptance within the grace of a new version, a re-grant keeping it.
func RunGfDelegateAcceptanceJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	registerType := detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE
	x, err := lib.NewCorporation(client, ctx, "gf43_x", append(gfMsgTypes, registerType)...)
	if err != nil {
		return err
	}
	params, err := lib.GfParams(client, ctx)
	if err != nil {
		return err
	}
	co, err := lib.QueryCorporation(client, ctx, x.ID)
	if err != nil {
		return err
	}
	a := co.Corporation.ActiveVersion
	acceptBy := func(account cosmosaccount.Account, addr string, corp uint64, version uint32) (lib.Events, time.Time, error) {
		return lib.GfSend(client, ctx, account, &gftypes.MsgAcceptCorporationGovernanceFramework{Signer: addr, CorporationId: corp, Version: version})
	}
	grant := func(grantee string, msg *detypes.MsgGrantDelegateAuthorization) error {
		msg.Corporation, msg.Signer, msg.Grantee = x.Policy, x.Policy, grantee
		if len(msg.MsgTypes) == 0 {
			msg.MsgTypes = []detypes.MsgType{registerType}
		}
		_, err := x.Propose(client, ctx, msg)
		return err
	}
	newAccount := func(name string) (cosmosaccount.Account, string, error) {
		return lib.Account(client, ctx, lib.Unique(name))
	}

	// [MOD-GF-MSG-4-2-1] basic checks
	_, _, err = acceptBy(x.Delegate, x.DelegateAddr, 0, a)
	c.Check("a missing corporation_id refused", lib.ErrIs(err, gftypes.ErrInvalidSubject, "corporation_id is required"), err)
	_, _, err = acceptBy(x.Delegate, x.DelegateAddr, x.ID, 0)
	c.Check("version 0 refused", lib.ErrIs(err, gftypes.ErrInvalidVersion, "version must be >= 1"), err)
	_, _, err = acceptBy(x.Delegate, x.DelegateAddr, 1<<40, a)
	c.Check("an unknown corporation refused", lib.ErrIs(err, gftypes.ErrSubjectNotFound, fmt.Sprintf("corporation %d", uint64(1)<<40)), err)
	stranger, strangerAddr, err := newAccount("gf43_stranger")
	if err != nil {
		return err
	}
	_, _, err = acceptBy(stranger, strangerAddr, x.ID, a)
	c.Check("an account the corporation never authorized refused", lib.ErrIs(err, detypes.ErrAuthzNotFound, fmt.Sprintf("corporation %d, delegate %s", x.ID, strangerAddr)), err)
	_, _, err = acceptBy(x.Delegate, x.DelegateAddr, x.ID, a+1)
	c.Check("a version other than the active one refused", lib.ErrIs(err, gftypes.ErrInvalidVersion, fmt.Sprintf("version must be %d, the active version of corporation %d", a, x.ID)), err)
	auth, err := gfAuthorization(client, ctx, x.ID, x.DelegateAddr)
	c.Check("the fixture's delegate accepted the active version", err == nil && auth.AcceptedCgfVersion == a, err, auth)
	evs, at, err := acceptBy(x.Delegate, x.DelegateAddr, x.ID, a)
	ev := evs.First(gftypes.EventTypeAcceptCorporationGovernanceFramework)
	c.Check("delegate accepts the active version again", err == nil, err)
	c.Check("event carries the corporation, the delegate, the version and the time", ev.Uint("corporation_id") == x.ID && ev[gftypes.AttributeKeySigner] == x.DelegateAddr &&
		ev.Uint(gftypes.AttributeKeyVersion) == uint64(a) && ev["now"] == gfStamp(at) && ev["msg"] == "", ev)

	// GF-CHECK-2: a new delegate accepts before its first use; a fee allowance from the corporation pays the acceptance.
	d2, d2Addr, err := newAccount("gf43_d2")
	if err != nil {
		return err
	}
	expiration := lib.ChainNow(client, ctx).Add(24 * time.Hour)
	c.Check("grant a delegate with a fee spend limit", grant(d2Addr, &detypes.MsgGrantDelegateAuthorization{FeegrantSpendLimit: lib.Uvna(math.NewInt(5_000_000)), Expiration: &expiration}) == nil)
	auth, err = gfAuthorization(client, ctx, x.ID, d2Addr)
	c.Check("a new authorization has no accepted version", err == nil && auth.AcceptedCgfVersion == 0, err, auth)
	c.Check("the new delegate refused before it accepts", gfDelegateRefused(gfRegister(client, ctx, x, d2, d2Addr), d2Addr, x.ID, a))
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	msg := &gftypes.MsgAcceptCorporationGovernanceFramework{Signer: d2Addr, CorporationId: x.ID, Version: a}
	gas := lib.GasCap(gp, msg)
	fee := lib.RequiredFee(gp.NetworkGasPriceNative, gas)
	resp, err := lib.BroadcastWithFee(client, ctx, d2, lib.TxFee{Gas: gas, Fee: lib.Uvna(fee), Granter: x.Policy}, msg)
	c.Check("the delegate accepts with the corporation as fee granter", err == nil && resp != nil && resp.Code == 0 && gas > 0, err, resp)
	if resp != nil && resp.Code == 0 {
		h := resp.Height
		c.Check("the corporation paid the fee", c.Balance(client, ctx, x.Policy, h-1).Sub(c.Balance(client, ctx, x.Policy, h)).Equal(fee), fee)
		c.Check("the delegate paid nothing", c.Balance(client, ctx, d2Addr, h-1).Equal(c.Balance(client, ctx, d2Addr, h)))
	}
	auth, _ = gfAuthorization(client, ctx, x.ID, d2Addr)
	c.Check("authorization records the accepted version", auth != nil && auth.AcceptedCgfVersion == a, auth)
	c.Check("the delegate acts once it accepted", gfRegister(client, ctx, x, d2, d2Addr) == nil)

	// A new version: delegates that accepted a former one act within its grace, a new delegate does not.
	next := a + 1
	if _, _, err := gfAddDoc(client, ctx, x, 0, "en", fmt.Sprintf("%s?gf43=%d", lib.FixtureDocURL, next), lib.FixtureDocSRI, next); err != nil {
		return err
	}
	_, _, err = gfIncrease(client, ctx, x, 0, params.Params.GfAcceptanceGraceMin)
	c.Check("corporation activates a new version with a grace", err == nil, err)
	c.Check("a delegate that accepted the former version acts within the grace", gfRegister(client, ctx, x, x.Delegate, x.DelegateAddr) == nil)
	d3, d3Addr, err := newAccount("gf43_d3")
	if err != nil {
		return err
	}
	c.Check("grant a delegate during the grace", grant(d3Addr, &detypes.MsgGrantDelegateAuthorization{}) == nil)
	c.Check("a delegate that never accepted is refused within the grace", gfDelegateRefused(gfRegister(client, ctx, x, d3, d3Addr), d3Addr, x.ID, next))
	_, _, err = acceptBy(d3, d3Addr, x.ID, a)
	c.Check("the former version can no longer be accepted", lib.ErrIs(err, gftypes.ErrInvalidVersion, fmt.Sprintf("version must be %d", next)), err)
	_, _, err = acceptBy(d3, d3Addr, x.ID, next)
	c.Check("the new delegate accepts the version in force and acts", err == nil && gfRegister(client, ctx, x, d3, d3Addr) == nil, err)
	auth, _ = gfAuthorization(client, ctx, x.ID, x.DelegateAddr)
	c.Check("the former acceptance is kept until the delegate accepts again", auth != nil && auth.AcceptedCgfVersion == a, auth)

	// The acceptance is the delegate's own act, never delegated.
	err = grant(d3Addr, &detypes.MsgGrantDelegateAuthorization{MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_ACCEPT_CORPORATION_GOVERNANCE_FRAMEWORK}})
	c.Check("Accept Corporation Governance Framework cannot be granted to a delegate", lib.ErrIs(err, detypes.ErrInvalidMsgType), err)

	// A re-grant keeps the accepted version.
	c.Check("re-grant the delegate other message types", grant(x.DelegateAddr, &detypes.MsgGrantDelegateAuthorization{MsgTypes: append(gfMsgTypes, registerType)}) == nil)
	auth, _ = gfAuthorization(client, ctx, x.ID, x.DelegateAddr)
	c.Check("the re-grant keeps the accepted version", auth != nil && auth.AcceptedCgfVersion == a && len(auth.MsgTypes) == 3, auth)

	// The expiration of the authorization is not checked by the acceptance.
	d4, d4Addr, err := newAccount("gf43_d4")
	if err != nil {
		return err
	}
	soon := lib.BlockTimeIn(client, ctx, 20*time.Second)
	c.Check("grant a delegate expiring in 20s", grant(d4Addr, &detypes.MsgGrantDelegateAuthorization{Expiration: &soon}) == nil)
	if err := lib.WaitForBlockTime(client, ctx, soon.Add(time.Second)); err != nil {
		return err
	}
	c.Check("the expired authorization is refused", lib.ErrIs(gfRegister(client, ctx, x, d4, d4Addr), detypes.ErrAuthzExpired))
	_, _, err = acceptBy(d4, d4Addr, x.ID, next)
	auth, _ = gfAuthorization(client, ctx, x.ID, d4Addr)
	c.Check("the delegate of an expired authorization still accepts", err == nil && auth != nil && auth.AcceptedCgfVersion == next, err, auth)

	return c.Err()
}
