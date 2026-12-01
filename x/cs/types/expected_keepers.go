package types

import (
	"context"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
)

// AccountKeeper defines the expected interface for the Account module.
type AccountKeeper interface {
	GetAccount(context.Context, sdk.AccAddress) sdk.AccountI
}

// BankKeeper defines the expected interface for the Bank module.
type BankKeeper interface {
	SpendableCoins(context.Context, sdk.AccAddress) sdk.Coins
	GetBalance(ctx context.Context, addr sdk.AccAddress, denom string) sdk.Coin
}

// ParamSubspace defines the expected Subspace interface for parameters.
type ParamSubspace interface {
	Get(context.Context, []byte, interface{})
	Set(context.Context, []byte, interface{})
}

// EcosystemKeeper is the cross-module surface MOD-CS needs from MOD-ES:
// fetch the Ecosystem row that owns a CredentialSchema (by ecosystem_id) so
// the ownership check can compare ec.CorporationId against the resolved
// message's corporation. Replaces the legacy TrustRegistryKeeper.
type EcosystemKeeper interface {
	Ecosystem
}

// Ecosystem is the read shape MOD-CS needs from MOD-ES. Method names are
// expressed on EcosystemKeeper above; this nested-interface form keeps the
// imported types out of the public method signature in autodiscovery tools.
type Ecosystem interface {
	GetEcosystem(ctx context.Context, id uint64) (ectypes.Ecosystem, error)
}

// CorporationView is the read shape MOD-CS needs about a Corporation subject.
type CorporationView struct {
	Id            uint64
	PolicyAddress string
}

// CorporationKeeper backs AUTHZ-CHECK-5 (with GF-CHECK-1) for MOD-CS messages:
// turn the signing `corporation` policy_address into the uint64 co.id used to
// validate ec.CorporationId ownership.
type CorporationKeeper interface {
	ResolveCorporationByPolicyAddress(ctx context.Context, policyAddress string) (CorporationView, error)
	ResolveSigner(ctx context.Context, corporation, signer string) (CorporationView, bool, error)
}

// DelegationKeeper backs AUTHZ-CHECK for delegable Msgs in x/cs.
type DelegationKeeper interface {
	CheckDelegateAuthorization(ctx context.Context, corporationID uint64, delegate string, msgType detypes.MsgType, now time.Time) error
}
