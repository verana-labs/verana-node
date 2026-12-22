package keeper_test

import (
	"context"
	"errors"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

type mockDelegation struct {
	err       error
	calls     int
	gotCorpID uint64

	spendErr     error
	spendCalls   int
	spendMsgType detypes.MsgType
	spent        sdk.Coins

	payer        sdk.AccAddress
	debitErr     error
	debitCalls   int
	debitMsgType detypes.MsgType
	debitTotals  sdk.Coins
}

func (m *mockDelegation) CheckDelegateAuthorization(_ context.Context, corporationID uint64, _ string, _ detypes.MsgType, _ time.Time) error {
	m.calls++
	m.gotCorpID = corporationID
	return m.err
}

func (m *mockDelegation) ConsumeDelegateSpend(_ context.Context, _ uint64, _ string, msgType detypes.MsgType, _ time.Time, amount sdk.Coins) error {
	m.spendCalls++
	m.spendMsgType = msgType
	m.spent = amount
	return m.spendErr
}

func (m *mockDelegation) ResolveDebitAccount(_ context.Context, _ uint64, msgType detypes.MsgType, totals sdk.Coins) (sdk.AccAddress, error) {
	m.debitCalls++
	m.debitMsgType = msgType
	m.debitTotals = totals
	return m.payer, m.debitErr
}

type mockCorporation struct {
	byAddr map[string]types.CorporationView
}

func newMockCorporation() *mockCorporation {
	return &mockCorporation{byAddr: map[string]types.CorporationView{}}
}

func (m *mockCorporation) register(addr string, id uint64) {
	m.byAddr[addr] = types.CorporationView{Id: id, PolicyAddress: addr, Language: "en", ActiveVersion: 1}
}

func (m *mockCorporation) ResolveSigner(_ context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	v, ok := m.byAddr[corporation]
	if !ok {
		return types.CorporationView{}, false, cotypes.ErrCorporationNotRegistered
	}
	return v, signer == corporation, nil
}

type mockGF struct {
	createErr   error
	createCalls int
	createArgs  struct {
		ecID                           uint64
		language, docURL, docDigestSRI string
	}

	// docFee is the native value of gf_document_creation_fee.
	docFee    math.Int
	docFeeErr error

	listResp  []gftypes.GovernanceFrameworkVersionWithDocs
	listErr   error
	listCalls int
	listArgs  struct {
		ecID          uint64
		language      string
		activeVersion uint32
		activeOnly    bool
		preferredLang string
	}
}

func (m *mockGF) CreateInitialGFVersionForEcosystem(_ context.Context, ecID uint64, language, docURL, docDigestSRI string) (uint64, uint64, error) {
	m.createCalls++
	m.createArgs.ecID = ecID
	m.createArgs.language = language
	m.createArgs.docURL = docURL
	m.createArgs.docDigestSRI = docDigestSRI
	if m.createErr != nil {
		return 0, 0, m.createErr
	}
	return 10 + ecID, 20 + ecID, nil
}

func (m *mockGF) DocumentCreationFee(context.Context) (math.Int, error) {
	if m.docFee.IsNil() {
		return math.ZeroInt(), m.docFeeErr
	}
	return m.docFee, m.docFeeErr
}

func (m *mockGF) ListVersionsByEcosystem(_ context.Context, ecID uint64, language string, activeVersion uint32, activeOnly bool, preferredLang string) ([]gftypes.GovernanceFrameworkVersionWithDocs, error) {
	m.listCalls++
	m.listArgs.ecID = ecID
	m.listArgs.language = language
	m.listArgs.activeVersion = activeVersion
	m.listArgs.activeOnly = activeOnly
	m.listArgs.preferredLang = preferredLang
	return m.listResp, m.listErr
}

// mockVS holds the owner of each service entry and the rotation window.
type mockVS struct {
	owners        map[uint64]uint64
	maxTransition time.Duration
}

func newMockVS() *mockVS {
	return &mockVS{owners: map[uint64]uint64{}, maxTransition: 180 * 24 * time.Hour}
}

func (m *mockVS) GetVerifiableServiceCorporationID(_ context.Context, vsID uint64) (uint64, error) {
	owner, ok := m.owners[vsID]
	if !ok {
		return 0, vstypes.ErrVerifiableServiceNotFound
	}
	return owner, nil
}

func (m *mockVS) VidRotationMaxTransition(context.Context) (time.Duration, error) {
	return m.maxTransition, nil
}

type mockBank struct {
	sendErr error
	from    sdk.AccAddress
	module  string
	sent    sdk.Coins
}

func (m *mockBank) SendCoinsFromAccountToModule(_ context.Context, from sdk.AccAddress, module string, amt sdk.Coins) error {
	m.from, m.module, m.sent = from, module, amt
	return m.sendErr
}

var errAuthDenied = errors.New("authorization denied")

var (
	_ types.DelegationKeeper        = (*mockDelegation)(nil)
	_ types.CorporationKeeper       = (*mockCorporation)(nil)
	_ types.GFKeeper                = (*mockGF)(nil)
	_ types.VerifiableServiceKeeper = (*mockVS)(nil)
	_ types.BankKeeper              = (*mockBank)(nil)
)
