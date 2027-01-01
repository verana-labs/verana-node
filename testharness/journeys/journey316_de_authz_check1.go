package journeys

import (
	"context"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 316, Area: "de", Name: "AUTHZ-CHECK-1: expiration, spend limit cycles, spend per denom, CGF acceptance", Run: RunDeAuthzCheck1Journey, Needs: []string{"council"}})
}

// RunDeAuthzCheck1Journey covers AUTHZ-CHECK-1 steps 2 to 4: the absolute expiration of an authorization, the
// cycle of a spend limit with a period, the consumed amount per denom, and GF-CHECK-2 within an activation grace.
func RunDeAuthzCheck1Journey(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	co, err := lib.NewCorporation(client, ctx, "de316_c", detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT,
		detypes.MsgType_MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION)
	if err != nil {
		return err
	}
	deposit, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return err
	}
	types := []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_UPDATE_CORPORATION}
	register := func(acc cosmosaccount.Account, addr string) (lib.Events, error) {
		return lib.Send(client, ctx, acc, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: addr, Vid: lib.GenerateUniqueDID(client, ctx)})
	}
	// act is a message that debits nothing: Update Corporation naming the entry the corporation already has.
	act := func(acc cosmosaccount.Account, addr string) error {
		_, err := lib.Send(client, ctx, acc, &cotypes.MsgUpdateCorporation{Corporation: co.Policy, Signer: addr, VsId: co.VsID})
		return err
	}
	regrant := func(addr string, m *detypes.MsgGrantDelegateAuthorization) error {
		m.Grantee = addr
		if m.MsgTypes == nil {
			m.MsgTypes = types
		}
		_, err := lib.DeGrant(client, ctx, co, m)
		return err
	}
	authz := func(addr string) *detypes.DelegateAuthorization {
		a, err := lib.DeAuthorization(client, ctx, co.ID, addr)
		if err != nil {
			c.Check("query the authorization", false, err)
			return &detypes.DelegateAuthorization{}
		}
		return a
	}

	// Step 2 without a period: the expiration is the end of the authorization.
	d1, d1Addr, err := lib.DeNewDelegate(client, ctx, co, "de316_d1", types...)
	if err != nil {
		return err
	}
	t0, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	window := lib.DeSpan(client, ctx, 20*time.Second)
	end := t0.Add(window).UTC().Truncate(time.Second)
	c.Check("grant with an expiration ahead", regrant(d1Addr, &detypes.MsgGrantDelegateAuthorization{Expiration: &end}) == nil)
	c.Check("delegate acts before the expiration", act(d1, d1Addr) == nil)
	if err := lib.WaitForBlockTime(client, ctx, end.Add(time.Second)); err != nil {
		return err
	}
	err = act(d1, d1Addr)
	c.Check("delegate refused once the expiration is reached", lib.ErrIs(err, detypes.ErrAuthzExpired), err)
	a := authz(d1Addr)
	c.Check("the expired authorization stays until revoked", a.Expiration != nil && a.Expiration.Equal(end), a)

	// Step 2 with a period: the cycle resets at its first use after the boundary, to now + period.
	d2, d2Addr, err := lib.DeNewDelegate(client, ctx, co, "de316_d2", types...)
	if err != nil {
		return err
	}
	period := window
	t0, err = lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	cycleEnd := t0.Add(period).UTC().Truncate(time.Second)
	c.Check("grant a spend limit of one deposit per cycle", regrant(d2Addr, &detypes.MsgGrantDelegateAuthorization{
		AuthzSpendLimit: lib.Uvna(deposit), AuthzSpendLimitPeriod: &period, Expiration: &cycleEnd}) == nil)
	_, err = register(d2, d2Addr)
	a = authz(d2Addr)
	c.Check("first deposit consumes the cycle", err == nil && a.RemainingSpend.IsZero() && a.SpendLimit.Equal(lib.Uvna(deposit)), err, a)
	_, err = register(d2, d2Addr)
	c.Check("a second deposit in the cycle refused", lib.ErrIs(err, detypes.ErrAuthzSpendLimitExceeded), err)
	c.Check("a message that consumes nothing passes with no remaining spend", act(d2, d2Addr) == nil)
	if err := lib.WaitForBlockTime(client, ctx, cycleEnd.Add(5*time.Second)); err != nil {
		return err
	}
	a = authz(d2Addr)
	c.Check("past the boundary a read shows the cycle the next use would open: the full limit, a later end", a.Expiration != nil && a.Expiration.After(cycleEnd) &&
		a.RemainingSpend.Equal(a.SpendLimit), a)
	evs, err := register(d2, d2Addr)
	now, perr := time.Parse(time.RFC3339, evs.First(vstypes.EventTypeRegisterVerifiableService)["now"])
	a = authz(d2Addr)
	c.Check("first use after the boundary resets remaining_spend and consumes it", err == nil && a.RemainingSpend.IsZero(), err, a)
	c.Check("the new cycle ends at now + period, not at the former end + period", perr == nil && a.Expiration != nil &&
		a.Expiration.Truncate(time.Second).Equal(now.Add(period)) && a.Expiration.After(cycleEnd.Add(period)), perr, a.Expiration, " now ", now)

	// Step 3: the consumed amount is covered per denom; a denom the limit does not list is not covered.
	d3, d3Addr, err := lib.DeNewDelegate(client, ctx, co, "de316_d3", types...)
	if err != nil {
		return err
	}
	usdc := sdk.NewCoins(sdk.NewInt64Coin("uusdc", 1_000_000_000))
	c.Check("grant a spend limit in another denom only", regrant(d3Addr, &detypes.MsgGrantDelegateAuthorization{AuthzSpendLimit: usdc}) == nil)
	_, err = register(d3, d3Addr)
	c.Check("a uvna deposit refused under a limit without uvna", lib.ErrIs(err, detypes.ErrAuthzSpendLimitExceeded), err)
	both := usdc.Add(sdk.NewCoin("uvna", deposit.AddRaw(1)))
	c.Check("grant a limit in both denoms", regrant(d3Addr, &detypes.MsgGrantDelegateAuthorization{AuthzSpendLimit: both}) == nil)
	_, err = register(d3, d3Addr)
	a = authz(d3Addr)
	c.Check("the deposit debits the uvna remaining spend only", err == nil && a.RemainingSpend.AmountOf("uvna").Equal(math.OneInt()) &&
		a.RemainingSpend.AmountOf("uusdc").Equal(usdc.AmountOf("uusdc")), err, a)

	// Step 4, GF-CHECK-2: within the grace of a new version, a former acceptance holds, no acceptance does not.
	d4, d4Addr, err := lib.Account(client, ctx, "de316_d4")
	if err != nil {
		return err
	}
	c.Check("grant a delegate that has not accepted the framework", regrant(d4Addr, &detypes.MsgGrantDelegateAuthorization{}) == nil)
	err = act(d4, d4Addr)
	c.Check("delegate refused before its acceptance", lib.ErrIs(err, gftypes.ErrGFNotAccepted, "must accept version 1"), err)
	gfp, err := gftypes.NewQueryClient(client.Context()).Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	if _, err := co.Send(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: co.Policy, Signer: co.DelegateAddr, DocLanguage: "en",
		DocUrl: lib.FixtureDocURL + "?cgf=2", DocDigestSri: lib.FixtureDocSRI, Version: 2}); err != nil {
		return err
	}
	_, err = co.Send(client, ctx, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: co.Policy, Signer: co.DelegateAddr,
		AcceptanceGrace: gfp.Params.GfAcceptanceGraceMin})
	corp, qerr := lib.QueryCorporation(client, ctx, co.ID)
	c.Check("corporation activates version 2 of its framework with a grace", err == nil && qerr == nil && corp.Corporation.ActiveVersion == 2 &&
		corp.Corporation.AcceptanceDeadline != nil, err, qerr)
	c.Check("a delegate that accepted version 1 acts within the grace", act(d2, d2Addr) == nil && authz(d2Addr).AcceptedCgfVersion == 1)
	err = act(d4, d4Addr)
	c.Check("a delegate that never accepted is refused within the grace", lib.ErrIs(err, gftypes.ErrGFNotAccepted, "must accept version 2"), err)
	_, err = lib.Send(client, ctx, d4, &gftypes.MsgAcceptCorporationGovernanceFramework{Signer: d4Addr, CorporationId: co.ID, Version: 1})
	c.Check("accepting the former version refused", lib.ErrHas(err, "version must be 2"), err)
	_, err = lib.Send(client, ctx, d4, &gftypes.MsgAcceptCorporationGovernanceFramework{Signer: d4Addr, CorporationId: co.ID, Version: 2})
	c.Check("delegate accepts version 2 and acts", err == nil && authz(d4Addr).AcceptedCgfVersion == 2 && act(d4, d4Addr) == nil, err)
	c.Check("a re-grant within the grace keeps the former acceptance", regrant(d2Addr, &detypes.MsgGrantDelegateAuthorization{}) == nil &&
		authz(d2Addr).AcceptedCgfVersion == 1 && act(d2, d2Addr) == nil)
	_, err = co.Propose(client, ctx, &ditypes.MsgStoreDigest{Corporation: co.Policy, Signer: co.Policy, Digest: lib.Digest(lib.Unique("de316-group")), VsId: co.VsID})
	c.Check("the corporation's own proposal needs no acceptance", err == nil, err)
	return c.Err()
}
