package app_test

import (
	"testing"

	abci "github.com/cometbft/cometbft/abci/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/cosmos-group"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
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

func TestGroupPath_StoreDigestThroughSubmitVoteExec(t *testing.T) {
	c, corps := seatedChain(t)
	co := corps[1]
	msg := &ditypes.MsgStoreDigest{Corporation: co.policy.String(), Signer: co.policy.String(), Digest: "sha384-group-path"}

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
	c, corps := seatedChain(t)
	co := corps[1]
	policy := co.policy.String()
	delegate := sdk.AccAddress("group_path_delegate_").String()

	cases := []struct {
		eventType string
		msg       sdk.Msg
	}{
		{ectypes.EventTypeCreateEcosystem, &ectypes.MsgCreateEcosystem{
			Corporation: policy, Signer: policy, Did: "did:example:eco-group", Language: "en",
			DocUrl: "https://example.com/egf.pdf", DocDigestSri: "sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M26",
		}},
		{detypes.EventTypeGrantDelegateAuthorization, &detypes.MsgGrantDelegateAuthorization{
			Corporation: policy, Signer: policy, Grantee: delegate, MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST},
			AuthzSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 100)),
		}},
		{cotypes.EventTypeUpdateCorporation, &cotypes.MsgUpdateCorporation{Corporation: policy, Signer: policy, Did: "did:example:corp1-moved"}},
		{gftypes.EventTypeAddGFDocument, &gftypes.MsgAddGovernanceFrameworkDocument{
			Corporation: policy, Signer: policy, EcosystemId: 1, DocLanguage: "en", DocUrl: "https://example.com/egf-v2.pdf",
			DocDigestSri: "sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M26", Version: 2,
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
	msg := &ditypes.MsgStoreDigest{Corporation: corps[2].policy.String(), Signer: corps[1].policy.String(), Digest: "sha384-other-corporation"}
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

	msg := &ditypes.MsgStoreDigest{Corporation: policy, Signer: delegate.member().String(), Digest: "sha384-by-delegate"}
	res = c.block(t, c.signed(t, delegate.key, msg))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	requireMsgEvent(t, c, res.TxResults[0], ditypes.EventTypeStoreDigest, msg, false)
}
