package co_test

import (
	"context"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/verana-labs/cosmos-group"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

type stubDelegation struct{}

func (stubDelegation) CheckDelegateAuthorization(_ context.Context, _ uint64, _ string, _ detypes.MsgType, _ time.Time) error {
	return nil
}

func (stubDelegation) SponsorshipLive(context.Context, uint64, uint64) (bool, error) {
	return false, nil
}

type stubGroup struct{}

func (stubGroup) CreateGroupWithPolicy(_ context.Context, _ *group.MsgCreateGroupWithPolicy) (*group.MsgCreateGroupWithPolicyResponse, error) {
	return &group.MsgCreateGroupWithPolicyResponse{GroupId: 1, GroupPolicyAddress: "cosmos1policy"}, nil
}

type stubGF struct{}

func (stubGF) CreateInitialGFVersionForCorporation(_ context.Context, _ uint64, _, _, _ string) (uint64, uint64, error) {
	return 1, 1, nil
}
func (stubGF) ListVersionsByCorporation(_ context.Context, _ uint64, _ string, _ uint32, _ bool, _ string) ([]gftypes.GovernanceFrameworkVersionWithDocs, error) {
	return nil, nil
}
func (stubGF) DocumentCreationFee(context.Context) (math.Int, error) {
	return math.ZeroInt(), nil
}
func (stubGF) NetworkGFVersionInForce(context.Context) (uint32, error) {
	return 1, nil
}
func (stubGF) CheckNetworkGFAcceptance(_ context.Context, _ gftypes.CorporationView, _ time.Time) error {
	return nil
}

// stubGFDelegation + stubEcosystem satisfy the MOD-GF NewKeeper signature for
// tests that need to build a real GF concrete keeper (post-cycle-break).
type stubGFDelegation struct{}

func (stubGFDelegation) CheckDelegateAuthorization(_ context.Context, _ uint64, _ string, _ detypes.MsgType, _ time.Time) error {
	return nil
}
func (stubGFDelegation) ConsumeDelegateSpend(_ context.Context, _ uint64, _ string, _ detypes.MsgType, _ time.Time, _ sdk.Coins) error {
	return nil
}

func (stubGFDelegation) ResolveDebitAccount(_ context.Context, _ uint64, _ detypes.MsgType, _ sdk.Coins) (sdk.AccAddress, error) {
	return nil, nil
}

func (stubGFDelegation) HasDelegateAuthorization(_ context.Context, _ uint64, _ sdk.AccAddress) (bool, error) {
	return true, nil
}
func (stubGFDelegation) SetDelegateAcceptedCGFVersion(_ context.Context, _ uint64, _ string, _ uint32) error {
	return nil
}

type stubEcosystem struct{}

func (stubEcosystem) GetEcosystemView(_ context.Context, _ uint64) (gftypes.EcosystemView, bool, error) {
	return gftypes.EcosystemView{}, false, nil
}
func (stubEcosystem) SetEcosystemActiveVersion(_ context.Context, _ uint64, _ uint32, _ time.Time) error {
	return nil
}

// Compile-time interface assertions.
var (
	_ cotypes.DelegationKeeper = stubDelegation{}
	_ cotypes.GroupKeeper      = stubGroup{}
	_ cotypes.GFKeeper         = stubGF{}
	_ gftypes.DelegationKeeper = stubGFDelegation{}
	_ gftypes.EcosystemKeeper  = stubEcosystem{}
)
