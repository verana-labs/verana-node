package app_test

import (
	"strings"
	"testing"

	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/app"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func TestProposal_TdUpdateParamsAtExecution(t *testing.T) {
	c, corps := seatedChain(t)
	td := c.app.TrustdepositKeeper
	params := td.GetParams(c.app.NewContext(true))

	pending := math.LegacyMustNewDecFromStr("0.005")
	res := c.councilVote(t, corps, []int{0, 1}, &tdtypes.MsgUpdateParams{Authority: app.CouncilAuthority, Params: params, PendingTuDecayRate: &pending})
	_, ok := lastProposal(t, res)
	require.True(t, ok)
	ctx := c.app.NewContext(true)
	got, found, err := td.GetPendingTuDecayRate(ctx)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, pending, got)
	require.Equal(t, params, td.GetParams(ctx))

	immutable := params
	immutable.EpochLength = 0
	res = c.councilVote(t, corps, []int{0, 1}, &tdtypes.MsgUpdateParams{Authority: app.CouncilAuthority, Params: immutable})
	_, ok = lastProposal(t, res)
	require.False(t, ok)
	require.Contains(t, execLogs(res), tdtypes.ErrImmutableParam.Error())
	require.Equal(t, params, td.GetParams(c.app.NewContext(true)))
}

func TestUpdateParams_SignerRefusedBeforeRanges(t *testing.T) {
	c, corps := seatedChain(t)
	p := cstypes.DefaultParams()
	p.CredentialSchemaSchemaMaxSize = 0
	res := c.block(t, c.signed(t, corps[0].key, &cstypes.MsgUpdateParams{Authority: corps[0].member().String(), Params: p}))
	require.Equal(t, cstypes.ErrInvalidSigner.ABCICode(), res.TxResults[0].Code, res.TxResults[0].Log)
	require.Equal(t, cstypes.ModuleName, res.TxResults[0].Codespace)
}

// execLogs joins the logs of the group executions in a tx.
func execLogs(res *abci.ExecTxResult) string {
	var logs []string
	for _, ev := range res.Events {
		if ev.Type == "cosmos.group.v1.EventExec" {
			logs = append(logs, attr(ev, "logs"))
		}
	}
	return strings.Join(logs, "; ")
}
