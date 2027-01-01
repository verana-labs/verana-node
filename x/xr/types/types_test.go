package types_test

import (
	"math"
	"testing"
	"time"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	"github.com/verana-labs/verana-node/x/xr/types"
)

func TestRateMovesByOneUnit(t *testing.T) {
	require.False(t, types.RateMovesByOneUnit(9_999, 1))
	require.True(t, types.RateMovesByOneUnit(10_000, 1))
	require.True(t, types.RateMovesByOneUnit(5_000, 2))
	require.False(t, types.RateMovesByOneUnit(0, 10_000))
	require.True(t, types.RateMovesByOneUnit(math.MaxUint64, 10_000))
}

func TestMsgRescaleExchangeRate_ValidateBasic(t *testing.T) {
	account := sdk.AccAddress([]byte("xr_signer___________")).String()
	require.NoError(t, (&types.MsgRescaleExchangeRate{Signer: account, Id: 1, RateScale: 0, RateScaleSet: true}).ValidateBasic())
	require.NoError(t, (&types.MsgRescaleExchangeRate{Signer: account, Id: 1, RateScale: 18, RateScaleSet: true}).ValidateBasic())
	require.ErrorIs(t, (&types.MsgRescaleExchangeRate{Signer: account, Id: 1}).ValidateBasic(), types.ErrMissingRateScale)
	require.ErrorIs(t, (&types.MsgRescaleExchangeRate{Signer: account, Id: 1, RateScale: 5}).ValidateBasic(), types.ErrMissingRateScale)
	require.ErrorIs(t, (&types.MsgRescaleExchangeRate{Signer: account, Id: 1, RateScale: 19, RateScaleSet: true}).ValidateBasic(), types.ErrInvalidRateScale)
}

func TestMsgUpdateExchangeRate_ValidateBasic(t *testing.T) {
	account := sdk.AccAddress([]byte("xr_signer___________")).String()
	require.NoError(t, (&types.MsgUpdateExchangeRate{Signer: account, Id: 1, Rate: 1, RateScale: 0, RateScaleSet: true}).ValidateBasic())
	require.ErrorIs(t, (&types.MsgUpdateExchangeRate{Signer: account, Id: 1, Rate: 1}).ValidateBasic(), types.ErrMissingRateScale)
	require.ErrorIs(t, (&types.MsgUpdateExchangeRate{Signer: account, Id: 1, Rate: 1, RateScale: 3}).ValidateBasic(), types.ErrMissingRateScale)
}

func TestValidateBasic_RegisteredErrors(t *testing.T) {
	account := sdk.AccAddress([]byte("xr_signer___________")).String()
	for name, msg := range map[string]sdk.HasValidateBasic{
		"create signer":    &types.MsgCreateExchangeRate{Signer: "x"},
		"update signer":    &types.MsgUpdateExchangeRate{Signer: "x"},
		"update id":        &types.MsgUpdateExchangeRate{Signer: account, Rate: 1},
		"update rate":      &types.MsgUpdateExchangeRate{Signer: account, Id: 1},
		"update scale":     &types.MsgUpdateExchangeRate{Signer: account, Id: 1, Rate: 1},
		"rescale signer":   &types.MsgRescaleExchangeRate{Signer: "x"},
		"rescale id":       &types.MsgRescaleExchangeRate{Signer: account},
		"rescale scale":    &types.MsgRescaleExchangeRate{Signer: account, Id: 1},
		"rescale above 18": &types.MsgRescaleExchangeRate{Signer: account, Id: 1, RateScale: 19, RateScaleSet: true},
		"create rate":      &types.MsgCreateExchangeRate{Signer: account, BaseAssetType: cstypes.PricingAssetType_COIN, BaseAsset: "uvna", QuoteAssetType: cstypes.PricingAssetType_FIAT, QuoteAsset: "USD", Rate: 9_999, ValidityDuration: time.Minute},
		"state signer":     &types.MsgSetExchangeRateState{Signer: "x"},
		"state id":         &types.MsgSetExchangeRateState{Signer: account},
		"grant signer":     &types.MsgGrantExchangeRateAuthorization{Signer: "x"},
		"grant feeder":     &types.MsgGrantExchangeRateAuthorization{Signer: account, Feeder: "x"},
		"grant xr_id":      &types.MsgGrantExchangeRateAuthorization{Signer: account, Feeder: account},
		"grant expiration": &types.MsgGrantExchangeRateAuthorization{Signer: account, Feeder: account, XrId: 1},
		"revoke signer":    &types.MsgRevokeExchangeRateAuthorization{Signer: "x"},
		"revoke feeder":    &types.MsgRevokeExchangeRateAuthorization{Signer: account, Feeder: "x"},
		"revoke xr_id":     &types.MsgRevokeExchangeRateAuthorization{Signer: account, Feeder: account},
	} {
		err := msg.ValidateBasic()
		require.Error(t, err, name)
		codespace, code, _ := errorsmod.ABCIInfo(err, false)
		require.NotEqual(t, errorsmod.UndefinedCodespace, codespace, name)
		require.NotEqual(t, uint32(1), code, name)
	}
}
