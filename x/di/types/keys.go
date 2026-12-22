package types

import "cosmossdk.io/collections"

const (
	// ModuleName defines the module name
	ModuleName = "di"

	// StoreKey defines the primary module store key
	StoreKey = ModuleName
)

var (
	// ParamsKey is the prefix of the module parameters.
	ParamsKey = collections.NewPrefix("p_di")
	// DigestKey prefixes the Digest entries, keyed by their raw bytes.
	DigestKey = collections.NewPrefix(1)
	// ExpiryQueueKey prefixes the expiry queue: expires (Unix seconds, 8 BE) ‖ digest.
	ExpiryQueueKey = collections.NewPrefix(2)
)
