package gf_test

import (
	"context"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/gf/types"
)

// Local stub keepers for module-level tests (the module pkg can't import
// x/gf/keeper without breaking the layer boundary; these mirror the runtime
// stubs).

type stubDelegationKeeper struct{}

func (stubDelegationKeeper) CheckDelegateAuthorization(_ context.Context, _ uint64, _ string, _ detypes.MsgType, _ time.Time) error {
	return nil
}
func (stubDelegationKeeper) ConsumeDelegateSpend(_ context.Context, _ uint64, _ string, _ detypes.MsgType, _ time.Time, _ sdk.Coins) error {
	return nil
}
func (stubDelegationKeeper) ResolveDebitAccount(_ context.Context, _ uint64, _ detypes.MsgType, _ sdk.Coins) (sdk.AccAddress, error) {
	return nil, nil
}
func (stubDelegationKeeper) HasDelegateAuthorization(_ context.Context, _ uint64, _ sdk.AccAddress) (bool, error) {
	return true, nil
}
func (stubDelegationKeeper) SetDelegateAcceptedCGFVersion(_ context.Context, _ uint64, _ string, _ uint32) error {
	return nil
}

type stubEcosystemKeeper struct{}

func (*stubEcosystemKeeper) GetEcosystemView(_ context.Context, _ uint64) (types.EcosystemView, bool, error) {
	return types.EcosystemView{}, false, nil
}
func (*stubEcosystemKeeper) SetEcosystemActiveVersion(_ context.Context, _ uint64, _ uint32, _ time.Time) error {
	return nil
}

type stubCorporationKeeper struct{}

func (*stubCorporationKeeper) ResolveSigner(_ context.Context, _, _ string) (types.CorporationView, bool, error) {
	return types.CorporationView{}, false, types.ErrSubjectNotFound
}
func (*stubCorporationKeeper) GetCorporationByPolicyAddress(_ context.Context, _ string) (types.CorporationView, error) {
	return types.CorporationView{}, types.ErrSubjectNotFound
}
func (*stubCorporationKeeper) GetByID(_ context.Context, _ uint64) (types.CorporationView, bool) {
	return types.CorporationView{}, false
}
func (*stubCorporationKeeper) SetActiveVersion(_ context.Context, _ uint64, _ uint32, _ time.Time) error {
	return nil
}
func (*stubCorporationKeeper) SetAcceptedNgfVersion(_ context.Context, _ uint64, _ uint32) error {
	return nil
}
