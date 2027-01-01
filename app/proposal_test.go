package app

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"sync/atomic"
	"testing"
	"time"

	sdkmath "cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	poolkeeper "github.com/cosmos/cosmos-sdk/x/protocolpool/keeper"
	pooltypes "github.com/cosmos/cosmos-sdk/x/protocolpool/types"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"
	"github.com/stretchr/testify/require"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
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

// At an upgrade height the replay would run before the migrations and no fee can be checked: the block is empty.
func TestPrepareProposal_EmptyAtUpgradeHeight(t *testing.T) {
	e := newFeeGranterEnv(t)
	require.NoError(t, e.app.UpgradeKeeper.ScheduleUpgrade(e.nextBlockCtx(), upgradetypes.Plan{Name: "next", Height: e.height + 2}))
	e.finalize(t)

	drain, giant := e.drainPair(t)
	require.Empty(t, e.prepareProposal(t, proposalMaxTxBytes, drain, giant))
}

// A panic in the selection gives an empty block, never the unchecked candidates.
func TestPrepareProposal_EmptyOnPanic(t *testing.T) {
	e := newFeeGranterEnv(t)
	drain, giant := e.drainPair(t)
	proposalClock = func() time.Time { panic("clock") }
	t.Cleanup(func() { proposalClock = time.Now })
	require.Empty(t, e.prepareProposal(t, proposalMaxTxBytes, drain, giant))
}

// A failing BeginBlock leaves nothing to replay on: the proposer offers an empty block and only that is accepted.
func TestProposal_EmptyWhenBeginBlockFails(t *testing.T) {
	for name, breakPool := range map[string]func(sdk.Context, *App) error{
		"panics": func(ctx sdk.Context, a *App) error {
			params, err := a.ProtocolPoolKeeper.Params.Get(ctx)
			params.DistributionFrequency = 0
			return errors.Join(err, a.ProtocolPoolKeeper.Params.Set(ctx, params))
		},
		"returns an error": func(ctx sdk.Context, a *App) error { return a.ProtocolPoolKeeper.Params.Remove(ctx) },
	} {
		t.Run(name, func(t *testing.T) {
			e := newFeeGranterEnv(t)
			drain, giant := e.drainPair(t)
			ctx := e.app.NewUncachedContext(false, cmtproto.Header{ChainID: feeGranterChainID, Height: e.height, Time: e.now})
			require.NoError(t, breakPool(ctx, e.app))

			require.Empty(t, e.prepareProposal(t, proposalMaxTxBytes, drain, giant))
			require.False(t, e.processProposal(t, drain))
			// the handler alone: the optimistic execution an acceptance starts would fail as FinalizeBlock does
			res, err := e.app.newProcessProposalHandler()(ctx, &abci.RequestProcessProposal{Height: e.height + 1, Time: e.now})
			require.NoError(t, err)
			require.Equal(t, abci.ResponseProcessProposal_ACCEPT, res.Status)
		})
	}
}

// NET-FEE-2: the replay runs on the state BeginBlock leaves, so a credit it makes counts before the fees.
func TestProposal_ReplayRunsBeginBlock(t *testing.T) {
	e := newFeeGranterEnv(t)
	payer := e.opAddr()
	const before, credit = 3 * envFee, 10 * envFee
	ctx := e.nextBlockCtx()
	require.NoError(t, e.app.ProtocolPoolKeeper.Params.Set(ctx,
		pooltypes.Params{EnabledDistributionDenoms: []string{"uvna"}, DistributionFrequency: 1}))
	_, err := poolkeeper.NewMsgServerImpl(e.app.ProtocolPoolKeeper).CreateContinuousFund(ctx, &pooltypes.MsgCreateContinuousFund{
		Authority: CouncilAuthority, Recipient: payer.String(), Percentage: sdkmath.LegacyOneDec(),
	})
	require.NoError(t, err)
	require.NoError(t, e.app.BankKeeper.SendCoins(ctx, payer, e.other, uvnaCoins(e.uvna(payer)-before)))
	e.finalize(t)
	escrow := authtypes.NewModuleAddress(pooltypes.ProtocolPoolEscrowAccount)
	res := e.finalize(t, e.signedTxWith(t, e.exec, nil, envGas, uvnaCoins(envFee),
		&banktypes.MsgSend{FromAddress: e.execAddr().String(), ToAddress: escrow.String(), Amount: uvnaCoins(credit)}))
	require.Zero(t, res[0].Code, res[0].Log)

	// the first transaction needs the credit and leaves less than a fee
	first := e.signedTxAt(t, e.op, nil, 0, envGas, uvnaCoins(envFee),
		&banktypes.MsgSend{FromAddress: payer.String(), ToAddress: e.other.String(), Amount: uvnaCoins(before + credit - envFee - 1)})
	second := e.signedTxAt(t, e.op, nil, 1, envGas, uvnaCoins(envFee),
		&banktypes.MsgSend{FromAddress: payer.String(), ToAddress: e.other.String(), Amount: uvnaCoins(1)})
	require.Equal(t, [][]byte{first}, e.prepareProposal(t, proposalMaxTxBytes, first, second))
	require.False(t, e.processProposal(t, first, second))
	require.True(t, e.processProposal(t, first))
	res = e.finalize(t, first)
	require.Zero(t, res[0].Code, res[0].Log)
}

// A normal block and an epoch-boundary block are both proposed and accepted.
func TestProposal_EpochBoundaryBlock(t *testing.T) {
	e := newFeeGranterEnv(t)
	closed := func() uint64 {
		epoch, err := e.app.TrustdepositKeeper.LastClosedEpoch.Get(e.app.NewContext(true))
		if err != nil {
			return 0
		}
		return epoch + 1
	}
	send := &banktypes.MsgSend{FromAddress: e.opAddr().String(), ToAddress: e.other.String(), Amount: uvnaCoins(1)}
	for _, after := range []time.Duration{time.Second, 400 * 24 * time.Hour} {
		e.now = e.now.Add(after)
		was := closed()
		tx := e.signedTxWith(t, e.op, nil, envGas, uvnaCoins(envFee), send)
		built := e.prepareProposal(t, proposalMaxTxBytes, tx)
		require.Equal(t, [][]byte{tx}, built)
		require.True(t, e.processProposal(t, built...))
		res := e.finalize(t, built...)
		require.Zero(t, res[0].Code, res[0].Log)
		require.Equal(t, after > time.Hour, closed() > was, "boundary after %s", after)
	}
}

// With a missed vote and an equivocation in the request, the block after a replay has the app hash of a node that
// never ran the proposal handlers.
func TestProposal_ReplayLeavesNoTrace(t *testing.T) {
	e, gen := newFeeGranterGenesis(t)
	other, _ := newFeeGranterGenesis(t)
	control := *e
	control.app = other.app
	for _, env := range []*feeGranterEnv{e, &control} {
		require.NoError(t, env.initChain(gen))
		env.finalize(t)
		env.seed(t)
	}

	validators, err := e.app.StakingKeeper.GetAllValidators(e.app.NewContext(true))
	require.NoError(t, err)
	require.Len(t, validators, 1)
	consAddr, err := validators[0].GetConsAddr()
	require.NoError(t, err)
	val := abci.Validator{Address: consAddr, Power: 1}
	evidence := []abci.Misbehavior{{
		Type: abci.MisbehaviorType_DUPLICATE_VOTE, Validator: val, Height: e.height, Time: e.now, TotalVotingPower: 1,
	}}
	const absent = cmtproto.BlockIDFlagAbsent
	send := e.signedTx(t, e.exec, nil, &banktypes.MsgSend{FromAddress: e.execAddr().String(), ToAddress: e.other.String(), Amount: uvnaCoins(1)})

	height, hash := e.height+1, []byte("replay-leaves-no-trace")
	built, err := e.app.PrepareProposal(&abci.RequestPrepareProposal{
		Height: height, Time: e.now, Txs: [][]byte{send}, MaxTxBytes: proposalMaxTxBytes, Misbehavior: evidence,
		LocalLastCommit: abci.ExtendedCommitInfo{Votes: []abci.ExtendedVoteInfo{{Validator: val, BlockIdFlag: absent}}},
	})
	require.NoError(t, err)
	require.Equal(t, [][]byte{send}, built.Txs)
	commit := abci.CommitInfo{Votes: []abci.VoteInfo{{Validator: val, BlockIdFlag: absent}}}
	accepted, err := e.app.ProcessProposal(&abci.RequestProcessProposal{
		Height: height, Time: e.now, Txs: built.Txs, Hash: hash, Misbehavior: evidence, ProposedLastCommit: commit,
	})
	require.NoError(t, err)
	require.Equal(t, abci.ResponseProcessProposal_ACCEPT, accepted.Status)

	var hashes [][]byte
	for _, env := range []*feeGranterEnv{e, &control} {
		res, err := env.app.FinalizeBlock(&abci.RequestFinalizeBlock{
			Height: height, Time: env.now, Txs: built.Txs, Hash: hash, Misbehavior: evidence, DecidedLastCommit: commit,
		})
		require.NoError(t, err)
		require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
		_, err = env.app.Commit()
		require.NoError(t, err)
		jailed, err := env.app.StakingKeeper.GetAllValidators(env.app.NewContext(true))
		require.NoError(t, err)
		require.True(t, jailed[0].Jailed, "the evidence took effect")
		hashes = append(hashes, res.AppHash)
	}
	require.Equal(t, hashes[1], hashes[0])
}

var proposalHashes atomic.Uint64

// processProposal reports whether the app accepts a proposal of txs for the next block; each proposal has its
// own hash, so that no accepted one is taken for another by optimistic execution.
func (e *feeGranterEnv) processProposal(t *testing.T, txs ...[]byte) bool {
	t.Helper()
	height := e.height + 1
	res, err := e.app.ProcessProposal(&abci.RequestProcessProposal{
		Height: height, Time: e.now, Txs: txs, Hash: []byte(fmt.Sprintf("proposal-%d", proposalHashes.Add(1))),
	})
	require.NoError(t, err)
	// PrepareProposal waits for the optimistic execution an accepted proposal starts, before the home is removed.
	t.Cleanup(func() { _, _ = e.app.PrepareProposal(&abci.RequestPrepareProposal{Height: height, Time: e.now}) })
	return res.Status == abci.ResponseProcessProposal_ACCEPT
}

// NET-FEE-2: a block whose later transaction is left unpaid by an earlier one is rejected, a block where every
// transaction pays its fee is accepted, whether the messages of a transaction succeed or not.
func TestProcessProposal_RejectsUnpaidTx(t *testing.T) {
	e := newFeeGranterEnv(t)
	payer := e.opAddr()
	drain, giant := e.drainPair(t)
	failing := e.signedTxWith(t, e.exec, nil, envGas, uvnaCoins(envFee),
		&banktypes.MsgSend{FromAddress: e.execAddr().String(), ToAddress: e.other.String(), Amount: uvnaCoins(2 * e.uvna(payer))})

	require.True(t, e.processProposal(t, drain))
	require.False(t, e.processProposal(t, drain, giant), "the drained payer cannot pay the second transaction")
	require.False(t, e.processProposal(t, giant, drain, giant), "the same transaction twice, the second at a stale sequence")
	require.True(t, e.processProposal(t, drain, failing), "a transaction that pays and then fails is a paying one")
	require.True(t, e.processProposal(t))
}

func TestProcessProposal_RejectsLowFee(t *testing.T) {
	e := newFeeGranterEnv(t)
	send := &banktypes.MsgSend{FromAddress: e.opAddr().String(), ToAddress: e.other.String(), Amount: uvnaCoins(1)}
	require.True(t, e.processProposal(t, e.signedTxWith(t, e.op, nil, envGas, uvnaCoins(envFee), send)))
	require.False(t, e.processProposal(t, e.signedTxWith(t, e.op, nil, envGas, uvnaCoins(envFee-1), send)))
}

func TestProcessProposal_RejectsUndecodableTx(t *testing.T) {
	e := newFeeGranterEnv(t)
	send := e.signedTxWith(t, e.op, nil, envGas, uvnaCoins(envFee), &banktypes.MsgSend{FromAddress: e.opAddr().String(), ToAddress: e.other.String(), Amount: uvnaCoins(1)})
	require.True(t, e.processProposal(t, send))
	require.False(t, e.processProposal(t, send, []byte("not a tx")))
}

// The transactions of a block declare at most the block gas.
func TestProcessProposal_RejectsBlockGasOverflow(t *testing.T) {
	e := newFeeGranterEnv(t)
	send := func(from sdk.AccAddress) sdk.Msg {
		return &banktypes.MsgSend{FromAddress: from.String(), ToAddress: e.other.String(), Amount: uvnaCoins(1)}
	}
	const bigGas = 60_000_000
	bigA := e.signedTxWith(t, e.op, nil, bigGas, uvnaCoins(bigGas/4), send(e.opAddr()))
	bigB := e.signedTxWith(t, e.exec, nil, bigGas, uvnaCoins(bigGas/4), send(e.execAddr()))
	small := e.signedTxWith(t, e.exec, nil, envGas, uvnaCoins(envFee), send(e.execAddr()))
	require.True(t, e.processProposal(t, bigA, small))
	require.False(t, e.processProposal(t, bigA, bigB))
	huge := e.signedTxWith(t, e.exec, nil, math.MaxUint64, sdk.NewCoins(sdk.NewCoin("uvna", sdkmath.NewIntFromUint64(math.MaxUint64).QuoRaw(4).AddRaw(1))), send(e.execAddr()))
	require.False(t, e.processProposal(t, bigA, huge), "the sum of the gas limits does not wrap")
}

// NET-FEE-3: a fee-granted transaction over the gas cap does not pay, so its block is rejected.
func TestProcessProposal_RejectsGasCapOverrun(t *testing.T) {
	e := newCorpMsgEnv(t)
	send := e.send()
	require.True(t, e.processProposal(t, e.signedTxWith(t, e.exec, e.corp, envGas, uvnaCoins(envFee), send)))
	require.False(t, e.processProposal(t, e.signedTxWith(t, e.exec, e.corp, envGas+4, uvnaCoins(envFee+1), send)))
}

// An earlier transaction that uses up the sponsor allowance leaves a later one to the corporation, which pays:
// the block holds two paying transactions.
func TestProcessProposal_SponsorFallbackAfterEarlierDraw(t *testing.T) {
	e := newCorpMsgEnv(t)
	sponsor := e.withSponsor(t, detypes.Sponsorship{CoversFees: true}, &feegrant.BasicAllowance{SpendLimit: vna(envFee + 100)}, vna(1_000_000))
	ctx := e.nextBlockCtx()
	require.NoError(t, e.app.FeeGrantKeeper.GrantAllowance(ctx, e.corp, e.opAddr(), &feegrant.BasicAllowance{}))
	e.finalize(t)

	first := e.signedTx(t, e.exec, e.corp, e.send())
	second := e.signedTx(t, e.op, e.corp, e.corpMsg(e.opAddr()))
	require.True(t, e.processProposal(t, first, second))

	res := e.finalize(t, first, second)
	for i, want := range []string{sponsor.String(), e.corp.String()} {
		require.Zero(t, res[i].Code, res[i].Log)
		_, payer := paidFee(t, res[i].Events)
		require.Equal(t, want, payer)
	}

	// with the corporation unable to pay, the second transaction is unpaid
	e = newCorpMsgEnv(t)
	e.withSponsor(t, detypes.Sponsorship{CoversFees: true}, &feegrant.BasicAllowance{SpendLimit: vna(envFee + 100)}, vna(1_000_000))
	ctx = e.nextBlockCtx()
	require.NoError(t, e.app.FeeGrantKeeper.GrantAllowance(ctx, e.corp, e.opAddr(), &feegrant.BasicAllowance{}))
	require.NoError(t, e.app.BankKeeper.SendCoins(ctx, e.corp, e.other, vna(e.uvna(e.corp)-envFee/2)))
	e.finalize(t)
	first = e.signedTx(t, e.exec, e.corp, e.send())
	second = e.signedTx(t, e.op, e.corp, e.corpMsg(e.opAddr()))
	require.False(t, e.processProposal(t, first, second))
	require.True(t, e.processProposal(t, first))
}

// A corporation pays only for its own messages: a fee-granted transaction that holds a message of another
// corporation is refused at admission, left out of a proposal, and rejects a block that holds it.
func TestProposal_MixedCorporationFeeGrantedTx(t *testing.T) {
	e := newCorpMsgEnv(t)
	ctx := e.nextBlockCtx()
	require.NoError(t, e.app.FeeGrantKeeper.GrantAllowance(ctx, e.corp, e.opAddr(), &feegrant.BasicAllowance{}))
	e.finalize(t)

	foreign := &gftypes.MsgAcceptCorporationGovernanceFramework{Signer: e.opAddr().String(), CorporationId: 5, Version: 1}
	own := e.signedTx(t, e.exec, e.corp, e.send())
	mixed := e.signedTx(t, e.op, e.corp, e.corpMsg(e.opAddr()), foreign)
	foreignOnly := e.signedTx(t, e.op, e.corp, foreign)
	bank := e.signedTx(t, e.op, e.corp, &banktypes.MsgSend{FromAddress: e.opAddr().String(), ToAddress: e.other.String(), Amount: uvnaCoins(1)})
	e.checkTx(t, own)
	for _, bz := range [][]byte{mixed, foreignOnly, bank} {
		res, err := e.app.CheckTx(&abci.RequestCheckTx{Tx: bz, Type: abci.CheckTxType_New})
		require.NoError(t, err)
		require.Equal(t, detypes.ErrFeeMsgNotForCorporation.ABCICode(), res.Code, res.Log)
	}

	require.Equal(t, [][]byte{own}, e.prepareProposal(t, proposalMaxTxBytes, mixed, own, foreignOnly, bank))
	require.True(t, e.processProposal(t, own))
	for _, bz := range [][]byte{mixed, foreignOnly, bank} {
		require.False(t, e.processProposal(t, bz))
		require.False(t, e.processProposal(t, own, bz))
	}

	// a block that holds it anyway charges nobody
	corp0 := e.committedUvna(e.corp)
	res := e.finalize(t, mixed)[0]
	require.Equal(t, detypes.ErrFeeMsgNotForCorporation.ABCICode(), res.Code, res.Log)
	require.Equal(t, corp0, e.committedUvna(e.corp))
}

// At an upgrade height no fee can be checked: only an empty block is accepted.
func TestProcessProposal_OnlyEmptyAtUpgradeHeight(t *testing.T) {
	e := newFeeGranterEnv(t)
	drain, giant := e.drainPair(t)
	require.False(t, e.processProposal(t, drain, giant))

	require.NoError(t, e.app.UpgradeKeeper.ScheduleUpgrade(e.nextBlockCtx(), upgradetypes.Plan{Name: "next", Height: e.height + 2}))
	e.finalize(t)
	drain, giant = e.drainPair(t)
	require.False(t, e.processProposal(t, drain, giant))
	require.False(t, e.processProposal(t, drain))
	require.True(t, e.processProposal(t))
}

// Whatever transactions the proposer is offered, the block it builds is accepted, and the block with an unpaid
// transaction added is rejected.
func TestProcessProposal_AcceptsWhatPrepareProposalBuilds(t *testing.T) {
	e := newFeeGranterEnv(t)
	r := rand.New(rand.NewSource(7))
	to := e.other.String()
	for round := 0; round < 25; round++ {
		ahead := map[string]uint64{}
		var offered [][]byte
		for n := r.Intn(8) + 1; n > 0; n-- {
			signer, granter := e.op, sdk.AccAddress(nil)
			switch r.Intn(4) {
			case 1:
				granter = e.other
			case 2:
				signer = e.exec
			case 3:
				signer, granter = e.exec, e.corp
			}
			from := sdk.AccAddress(signer.PubKey().Address())
			gas := uint64(envGas)
			switch r.Intn(5) {
			case 0:
				gas = 90_000_000
			case 1:
				gas = envGas + uint64(r.Intn(4))
			}
			fee := (gas + 3) / 4
			if r.Intn(6) == 0 {
				fee--
			}
			amount := e.uvna(from) * int64(r.Intn(120)) / 100
			key := from.String()
			offered = append(offered, e.signedTxAt(t, signer, granter, ahead[key], gas, uvnaCoins(int64(fee)),
				&banktypes.MsgSend{FromAddress: from.String(), ToAddress: to, Amount: uvnaCoins(amount + 1)}))
			ahead[key]++
			if r.Intn(10) == 0 {
				offered = append(offered, []byte("not a tx"))
			}
		}
		built := e.prepareProposal(t, proposalMaxTxBytes, offered...)
		require.True(t, e.processProposal(t, built...), "round %d", round)
		unpaid := e.signedTxAt(t, e.exec, nil, ahead[e.execAddr().String()]+uint64(len(built)), envGas, uvnaCoins(1),
			&banktypes.MsgSend{FromAddress: e.execAddr().String(), ToAddress: to, Amount: uvnaCoins(1)})
		require.False(t, e.processProposal(t, append(built, unpaid)...), "round %d", round)
		for i, res := range e.finalize(t, built...) {
			require.NotEqual(t, sdkerrors.ErrInsufficientFee.ABCICode(), res.Code, "round %d tx %d: %s", round, i, res.Log)
			require.NotEqual(t, sdkerrors.ErrWrongSequence.ABCICode(), res.Code, "round %d tx %d: %s", round, i, res.Log)
		}
	}
}
