package types

import (
	"context"
	"time"

	"cosmossdk.io/core/address"
	sdk "github.com/cosmos/cosmos-sdk/types"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// AuthKeeper defines the expected interface for the Auth module.
type AuthKeeper interface {
	AddressCodec() address.Codec
	GetAccount(context.Context, sdk.AccAddress) sdk.AccountI // only used for simulation
}

// BankKeeper defines the expected interface for the Bank module.
type BankKeeper interface {
	SpendableCoins(context.Context, sdk.AccAddress) sdk.Coins
}

// DelegationKeeper runs AUTHZ-CHECK-1, AUTHZ-CHECK-3 and AUTHZ-CHECK-4; AUTHZ-CHECK-2
// is the corporation's x/feegrant allowance.
type DelegationKeeper interface {
	CheckDelegateAuthorization(ctx context.Context, corporationID uint64, delegate string, msgType detypes.MsgType, now time.Time) error
	CheckVSAccountAuthorization(ctx context.Context, corporationID uint64, signer string, perm *detypes.AccreditationView, vs *detypes.VerifiableServiceView, msgType detypes.MsgType) error
	CheckVSAccountFeeGrant(ctx context.Context, corporation string, vs *detypes.VerifiableServiceView) error
}

// CorporationView is the corporation AUTHZ-CHECK-5 resolved.
type CorporationView struct {
	Id            uint64
	PolicyAddress string
}

// CorporationKeeper runs AUTHZ-CHECK-5 and reports the group-proposal path.
type CorporationKeeper interface {
	ResolveSigner(ctx context.Context, corporation, signer string) (CorporationView, bool, error)
}

// VerifiableServiceKeeper gives the entries digests are anchored under.
type VerifiableServiceKeeper interface {
	GetVerifiableService(ctx context.Context, id uint64) (vstypes.VerifiableService, error)
}

// TrustDepositKeeper gives the issuer's participation and its accreditation_ids.
type TrustDepositKeeper interface {
	GetParticipation(ctx context.Context, p tdtypes.Participation) (tdtypes.ParticipationTrustDeposit, error)
}

// CredentialSchemaKeeper gives the ecosystem of a digest's schema.
type CredentialSchemaKeeper interface {
	GetCredentialSchemaById(ctx sdk.Context, id uint64) (cstypes.CredentialSchema, error)
}

// EcosystemKeeper gives the corporation controlling an ecosystem.
type EcosystemKeeper interface {
	EcosystemCorporationID(ctx context.Context, id uint64) (uint64, error)
}

// AccreditationContext is what Revoke Digest reads of an Accreditation entry.
type AccreditationContext struct {
	VsId                     uint64
	CorporationId            uint64 // set for an active accreditation only
	EffectiveFromSet         bool
	ValidatorAccreditationId uint64
	Active                   bool
}

// AccreditationKeeper reads the entries of the authority set. It is wired after
// construction, since the accreditation module calls this one.
type AccreditationKeeper interface {
	AccreditationContext(ctx context.Context, id uint64, now time.Time) (AccreditationContext, bool, error)
}
