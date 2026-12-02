package types

import (
	"context"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
)

// CorporationView is what MOD-VS reads of a Corporation.
type CorporationView struct {
	Id            uint64
	PolicyAddress string
}

// CorporationKeeper backs AUTHZ-CHECK-5; MOD-CO wires it after construction.
type CorporationKeeper interface {
	ResolveCorporationByPolicyAddress(ctx context.Context, policyAddress string) (CorporationView, error)
	ResolveSigner(ctx context.Context, corporation, signer string) (CorporationView, bool, error)
}

// DelegationKeeper backs AUTHZ-CHECK-1, FUND-CHECK-1 and the VS account
// configuration [MOD-DE-MSG-5], [MOD-DE-MSG-6].
type DelegationKeeper interface {
	CheckDelegateAuthorization(ctx context.Context, corporationID uint64, delegate string, msgType detypes.MsgType, now time.Time) error
	ConsumeDelegateSpend(ctx context.Context, corporationID uint64, delegate string, msgType detypes.MsgType, now time.Time, amount sdk.Coins) error
	HasDelegateAuthorization(ctx context.Context, corporationID uint64, delegate sdk.AccAddress) (bool, error)
	// HasVSOperatorAuthorization reports whether account is a VS operator of the interim participant module.
	HasVSOperatorAuthorization(ctx context.Context, corporationID uint64, account sdk.AccAddress) (bool, error)
	// CheckVSAccountSlot runs the fee slot check of [MOD-DE-MSG-5-2] for a configured VS account.
	CheckVSAccountSlot(ctx context.Context, corporationID uint64, account sdk.AccAddress) error
	ResolveDebitAccount(ctx context.Context, corporationID uint64, msgType detypes.MsgType, totals sdk.Coins) (sdk.AccAddress, error)
	SetVSAccountAuthorization(ctx context.Context, corporationID uint64, vs *detypes.VerifiableServiceView, cfg *detypes.VSAccountConfig) error
	RevokeVSAccountAuthorization(ctx context.Context, vs *detypes.VerifiableServiceView) error
	// VSAccountFeeAllowance returns the total of the corporation's fee allowance to account.
	VSAccountFeeAllowance(ctx context.Context, corporationID uint64, account string) (sdk.Coins, error)
}

// ExchangeRateKeeper prices the registration deposit [MOD-XR-QRY-3].
type ExchangeRateKeeper interface {
	GenesisRate(ctx context.Context) (uint64, uint32, error)
	GetPrice(ctx context.Context, baseAssetType cstypes.PricingAssetType, baseAsset string, quoteAssetType cstypes.PricingAssetType, quoteAsset string, amount math.Int) (math.Int, error)
}

// TrustDepositKeeper serves main_fiat_currency and the barred predicate; wired after construction.
type TrustDepositKeeper interface {
	MainFiatCurrency(ctx context.Context) string
	CorporationBarred(ctx context.Context, corporationID uint64) (bool, error)
}

// BankKeeper moves the registration deposit to the distribution pool.
type BankKeeper interface {
	SendCoinsFromAccountToModule(ctx context.Context, senderAddr sdk.AccAddress, recipientModule string, amt sdk.Coins) error
	SpendableCoin(ctx context.Context, addr sdk.AccAddress, denom string) sdk.Coin
}
