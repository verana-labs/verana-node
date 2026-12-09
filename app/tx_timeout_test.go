package app

import (
	"testing"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/cosmos/cosmos-sdk/client"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsign "github.com/cosmos/cosmos-sdk/x/auth/signing"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/stretchr/testify/require"
)

// timeoutTx is a self-paid send from op with its timeout fields set by edit.
func (e *feeGranterEnv) timeoutTx(t *testing.T, edit func(client.TxBuilder)) []byte {
	t.Helper()
	txCfg := e.app.TxConfig()
	acc := e.app.AccountKeeper.GetAccount(e.app.NewContext(true), e.opAddr())
	signMode, err := authsign.APISignModeToInternal(txCfg.SignModeHandler().DefaultMode())
	require.NoError(t, err)

	b := txCfg.NewTxBuilder()
	require.NoError(t, b.SetMsgs(&banktypes.MsgSend{FromAddress: e.opAddr().String(), ToAddress: e.other.String(), Amount: uvnaCoins(1)}))
	b.SetGasLimit(envGas)
	b.SetFeeAmount(uvnaCoins(envFee))
	edit(b)
	sig := signing.SignatureV2{PubKey: e.op.PubKey(), Data: &signing.SingleSignatureData{SignMode: signMode}, Sequence: acc.GetSequence()}
	require.NoError(t, b.SetSignatures(sig))
	signBytes, err := authsign.GetSignBytesAdapter(t.Context(), txCfg.SignModeHandler(), signMode, authsign.SignerData{
		Address: acc.GetAddress().String(), ChainID: feeGranterChainID,
		AccountNumber: acc.GetAccountNumber(), Sequence: acc.GetSequence(), PubKey: e.op.PubKey(),
	}, b.GetTx())
	require.NoError(t, err)
	sig.Data.(*signing.SingleSignatureData).Signature, err = e.op.Sign(signBytes)
	require.NoError(t, err)
	require.NoError(t, b.SetSignatures(sig))
	bz, err := txCfg.TxEncoder()(b.GetTx())
	require.NoError(t, err)
	return bz
}

// CheckTx refuses a timeout equal to the last committed height or block time, which the next block
// has passed; FinalizeBlock still executes a timeout equal to its own height.
func TestTxTimeout_CheckTxRefusesLastCommittedBlock(t *testing.T) {
	e := newFeeGranterEnv(t)
	last := uint64(e.height)
	for _, tc := range []struct {
		name string
		edit func(client.TxBuilder)
		code uint32
	}{
		{"height", func(b client.TxBuilder) { b.SetTimeoutHeight(last) }, sdkerrors.ErrTxTimeoutHeight.ABCICode()},
		{"timestamp", func(b client.TxBuilder) { b.SetTimeoutTimestamp(e.now) }, sdkerrors.ErrTxTimeout.ABCICode()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check, err := e.app.CheckTx(&abci.RequestCheckTx{Tx: e.timeoutTx(t, tc.edit), Type: abci.CheckTxType_New})
			require.NoError(t, err)
			require.Equal(t, tc.code, check.Code, check.Log)
		})
	}

	next := e.timeoutTx(t, func(b client.TxBuilder) {
		b.SetTimeoutHeight(last + 1)
		b.SetTimeoutTimestamp(e.now.Add(time.Second))
	})
	check, err := e.app.CheckTx(&abci.RequestCheckTx{Tx: next, Type: abci.CheckTxType_New})
	require.NoError(t, err)
	require.Zero(t, check.Code, check.Log)
	res := e.finalize(t, next)[0]
	require.Zero(t, res.Code, res.Log)
}

// Before the first block commits, the check state is at the initial height, which is still open.
func TestTxTimeout_InitialBlockAcceptsInitialHeight(t *testing.T) {
	e := newFeeGranterEnv(t)
	builder := e.app.TxConfig().NewTxBuilder()
	builder.SetTimeoutHeight(1)
	builder.SetTimeoutTimestamp(e.now)
	ctx := e.app.NewContextLegacy(true, cmtproto.Header{Height: 1, Time: e.now})
	next := func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) { return ctx, nil }

	_, err := txTimeoutDecorator{lastHeight: func() int64 { return 0 }}.AnteHandle(ctx, builder.GetTx(), false, next)
	require.NoError(t, err)
	_, err = txTimeoutDecorator{lastHeight: func() int64 { return 1 }}.AnteHandle(ctx, builder.GetTx(), false, next)
	require.ErrorIs(t, err, sdkerrors.ErrTxTimeoutHeight)
	_, err = txTimeoutDecorator{lastHeight: func() int64 { return 1 }}.AnteHandle(ctx.WithIsCheckTx(false), builder.GetTx(), false, next)
	require.NoError(t, err, "execution keeps the strict rule")
}
