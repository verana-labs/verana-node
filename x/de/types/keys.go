package types

import "cosmossdk.io/collections"

const (
	// ModuleName defines the module name
	ModuleName = "de"

	// StoreKey defines the primary module store key
	StoreKey = ModuleName
)

var (
	// ParamsKey is the prefix of the module parameters.
	ParamsKey = collections.NewPrefix("p_de")

	// DelegateAuthorizationKey is the prefix for DelegateAuthorization storage,
	// keyed by (corporation_id, delegate).
	DelegateAuthorizationKey = collections.NewPrefix("da_de")

	// FeeGrantKey is the prefix for FeeGrant storage, keyed by the composite
	// (grantor_corporation_id, grantee).
	FeeGrantKey = collections.NewPrefix("fg_de")

	// SponsorshipKey is the prefix for Sponsorship storage, keyed by the
	// composite (sponsor_corporation_id, sponsored_corporation_id).
	SponsorshipKey = collections.NewPrefix("sp_de")
)
