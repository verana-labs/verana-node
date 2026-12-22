package types

import (
	"context"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/verana-labs/cosmos-group"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// DelegationKeeper is the minimum surface MOD-CO needs from x/de for
// AUTHZ-CHECK-1 (delegate authorization on MSG-2). Signature matches
// x/de/keeper.Keeper.CheckDelegateAuthorization exactly so the DE keeper
// concrete type satisfies this interface and depinject can auto-wire it.
type DelegationKeeper interface {
	CheckDelegateAuthorization(ctx context.Context, corporationID uint64, delegate string, msgType detypes.MsgType, now time.Time) error
	// SponsorshipLive reports whether a non-expired Sponsorship from sponsor to sponsored exists.
	SponsorshipLive(ctx context.Context, sponsorID, sponsoredID uint64) (bool, error)
}

// VerifiableServiceKeeper registers the corporation's own identifier and
// resolves the owner of a service entry.
type VerifiableServiceKeeper interface {
	CheckCorporationRegistration(ctx context.Context, vid, vsAccount string) error
	// RegistrationFee is the native value of vs_creation_fee at the rate of the block.
	RegistrationFee(ctx context.Context) (math.Int, error)
	RegisterForCorporation(ctx context.Context, co vstypes.CorporationView, payer sdk.AccAddress, vid, vsAccount string, fee math.Int) (uint64, error)
	GetVerifiableServiceCorporationID(ctx context.Context, vsID uint64) (uint64, error)
	ConfigureForCorporation(ctx context.Context, corporationID, vsID uint64, cfg detypes.VSAccountConfig) error
}

// ExchangeRateKeeper prices a creation fee [MOD-XR-QRY-3].
type ExchangeRateKeeper interface {
	CreationFee(ctx context.Context, fiat uint64) (math.Int, error)
}

// BankKeeper moves the creation fees of a corporation to the distribution pool.
type BankKeeper interface {
	SendCoinsFromAccountToModule(ctx context.Context, senderAddr sdk.AccAddress, recipientModule string, amt sdk.Coins) error
	SpendableCoin(ctx context.Context, addr sdk.AccAddress, denom string) sdk.Coin
}

// GroupKeeper is the minimum surface MOD-CO needs from x/group for MSG-1.
// `CreateGroupWithPolicy` is a public method on x/group/keeper.Keeper that
// atomically creates a Group, a GroupPolicy, and (with group_policy_as_admin
// set) makes the policy address the admin of both — exactly the shape MOD-CO
// needs for the "group + Corporation in one tx" flow.
type GroupKeeper interface {
	CreateGroupWithPolicy(ctx context.Context, req *group.MsgCreateGroupWithPolicy) (*group.MsgCreateGroupWithPolicyResponse, error)
}

// GFKeeper is the minimum surface MOD-CO needs from x/gf for:
//   - MSG-1 post-commit step: seed the first GovernanceFrameworkVersion +
//     GovernanceFrameworkDocument bound to the new Corporation.
//   - Query enrichment: list the Corporation's GF versions + docs for the
//     CorporationWithGF response shape.
//
// The MOD-CO ↔ MOD-GF construction-time cycle is broken by giving MOD-GF a
// SetCorporationKeeper setter that runs after both keepers are built; this
// interface is the read direction (MOD-CO calling MOD-GF) and has no cycle
// concern.
type GFKeeper interface {
	CreateInitialGFVersionForCorporation(ctx context.Context, corpID uint64, language, docURL, docDigestSRI string) (gfvID, gfdID uint64, err error)
	ListVersionsByCorporation(ctx context.Context, corpID uint64, language string, activeVersion uint32, activeOnly bool, preferredLang string) ([]gftypes.GovernanceFrameworkVersionWithDocs, error)
	// CheckNetworkGFAcceptance runs GF-CHECK-1 for a resolved corporation.
	CheckNetworkGFAcceptance(ctx context.Context, co gftypes.CorporationView, now time.Time) error
	// NetworkGFVersionInForce returns the network governance framework version
	// a new corporation accepts.
	NetworkGFVersionInForce(ctx context.Context) (uint32, error)
	// DocumentCreationFee is the native value of gf_document_creation_fee at the rate of the block.
	DocumentCreationFee(ctx context.Context) (math.Int, error)
}
