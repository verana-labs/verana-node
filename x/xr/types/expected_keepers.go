package types

import (
	"context"

	"cosmossdk.io/core/address"
	sdk "github.com/cosmos/cosmos-sdk/types"
	ibctransfertypes "github.com/cosmos/ibc-go/v11/modules/apps/transfer/types"
)

// AuthKeeper defines the expected interface for the Auth module.
type AuthKeeper interface {
	AddressCodec() address.Codec
	GetAccount(context.Context, sdk.AccAddress) sdk.AccountI // only used for simulation
	// Methods imported from account should be defined here
}

// BankKeeper defines the expected interface for the Bank module.
type BankKeeper interface {
	SpendableCoins(context.Context, sdk.AccAddress) sdk.Coins
	// HasSupply reports whether a denom is recognized on-chain; used by the
	// [MOD-XR-MSG-1-2-1] COIN existence check.
	HasSupply(context.Context, string) bool
}

// TrustDepositKeeper serves main_fiat_currency, the base asset of the genesis exchange rate.
type TrustDepositKeeper interface {
	MainFiatCurrency(ctx context.Context) string
}

// TransferKeeper serves the denom trace of an ibc/ denom, for the COIN existence check.
type TransferKeeper interface {
	GetDenomFromIBCDenom(ctx sdk.Context, ibcDenom string) (ibctransfertypes.Denom, error)
}

// ParamSubspace defines the expected Subspace interface for parameters.
type ParamSubspace interface {
	Get(context.Context, []byte, interface{})
	Set(context.Context, []byte, interface{})
}
