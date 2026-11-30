package types

import "cosmossdk.io/collections"

const (
	// ModuleName defines the module name.
	ModuleName = "ac"

	// StoreKey defines the primary module store key.
	StoreKey = ModuleName
)

var (
	ParamsKey              = collections.NewPrefix(0)
	AccreditationKey       = collections.NewPrefix(1)
	NextAccreditationIDKey = collections.NewPrefix(2)
	// ExpiryQueueKey holds (effective_until, id) for every VALIDATED entry with an effective_until.
	ExpiryQueueKey = collections.NewPrefix(3)
)
