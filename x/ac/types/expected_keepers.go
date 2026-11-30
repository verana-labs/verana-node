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
	MintTrustUnits(ctx sdk.Context, p tdtypes.Participation, source sdk.AccAddress, amount math.Int) (mintedTu, mintedFiat math.LegacyDec, err error)
	GetParams(ctx context.Context) tdtypes.Params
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
	GetVerifiableService(ctx context.Context, id uint64) (vstypes.VerifiableService, error)
}

// CorporationView is what the accreditation module reads of a corporation.
type CorporationView struct {
	Id            uint64
	PolicyAddress string
}

// CorporationKeeper resolves the corporation of a message ([AUTHZ-CHECK-5]) and
// reports the group-proposal path.
type CorporationKeeper interface {
	ResolveSigner(ctx context.Context, corporation, signer string) (CorporationView, bool, error)
}

// DelegationKeeper runs the authorization checks and resolves funding accounts.
type DelegationKeeper interface {
	CheckDelegateAuthorization(ctx context.Context, corporationID uint64, delegate string, msgType detypes.MsgType, now time.Time) error
	ConsumeDelegateSpend(ctx context.Context, corporationID uint64, delegate string, msgType detypes.MsgType, now time.Time, amount sdk.Coins) error
	CheckVSAccountAuthorization(ctx context.Context, corporationID uint64, signer string, perm *detypes.AccreditationView, vs *detypes.VerifiableServiceView, msgType detypes.MsgType) error
	CheckVSAccountFeeGrant(ctx context.Context, corporation string, vs *detypes.VerifiableServiceView) error
	ResolveDebitAccount(ctx context.Context, corporationID uint64, msgType detypes.MsgType, totals sdk.Coins) (sdk.AccAddress, error)
	ResolveCreditAccount(ctx context.Context, corporationID uint64) (sdk.AccAddress, error)
}

// GovernanceFrameworkKeeper runs [GF-CHECK-3].
type GovernanceFrameworkKeeper interface {
	CheckEcosystemGFAcceptance(ctx context.Context, ecosystemID, corporationID uint64, now time.Time) error
}

// EcosystemKeeper gives the corporation that controls an ecosystem.
type EcosystemKeeper interface {
	EcosystemCorporationID(ctx context.Context, id uint64) (uint64, error)
}

// ExchangeRateKeeper prices the validation fees in native denom.
type ExchangeRateKeeper interface {
	GetPrice(ctx context.Context, baseAssetType cstypes.PricingAssetType, baseAsset string, quoteAssetType cstypes.PricingAssetType, quoteAsset string, amount math.Int) (math.Int, error)
}

// BankKeeper moves the escrowed amounts.
type BankKeeper interface {
	SendCoinsFromAccountToModule(ctx context.Context, senderAddr sdk.AccAddress, recipientModule string, amt sdk.Coins) error
	SendCoinsFromModuleToAccount(ctx context.Context, senderModule string, recipientAddr sdk.AccAddress, amt sdk.Coins) error
}

// AccountKeeper creates the escrow module account at genesis.
type AccountKeeper interface {
	GetModuleAccount(ctx context.Context, moduleName string) sdk.ModuleAccountI
}
