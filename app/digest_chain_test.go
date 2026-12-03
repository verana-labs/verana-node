package app_test

import (
	"bytes"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"testing"
	"time"

	"cosmossdk.io/collections"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/cosmos-group"

	ditypes "github.com/verana-labs/verana-node/x/di/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// digestEntry writes service entry 100+corpID of corporation corpID, under which it stores digests.
func digestEntry(t *testing.T, c *liveChain, corpID uint64) uint64 {
	t.Helper()
	ctx := c.app.NewNextBlockContext(cmtproto.Header{ChainID: "council-test", Height: c.height + 1, Time: c.now.Add(time.Second)})
	id := 100 + corpID
	require.NoError(t, c.app.VsKeeper.VerifiableServices.Set(ctx, id, vstypes.VerifiableServiceRecord{
		CorporationId: corpID, Vid: fmt.Sprintf("did:web:digest%d.example", corpID), Created: ctx.BlockTime().Unix(),
	}))
	c.block(t)
	return id
}

func sha384(s string) []byte {
	d := sha512.Sum384([]byte(s))
	return d[:]
}

// Store and Revoke Digest executed by a corporation's group through MsgExec.
func TestDigest_GroupProposal(t *testing.T) {
	c, corps := seatedChain(t)
	a, co := c.app, corps[1]
	policy := co.policy.String()
	vsID := digestEntry(t, c, 2)

	exec := func(msg sdk.Msg) *abci.ExecTxResult {
		t.Helper()
		submit := &group.MsgSubmitProposal{GroupPolicyAddress: policy, Proposers: []string{co.member().String()}, Title: "t", Summary: "s"}
		require.NoError(t, submit.SetMsgs([]sdk.Msg{msg}))
		res := c.block(t, c.signed(t, co.key, submit))
		require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
		id, _ := lastProposal(t, res.TxResults[0])
		res = c.block(t, c.signed(t, co.key, &group.MsgVote{ProposalId: id, Voter: co.member().String(), Option: group.VOTE_OPTION_YES}))
		require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
		res = c.block(t, c.signed(t, co.key, &group.MsgExec{ProposalId: id, Executor: co.member().String()}))
		require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
		return res.TxResults[0]
	}
	event := func(res *abci.ExecTxResult, typ string) abci.Event {
		t.Helper()
		for _, ev := range res.Events {
			if ev.Type == typ {
				return ev
			}
		}
		require.Failf(t, "event not emitted", typ)
		return abci.Event{}
	}

	d := bytes.Repeat([]byte{7}, 48)
	exp := c.now.Add(time.Hour)
	res := exec(&ditypes.MsgStoreDigest{Corporation: policy, Signer: policy, VsId: vsID, Digest: d, Expires: &exp})
	_, ok := lastProposal(t, res)
	require.True(t, ok)
	require.Contains(t, attr(event(res, ditypes.EventTypeStoreDigest), "msg"), fmt.Sprintf(`"vs_id":"%d"`, vsID))
	got, err := a.DiKeeper.Digests.Get(a.NewContext(true), d)
	require.NoError(t, err)
	require.Equal(t, ditypes.DigestRecord{VsId: vsID, Created: got.Created, Expires: exp.Unix()}, got)

	// The group path names no accreditation.
	res = exec(&ditypes.MsgRevokeDigest{Corporation: policy, Signer: policy, Digest: d, AccreditationId: 3})
	_, ok = lastProposal(t, res)
	require.False(t, ok)
	require.Contains(t, attr(event(res, "cosmos.group.v1.EventExec"), "logs"), "accreditation_id is only given by a VS account")

	res = exec(&ditypes.MsgRevokeDigest{Corporation: policy, Signer: policy, Digest: d})
	_, ok = lastProposal(t, res)
	require.True(t, ok)
	require.Contains(t, attr(event(res, ditypes.EventTypeRevokeDigest), "msg"), base64.StdEncoding.EncodeToString(d))
	got, err = a.DiKeeper.Digests.Get(a.NewContext(true), d)
	require.NoError(t, err)
	require.NotZero(t, got.Revoked)
}

// A queue key whose entry is gone is skipped at the end of the block, and the chain goes on.
func TestDigestExpiry_SkipsADanglingKey(t *testing.T) {
	c, _ := seatedChain(t)
	a := c.app
	ctx := a.NewNextBlockContext(cmtproto.Header{ChainID: "council-test", Height: c.height + 1, Time: c.now.Add(time.Second)})
	until := c.now.Add(2 * time.Second)
	kept, dangling := bytes.Repeat([]byte{1}, 48), bytes.Repeat([]byte{2}, 48)
	require.NoError(t, a.DiKeeper.StoreCredentialDigest(ctx, kept, 50, 11, until))
	require.NoError(t, a.DiKeeper.ExpiryQueue.Set(ctx, collections.Join(uint64(until.Unix()), dangling)))
	c.block(t)

	res := c.block(t)
	expired := eventsOfType(res, ditypes.EventTypeExpireDigest)
	require.Len(t, expired, 1)
	require.Equal(t, base64.StdEncoding.EncodeToString(kept), attr(expired[0], ditypes.AttributeKeyDigest))
	skipped := eventsOfType(res, ditypes.EventTypeExpireDigestSkipped)
	require.Len(t, skipped, 1)
	require.Equal(t, base64.StdEncoding.EncodeToString(dangling), attr(skipped[0], ditypes.AttributeKeyDigest))
	require.Equal(t, ditypes.ErrDigestNotFound.Error(), attr(skipped[0], ditypes.AttributeKeyError))
	require.Empty(t, eventsOfType(c.block(t), ditypes.EventTypeExpireDigestSkipped), "a dropped key is not retried")
}

func TestInitChain_RefusesADuplicateDigest(t *testing.T) {
	a := newTestApp(t)
	gs, _ := councilGenesis(t, a, 3)
	d := ditypes.Digest{Digest: bytes.Repeat([]byte{1}, 48), VsId: 1, Created: time.Unix(1, 0).UTC()}
	mutate(t, a, gs, ditypes.ModuleName, func(g *ditypes.GenesisState) { g.Digests = []ditypes.Digest{d, d} })
	require.PanicsWithError(t, "failed to initialize di genesis state: digest 1: duplicate", func() { _ = initChain(t, a, gs) })
}
