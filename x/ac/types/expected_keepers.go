package types

import (
	"context"

	sdk "github.com/cosmos/cosmos-sdk/types"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// TrustDepositKeeper maintains the accreditation_ids of the participation deposits
// and reports the barred state; the accreditation module calls it, never the reverse.
type TrustDepositKeeper interface {
	AddParticipationAccreditation(ctx context.Context, p tdtypes.Participation, accreditationID uint64) error
	RemoveParticipationAccreditation(ctx context.Context, p tdtypes.Participation, accreditationID uint64) error
	CorporationBarred(ctx context.Context, corporationID uint64) (bool, error)
	ParticipationBarred(ctx context.Context, p tdtypes.Participation) (bool, error)
	WalkServiceParticipations(ctx context.Context, vsID, schemaID uint64, fn func(tdtypes.ParticipationTrustDeposit) (bool, error)) error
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
