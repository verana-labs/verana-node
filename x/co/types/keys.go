package types

import "cosmossdk.io/collections"

const (
	// ModuleName defines the module name.
	ModuleName = "co"

	// StoreKey defines the primary module store key.
	StoreKey = ModuleName
)

var (
	ParamsKey                     = collections.NewPrefix(1)
	CorporationKey                = collections.NewPrefix(2) // id → CorporationRecord
	CorporationByPolicyAddressKey = collections.NewPrefix(3) // policy_address bytes → id (AUTHZ-CHECK-5)
	CounterKey                    = collections.NewPrefix(5)
)
