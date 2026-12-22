package app_test

import (
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	ibctransfertypes "github.com/cosmos/ibc-go/v11/modules/apps/transfer/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/app"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	xrkeeper "github.com/verana-labs/verana-node/x/xr/keeper"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func TestCreateExchangeRate_IBCAssetNeedsDenomTrace(t *testing.T) {
	a := newTestApp(t)
	gs, _ := councilGenesis(t, a, 3)
	require.NoError(t, initChain(t, a, gs))
	ctx := a.NewContext(false)

	denom := ibctransfertypes.NewDenom("uatom", ibctransfertypes.NewHop(ibctransfertypes.PortID, "channel-0"))
	require.NoError(t, a.BankKeeper.MintCoins(ctx, ibctransfertypes.ModuleName, sdk.NewCoins(sdk.NewInt64Coin(denom.IBCDenom(), 1))))
	msg := &xrtypes.MsgCreateExchangeRate{
		Signer:           app.CouncilAuthority,
		BaseAssetType:    cstypes.PricingAssetType_COIN,
		BaseAsset:        denom.IBCDenom(),
		QuoteAssetType:   cstypes.PricingAssetType_FIAT,
		QuoteAsset:       "USD",
		Rate:             10_000,
		RateScale:        4,
		ValidityDuration: time.Hour,
	}
	ms := xrkeeper.NewMsgServerImpl(a.XrKeeper)
	_, err := ms.CreateExchangeRate(ctx, msg)
	require.ErrorIs(t, err, xrtypes.ErrInvalidRequest)
	require.ErrorContains(t, err, "denom trace")

	a.TransferKeeper.SetDenom(ctx, denom)
	_, err = ms.CreateExchangeRate(ctx, msg)
	require.NoError(t, err)
}
