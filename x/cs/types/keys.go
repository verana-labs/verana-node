package types

import (
	"cosmossdk.io/collections"
)

const (
	// ModuleName defines the module name
	ModuleName = "cs"

	// StoreKey defines the primary module store key
	StoreKey = ModuleName

	// MemStoreKey defines the in-memory store key
	MemStoreKey = "mem_credentialschema"

	// RouterKey defines the module's message routing key
	RouterKey = ModuleName

	// MaxRootAccreditations bounds root_accreditation_ids: the current root entry and one successor.
	MaxRootAccreditations = 2
)

var (
	ParamsKey           = []byte("p_credentialschema")
	CredentialSchemaKey = collections.NewPrefix(1)
	CounterKey          = collections.NewPrefix(2)
)

func KeyPrefix(p string) []byte {
	return []byte(p)
}
