package types

import "cosmossdk.io/collections"

const (
	// ModuleName defines the module name
	ModuleName = "vs"

	// StoreKey defines the primary module store key
	StoreKey = ModuleName

	// MaxVidLength is the maximum length of a VID.
	MaxVidLength = 512
)

var (
	// ParamsKey is the prefix to retrieve all Params
	ParamsKey = collections.NewPrefix("p_vs")

	VerifiableServiceKey = collections.NewPrefix(1)
	// VerifiableServiceByVidKey indexes sha256 of a vid or a reserved_vid to vs_id.
	VerifiableServiceByVidKey = collections.NewPrefix(2)
	// VerifiableServiceByVsAccountKey indexes (vs_account, vs_id).
	VerifiableServiceByVsAccountKey = collections.NewPrefix(3)
	NextVerifiableServiceIDKey      = collections.NewPrefix(4)
	VsAccountBudgetKey              = collections.NewPrefix(5)
)
