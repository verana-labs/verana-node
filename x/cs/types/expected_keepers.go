package types

import (
	"context"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	detypes "github.com/verana-labs/verana-node/x/de/types"
)

// AccountKeeper defines the expected interface for the Account module.
type AccountKeeper interface {
	GetAccount(context.Context, sdk.AccAddress) sdk.AccountI
}

// EcosystemKeeper resolves ecosystem.corporation_id for the schema ownership checks.
type EcosystemKeeper interface {
	EcosystemCorporationID(ctx context.Context, id uint64) (uint64, error)
}

// CorporationView is the read shape MOD-CS needs about a Corporation subject.
type CorporationView struct {
	Id            uint64
	PolicyAddress string
}

// CorporationKeeper backs AUTHZ-CHECK-5 (with GF-CHECK-1) for MOD-CS messages:
// turn the signing `corporation` policy_address into the uint64 co.id used to
// validate ecosystem.corporation_id ownership.
type CorporationKeeper interface {
	ResolveSigner(ctx context.Context, corporation, signer string) (CorporationView, bool, error)
}

// DelegationKeeper backs AUTHZ-CHECK and FUND-CHECK-1 for delegable Msgs in x/cs.
type DelegationKeeper interface {
	CheckDelegateAuthorization(ctx context.Context, corporationID uint64, delegate string, msgType detypes.MsgType, now time.Time) error
	ConsumeDelegateSpend(ctx context.Context, corporationID uint64, delegate string, msgType detypes.MsgType, now time.Time, amount sdk.Coins) error
	ResolveDebitAccount(ctx context.Context, corporationID uint64, msgType detypes.MsgType, totals sdk.Coins) (sdk.AccAddress, error)
}

// ExchangeRateKeeper prices a creation fee [MOD-XR-QRY-3].
type ExchangeRateKeeper interface {
	CreationFee(ctx context.Context, fiat uint64) (math.Int, error)
}

// BankKeeper moves the creation fee to the distribution pool.
type BankKeeper interface {
	SendCoinsFromAccountToModule(ctx context.Context, senderAddr sdk.AccAddress, recipientModule string, amt sdk.Coins) error
}

// VprKeeper reads the identifier of this VPR from MOD-GF.
type VprKeeper interface {
	VprID(ctx context.Context) (string, error)
}
