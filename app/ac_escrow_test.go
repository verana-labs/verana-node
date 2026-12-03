package app

import (
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/stretchr/testify/require"

	actypes "github.com/verana-labs/verana-node/x/ac/types"
)

// The escrow account exists from genesis and refuses a plain send; only the
// module funds it.
func TestACEscrowAccountAtGenesis_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	escrow := authtypes.NewModuleAddress(actypes.ModuleName)

	send := &banktypes.MsgSend{FromAddress: e.opAddr().String(), ToAddress: escrow.String(), Amount: sdk.NewCoins(sdk.NewInt64Coin("uvna", 1))}
	res := e.finalize(t, e.signedTx(t, e.op, nil, send))[0]
	require.NotZero(t, res.Code)
	require.Contains(t, res.Log, "is not allowed to receive funds")

	ctx := e.nextBlockCtx()
	_, ok := e.app.AccountKeeper.GetAccount(ctx, escrow).(sdk.ModuleAccountI)
	require.True(t, ok)
	require.NotPanics(t, func() {
		require.NoError(t, e.app.BankKeeper.SendCoinsFromAccountToModule(ctx, e.other, actypes.ModuleName, sdk.NewCoins(sdk.NewInt64Coin("uvna", 10))))
	})
	require.Equal(t, int64(10), e.app.BankKeeper.GetBalance(ctx, escrow, "uvna").Amount.Int64())
}
