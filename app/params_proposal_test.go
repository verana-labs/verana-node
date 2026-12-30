package app_test

import (
	"strings"
	"testing"

	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/verana-labs/verana-node/app"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func TestProposal_TdUpdateParamsAtExecution(t *testing.T) {
	c, corps := seatedChain(t)
	td := c.app.TrustdepositKeeper
	params := td.GetParams(c.app.NewContext(true))

	pending := math.LegacyMustNewDecFromStr("0.005")
	next := params
	next.TuDecayRate = pending
	res := c.councilVote(t, corps, []int{0, 1}, &tdtypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: next, Keys: []string{"tu_decay_rate"}})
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
	res = c.councilVote(t, corps, []int{0, 1}, &tdtypes.MsgUpdateParams{Signer: app.CouncilAuthority, Params: immutable, Keys: []string{"epoch_length"}})
	_, ok = lastProposal(t, res)
	require.False(t, ok)
	require.Contains(t, execLogs(res), tdtypes.ErrImmutableParam.Error())
	require.Equal(t, params, td.GetParams(c.app.NewContext(true)))
}

func TestProposal_TdUpdateParamsFromOneSnapshot(t *testing.T) {
	c, corps := seatedChain(t)
	td := c.app.TrustdepositKeeper
	snapshot := td.GetParams(c.app.NewContext(true))

	gas := snapshot
	gas.NetworkGasPrice = snapshot.NetworkGasPrice.MulInt64(2)
	rate := snapshot
	rate.TrustDepositRate = math.LegacyMustNewDecFromStr("0.1")
	for _, m := range []*tdtypes.MsgUpdateParams{
		{Signer: app.CouncilAuthority, Params: gas, Keys: []string{"network_gas_price"}},
		{Signer: app.CouncilAuthority, Params: rate, Keys: []string{"trust_deposit_rate"}},
	} {
		_, ok := lastProposal(t, c.councilVote(t, corps, []int{0, 1}, m))
		require.True(t, ok)
	}

	want := snapshot
	want.NetworkGasPrice = gas.NetworkGasPrice
	want.TrustDepositRate = rate.TrustDepositRate
	require.Equal(t, want, td.GetParams(c.app.NewContext(true)))
}

// A client may leave an unset decimal out of the message or write it as an empty string: both arrive as zero.
func TestProposal_UnsetDecimalIsZero(t *testing.T) {
	for name, params := range map[string][]byte{
		"no params": nil,
		"absent":    {},
		"empty":     protowire.AppendString(protowire.AppendTag(nil, 1, protowire.BytesType), ""),
	} {
		t.Run(name, func(t *testing.T) {
			c, corps := seatedChain(t)
			td := c.app.TrustdepositKeeper
			require.True(t, td.GetParams(c.app.NewContext(true)).TrustDepositRate.IsPositive())

			msg := protowire.AppendString(protowire.AppendTag(nil, 1, protowire.BytesType), app.CouncilAuthority)
			if params != nil {
				msg = protowire.AppendBytes(protowire.AppendTag(msg, 2, protowire.BytesType), params)
			}
			msg = protowire.AppendString(protowire.AppendTag(msg, 4, protowire.BytesType), "trust_deposit_rate")
			proposal := councilProposal(t, corps[0])
			proposal.Messages = []*codectypes.Any{{TypeUrl: sdk.MsgTypeURL(&tdtypes.MsgUpdateParams{}), Value: msg}}
			res := c.block(t, c.asCorp(t, corps[0], proposal))
			require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
			id, ok := lastProposal(t, res.TxResults[0])
			require.True(t, ok)
			require.True(t, c.voteAndExec(t, corps, []int{0, 1}, id))
			require.Equal(t, math.LegacyZeroDec(), td.GetParams(c.app.NewContext(true)).TrustDepositRate)
		})
	}
}

func TestUpdateParams_SignerRefusedBeforeRanges(t *testing.T) {
	c, corps := seatedChain(t)
	p := cstypes.DefaultParams()
	p.CredentialSchemaSchemaMaxSize = 0
	res := c.block(t, c.signed(t, corps[0].key, &cstypes.MsgUpdateParams{Signer: corps[0].member().String(), Params: p, Keys: []string{"credential_schema_schema_max_size"}}))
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
