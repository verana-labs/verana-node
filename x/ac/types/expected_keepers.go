package types

import (
	"context"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// TrustDepositKeeper maintains the participation deposits, records their slashes
// and exclusions, and reports the bars and the network debt; the accreditation
// module calls it, never the reverse.
type TrustDepositKeeper interface {
	AddParticipationAccreditation(ctx context.Context, p tdtypes.Participation, accreditationID uint64) error
	RemoveParticipationAccreditation(ctx context.Context, p tdtypes.Participation, accreditationID uint64) error
	CorporationBarred(ctx context.Context, corporationID uint64) (bool, error)
	ParticipationBarred(ctx context.Context, p tdtypes.Participation) (bool, error)
	WalkServiceParticipations(ctx context.Context, vsID, schemaID uint64, fn func(tdtypes.ParticipationTrustDeposit) (bool, error)) error
	GetParticipation(ctx context.Context, p tdtypes.Participation) (tdtypes.ParticipationTrustDeposit, error)
	OpenNetworkDebt(ctx context.Context, corporationID uint64) (bool, error)
	CheckEcosystemBar(ctx context.Context, ecosystemID, corporationID uint64) error
	RecordEcosystemSlash(ctx sdk.Context, p tdtypes.Participation, tuAmount, fiatAmount math.LegacyDec, exclude bool) (*tdtypes.BarChange, error)
	SetParticipationExclusion(ctx sdk.Context, p tdtypes.Participation, excluded bool) (*tdtypes.BarChange, error)
}

// CredentialSchemaKeeper maintains root_accreditation_ids and gives the schema's digest algorithm.
type CredentialSchemaKeeper interface {
	GetCredentialSchemaById(ctx sdk.Context, id uint64) (cstypes.CredentialSchema, error)
	AddRootAccreditation(ctx context.Context, schemaID, accreditationID uint64) error
	RemoveRootAccreditation(ctx context.Context, schemaID, accreditationID uint64) error
}

// VerifiableServiceKeeper gives the corporation of an entry, the owner of its
// service entry, and the entry itself for its vid and VS account.
type VerifiableServiceKeeper interface {
	GetVerifiableServiceCorporationID(ctx context.Context, vsID uint64) (uint64, error)
	GetVerifiableService(ctx context.Context, id uint64) (vstypes.VerifiableService, error)
}

// CorporationView is what MOD-AC reads of a Corporation.
type CorporationView struct {
	Id uint64
}

// CorporationKeeper backs AUTHZ-CHECK-5 and the group-proposal path.
type CorporationKeeper interface {
	ResolveSigner(ctx context.Context, corporation, signer string) (CorporationView, bool, error)
}

// DelegationKeeper backs AUTHZ-CHECK-1, -3 and -4.
type DelegationKeeper interface {
	CheckDelegateAuthorization(ctx context.Context, corporationID uint64, delegate string, msgType detypes.MsgType, now time.Time) error
	CheckVSAccountAuthorization(ctx context.Context, corporationID uint64, signer string, perm *detypes.AccreditationView, vs *detypes.VerifiableServiceView, msgType detypes.MsgType) error
	CheckVSAccountFeeGrant(ctx context.Context, corporation string, vs *detypes.VerifiableServiceView) error
}

// EcosystemKeeper gives the controller of an ecosystem.
type EcosystemKeeper interface {
	EcosystemCorporationID(ctx context.Context, id uint64) (uint64, error)
}

// AccountKeeper creates the escrow module account at genesis.
type AccountKeeper interface {
	GetModuleAccount(ctx context.Context, moduleName string) sdk.ModuleAccountI
}

// BankKeeper refunds the escrow of a pending renewal.
type BankKeeper interface {
	SendCoinsFromModuleToAccount(ctx context.Context, senderModule string, recipientAddr sdk.AccAddress, amt sdk.Coins) error
}

// GovernanceFrameworkKeeper runs GF-CHECK-3.
type GovernanceFrameworkKeeper interface {
	CheckEcosystemGFAcceptance(ctx context.Context, ecosystemID, corporationID uint64, now time.Time) error
}
