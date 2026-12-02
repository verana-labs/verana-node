package types

import (
	"encoding/binary"
	"fmt"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
)

const (
	// ModuleName defines the module name
	ModuleName = "td"

	// StoreKey defines the primary module store key
	StoreKey = ModuleName

	// MemStoreKey defines the in-memory store key
	MemStoreKey = "mem_trustdeposit"

	RouterKey = ModuleName
)

var (
	ParamsKey       = []byte("p_trustdeposit")
	TrustDepositKey = collections.NewPrefix(1)
	// ParticipationTrustDepositKey is keyed by vs_id (8) ‖ schema_id (8) ‖ role (1).
	ParticipationTrustDepositKey = collections.NewPrefix(2)
	// PendingTuDecayRateKey holds the tu_decay_rate applied at the first epoch boundary processed after the update.
	PendingTuDecayRateKey = collections.NewPrefix(3)
	// EcosystemBarKey is keyed by ecosystem_id (8) ‖ corporation_id (8).
	EcosystemBarKey    = collections.NewPrefix(4)
	TuPegValueKey      = collections.NewPrefix(5)
	EpochOriginKey     = collections.NewPrefix(6)
	LastClosedEpochKey = collections.NewPrefix(7)
	// NetworkGasPriceNativeKey holds the gas price of the current epoch in native denom base units.
	NetworkGasPriceNativeKey = collections.NewPrefix(8)
)

const (
	BondDenom = "uvna"
)

func KeyPrefix(p string) []byte {
	return []byte(p)
}

// participationKeyLen is the length of a ParticipationTrustDeposit key.
const participationKeyLen = 17

// Key returns the store key of the participation.
func (p Participation) Key() []byte {
	k := make([]byte, 0, participationKeyLen)
	k = binary.BigEndian.AppendUint64(k, p.VsId)
	k = binary.BigEndian.AppendUint64(k, p.SchemaId)
	return append(k, byte(p.Role))
}

// ParseParticipationKey decodes a ParticipationTrustDeposit key.
func ParseParticipationKey(k []byte) (Participation, error) {
	if len(k) != participationKeyLen {
		return Participation{}, fmt.Errorf("invalid participation key length %d", len(k))
	}
	return Participation{
		VsId:     binary.BigEndian.Uint64(k[:8]),
		SchemaId: binary.BigEndian.Uint64(k[8:16]),
		Role:     AccreditationRole(k[16]),
	}, nil
}

// Validate checks that the participation names a service entry, a schema and a role.
func (p Participation) Validate() error {
	if p.VsId == 0 || p.SchemaId == 0 {
		return errorsmod.Wrap(ErrInvalidParticipation, "vs_id and schema_id must be set")
	}
	if p.Role == AccreditationRole_UNSPECIFIED || AccreditationRole_name[int32(p.Role)] == "" {
		return errorsmod.Wrapf(ErrInvalidParticipation, "invalid role %d", p.Role)
	}
	return nil
}

// String formats the participation as its key (vs_id, schema_id, role).
func (p Participation) String() string {
	return fmt.Sprintf("(%d, %d, %s)", p.VsId, p.SchemaId, p.Role)
}

// Participation returns the key of the deposit.
func (d ParticipationTrustDeposit) Participation() Participation {
	return Participation{VsId: d.VsId, SchemaId: d.SchemaId, Role: d.Role}
}

// Barred reports a positive debt or an exclusion.
func (d ParticipationTrustDeposit) Barred() bool {
	return d.UnrepaidSlash.IsPositive() || d.Excluded
}

// Empty reports a deposit with no entry, no trust units, no debt, no slash and no
// exclusion. A cost basis left by a mint whose units rounded to 0 keeps it.
func (d ParticipationTrustDeposit) Empty() bool {
	return len(d.AccreditationIds) == 0 && d.Tu.IsZero() && d.FiatCost.IsZero() && d.UnrepaidSlash.IsZero() && d.SlashCount == 0 && !d.Excluded
}

// Barred reports a positive network debt or an exclusion.
func (td TrustDeposit) Barred() bool {
	return td.UnrepaidSlash.IsPositive() || td.Excluded
}
