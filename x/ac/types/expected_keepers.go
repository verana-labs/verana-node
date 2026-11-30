package types

import (
	"context"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// TrustDepositKeeper maintains the accreditation_ids of the participation deposits
// and reports the barred state; the accreditation module calls it, never the reverse.
type TrustDepositKeeper interface {
	AddParticipationAccreditation(ctx context.Context, p tdtypes.Participation, accreditationID uint64) error
	RemoveParticipationAccreditation(ctx context.Context, p tdtypes.Participation, accreditationID uint64) error
	CorporationBarred(ctx context.Context, corporationID uint64) (bool, error)
	ParticipationBarred(ctx context.Context, p tdtypes.Participation) (bool, error)
	WalkServiceParticipations(ctx context.Context, vsID uint64, fn func(tdtypes.ParticipationTrustDeposit) (bool, error)) error
	GetParticipation(ctx context.Context, p tdtypes.Participation) (tdtypes.ParticipationTrustDeposit, error)
	CheckEcosystemBar(ctx context.Context, ecosystemID, corporationID uint64) error
}

// CredentialSchemaKeeper maintains root_accreditation_ids and gives the schema's digest algorithm.
type CredentialSchemaKeeper interface {
	GetCredentialSchemaById(ctx sdk.Context, id uint64) (cstypes.CredentialSchema, error)
	AddRootAccreditation(ctx context.Context, schemaID, accreditationID uint64) error
	RemoveRootAccreditation(ctx context.Context, schemaID, accreditationID uint64) error
}

// VerifiableServiceKeeper gives the corporation of an entry, the owner of its service entry.
type VerifiableServiceKeeper interface {
	GetVerifiableServiceCorporationID(ctx context.Context, vsID uint64) (uint64, error)
}

// CorporationKeeper runs AUTHZ-CHECK-5 (with GF-CHECK-1) on the message's
// corporation and reports the group-proposal path.
type CorporationKeeper interface {
	ResolveSigner(ctx context.Context, corporation, signer string) (uint64, bool, error)
}

// DelegationKeeper runs AUTHZ-CHECK for a delegate.
type DelegationKeeper interface {
	CheckDelegateAuthorization(ctx context.Context, corporationID uint64, delegate string, msgType detypes.MsgType, now time.Time) error
}

// GovernanceFrameworkKeeper runs GF-CHECK-3.
type GovernanceFrameworkKeeper interface {
	CheckEcosystemGFAcceptance(ctx context.Context, ecosystemID, corporationID uint64, now time.Time) error
}

// EcosystemKeeper gives the corporation controlling an ecosystem.
type EcosystemKeeper interface {
	EcosystemCorporationID(ctx context.Context, id uint64) (uint64, error)
}

// BankKeeper refunds the escrow of a pending renewal.
type BankKeeper interface {
	SendCoinsFromModuleToAccount(ctx context.Context, senderModule string, recipientAddr sdk.AccAddress, amt sdk.Coins) error
}
