package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"

	"github.com/verana-labs/verana-node/testharness/lib"
)

const authzCheck5UnregName = "authz5_unregistered"

// dePlainGroup creates an x/group of member alone, administered by its threshold-1 policy, which no corporation binds.
func dePlainGroup(client cosmosclient.Client, ctx context.Context, member cosmosaccount.Account, addr string) (string, error) {
	policy, err := codectypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{Threshold: "1", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Minute}})
	if err != nil {
		return "", err
	}
	evs, err := lib.Send(client, ctx, member, &group.MsgCreateGroupWithPolicy{Admin: addr, Members: []group.MemberRequest{{Address: addr, Weight: "1"}},
		GroupMetadata: "plain group", GroupPolicyMetadata: "plain policy", GroupPolicyAsAdmin: true, DecisionPolicy: policy})
	if err != nil {
		return "", err
	}
	if p := evs.First("cosmos.group.v1.EventCreateGroupPolicy")["address"]; p != "" {
		return p, nil
	}
	return "", fmt.Errorf("no group policy in events")
}

// deGroupExec has member submit msgs to policy and execute them at once; it returns the execution failure.
func deGroupExec(client cosmosclient.Client, ctx context.Context, member cosmosaccount.Account, addr, policy string, msgs ...sdk.Msg) error {
	submit := &group.MsgSubmitProposal{GroupPolicyAddress: policy, Proposers: []string{addr}, Exec: group.Exec_EXEC_TRY, Title: "plain", Summary: "plain"}
	if err := submit.SetMsgs(msgs); err != nil {
		return err
	}
	evs, err := lib.Send(client, ctx, member, submit)
	if err != nil {
		return err
	}
	if exec := evs.First("cosmos.group.v1.EventExec"); exec["result"] != group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String() {
		return fmt.Errorf("proposal not executed: %s", exec["logs"])
	}
	return nil
}

// RunAuthzCheck5UnregisteredJourney implements Journey 110: AUTHZ-CHECK-5, the corporation registration check,
// on every path: a message whose corporation account (or signer, for the messages without one) is not the
// policy_address of a registered corporation aborts with ErrCorporationNotRegistered before any other check.
func RunAuthzCheck5UnregisteredJourney(ctx context.Context, client cosmosclient.Client) error {
	fmt.Println("Starting Journey 110: AUTHZ-CHECK-5 negative (unregistered corporation)")
	var c lib.Checks
	unregistered, addr, err := lib.Account(client, ctx, authzCheck5UnregName)
	if err != nil {
		return err
	}
	notRegistered := func(err error) bool {
		return lib.ErrIs(err, cotypes.ErrCorporationNotRegistered, "policy_address", "Corporation")
	}

	// A self-grant from an account never registered: AUTHZ-CHECK-5 is the gate.
	_, err = lib.Send(client, ctx, unregistered, &detypes.MsgGrantDelegateAuthorization{Corporation: addr, Signer: addr, Grantee: addr,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}})
	c.Check("self-grant from an unregistered corporation account refused", notRegistered(err), err)

	// The delegate path: AUTHZ-CHECK-5 runs before AUTHZ-CHECK-1, for every module.
	co, err := lib.NewCorporation(client, ctx, "authz5_c", detypes.MsgType_MSG_TYPE_STORE_DIGEST)
	if err != nil {
		return err
	}
	d := co.DelegateAddr
	admin, err := co.Admin.Address(lib.GetAddressPrefix())
	if err != nil {
		return err
	}
	for _, m := range []struct {
		name string
		msg  sdk.Msg
	}{
		{"GrantDelegateAuthorization", &detypes.MsgGrantDelegateAuthorization{Corporation: addr, Signer: d, Grantee: admin,
			MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}}},
		{"RevokeDelegateAuthorization", &detypes.MsgRevokeDelegateAuthorization{Corporation: addr, Signer: d, Grantee: addr}},
		{"StoreDigest", &ditypes.MsgStoreDigest{Corporation: addr, Signer: d, Digest: lib.Digest(lib.Unique("authz5")), VsId: co.VsID}},
		{"RegisterVerifiableService", &vstypes.MsgRegisterVerifiableService{Corporation: addr, Signer: d, Vid: lib.GenerateUniqueDID(client, ctx)}},
		{"CreateEcosystem", &ectypes.MsgCreateEcosystem{Corporation: addr, Signer: d, VsId: co.VsID, Language: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI}},
		{"UpdateCorporation", &cotypes.MsgUpdateCorporation{Corporation: addr, Signer: d, VsId: co.VsID}},
	} {
		_, err := lib.Send(client, ctx, co.Delegate, m.msg)
		c.Check(m.name+" for an unregistered corporation account refused to a delegate", notRegistered(err), err)
	}
	_, err = lib.Send(client, ctx, co.Delegate, &ditypes.MsgStoreDigest{Corporation: admin, Signer: d, Digest: lib.Digest(lib.Unique("authz5-admin")), VsId: co.VsID})
	c.Check("a member of the corporation's group is not its corporation account", notRegistered(err), err)
	_, err = lib.Send(client, ctx, unregistered, &ditypes.MsgStoreDigest{Corporation: co.Policy, Signer: addr, Digest: lib.Digest(lib.Unique("authz5-stranger")), VsId: co.VsID})
	c.Check("a registered corporation account passes AUTHZ-CHECK-5: a stranger is refused by AUTHZ-CHECK-1", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)

	// The group-proposal path of a policy no corporation binds.
	policy, err := dePlainGroup(client, ctx, unregistered, addr)
	if err != nil {
		return err
	}
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, policy, lib.Uvna(math.NewInt(10_000_000))); err != nil {
		return err
	}
	err = deGroupExec(client, ctx, unregistered, addr, policy, &ditypes.MsgStoreDigest{Corporation: policy, Signer: policy,
		Digest: lib.Digest(lib.Unique("authz5-group")), VsId: co.VsID})
	c.Check("a delegable message through the proposal of a policy that is no corporation refused", notRegistered(err), err)
	err = deGroupExec(client, ctx, unregistered, addr, policy, &detypes.MsgGrantSponsorship{Signer: policy, SponsoredCorporationId: co.ID})
	c.Check("GrantSponsorship (no corporation field) through such a proposal refused on its signer", notRegistered(err), err)
	err = deGroupExec(client, ctx, unregistered, addr, policy, &cotypes.MsgSetSponsor{Signer: policy, SponsorCorporationId: co.ID})
	c.Check("SetSponsor (no corporation field) through such a proposal refused on its signer", notRegistered(err), err)
	err = deGroupExec(client, ctx, unregistered, addr, policy, &vstypes.MsgRotateVerifiableIdentifier{Signer: policy, VsId: co.VsID, Vid: lib.GenerateUniqueDID(client, ctx)})
	c.Check("RotateVerifiableIdentifier (no corporation field) through such a proposal refused on its signer", notRegistered(err), err)
	return c.Err()
}
