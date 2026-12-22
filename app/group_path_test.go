package app_test

import (
	"context"
	"testing"
	"time"

	"cosmossdk.io/collections"
	abci "github.com/cometbft/cometbft/abci/types"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/testutil/testdata"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/x/authz"
	"github.com/cosmos/gogoproto/proto"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/app"
	"github.com/verana-labs/verana-node/util/council"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// requireMsgEvent checks that the event of the given type carries msg as its parameters, or none.
func requireMsgEvent(t *testing.T, c *liveChain, res *abci.ExecTxResult, eventType string, msg proto.Message, want bool) {
	t.Helper()
	for _, ev := range res.Events {
		if ev.Type != eventType {
			continue
		}
		raw := attr(ev, "msg")
		if !want {
			require.Empty(t, raw, eventType)
			return
		}
		want, err := c.app.AppCodec().MarshalJSON(msg)
		require.NoError(t, err)
		require.Equal(t, string(want), raw, eventType)
		return
	}
	t.Fatalf("no %s event in %s", eventType, res.Log)
}

// requireExecuted checks that every group execution of the tx succeeded.
func requireExecuted(t *testing.T, res *abci.ExecTxResult) {
	t.Helper()
	require.Zero(t, res.Code, res.Log)
	_, ok := lastProposal(t, res)
	var logs []string
	for _, ev := range res.Events {
		if ev.Type == "cosmos.group.v1.EventExec" {
			logs = append(logs, attr(ev, "logs"))
		}
	}
	require.True(t, ok, logs)
}

// acceptCGF is the delegate's acceptance of the governance framework in force of owner, without which GF-CHECK-2 refuses it.
func acceptCGF(t *testing.T, c *liveChain, owner corp, delegate sdk.AccAddress) *gftypes.MsgAcceptCorporationGovernanceFramework {
	t.Helper()
	ctx := c.app.NewContext(true)
	co, err := c.app.CoKeeper.GetCorporationByPolicyAddress(ctx, owner.policy.String())
	require.NoError(t, err)
	return &gftypes.MsgAcceptCorporationGovernanceFramework{Signer: delegate.String(), CorporationId: co.Id, Version: co.ActiveVersion}
}

func TestGroupPath_StoreDigestThroughSubmitVoteExec(t *testing.T) {
	c, corps := seatedChain(t)
	co := corps[1]
	msg := &ditypes.MsgStoreDigest{Corporation: co.policy.String(), Signer: co.policy.String(), VsId: digestEntry(t, c, 2), Digest: sha384("group-path")}

	submit := &group.MsgSubmitProposal{GroupPolicyAddress: co.policy.String(), Proposers: []string{co.member().String()}, Title: "t", Summary: "s"}
	require.NoError(t, submit.SetMsgs([]sdk.Msg{msg}))
	res := c.block(t, c.signed(t, co.key, submit))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	id, _ := lastProposal(t, res.TxResults[0])
	require.NotZero(t, id)

	res = c.block(t, c.signed(t, co.key, &group.MsgVote{ProposalId: id, Voter: co.member().String(), Option: group.VOTE_OPTION_YES}))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)

	res = c.block(t, c.signed(t, co.key, &group.MsgExec{ProposalId: id, Executor: co.member().String()}))
	requireExecuted(t, res.TxResults[0])
	requireMsgEvent(t, c, res.TxResults[0], ditypes.EventTypeStoreDigest, msg, true)

	has, err := c.app.DiKeeper.Digests.Has(c.app.NewContext(true), msg.Digest)
	require.NoError(t, err)
	require.True(t, has)
}

func TestGroupPath_DelegableMessages(t *testing.T) {
	c, corps := vsChain(t)
	co := corps[1]
	policy := co.policy.String()
	delegate := sdk.AccAddress("group_path_delegate_").String()
	requireExecuted(t, c.block(t, c.asCorp(t, co, &vstypes.MsgRegisterVerifiableService{Corporation: policy, Signer: policy, Vid: "did:web:corp1-moved.example"})).TxResults[0])
	moved, err := c.app.VsKeeper.NextID.Peek(c.app.NewContext(true))
	require.NoError(t, err)

	cases := []struct {
		eventType string
		msg       sdk.Msg
	}{
		{vstypes.EventTypeRegisterVerifiableService, &vstypes.MsgRegisterVerifiableService{Corporation: policy, Signer: policy, Vid: "did:web:eco-group.example"}},
		{ectypes.EventTypeCreateEcosystem, &ectypes.MsgCreateEcosystem{
			Corporation: policy, Signer: policy, VsId: moved + 1, Language: "en",
			DocUrl: "https://example.com/egf.pdf", DocDigestSri: "sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2",
		}},
		{detypes.EventTypeGrantDelegateAuthorization, &detypes.MsgGrantDelegateAuthorization{
			Corporation: policy, Signer: policy, Grantee: delegate, MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST},
			AuthzSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 100)),
		}},
		{cotypes.EventTypeUpdateCorporation, &cotypes.MsgUpdateCorporation{Corporation: policy, Signer: policy, VsId: moved}},
		{gftypes.EventTypeAddGovernanceFrameworkDocument, &gftypes.MsgAddGovernanceFrameworkDocument{
			Corporation: policy, Signer: policy, EcosystemId: 1, DocLanguage: "en", DocUrl: "https://example.com/egf-v2.pdf",
			DocDigestSri: "sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2", Version: 2,
		}},
	}
	for _, tc := range cases {
		res := c.block(t, c.asCorp(t, co, tc.msg))
		requireExecuted(t, res.TxResults[0])
		requireMsgEvent(t, c, res.TxResults[0], tc.eventType, tc.msg, true)
	}
}

// The policy of one corporation is a delegate like any other account for another corporation.
func TestGroupPath_OtherCorporationNeedsAuthorization(t *testing.T) {
	c, corps := seatedChain(t)
	msg := &ditypes.MsgStoreDigest{Corporation: corps[2].policy.String(), Signer: corps[1].policy.String(), VsId: digestEntry(t, c, 3), Digest: sha384("other-corporation")}
	res := c.block(t, c.asCorp(t, corps[1], msg))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	_, ok := lastProposal(t, res.TxResults[0])
	require.False(t, ok)

	has, err := c.app.DiKeeper.Digests.Has(c.app.NewContext(true), msg.Digest)
	require.NoError(t, err)
	require.False(t, has)
}

// A delegate's transaction carries the message, so its event does not.
func TestGroupPath_DelegateEventCarriesNoMsg(t *testing.T) {
	c, corps := seatedChain(t)
	co := corps[1]
	policy := co.policy.String()
	delegate := corps[2]

	grant := &detypes.MsgGrantDelegateAuthorization{
		Corporation: policy, Signer: policy, Grantee: delegate.member().String(), MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST},
	}
	res := c.block(t, c.asCorp(t, co, grant))
	requireExecuted(t, res.TxResults[0])
	res = c.block(t, c.signed(t, delegate.key, acceptCGF(t, c, co, delegate.member())))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)

	msg := &ditypes.MsgStoreDigest{Corporation: policy, Signer: delegate.member().String(), VsId: digestEntry(t, c, 2), Digest: sha384("by-delegate")}
	res = c.block(t, c.signed(t, delegate.key, msg))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	requireMsgEvent(t, c, res.TxResults[0], ditypes.EventTypeStoreDigest, msg, false)
}

// A corporation's group acting as the delegate of another corporation runs
// through a proposal, so its event carries the message although the signer is
// not the message's corporation.
func TestGroupPath_PolicyAsDelegateOfAnotherCorporation(t *testing.T) {
	c, corps := seatedChain(t)
	owner, acting := corps[2], corps[1]

	grant := &detypes.MsgGrantDelegateAuthorization{
		Corporation: owner.policy.String(), Signer: owner.policy.String(), Grantee: acting.policy.String(),
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST},
	}
	requireExecuted(t, c.block(t, c.asCorp(t, owner, grant)).TxResults[0])
	accept := acceptCGF(t, c, owner, acting.policy)
	res := c.block(t, c.asCorp(t, acting, accept))
	requireExecuted(t, res.TxResults[0])
	requireMsgEvent(t, c, res.TxResults[0], gftypes.EventTypeAcceptCorporationGovernanceFramework, accept, true)

	msg := &ditypes.MsgStoreDigest{Corporation: owner.policy.String(), Signer: acting.policy.String(), VsId: digestEntry(t, c, 3), Digest: sha384("policy-as-delegate")}
	res = c.block(t, c.asCorp(t, acting, msg))
	requireExecuted(t, res.TxResults[0])
	requireMsgEvent(t, c, res.TxResults[0], ditypes.EventTypeStoreDigest, msg, true)
}

// x/authz dispatch is not a proposal: the transaction carries the message. A
// proposal holding an authz MsgExec still marks the messages it dispatches.
func TestGroupPath_AuthzExecMarksOnlyInsideAProposal(t *testing.T) {
	c, corps := seatedChain(t)
	owner, acting := corps[2], corps[1]
	delegate := corps[0]

	grant := &detypes.MsgGrantDelegateAuthorization{
		Corporation: owner.policy.String(), Signer: owner.policy.String(), Grantee: delegate.member().String(),
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST},
	}
	requireExecuted(t, c.block(t, c.asCorp(t, owner, grant)).TxResults[0])
	res := c.block(t, c.signed(t, delegate.key, acceptCGF(t, c, owner, delegate.member())))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)

	storeDigestURL := sdk.MsgTypeURL(&ditypes.MsgStoreDigest{})
	for _, grantee := range []sdk.AccAddress{acting.member(), acting.policy} {
		authzGrant, err := authz.NewMsgGrant(delegate.member(), grantee, authz.NewGenericAuthorization(storeDigestURL), nil)
		require.NoError(t, err)
		res := c.block(t, c.signed(t, delegate.key, authzGrant))
		require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	}

	vsID := digestEntry(t, c, 3)
	direct := &ditypes.MsgStoreDigest{Corporation: owner.policy.String(), Signer: delegate.member().String(), VsId: vsID, Digest: sha384("authz-direct")}
	exec := authz.NewMsgExec(acting.member(), []sdk.Msg{direct})
	res = c.block(t, c.signed(t, acting.key, &exec))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	requireMsgEvent(t, c, res.TxResults[0], ditypes.EventTypeStoreDigest, direct, false)

	inner := &ditypes.MsgStoreDigest{Corporation: owner.policy.String(), Signer: delegate.member().String(), VsId: vsID, Digest: sha384("authz-in-proposal")}
	proposed := authz.NewMsgExec(acting.policy, []sdk.Msg{inner})
	res = c.block(t, c.asCorp(t, acting, &proposed))
	requireExecuted(t, res.TxResults[0])
	requireMsgEvent(t, c, res.TxResults[0], ditypes.EventTypeStoreDigest, inner, true)
}

// A council proposal carries the parameters of the council-only messages it executes.
func TestGroupPath_CouncilProposalCarriesMsg(t *testing.T) {
	c, corps := seatedChain(t)
	ctx := c.app.NewContext(true)
	dsParams, err := c.app.DsKeeper.Params.Get(ctx)
	require.NoError(t, err)
	vsParams, err := c.app.VsKeeper.Params.Get(ctx)
	require.NoError(t, err)
	xrParams, err := c.app.XrKeeper.Params.Get(ctx)
	require.NoError(t, err)
	acParams, err := c.app.AcKeeper.Params.Get(ctx)
	require.NoError(t, err)
	msgs := []sdk.Msg{
		&actypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: acParams, Keys: []string{"accreditation_max_entries_per_participation"}},
		&cstypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: c.app.CredentialschemaKeeper.GetParams(ctx), Keys: []string{"credential_schema_schema_max_size"}},
		&dstypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: dsParams, Keys: []string{"council_budget"}},
		&gftypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: c.app.GfKeeper.GetParams(ctx), Keys: []string{"gf_acceptance_grace_min"}},
		&tdtypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: c.app.TrustdepositKeeper.GetParams(ctx), Keys: []string{"network_gas_price"}},
		&vstypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: vsParams, Keys: []string{"vs_creation_fee"}},
		&cotypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: cotypes.NewParams(11), Keys: []string{"corporation_creation_fee"}},
		&ectypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: ectypes.NewParams(12), Keys: []string{"ecosystem_creation_fee"}},
		&detypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: detypes.NewParams(12 * time.Hour), Keys: []string{"vs_account_fee_period"}},
		&ditypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: ditypes.NewParams(13), Keys: []string{"digest_creation_fee"}},
		&xrtypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: xrParams, Keys: []string{"twap_window"}},
	}
	res := c.councilVote(t, corps, []int{0, 1}, msgs...)
	requireExecuted(t, res)

	after := c.app.NewContext(true)
	require.Equal(t, uint64(11), c.app.CoKeeper.GetParams(after).CorporationCreationFee)
	require.Equal(t, uint64(12), c.app.EcosystemKeeper.GetParams(after).EcosystemCreationFee)
	require.Equal(t, 12*time.Hour, c.app.DeKeeper.GetParams(after).VsAccountFeePeriod)
	require.Equal(t, uint64(13), c.app.DiKeeper.GetParams(after).DigestCreationFee)

	carried := map[string]bool{}
	for _, ev := range res.Events {
		if ev.Type == gftypes.EventTypeUpdateModuleParameters || ev.Type == actypes.EventTypeUpdateModuleParameters {
			carried[attr(ev, "msg")] = true
		}
	}
	for _, m := range msgs {
		want, err := c.app.AppCodec().MarshalJSON(m.(proto.Message))
		require.NoError(t, err)
		require.True(t, carried[string(want)], "%T", m)
	}
}

// Create Corporation is not delegable, but executed through a proposal its event carries the message too.
func TestGroupPath_CreateCorporationThroughAProposal(t *testing.T) {
	c, corps := vsChain(t)
	policy, err := codectypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{Threshold: "1", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Hour}})
	require.NoError(t, err)
	ngf, err := c.app.GfKeeper.NetworkGFVersionInForce(c.app.NewContext(true))
	require.NoError(t, err)
	msg := &cotypes.MsgCreateCorporation{
		Signer: corps[1].policy.String(), Members: []cotypes.Member{{Address: corps[1].member().String(), Weight: "1"}},
		DecisionPolicy: policy, Vid: "did:web:created-by-proposal.example", Language: "en", NgfVersion: ngf,
		DocUrl: "https://example.com/cgf.pdf", DocDigestSri: "sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2",
	}
	res := c.block(t, c.asCorp(t, corps[1], msg))
	requireExecuted(t, res.TxResults[0])
	requireMsgEvent(t, c, res.TxResults[0], cotypes.EventTypeCreateCorporation, msg, true)
}

// The validator messages always run through a council or corporation proposal, so their events carry the message.
func TestGroupPath_ValidatorMessagesCarryMsg(t *testing.T) {
	c, corps := seatedChain(t)
	for _, seat := range corps[1:] {
		add := addValidatorMsg(t, seat)
		res := c.councilVote(t, corps, []int{0, 1}, add)
		requireExecuted(t, res)
		requireMsgEvent(t, c, res, poatypes.EventTypeAddValidator, add, true)
		c.block(t)
	}

	remove := &poatypes.MsgRemoveValidator{Authority: app.CouncilAuthority, ValidatorAddress: corps[1].policy.String()}
	res := c.councilVote(t, corps, []int{0, 1}, remove)
	requireExecuted(t, res)
	requireMsgEvent(t, c, res, poatypes.EventTypeRemoveValidator, remove, true)
	c.block(t)

	self := &poatypes.MsgSelfRemoveValidator{ValidatorAddress: corps[2].policy.String()}
	exec := c.block(t, c.asCorp(t, corps[2], self)).TxResults[0]
	requireExecuted(t, exec)
	requireMsgEvent(t, c, exec, poatypes.EventTypeRemoveValidator, self, true)
}

// ownProposalRoute is a test-only non-delegable corporation message, signed by its owner's policy.
type ownProposalRoute struct{ executed []string }

func (r *ownProposalRoute) CreateDog(goCtx context.Context, msg *testdata.MsgCreateDog) (*testdata.MsgCreateDogResponse, error) {
	if err := council.CheckProposal(sdk.UnwrapSDKContext(goCtx), msg.Owner); err != nil {
		return nil, err
	}
	r.executed = append(r.executed, msg.Owner)
	return &testdata.MsgCreateDogResponse{}, nil
}

// A non-delegable message runs only through a proposal of its own corporation:
// not through x/authz, not even inside another corporation's proposal.
func TestGroupPath_NonDelegableOnlyThroughOwnProposal(t *testing.T) {
	c, corps := seatedChain(t)
	route := &ownProposalRoute{}
	testdata.RegisterInterfaces(c.app.InterfaceRegistry())
	testdata.RegisterMsgServer(c.app.MsgServiceRouter(), route)
	a, b, key := corps[1], corps[2], corps[0]
	msgOf := func(co corp) *testdata.MsgCreateDog {
		return &testdata.MsgCreateDog{Owner: co.policy.String(), Dog: &testdata.Dog{Name: "d"}}
	}
	generic := authz.NewGenericAuthorization(sdk.MsgTypeURL(&testdata.MsgCreateDog{}))
	refusal := func(co corp) string { return "must be executed through a proposal of " + co.policy.String() }

	requireExecuted(t, c.block(t, c.asCorp(t, a, msgOf(a))).TxResults[0])
	require.Equal(t, []string{a.policy.String()}, route.executed)

	grant, err := authz.NewMsgGrant(a.policy, key.member(), generic, nil)
	require.NoError(t, err)
	requireExecuted(t, c.block(t, c.asCorp(t, a, grant)).TxResults[0])
	direct := authz.NewMsgExec(key.member(), []sdk.Msg{msgOf(a)})
	res := c.block(t, c.signed(t, key.key, &direct)).TxResults[0]
	require.Equal(t, sdkerrors.ErrUnauthorized.Codespace(), res.Codespace, res.Log)
	require.Equal(t, sdkerrors.ErrUnauthorized.ABCICode(), res.Code, res.Log)
	require.Contains(t, res.Log, refusal(a))

	grant, err = authz.NewMsgGrant(b.policy, a.policy, generic, nil)
	require.NoError(t, err)
	requireExecuted(t, c.block(t, c.asCorp(t, b, grant)).TxResults[0])
	nested := authz.NewMsgExec(a.policy, []sdk.Msg{msgOf(b)})
	res = c.block(t, c.asCorp(t, a, &nested)).TxResults[0]
	require.Zero(t, res.Code, res.Log)
	_, ok := lastProposal(t, res)
	require.False(t, ok, "corporation A's proposal runs no message of corporation B")
	var logs string
	for _, ev := range res.Events {
		if ev.Type == "cosmos.group.v1.EventExec" {
			logs += attr(ev, "logs")
		}
	}
	require.Contains(t, logs, refusal(b))

	requireExecuted(t, c.block(t, c.asCorp(t, b, msgOf(b))).TxResults[0])
	require.Equal(t, []string{a.policy.String(), b.policy.String()}, route.executed)
}

// Grant Sponsorship is not delegable: only a proposal of the sponsor's own group runs it.
func TestGroupPath_GrantSponsorshipOnlyThroughOwnProposal(t *testing.T) {
	c, corps := seatedChain(t)
	a, b, key := corps[1], corps[2], corps[0]
	ctx := c.app.NewContext(true)
	sponsored, err := c.app.CoKeeper.GetCorporationByPolicyAddress(ctx, key.policy.String())
	require.NoError(t, err)
	grantOf := func(co corp) *detypes.MsgGrantSponsorship {
		return &detypes.MsgGrantSponsorship{Signer: co.policy.String(), SponsoredCorporationId: sponsored.Id}
	}
	has := func(co corp) bool {
		sponsor, err := c.app.CoKeeper.GetCorporationByPolicyAddress(c.app.NewContext(true), co.policy.String())
		require.NoError(t, err)
		ok, err := c.app.DeKeeper.Sponsorships.Has(c.app.NewContext(true), collections.Join(sponsor.Id, sponsored.Id))
		require.NoError(t, err)
		return ok
	}
	generic := authz.NewGenericAuthorization(sdk.MsgTypeURL(&detypes.MsgGrantSponsorship{}))
	refusal := func(co corp) string { return "must be executed through a proposal of " + co.policy.String() }

	grant, err := authz.NewMsgGrant(a.policy, key.member(), generic, nil)
	require.NoError(t, err)
	requireExecuted(t, c.block(t, c.asCorp(t, a, grant)).TxResults[0])
	direct := authz.NewMsgExec(key.member(), []sdk.Msg{grantOf(a)})
	res := c.block(t, c.signed(t, key.key, &direct)).TxResults[0]
	require.Equal(t, sdkerrors.ErrUnauthorized.Codespace(), res.Codespace, res.Log)
	require.Equal(t, sdkerrors.ErrUnauthorized.ABCICode(), res.Code, res.Log)
	require.Contains(t, res.Log, refusal(a))
	require.False(t, has(a))

	grant, err = authz.NewMsgGrant(a.policy, b.policy, generic, nil)
	require.NoError(t, err)
	requireExecuted(t, c.block(t, c.asCorp(t, a, grant)).TxResults[0])
	nested := authz.NewMsgExec(b.policy, []sdk.Msg{grantOf(a)})
	res = c.block(t, c.asCorp(t, b, &nested)).TxResults[0]
	require.Zero(t, res.Code, res.Log)
	_, ok := lastProposal(t, res)
	require.False(t, ok, "corporation B's proposal runs no message of corporation A")
	var logs string
	for _, ev := range res.Events {
		if ev.Type == "cosmos.group.v1.EventExec" {
			logs += attr(ev, "logs")
		}
	}
	require.Contains(t, logs, refusal(a))
	require.False(t, has(a))

	res = c.block(t, c.asCorp(t, a, grantOf(a))).TxResults[0]
	requireExecuted(t, res)
	requireMsgEvent(t, c, res, detypes.EventTypeGrantSponsorship, grantOf(a), true)
	require.True(t, has(a))
}

// Set Sponsor is not delegable: only a proposal of the sponsored corporation's own group runs it.
func TestGroupPath_SetSponsorOnlyThroughOwnProposal(t *testing.T) {
	c, corps := seatedChain(t)
	key, a, b := corps[0], corps[1], corps[2]
	ctx := c.app.NewContext(true)
	co, err := c.app.CoKeeper.GetCorporationByPolicyAddress(ctx, a.policy.String())
	require.NoError(t, err)
	sponsor, err := c.app.CoKeeper.GetCorporationByPolicyAddress(ctx, b.policy.String())
	require.NoError(t, err)
	requireExecuted(t, c.block(t, c.asCorp(t, b, &detypes.MsgGrantSponsorship{Signer: b.policy.String(), SponsoredCorporationId: co.Id})).TxResults[0])
	set := &cotypes.MsgSetSponsor{Signer: a.policy.String(), SponsorCorporationId: sponsor.Id}
	elected := func() uint64 {
		got, err := c.app.CoKeeper.GetCorporation(c.app.NewContext(true), co.Id)
		require.NoError(t, err)
		return got.SponsorCorporationId
	}
	generic := authz.NewGenericAuthorization(sdk.MsgTypeURL(set))
	refusal := "must be executed through a proposal of " + a.policy.String()

	grant, err := authz.NewMsgGrant(a.policy, key.member(), generic, nil)
	require.NoError(t, err)
	requireExecuted(t, c.block(t, c.asCorp(t, a, grant)).TxResults[0])
	direct := authz.NewMsgExec(key.member(), []sdk.Msg{set})
	res := c.block(t, c.signed(t, key.key, &direct)).TxResults[0]
	require.Equal(t, sdkerrors.ErrUnauthorized.Codespace(), res.Codespace, res.Log)
	require.Equal(t, sdkerrors.ErrUnauthorized.ABCICode(), res.Code, res.Log)
	require.Contains(t, res.Log, refusal)
	require.Zero(t, elected())

	grant, err = authz.NewMsgGrant(a.policy, b.policy, generic, nil)
	require.NoError(t, err)
	requireExecuted(t, c.block(t, c.asCorp(t, a, grant)).TxResults[0])
	nested := authz.NewMsgExec(b.policy, []sdk.Msg{set})
	res = c.block(t, c.asCorp(t, b, &nested)).TxResults[0]
	require.Zero(t, res.Code, res.Log)
	var logs string
	for _, ev := range res.Events {
		if ev.Type == "cosmos.group.v1.EventExec" {
			logs += attr(ev, "logs")
		}
	}
	require.Contains(t, logs, refusal)
	require.Zero(t, elected())

	res = c.block(t, c.asCorp(t, a, set)).TxResults[0]
	requireExecuted(t, res)
	requireMsgEvent(t, c, res, cotypes.EventTypeSetSponsor, set, true)
	require.Equal(t, sponsor.Id, elected())
}

// A nested group execution runs under its own policy, and an authz MsgExec inside
// the sponsor's own proposal keeps that proposal's policy.
func TestGroupPath_GrantSponsorshipNestedAndThroughOwnAuthz(t *testing.T) {
	c, corps := vsChain(t)
	a := corps[1]
	ctx := c.app.NewContext(true)
	sponsored, err := c.app.CoKeeper.GetCorporationByPolicyAddress(ctx, corps[0].policy.String())
	require.NoError(t, err)
	has := func(policy string) bool {
		sponsor, err := c.app.CoKeeper.GetCorporationByPolicyAddress(c.app.NewContext(true), policy)
		require.NoError(t, err)
		ok, err := c.app.DeKeeper.Sponsorships.Has(c.app.NewContext(true), collections.Join(sponsor.Id, sponsored.Id))
		require.NoError(t, err)
		return ok
	}

	// S's only member is A's policy, so A's proposal can submit and execute S's proposal.
	policy, err := codectypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{Threshold: "1", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Hour}})
	require.NoError(t, err)
	ngf, err := c.app.GfKeeper.NetworkGFVersionInForce(ctx)
	require.NoError(t, err)
	create := &cotypes.MsgCreateCorporation{
		Signer: a.policy.String(), Members: []cotypes.Member{{Address: a.policy.String(), Weight: "1"}},
		DecisionPolicy: policy, Vid: "did:web:nested-sponsor.example", Language: "en", NgfVersion: ngf,
		DocUrl: "https://example.com/cgf.pdf", DocDigestSri: "sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2",
	}
	res := c.block(t, c.asCorp(t, a, create)).TxResults[0]
	requireExecuted(t, res)
	var s string
	for _, ev := range res.Events {
		if ev.Type == cotypes.EventTypeCreateCorporation {
			s = attr(ev, cotypes.AttributeKeyPolicyAddress)
		}
	}
	require.NotEmpty(t, s)

	inner := &group.MsgSubmitProposal{GroupPolicyAddress: s, Proposers: []string{a.policy.String()}, Title: "t", Summary: "s", Exec: group.Exec_EXEC_TRY}
	require.NoError(t, inner.SetMsgs([]sdk.Msg{&detypes.MsgGrantSponsorship{Signer: s, SponsoredCorporationId: sponsored.Id}}))
	res = c.block(t, c.asCorp(t, a, inner)).TxResults[0]
	requireExecuted(t, res)
	require.True(t, has(s), "S's nested proposal runs S's message")

	self := authz.NewMsgExec(a.policy, []sdk.Msg{&detypes.MsgGrantSponsorship{Signer: a.policy.String(), SponsoredCorporationId: sponsored.Id}})
	res = c.block(t, c.asCorp(t, a, &self)).TxResults[0]
	requireExecuted(t, res)
	require.True(t, has(a.policy.String()), "an authz MsgExec inside A's own proposal keeps A's policy")
}
