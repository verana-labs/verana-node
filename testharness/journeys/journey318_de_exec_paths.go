package journeys

import (
	"context"
	"fmt"
	"time"

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/x/authz"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 318, Area: "de", Name: "Execution paths: group proposals, another corporation's group, x/authz MsgExec", Run: RunDeExecPathsJourney, Needs: []string{"council"}})
}

// deExec wraps msgs in an x/authz MsgExec of grantee.
func deExec(grantee string, msgs ...sdk.Msg) (*authz.MsgExec, error) {
	anys := make([]*codectypes.Any, len(msgs))
	for i, m := range msgs {
		a, err := codectypes.NewAnyWithValue(m)
		if err != nil {
			return nil, err
		}
		anys[i] = a
	}
	return &authz.MsgExec{Grantee: grantee, Msgs: anys}, nil
}

// deAuthzGrant is an x/authz generic grant of msg's type from granter to grantee until exp.
func deAuthzGrant(granter, grantee string, msg sdk.Msg, exp time.Time) (*authz.MsgGrant, error) {
	a, err := codectypes.NewAnyWithValue(authz.NewGenericAuthorization(sdk.MsgTypeURL(msg)))
	if err != nil {
		return nil, err
	}
	return &authz.MsgGrant{Granter: granter, Grantee: grantee, Grant: authz.Grant{Authorization: a, Expiration: &exp}}, nil
}

// RunDeExecPathsJourney covers the paths a delegable message reaches its method by: the corporation's own
// proposal (AUTHZ-CHECK-5 only), another corporation's proposal (its policy is then a delegate, AUTHZ-CHECK-1
// and GF-CHECK-2 apply), and x/authz MsgExec: a delegate wrapping its own message, a grantee without grant, a
// grant of the corporation's policy (delegable and not delegable messages) and a grant of a delegate.
func RunDeExecPathsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureRegistrationDeposit(client, ctx); err != nil {
		return err
	}
	co, err := lib.NewCorporation(client, ctx, "de318_c", detypes.MsgType_MSG_TYPE_STORE_DIGEST)
	if err != nil {
		return err
	}
	other, err := lib.NewCorporation(client, ctx, "de318_o")
	if err != nil {
		return err
	}
	w, wAddr, err := lib.Account(client, ctx, "de318_w")
	if err != nil {
		return err
	}
	w2, w2Addr, err := lib.Account(client, ctx, "de318_w2")
	if err != nil {
		return err
	}
	store := func(signer string) *ditypes.MsgStoreDigest {
		return &ditypes.MsgStoreDigest{Corporation: co.Policy, Signer: signer, Digest: lib.Digest(lib.Unique("de318")), VsId: co.VsID}
	}
	stored := func(m *ditypes.MsgStoreDigest) bool {
		_, err := ditypes.NewQueryClient(client.Context()).GetDigest(ctx, &ditypes.QueryGetDigestRequest{Digest: m.Digest})
		return err == nil
	}

	// The corporation's own proposal: no delegate authorization, the corporation the funding account.
	deposit, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return err
	}
	m := &ditypes.MsgStoreDigest{Corporation: other.Policy, Signer: other.Policy, Digest: lib.Digest(lib.Unique("de318-own")), VsId: other.VsID}
	evs, err := other.Propose(client, ctx, m)
	c.Check("a corporation without delegates acts through its proposal; the event carries the message", err == nil && stored(m) &&
		evs.First(ditypes.EventTypeStoreDigest)["msg"] != "", err)
	before := c.Balance(client, ctx, other.Policy)
	_, err = other.Propose(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: other.Policy, Signer: other.Policy, Vid: lib.GenerateUniqueDID(client, ctx)})
	c.Check("on the group path the corporation pays the deposit itself", err == nil && before.Sub(c.Balance(client, ctx, other.Policy)).Equal(deposit), err)

	// Another corporation's proposal is the delegate path of its policy address.
	m = store(other.Policy)
	_, err = other.Propose(client, ctx, m)
	c.Check("another corporation's proposal refused without an authorization", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	_, err = lib.DeGrant(client, ctx, co, &detypes.MsgGrantDelegateAuthorization{Grantee: other.Policy, MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}})
	c.Check("the corporation authorizes the other's policy address", err == nil, err)
	_, err = other.Propose(client, ctx, store(other.Policy))
	c.Check("the other's proposal refused until its policy accepts the framework (GF-CHECK-2)", lib.ErrIs(err, gftypes.ErrGFNotAccepted), err)
	_, err = other.Propose(client, ctx, &gftypes.MsgAcceptCorporationGovernanceFramework{Signer: other.Policy, CorporationId: co.ID, Version: 1})
	c.Check("the other's policy accepts the framework through its proposal", err == nil, err)
	m = store(other.Policy)
	evs, err = other.Propose(client, ctx, m)
	c.Check("the other corporation acts for it through its proposal; the event carries the message", err == nil && stored(m) &&
		evs.First(ditypes.EventTypeStoreDigest)["msg"] != "", err)

	// x/authz: a delegate wrapping its own message is checked as if it signed it.
	m = store(co.DelegateAddr)
	exec, err := deExec(co.DelegateAddr, m)
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, co.Delegate, exec)
	c.Check("a delegate's MsgExec of its own message accepted", err == nil && stored(m), err)
	exec, err = deExec(co.DelegateAddr, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, Vid: lib.GenerateUniqueDID(client, ctx)})
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, co.Delegate, exec)
	c.Check("a delegate's MsgExec of a type it is not authorized for refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)

	// x/authz: nobody executes as the corporation without a grant of its policy.
	exec, err = deExec(wAddr, store(co.Policy))
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, w, exec)
	c.Check("a MsgExec as the corporation without an x/authz grant refused", lib.ErrHas(err, "authorization not found"), err)

	// x/authz grants of the corporation's policy: a not delegable message stays proposal-only.
	sponsor := &detypes.MsgGrantSponsorship{Signer: co.Policy, SponsoredCorporationId: other.ID}
	g1, err := deAuthzGrant(co.Policy, wAddr, store(co.Policy), lib.ChainNow(client, ctx).Add(time.Hour))
	if err != nil {
		return err
	}
	g2, err := deAuthzGrant(co.Policy, wAddr, sponsor, lib.ChainNow(client, ctx).Add(time.Hour))
	if err != nil {
		return err
	}
	_, err = co.Propose(client, ctx, g1, g2)
	c.Check("the corporation grants x/authz authorizations of its policy", err == nil, err)
	exec, err = deExec(wAddr, sponsor)
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, w, exec)
	c.Check("a not delegable message refused through an x/authz grant of the policy", lib.ErrIs(err, sdkerrors.ErrUnauthorized, "must be executed through a proposal of "+co.Policy), err)
	m = store(co.Policy)
	exec, err = deExec(wAddr, m)
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, w, exec)
	fmt.Printf("ℹ️  a delegable message executed through an x/authz grant of the policy, with no delegate authorization: accepted=%v (%v)\n", err == nil && stored(m), err)

	// x/authz grant of a delegate: another key executes as the delegate.
	g3, err := deAuthzGrant(co.DelegateAddr, w2Addr, store(co.DelegateAddr), lib.ChainNow(client, ctx).Add(time.Hour))
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, co.Delegate, g3)
	c.Check("a delegate grants an x/authz authorization of its own account", err == nil, err)
	m = store(co.DelegateAddr)
	exec, err = deExec(w2Addr, m)
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, w2, exec)
	fmt.Printf("ℹ️  a message signed as a delegate executed by its x/authz grantee: accepted=%v (%v)\n", err == nil && stored(m), err)
	return c.Err()
}
