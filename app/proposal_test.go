package app

import (
	"testing"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"
	"github.com/stretchr/testify/require"

	dstypes "github.com/verana-labs/verana-node/x/ds/types"
)

const proposalMaxTxBytes = 22020096

func (e *feeGranterEnv) checkTx(t *testing.T, bz []byte) {
	t.Helper()
	res, err := e.app.CheckTx(&abci.RequestCheckTx{Tx: bz, Type: abci.CheckTxType_New})
	require.NoError(t, err)
	require.Zero(t, res.Code, res.Log)
}

func (e *feeGranterEnv) prepareProposal(t *testing.T, maxTxBytes int64, txs ...[]byte) [][]byte {
	t.Helper()
	res, err := e.app.PrepareProposal(&abci.RequestPrepareProposal{
		Height: e.height + 1, Time: e.now, Txs: txs, MaxTxBytes: maxTxBytes,
	})
	require.NoError(t, err)
	return res.Txs
}

// drainPair is a send of op's whole balance, then a large self-paid op transaction that passes CheckTx.
func (e *feeGranterEnv) drainPair(t *testing.T) (drain, giant []byte) {
	t.Helper()
	payer := e.opAddr()
	drain = e.signedTxWith(t, e.op, nil, envGas, uvnaCoins(envFee),
		&banktypes.MsgSend{FromAddress: payer.String(), ToAddress: e.other.String(), Amount: uvnaCoins(e.uvna(payer) - envFee)})
	e.checkTx(t, drain)
	const giantGas = 90_000_000
	giant = e.signedTxWith(t, e.op, nil, giantGas, uvnaCoins(giantGas/4),
		&banktypes.MsgSend{FromAddress: payer.String(), ToAddress: e.other.String(), Amount: uvnaCoins(1)})
	e.checkTx(t, giant)
	return drain, giant
}

// NET-FEE-2: a transaction whose payer an earlier transaction of the block drains passes CheckTx but
// is left out of the proposal; a transaction that pays and then fails in its messages stays.
func TestPrepareProposal_LeavesOutDrainedPayer(t *testing.T) {
	e := newFeeGranterEnv(t)
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	payer := e.opAddr()
	balance, pool0 := e.uvna(payer), e.uvna(pool)

	drain, giant := e.drainPair(t)
	failing := e.signedTxWith(t, e.exec, nil, envGas, uvnaCoins(envFee),
		&banktypes.MsgSend{FromAddress: e.execAddr().String(), ToAddress: e.other.String(), Amount: uvnaCoins(2 * balance)})
	e.checkTx(t, failing)

	txs := e.prepareProposal(t, proposalMaxTxBytes, drain, giant, failing)
	require.Equal(t, [][]byte{drain, failing}, txs)

	res := e.finalize(t, txs...)
	require.Zero(t, res[0].Code, res[0].Log)
	require.Equal(t, sdkerrors.ErrInsufficientFunds.ABCICode(), res[1].Code, res[1].Log)
	require.Equal(t, pool0+2*envFee, e.uvna(pool), "every included transaction paid")
	require.Zero(t, e.uvna(payer))
}

// The proposal keeps the default byte and gas limits, counting only the transactions it keeps.
func TestPrepareProposal_KeepsBlockLimits(t *testing.T) {
	e := newFeeGranterEnv(t)
	send := func(from sdk.AccAddress) sdk.Msg {
		return &banktypes.MsgSend{FromAddress: from.String(), ToAddress: e.other.String(), Amount: uvnaCoins(1)}
	}
	const bigGas = 60_000_000
	bigA := e.signedTxWith(t, e.op, nil, bigGas, uvnaCoins(bigGas/4), send(e.opAddr()))
	e.checkTx(t, bigA)
	bigB := e.signedTxWith(t, e.exec, nil, bigGas, uvnaCoins(bigGas/4), send(e.execAddr()))
	e.checkTx(t, bigB)
	small := e.signedTxWith(t, e.op, nil, envGas, uvnaCoins(envFee), send(e.opAddr()))
	e.checkTx(t, small)

	require.Equal(t, [][]byte{bigA, small}, e.prepareProposal(t, proposalMaxTxBytes, bigA, bigB, small), "block gas")
	require.Equal(t, [][]byte{bigA}, e.prepareProposal(t, int64(len(bigA)+len(small)), bigA, bigB, small), "block bytes")
	require.Equal(t, [][]byte{bigA, small}, e.prepareProposal(t, proposalMaxTxBytes, bigA, []byte("not a tx"), bigB, small), "undecodable")
}

// Past the time budget the proposal stops selecting and holds the transactions selected so far.
func TestPrepareProposal_StopsAtTheTimeBudget(t *testing.T) {
	e := newFeeGranterEnv(t)
	send := func(from sdk.AccAddress) sdk.Msg {
		return &banktypes.MsgSend{FromAddress: from.String(), ToAddress: e.other.String(), Amount: uvnaCoins(1)}
	}
	first := e.signedTxWith(t, e.op, nil, envGas, uvnaCoins(envFee), send(e.opAddr()))
	e.checkTx(t, first)
	second := e.signedTxWith(t, e.exec, nil, envGas, uvnaCoins(envFee), send(e.execAddr()))
	e.checkTx(t, second)
	require.Equal(t, [][]byte{first, second}, e.prepareProposal(t, proposalMaxTxBytes, first, second))

	// each reading is 3/5 of the budget after the last: the budget runs out once the first transaction is replayed
	now := time.Now()
	proposalClock = func() time.Time {
		now = now.Add(proposalReplayBudget * 3 / 5)
		return now
	}
	t.Cleanup(func() { proposalClock = time.Now })
	require.Equal(t, [][]byte{first}, e.prepareProposal(t, proposalMaxTxBytes, first, second))
}

// At an upgrade height the replay would run before the migrations: the default selection applies.
func TestPrepareProposal_DefaultSelectionAtUpgradeHeight(t *testing.T) {
	e := newFeeGranterEnv(t)
	require.NoError(t, e.app.UpgradeKeeper.ScheduleUpgrade(e.nextBlockCtx(), upgradetypes.Plan{Name: "next", Height: e.height + 2}))
	e.finalize(t)

	drain, giant := e.drainPair(t)
	require.Equal(t, [][]byte{drain, giant}, e.prepareProposal(t, proposalMaxTxBytes, drain, giant))
}
