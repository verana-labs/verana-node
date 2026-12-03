package keeper_test

import (
	"context"
	"errors"
	"slices"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

var errUnauthorized = errors.New("delegate not authorized")

type debit struct {
	msgType detypes.MsgType
	totals  sdk.Coins
}

// onboardingMocks stands for the corporation, delegation, governance framework,
// ecosystem, exchange rate, bank and auth keepers.
type onboardingMocks struct {
	corps       map[string]uint64
	delegates   map[string]bool
	consumed    []sdk.Coins
	vsChecks    []detypes.AccreditationView
	notAccepted map[[2]uint64]bool
	controllers map[uint64]uint64
	prices      map[string]int64
	priceErr    error
	balances    map[string]sdk.Coins
	funders     map[uint64]sdk.AccAddress
	debits      []debit
	vsAccounts  map[uint64]vstypes.VerifiableService
	vsSpent     map[uint64]sdk.Coins
}

func newOnboardingMocks() *onboardingMocks {
	return &onboardingMocks{
		corps: map[string]uint64{}, delegates: map[string]bool{}, notAccepted: map[[2]uint64]bool{},
		controllers: map[uint64]uint64{}, prices: map[string]int64{}, balances: map[string]sdk.Coins{},
		funders: map[uint64]sdk.AccAddress{}, vsAccounts: map[uint64]vstypes.VerifiableService{}, vsSpent: map[uint64]sdk.Coins{},
	}
}

func (m *onboardingMocks) ResolveSigner(_ context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	id, ok := m.corps[corporation]
	if !ok {
		return types.CorporationView{}, false, errors.New("corporation not registered")
	}
	return types.CorporationView{Id: id}, signer == corporation, nil
}

func (m *onboardingMocks) CheckDelegateAuthorization(_ context.Context, _ uint64, delegate string, msgType detypes.MsgType, _ time.Time) error {
	if !m.delegates[delegate+msgType.String()] {
		return errUnauthorized
	}
	return nil
}

func (m *onboardingMocks) ConsumeDelegateSpend(_ context.Context, _ uint64, _ string, _ detypes.MsgType, _ time.Time, amount sdk.Coins) error {
	m.consumed = append(m.consumed, amount)
	return nil
}

func (m *onboardingMocks) CheckVSAccountAuthorization(_ context.Context, corporationID uint64, signer string, perm *detypes.AccreditationView, vs *detypes.VerifiableServiceView, msgType detypes.MsgType) error {
	if perm != nil {
		m.vsChecks = append(m.vsChecks, *perm)
		if !perm.Active {
			return errUnauthorized
		}
	}
	if vs.CorporationId != corporationID || vs.VsAccount != signer || !slices.Contains(vs.MsgTypes, msgType) {
		return errUnauthorized
	}
	return nil
}

func (m *onboardingMocks) ConsumeVSAccountSpend(_ context.Context, vsID uint64, amount sdk.Coins) error {
	m.vsSpent[vsID] = m.vsSpent[vsID].Add(amount...)
	return nil
}

func (m *onboardingMocks) SendCoins(_ context.Context, from, to sdk.AccAddress, amt sdk.Coins) error {
	return m.move(from, to, amt)
}

func (m *onboardingMocks) CheckVSAccountFeeGrant(context.Context, string, *detypes.VerifiableServiceView) error {
	return nil
}

func (m *onboardingMocks) ResolveDebitAccount(_ context.Context, corporationID uint64, msgType detypes.MsgType, totals sdk.Coins) (sdk.AccAddress, error) {
	m.debits = append(m.debits, debit{msgType, totals})
	funder := m.funders[corporationID]
	if !m.balances[funder.String()].IsAllGTE(totals) {
		return nil, errors.New("no funding account")
	}
	return funder, nil
}

func (m *onboardingMocks) ResolveCreditAccount(_ context.Context, corporationID uint64) (sdk.AccAddress, error) {
	return m.funders[corporationID], nil
}

func (m *onboardingMocks) CheckEcosystemGFAcceptance(_ context.Context, ecosystemID, corporationID uint64, _ time.Time) error {
	if m.notAccepted[[2]uint64{ecosystemID, corporationID}] {
		return gftypes.ErrGFNotAccepted
	}
	return nil
}

func (m *onboardingMocks) EcosystemCorporationID(_ context.Context, id uint64) (uint64, error) {
	return m.controllers[id], nil
}

func (m *onboardingMocks) GetPrice(_ context.Context, _ cstypes.PricingAssetType, base string, _ cstypes.PricingAssetType, _ string, amount math.Int) (math.Int, error) {
	if m.priceErr != nil {
		return math.Int{}, m.priceErr
	}
	return amount.MulRaw(m.prices[base]), nil
}

func (m *onboardingMocks) move(from, to sdk.AccAddress, amt sdk.Coins) error {
	if !m.balances[from.String()].IsAllGTE(amt) {
		return errors.New("insufficient funds")
	}
	m.balances[from.String()] = m.balances[from.String()].Sub(amt...)
	m.balances[to.String()] = m.balances[to.String()].Add(amt...)
	return nil
}

func (m *onboardingMocks) SendCoinsFromAccountToModule(_ context.Context, from sdk.AccAddress, module string, amt sdk.Coins) error {
	return m.move(from, authtypes.NewModuleAddress(module), amt)
}

func (m *onboardingMocks) SendCoinsFromModuleToAccount(_ context.Context, module string, to sdk.AccAddress, amt sdk.Coins) error {
	return m.move(authtypes.NewModuleAddress(module), to, amt)
}

func (m *onboardingMocks) GetModuleAccount(_ context.Context, name string) sdk.ModuleAccountI {
	return authtypes.NewEmptyModuleAccount(name)
}

func (m *onboardingMocks) balance(addr sdk.AccAddress) sdk.Coins { return m.balances[addr.String()] }

// mockVS gives the VS accounts of the onboarding tests their message types.
type mockVS struct {
	*mockServices
	accounts map[uint64]vstypes.VerifiableService
}

func (m *mockVS) GetVerifiableService(ctx context.Context, id uint64) (vstypes.VerifiableService, error) {
	vs, ok := m.accounts[id]
	if !ok {
		return m.mockServices.GetVerifiableService(ctx, id)
	}
	vs.Id, vs.CorporationId = id, m.owners[id]
	return vs, nil
}

// The slash and resolver tests never touch an escrow.

func (m *mockDelegation) ConsumeDelegateSpend(context.Context, uint64, string, detypes.MsgType, time.Time, sdk.Coins) error {
	return nil
}

func (m *mockDelegation) ResolveDebitAccount(context.Context, uint64, detypes.MsgType, sdk.Coins) (sdk.AccAddress, error) {
	return nil, errors.New("no funding account")
}

func (m *mockDelegation) ResolveCreditAccount(context.Context, uint64) (sdk.AccAddress, error) {
	return nil, errors.New("no funding account")
}

func (m *mockBank) SendCoinsFromAccountToModule(context.Context, sdk.AccAddress, string, sdk.Coins) error {
	return errors.New("unexpected escrow")
}

// mockDigests holds the anchors of the credential digests.
type mockDigests struct {
	anchors map[string][2]uint64
	expires map[string]time.Time
}

func (m *mockDigests) DigestAnchor(_ context.Context, digest []byte) (uint64, uint64, bool, error) {
	a, ok := m.anchors[string(digest)]
	return a[0], a[1], ok, nil
}

func (m *mockDigests) StoreCredentialDigest(_ context.Context, digest []byte, vsID, schemaID uint64, expires time.Time) error {
	if _, ok := m.anchors[string(digest)]; ok {
		return nil
	}
	m.anchors[string(digest)] = [2]uint64{vsID, schemaID}
	if m.expires == nil {
		m.expires = map[string]time.Time{}
	}
	m.expires[string(digest)] = expires
	return nil
}
