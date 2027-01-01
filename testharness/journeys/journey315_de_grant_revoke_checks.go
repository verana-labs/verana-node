package journeys

import (
	"context"
	"strings"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 315, Area: "de", Name: "Grant and Revoke Delegate Authorization: basic checks, execution, events and queries", Run: RunDeGrantRevokeChecksJourney, Needs: []string{"council"}})
}

// RunDeGrantRevokeChecksJourney covers MOD-DE-MSG-3 and MOD-DE-MSG-4 on the group-proposal and the delegate
// paths: every basic check, the execution and its events, and MOD-DE-QRY-1 and MOD-DE-QRY-3.
func RunDeGrantRevokeChecksJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	deQ := detypes.NewQueryClient(client.Context())
	co, err := lib.NewCorporation(client, ctx, "de315_c")
	if err != nil {
		return err
	}
	other, err := lib.NewCorporation(client, ctx, "de315_o")
	if err != nil {
		return err
	}
	gd, gdAddr, err := lib.DeNewDelegate(client, ctx, co, "de315_gd", detypes.MsgType_MSG_TYPE_GRANT_DELEGATE_AUTHORIZATION, detypes.MsgType_MSG_TYPE_REVOKE_DELEGATE_AUTHORIZATION)
	if err != nil {
		return err
	}
	pd, pdAddr, err := lib.DeNewDelegate(client, ctx, co, "de315_pd", detypes.MsgType_MSG_TYPE_STORE_DIGEST)
	if err != nil {
		return err
	}
	a1, a1Addr, err := lib.Account(client, ctx, "de315_a1")
	if err != nil {
		return err
	}
	_, a2Addr, err := lib.Account(client, ctx, "de315_a2")
	if err != nil {
		return err
	}
	registerVS := []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE}
	grant := func(signer string, m *detypes.MsgGrantDelegateAuthorization) (lib.Events, error) {
		m.Corporation, m.Signer = co.Policy, signer
		if signer == co.Policy {
			return co.Propose(client, ctx, m)
		}
		return lib.Send(client, ctx, gd, m)
	}
	byDelegate := func(m *detypes.MsgGrantDelegateAuthorization) error {
		_, err := grant(gdAddr, m)
		return err
	}

	// Group path: the corporation grants alone; the event carries the message.
	expiration := lib.ChainNow(client, ctx).Add(24 * time.Hour).Truncate(time.Second)
	limit := lib.Uvna(math.NewInt(50_000_000))
	evs, err := grant(co.Policy, &detypes.MsgGrantDelegateAuthorization{Grantee: a1Addr, MsgTypes: registerVS, Expiration: &expiration, AuthzSpendLimit: limit})
	ev := evs.First(detypes.EventTypeGrantDelegateAuthorization)
	c.Check("corporation grants through its proposal", err == nil && ev["module"] == detypes.ModuleName && ev.Uint("corporation_id") == co.ID &&
		ev[detypes.AttributeKeyDelegate] == a1Addr && strings.Contains(ev["msg"], a1Addr), err, ev)
	a, err := lib.DeAuthorization(client, ctx, co.ID, a1Addr)
	c.Check("authorization created with its fields and no accepted version", err == nil && a.CorporationId == co.ID && a.Delegate == a1Addr &&
		len(a.MsgTypes) == 1 && a.MsgTypes[0] == registerVS[0] && a.Expiration != nil && a.Expiration.Equal(expiration) && a.SpendLimit.Equal(limit) &&
		a.RemainingSpend.Equal(limit) && a.Period == nil && a.AcceptedCgfVersion == 0, err, a)

	// MOD-DE-MSG-3-2 basic checks, on the delegate path.
	invalidTypes := map[string][]detypes.MsgType{
		"an empty msg_types":                           nil,
		"an unspecified message type":                  {detypes.MsgType_MSG_TYPE_UNSPECIFIED},
		"RecordCredentialIssuance":                     {detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE},
		"RecordCredentialPresentation":                 {detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION},
		"AcceptCorporationGovernanceFramework":         {detypes.MsgType_MSG_TYPE_ACCEPT_CORPORATION_GOVERNANCE_FRAMEWORK},
		"an undefined message type":                    {detypes.MsgType(99)},
		"a delegable type listed with a forbidden one": {detypes.MsgType_MSG_TYPE_STORE_DIGEST, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE},
	}
	for name, mts := range invalidTypes {
		err := byDelegate(&detypes.MsgGrantDelegateAuthorization{Grantee: a2Addr, MsgTypes: mts})
		c.Check(name+" refused", lib.ErrIs(err, detypes.ErrInvalidMsgType), err)
	}
	past := lib.ChainNow(client, ctx).Add(-time.Hour)
	zero := sdk.Coins{sdk.Coin{Denom: "uvna", Amount: math.ZeroInt()}}
	negative := -time.Minute
	hour := time.Hour
	invalid := []struct {
		name string
		msg  *detypes.MsgGrantDelegateAuthorization
		want func(error) bool
	}{
		{"an expiration in the past", &detypes.MsgGrantDelegateAuthorization{Expiration: &past},
			func(err error) bool { return lib.ErrIs(err, detypes.ErrExpirationInPast) }},
		{"an invalid authz_spend_limit", &detypes.MsgGrantDelegateAuthorization{AuthzSpendLimit: zero},
			func(err error) bool { return lib.ErrIs(err, detypes.ErrInvalidSpendLimit, "authz_spend_limit") }},
		{"an invalid feegrant_spend_limit", &detypes.MsgGrantDelegateAuthorization{FeegrantSpendLimit: zero},
			func(err error) bool { return lib.ErrIs(err, detypes.ErrInvalidSpendLimit, "feegrant_spend_limit") }},
		{"a negative authz_spend_limit_period", &detypes.MsgGrantDelegateAuthorization{AuthzSpendLimit: limit, AuthzSpendLimitPeriod: &negative, Expiration: &expiration},
			func(err error) bool {
				return lib.ErrHas(err, "authz_spend_limit_period must be a positive whole number of seconds")
			}},
		{"a negative feegrant_spend_limit_period", &detypes.MsgGrantDelegateAuthorization{AuthzSpendLimit: limit, AuthzSpendLimitPeriod: &hour,
			FeegrantSpendLimit: limit, FeegrantSpendLimitPeriod: &negative, Expiration: &expiration},
			func(err error) bool {
				return lib.ErrHas(err, "feegrant_spend_limit_period must be a positive whole number of seconds")
			}},
		{"an authz_spend_limit_period without expiration", &detypes.MsgGrantDelegateAuthorization{AuthzSpendLimit: limit, AuthzSpendLimitPeriod: &hour},
			func(err error) bool { return lib.ErrHas(err, "expiration must be set with a spend limit period") }},
		{"a feegrant_spend_limit_period without expiration", &detypes.MsgGrantDelegateAuthorization{FeegrantSpendLimit: limit, FeegrantSpendLimitPeriod: &hour},
			func(err error) bool { return lib.ErrHas(err, "expiration must be set with a spend limit period") }},
		{"a feegrant_spend_limit_period without authz_spend_limit_period", &detypes.MsgGrantDelegateAuthorization{AuthzSpendLimit: limit,
			FeegrantSpendLimit: limit, FeegrantSpendLimitPeriod: &hour, Expiration: &expiration},
			func(err error) bool {
				return lib.ErrHas(err, "feegrant_spend_limit_period requires authz_spend_limit and authz_spend_limit_period")
			}},
		{"a feegrant_spend_limit_period without authz_spend_limit", &detypes.MsgGrantDelegateAuthorization{AuthzSpendLimitPeriod: &hour,
			FeegrantSpendLimit: limit, FeegrantSpendLimitPeriod: &hour, Expiration: &expiration},
			func(err error) bool {
				return lib.ErrHas(err, "feegrant_spend_limit_period requires authz_spend_limit and authz_spend_limit_period")
			}},
		{"the corporation's own policy address", &detypes.MsgGrantDelegateAuthorization{Grantee: co.Policy},
			func(err error) bool { return lib.ErrIs(err, detypes.ErrOwnPolicyAddress) }},
		{"the corporation's own policy address in upper case", &detypes.MsgGrantDelegateAuthorization{Grantee: strings.ToUpper(co.Policy)},
			func(err error) bool { return lib.ErrIs(err, detypes.ErrOwnPolicyAddress) }},
		{"the own policy address with a fee allowance", &detypes.MsgGrantDelegateAuthorization{Grantee: co.Policy, FeegrantSpendLimit: limit},
			func(err error) bool { return lib.ErrIs(err, detypes.ErrOwnPolicyAddress) }},
		{"the signer itself", &detypes.MsgGrantDelegateAuthorization{Grantee: gdAddr},
			func(err error) bool { return lib.ErrIs(err, detypes.ErrGranteeIsSigner) }},
		{"the signer itself in upper case", &detypes.MsgGrantDelegateAuthorization{Grantee: strings.ToUpper(gdAddr)},
			func(err error) bool { return lib.ErrIs(err, detypes.ErrGranteeIsSigner) }},
	}
	for _, tc := range invalid {
		if tc.msg.Grantee == "" {
			tc.msg.Grantee = a2Addr
		}
		if tc.msg.MsgTypes == nil {
			tc.msg.MsgTypes = registerVS
		}
		err := byDelegate(tc.msg)
		c.Check(tc.name+" refused", tc.want(err), err)
	}
	_, err = lib.Send(client, ctx, pd, &detypes.MsgGrantDelegateAuthorization{Corporation: co.Policy, Signer: pdAddr, Grantee: a2Addr, MsgTypes: registerVS})
	c.Check("a delegate not authorized for GrantDelegateAuthorization refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound, "MSG_TYPE_GRANT_DELEGATE_AUTHORIZATION"), err)
	_, unregAddr, err := lib.Account(client, ctx, "de315_unregistered")
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, gd, &detypes.MsgGrantDelegateAuthorization{Corporation: unregAddr, Signer: gdAddr, Grantee: a2Addr, MsgTypes: registerVS})
	c.Check("a corporation account that is no corporation refused", lib.ErrIs(err, cotypes.ErrCorporationNotRegistered), err)

	// The VS account of an entry of the corporation is refused; one of another corporation is not.
	_, vsAcc, err := lib.Account(client, ctx, lib.Unique("de315_vs"))
	if err != nil {
		return err
	}
	_, err = co.Propose(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: co.Policy, Vid: lib.GenerateUniqueDID(client, ctx),
		VsAccount: vsAcc, VsAccountMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}})
	if err != nil {
		return err
	}
	_, err = grant(gdAddr, &detypes.MsgGrantDelegateAuthorization{Grantee: vsAcc, MsgTypes: registerVS})
	c.Check("a VS account of the corporation refused", lib.ErrIs(err, detypes.ErrVSOperatorAuthzExists), err)
	_, otherVsAcc, err := lib.Account(client, ctx, lib.Unique("de315_ovs"))
	if err != nil {
		return err
	}
	_, err = other.Propose(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: other.Policy, Signer: other.Policy, Vid: lib.GenerateUniqueDID(client, ctx),
		VsAccount: otherVsAcc, VsAccountMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}})
	if err != nil {
		return err
	}
	_, err = grant(gdAddr, &detypes.MsgGrantDelegateAuthorization{Grantee: otherVsAcc, MsgTypes: registerVS})
	c.Check("a VS account of another corporation accepted as delegate", err == nil, err)

	// The policy address of a corporation the corporation sponsors is refused; another corporation's is not.
	z, err := lib.NewCorporation(client, ctx, "de315_z")
	if err != nil {
		return err
	}
	if _, err := co.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: co.Policy, SponsoredCorporationId: z.ID}); err != nil {
		return err
	}
	_, err = grant(gdAddr, &detypes.MsgGrantDelegateAuthorization{Grantee: z.Policy, MsgTypes: registerVS})
	c.Check("the policy address of a sponsored corporation refused", lib.ErrIs(err, detypes.ErrSponsorshipSlotTaken), err)
	_, err = grant(gdAddr, &detypes.MsgGrantDelegateAuthorization{Grantee: other.Policy, MsgTypes: registerVS})
	c.Check("the policy address of a corporation it does not sponsor accepted", err == nil, err)

	// Delegate path: the event carries no message; a delegate grants types it does not hold itself.
	evs, err = grant(gdAddr, &detypes.MsgGrantDelegateAuthorization{Grantee: a2Addr, MsgTypes: registerVS})
	ev = evs.First(detypes.EventTypeGrantDelegateAuthorization)
	c.Check("delegate grants a type it does not hold", err == nil && ev.Uint("corporation_id") == co.ID && ev[detypes.AttributeKeyDelegate] == a2Addr && ev["msg"] == "", err, ev)

	// Re-grant: every field replaced, remaining_spend reset, the accepted version kept.
	if err := lib.AcceptCorporationGovernanceFramework(client, ctx, co.ID, a1Addr); err != nil {
		return err
	}
	deposit, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, a1, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: a1Addr, Vid: lib.GenerateUniqueDID(client, ctx)})
	a, _ = lib.DeAuthorization(client, ctx, co.ID, a1Addr)
	c.Check("delegate spends a registration fee", err == nil && a != nil && a.RemainingSpend.Equal(limit.Sub(lib.Uvna(deposit)...)), err, a)
	period := 2 * time.Hour
	_, err = grant(co.Policy, &detypes.MsgGrantDelegateAuthorization{Grantee: a1Addr, MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST},
		AuthzSpendLimit: limit, AuthzSpendLimitPeriod: &period, Expiration: &expiration})
	a, aerr := lib.DeAuthorization(client, ctx, co.ID, a1Addr)
	c.Check("re-grant replaces the fields, resets remaining_spend and keeps the accepted version", err == nil && aerr == nil &&
		len(a.MsgTypes) == 1 && a.MsgTypes[0] == detypes.MsgType_MSG_TYPE_STORE_DIGEST && a.RemainingSpend.Equal(limit) &&
		a.Period != nil && *a.Period == period && a.AcceptedCgfVersion > 0, err, aerr, a)
	_, err = grant(co.Policy, &detypes.MsgGrantDelegateAuthorization{Grantee: a1Addr, MsgTypes: registerVS, AuthzSpendLimitPeriod: &period, Expiration: &expiration})
	a, aerr = lib.DeAuthorization(client, ctx, co.ID, a1Addr)
	c.Check("a period without authz_spend_limit is not stored", err == nil && aerr == nil && a.Period == nil && len(a.SpendLimit) == 0 &&
		len(a.RemainingSpend) == 0 && a.Expiration != nil, err, aerr, a)
	_, err = grant(co.Policy, &detypes.MsgGrantDelegateAuthorization{Grantee: a1Addr, MsgTypes: registerVS})
	a, aerr = lib.DeAuthorization(client, ctx, co.ID, a1Addr)
	c.Check("a re-grant without expiration clears it", err == nil && aerr == nil && a.Expiration == nil, err, aerr, a)

	// MOD-DE-QRY-1 and MOD-DE-QRY-3.
	listed, err := deQ.ListDelegateAuthorizations(ctx, &detypes.QueryListDelegateAuthorizationsRequest{CorporationId: co.ID})
	want := map[string]bool{gdAddr: true, pdAddr: true, a1Addr: true, a2Addr: true, otherVsAcc: true, other.Policy: true}
	got := map[string]bool{}
	keyed := true
	if listed != nil {
		for _, da := range listed.DelegateAuthorizations {
			got[da.Delegate] = true
			keyed = keyed && da.CorporationId == co.ID
		}
	}
	c.Check("list returns every authorization of the corporation with its keys", err == nil && len(got) == len(want) && keyed && deSameKeys(got, want), err, got)
	one, err := deQ.ListDelegateAuthorizations(ctx, &detypes.QueryListDelegateAuthorizationsRequest{CorporationId: co.ID, ResponseMaxSize: 1})
	c.Check("response_max_size limits the list", err == nil && len(one.DelegateAuthorizations) == 1, err)
	_, err = deQ.ListDelegateAuthorizations(ctx, &detypes.QueryListDelegateAuthorizationsRequest{CorporationId: co.ID, ResponseMaxSize: 1025})
	c.Check("response_max_size above 1024 refused", status.Code(err) == codes.InvalidArgument, err)
	_, err = deQ.ListDelegateAuthorizations(ctx, &detypes.QueryListDelegateAuthorizationsRequest{})
	c.Check("list without corporation_id refused", status.Code(err) == codes.InvalidArgument, err)
	empty, err := deQ.ListDelegateAuthorizations(ctx, &detypes.QueryListDelegateAuthorizationsRequest{CorporationId: z.ID})
	c.Check("a corporation without authorizations lists none", err == nil && len(empty.DelegateAuthorizations) == 0, err)
	_, err = deQ.GetDelegateAuthorization(ctx, &detypes.QueryGetDelegateAuthorizationRequest{Delegate: a1Addr})
	c.Check("get without corporation_id refused", status.Code(err) == codes.InvalidArgument, err)
	_, err = deQ.GetDelegateAuthorization(ctx, &detypes.QueryGetDelegateAuthorizationRequest{CorporationId: co.ID})
	c.Check("get without delegate refused", status.Code(err) == codes.InvalidArgument, err)
	_, err = deQ.GetDelegateAuthorization(ctx, &detypes.QueryGetDelegateAuthorizationRequest{CorporationId: co.ID, Delegate: unregAddr})
	c.Check("get of a missing authorization is NotFound", status.Code(err) == codes.NotFound, err)

	// Revoke on the delegate path; the event carries no message.
	_, err = lib.Send(client, ctx, pd, &detypes.MsgRevokeDelegateAuthorization{Corporation: co.Policy, Signer: pdAddr, Grantee: a2Addr})
	c.Check("a delegate not authorized for RevokeDelegateAuthorization refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound, "MSG_TYPE_REVOKE_DELEGATE_AUTHORIZATION"), err)
	_, err = lib.Send(client, ctx, gd, &detypes.MsgRevokeDelegateAuthorization{Corporation: unregAddr, Signer: gdAddr, Grantee: a2Addr})
	c.Check("revoke for an account that is no corporation refused", lib.ErrIs(err, cotypes.ErrCorporationNotRegistered), err)
	evs, err = lib.Send(client, ctx, gd, &detypes.MsgRevokeDelegateAuthorization{Corporation: co.Policy, Signer: gdAddr, Grantee: a2Addr})
	ev = evs.First(detypes.EventTypeRevokeDelegateAuthorization)
	c.Check("delegate revokes another delegate", err == nil && ev.Uint("corporation_id") == co.ID && ev[detypes.AttributeKeyDelegate] == a2Addr && ev["msg"] == "", err, ev)
	_, err = lib.DeAuthorization(client, ctx, co.ID, a2Addr)
	c.Check("revoked authorization deleted", c.Absent(err), err)
	_, err = lib.Send(client, ctx, gd, &detypes.MsgRevokeDelegateAuthorization{Corporation: co.Policy, Signer: gdAddr, Grantee: a2Addr})
	c.Check("revoking a missing authorization refused on the delegate path", lib.ErrIs(err, detypes.ErrDelegateAuthzNotFound), err)

	// Revoke removes the fee allowance with the authorization.
	_, err = grant(co.Policy, &detypes.MsgGrantDelegateAuthorization{Grantee: a2Addr, MsgTypes: registerVS, FeegrantSpendLimit: limit, Expiration: &expiration})
	_, aerr = lib.DeAllowance(client, ctx, co.Policy, a2Addr)
	c.Check("grant with a fee allowance", err == nil && aerr == nil, err, aerr)
	evs, err = grant(co.Policy, &detypes.MsgGrantDelegateAuthorization{Grantee: a2Addr, MsgTypes: registerVS, FeegrantSpendLimit: limit, Expiration: &expiration})
	c.Check("re-grant with a fee allowance replaces it", err == nil && len(evs.Of(detypes.EventTypeGrantFeeAllowance)) == 1, err)
	evs, err = co.Propose(client, ctx, &detypes.MsgRevokeDelegateAuthorization{Corporation: co.Policy, Signer: co.Policy, Grantee: a2Addr})
	ev = evs.First(detypes.EventTypeRevokeDelegateAuthorization)
	fa := evs.First(detypes.EventTypeRevokeFeeAllowance)
	_, aerr = lib.DeAllowance(client, ctx, co.Policy, a2Addr)
	c.Check("corporation revokes through its proposal, with the fee allowance", err == nil && ev[detypes.AttributeKeyDelegate] == a2Addr && ev["msg"] != "" &&
		fa.Uint(detypes.AttributeKeyGrantorCorporationID) == co.ID && fa[detypes.AttributeKeyGrantee] == a2Addr && lib.DeNoAllowance(aerr), err, ev, fa, aerr)
	_, err = lib.Send(client, ctx, gd, &detypes.MsgRevokeDelegateAuthorization{Corporation: co.Policy, Signer: gdAddr, Grantee: gdAddr})
	c.Check("a delegate revokes its own authorization", err == nil, err)
	_, err = lib.Send(client, ctx, gd, &detypes.MsgGrantDelegateAuthorization{Corporation: co.Policy, Signer: gdAddr, Grantee: a2Addr, MsgTypes: registerVS})
	c.Check("the revoked delegate is refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	return c.Err()
}

func deSameKeys(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}
