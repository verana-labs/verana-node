package journeys

import (
	"context"
	"slices"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// RunDelegateGrantsJourney covers Grant and Revoke Delegate Authorization: message types, the
// operation spend limit, the corporation fee allowance and the queries.
func RunDelegateGrantsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	deQ := detypes.NewQueryClient(client.Context())
	fgQ := feegrant.NewQueryClient(client.Context())
	co, err := lib.NewCorporation(client, ctx, "de_c")
	if err != nil {
		return err
	}
	register := func() (lib.Events, error) {
		return co.Send(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, Vid: lib.GenerateUniqueDID(client, ctx)})
	}
	authorization := func() (*detypes.DelegateAuthorization, error) {
		r, err := deQ.GetDelegateAuthorization(ctx, &detypes.QueryGetDelegateAuthorizationRequest{CorporationId: co.ID, Delegate: co.DelegateAddr})
		if err != nil {
			return nil, err
		}
		return &r.DelegateAuthorization, nil
	}
	allowance := func() error {
		_, err := fgQ.Allowance(ctx, &feegrant.QueryAllowanceRequest{Granter: co.Policy, Grantee: co.DelegateAddr})
		return err
	}
	expected, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return err
	}
	_, err = register()
	c.Check("delegate without authorization refused", lib.ErrHas(err, "delegate authorization not found"), err)

	// The spend limit caps what the delegate moves out of the corporation per period.
	evs, err := co.Propose(client, ctx, &detypes.MsgGrantDelegateAuthorization{Corporation: co.Policy, Signer: co.Policy, Grantee: co.DelegateAddr,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE}})
	c.Check("grant through a corporation proposal", err == nil && evs.First(detypes.EventTypeGrantDelegateAuthorization)["delegate"] == co.DelegateAddr, err, evs.First(detypes.EventTypeGrantDelegateAuthorization))
	_, err = register()
	c.Check("delegate refused until it accepts the corporation's governance framework", lib.ErrHas(err, "must accept version"), err)
	if err := lib.AcceptCorporationGovernanceFramework(client, ctx, co.ID, co.DelegateAddr); err != nil {
		return err
	}
	a, err := authorization()
	c.Check("authorization records the accepted version", err == nil && a.AcceptedCgfVersion > 0, err, a)
	evs, err = register()
	deposit := evs.First(vstypes.EventTypeRegisterVerifiableService)[vstypes.AttributeKeyCreationFee]
	c.Check("authorized delegate registers a service for vs_creation_fee at the block rate", err == nil && deposit == expected.String(), err, deposit)

	limit := lib.Uvna(expected)
	period := time.Hour
	_, err = co.Propose(client, ctx, &detypes.MsgGrantDelegateAuthorization{Corporation: co.Policy, Signer: co.Policy, Grantee: co.DelegateAddr,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE}, AuthzSpendLimit: limit.Add(limit...), AuthzSpendLimitPeriod: &period,
		Expiration: func() *time.Time { t := lib.ChainNow(client, ctx).Add(24 * time.Hour); return &t }()})
	c.Check("re-grant with a spend limit of two deposits per hour", err == nil, err)
	a, _ = authorization()
	c.Check("re-grant keeps the governance framework acceptance", a != nil && a.AcceptedCgfVersion > 0 && a.RemainingSpend.Equal(limit.Add(limit...)), a)
	c.Check("re-grant stores the period with the spend limit and the expiration", a != nil && a.Period != nil && *a.Period == period && a.Expiration != nil, a)
	_, err1 := register()
	_, err2 := register()
	_, err3 := register()
	a, _ = authorization()
	c.Check("two deposits within the spend limit", err1 == nil && err2 == nil, err1, err2)
	c.Check("a third deposit exceeds the spend limit", lib.ErrHas(err3, "spend limit exceeded"), err3)
	c.Check("remaining spend consumed", a != nil && a.RemainingSpend.IsZero(), a)

	// The queries show a cycle that has ended as the next check would leave it, and write nothing.
	cycle := lib.DeSpan(client, ctx, 45*time.Second)
	end := lib.ChainNow(client, ctx).Add(cycle)
	_, err = co.Propose(client, ctx, &detypes.MsgGrantDelegateAuthorization{Corporation: co.Policy, Signer: co.Policy, Grantee: co.DelegateAddr,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE}, AuthzSpendLimit: limit, AuthzSpendLimitPeriod: &cycle, Expiration: &end})
	c.Check("re-grant with a spend limit of one deposit per cycle", err == nil, err)
	_, err = register()
	a, _ = authorization()
	c.Check("the deposit spends the limit", err == nil && a != nil && a.RemainingSpend.IsZero(), err, a)
	if err := lib.WaitForBlockTime(client, ctx, end.Add(2*time.Second)); err != nil {
		return err
	}
	a, err = authorization()
	c.Check("a query after the cycle ended shows the full limit and the next end", err == nil && a.RemainingSpend.Equal(limit) && a.Expiration != nil && a.Expiration.After(end), err, a)
	listed, err := deQ.ListDelegateAuthorizations(ctx, &detypes.QueryListDelegateAuthorizationsRequest{CorporationId: co.ID})
	c.Check("the list shows it too", err == nil && len(listed.DelegateAuthorizations) == 1 && listed.DelegateAuthorizations[0].RemainingSpend.Equal(limit), err, listed)
	_, err = register()
	c.Check("the check agrees: the new cycle spends in full", err == nil, err)

	// A fee spend limit realizes a fee allowance from the corporation; a re-grant without it revokes it.
	expiration := lib.ChainNow(client, ctx).Add(24 * time.Hour)
	evs, err = co.Propose(client, ctx, &detypes.MsgGrantDelegateAuthorization{Corporation: co.Policy, Signer: co.Policy, Grantee: co.DelegateAddr,
		MsgTypes:           []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_REVOKE_DELEGATE_AUTHORIZATION},
		FeegrantSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 5_000_000)), Expiration: &expiration})
	c.Check("grant with a fee spend limit", err == nil && len(evs.Of(detypes.EventTypeGrantFeeAllowance)) == 1, err)
	c.Check("fee allowance from the corporation to its delegate", allowance() == nil)
	fa, err := lib.DeAllowance(client, ctx, co.Policy, co.DelegateAddr)
	allowed, _ := fa.(*feegrant.AllowedMsgAllowance)
	c.Check("the allowance covers the authorized types and the CGF acceptance", err == nil && allowed != nil && slices.Equal(allowed.AllowedMessages,
		[]string{"/verana.vs.v1.MsgRegisterVerifiableService", "/verana.de.v1.MsgRevokeDelegateAuthorization", "/verana.gf.v1.MsgAcceptCorporationGovernanceFramework"}), err, fa)
	evs, err = co.Propose(client, ctx, &detypes.MsgGrantDelegateAuthorization{Corporation: co.Policy, Signer: co.Policy, Grantee: co.DelegateAddr,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_REVOKE_DELEGATE_AUTHORIZATION}})
	c.Check("re-grant without a fee spend limit revokes the allowance", err == nil && len(evs.Of(detypes.EventTypeRevokeFeeAllowance)) == 1 && allowance() != nil, err)

	_, err = co.Propose(client, ctx, &detypes.MsgGrantDelegateAuthorization{Corporation: co.Policy, Signer: co.Policy, Grantee: co.Policy,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE}})
	c.Check("the corporation's own policy address refused as delegate", lib.ErrIs(err, detypes.ErrOwnPolicyAddress), err)
	_, err = co.Propose(client, ctx, &detypes.MsgGrantDelegateAuthorization{Corporation: co.Policy, Signer: co.Policy, Grantee: co.DelegateAddr,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_UNSPECIFIED}})
	c.Check("an unspecified message type refused", lib.ErrHas(err, "invalid or non-delegable message type"), err)

	listed, err = deQ.ListDelegateAuthorizations(ctx, &detypes.QueryListDelegateAuthorizationsRequest{CorporationId: co.ID})
	c.Check("authorizations listed by corporation", err == nil && len(listed.DelegateAuthorizations) == 1 && listed.DelegateAuthorizations[0].Delegate == co.DelegateAddr, err, listed)

	// Revoke Delegate Authorization is delegable: the delegate revokes its own authorization.
	evs, err = co.Send(client, ctx, &detypes.MsgRevokeDelegateAuthorization{Corporation: co.Policy, Signer: co.DelegateAddr, Grantee: co.DelegateAddr})
	c.Check("delegate revokes its authorization", err == nil && len(evs.Of(detypes.EventTypeRevokeDelegateAuthorization)) == 1, err)
	_, err = authorization()
	c.Check("authorization deleted", c.Absent(err), err)
	_, err = register()
	c.Check("revoked delegate refused", lib.ErrHas(err, "delegate authorization not found"), err)
	_, err = co.Propose(client, ctx, &detypes.MsgRevokeDelegateAuthorization{Corporation: co.Policy, Signer: co.Policy, Grantee: co.DelegateAddr})
	c.Check("revoking a missing authorization refused", lib.ErrHas(err, "delegate authorization not found for this corporation/grantee pair"), err)
	return c.Err()
}
