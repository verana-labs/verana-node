package app_test

import (
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	bankkeeper "github.com/cosmos/cosmos-sdk/x/bank/keeper"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	icatypes "github.com/cosmos/ibc-go/v11/modules/apps/27-interchain-accounts/types"
	ibctransfertypes "github.com/cosmos/ibc-go/v11/modules/apps/transfer/types"
	"github.com/stretchr/testify/require"

	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// The IBC transfer and interchain-accounts module accounts refuse bank sends; IBC still escrows, mints, credits and
// burns through them, and the interchain accounts are other addresses.
func TestModuleAccounts_IBCAccountsRefuseSends(t *testing.T) {
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	require.NoError(t, initChain(t, a, gs))
	ctx := a.NewContext(false)
	sender := corps[0].member()
	bank := bankkeeper.NewMsgServerImpl(a.BankKeeper)
	native := sdk.NewCoins(sdk.NewInt64Coin(tdtypes.BondDenom, 777))

	for _, name := range []string{ibctransfertypes.ModuleName, icatypes.ModuleName} {
		addr := authtypes.NewModuleAddress(name)
		require.True(t, a.BankKeeper.BlockedAddr(addr), name)
		_, err := bank.Send(ctx, banktypes.NewMsgSend(sender, addr, native))
		require.ErrorIs(t, err, sdkerrors.ErrUnauthorized, name)
		_, err = bank.MultiSend(ctx, &banktypes.MsgMultiSend{
			Inputs:  []banktypes.Input{banktypes.NewInput(sender, native)},
			Outputs: []banktypes.Output{banktypes.NewOutput(addr, native)},
		})
		require.ErrorIs(t, err, sdkerrors.ErrUnauthorized, name)
	}

	escrow := ibctransfertypes.GetEscrowAddress(ibctransfertypes.PortID, "channel-0")
	require.False(t, a.BankKeeper.BlockedAddr(escrow))
	require.False(t, a.BankKeeper.BlockedAddr(icatypes.GenerateAddress(ctx, "connection-0", "icacontroller-owner")))
	require.False(t, a.TransferKeeper.IsBlockedAddr(authtypes.NewModuleAddress(ibctransfertypes.ModuleName)))

	// a native coin sent out is escrowed, and released on its way back
	require.NoError(t, a.BankKeeper.SendCoins(ctx, sender, escrow, native))
	require.NoError(t, a.BankKeeper.SendCoins(ctx, escrow, sender, native))
	// a voucher received is minted and credited; sent back, it is burned
	voucher := sdk.NewCoins(sdk.NewInt64Coin(ibctransfertypes.NewDenom("uatom", ibctransfertypes.NewHop(ibctransfertypes.PortID, "channel-0")).IBCDenom(), 5))
	require.NoError(t, a.BankKeeper.MintCoins(ctx, ibctransfertypes.ModuleName, voucher))
	require.NoError(t, a.BankKeeper.SendCoinsFromModuleToAccount(ctx, ibctransfertypes.ModuleName, sender, voucher))
	require.NoError(t, a.BankKeeper.SendCoinsFromAccountToModule(ctx, sender, ibctransfertypes.ModuleName, voucher))
	require.NoError(t, a.BankKeeper.BurnCoins(ctx, ibctransfertypes.ModuleName, voucher))
}
