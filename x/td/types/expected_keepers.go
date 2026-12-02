package types

import (
	"context"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
)

// AccountKeeper defines the expected interface for the Account module.
type AccountKeeper interface {
	GetAccount(context.Context, sdk.AccAddress) sdk.AccountI // only used for simulation
	// Methods imported from account should be defined here
}

// BankKeeper defines the expected interface for the Bank module.
type BankKeeper interface {
	SendCoinsFromAccountToModule(ctx context.Context, senderAddr sdk.AccAddress, recipientModule string, amt sdk.Coins) error
}

// ParamSubspace defines the expected Subspace interface for parameters.
type ParamSubspace interface {
	Get(context.Context, []byte, interface{})
	Set(context.Context, []byte, interface{})
}

// DelegationKeeper performs [AUTHZ-CHECK-1] for (corporation, delegate) pairs
// and [FUND-CHECK-1].
type DelegationKeeper interface {
	CheckDelegateAuthorization(ctx context.Context, corporationID uint64, delegate string, msgType detypes.MsgType, now time.Time) error
	ConsumeDelegateSpend(ctx context.Context, corporationID uint64, delegate string, msgType detypes.MsgType, now time.Time, amount sdk.Coins) error
	ResolveDebitAccount(ctx context.Context, corporationID uint64, msgType detypes.MsgType, totals sdk.Coins) (sdk.AccAddress, error)
}

// CorporationView is the read shape MOD-TD needs about a Corporation subject
// for AUTHZ-CHECK-5: the message's corporation policy_address resolved to its id.
type CorporationView struct {
	Id            uint64
	PolicyAddress string
}

// CorporationKeeper backs AUTHZ-CHECK-5 (with GF-CHECK-1) for MOD-TD delegable
// messages and the corporation lookups of the council messages.
type CorporationKeeper interface {
	ResolveSigner(ctx context.Context, corporation, signer string) (CorporationView, bool, error)
	HasCorporation(ctx context.Context, id uint64) (bool, error)
}

// ExchangeRateKeeper reads the genesis exchange rate entry of [XRG].
type ExchangeRateKeeper interface {
	// GenesisRate returns rate and rate_scale of the entry; it fails while the entry is disabled or expired.
	GenesisRate(ctx context.Context) (uint64, uint32, error)
	// LastGenesisRate returns rate and rate_scale of the entry, even if disabled or expired.
	LastGenesisRate(ctx context.Context) (uint64, uint32, error)
}

// DistributionKeeper performs steps (1) and (2) of an epoch boundary: the signed-block ratios and the payout or its skip.
// PayoutEpoch should return errors, not panic. An error or a panic skips the payout: its writes and events are
// discarded and the epoch still closes.
type DistributionKeeper interface {
	PayoutEpoch(ctx context.Context, epoch uint64) error
}

// CredentialSchemaKeeper resolves the ecosystem of a participation for [BAR-CHECK-2].
type CredentialSchemaKeeper interface {
	GetCredentialSchemaById(ctx sdk.Context, id uint64) (cstypes.CredentialSchema, error)
}

// VerifiableServiceKeeper resolves the corporation that owns a service entry.
type VerifiableServiceKeeper interface {
	GetVerifiableServiceCorporationID(ctx context.Context, vsID uint64) (uint64, error)
}
