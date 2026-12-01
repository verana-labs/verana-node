package keeper

import (
	"context"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
)

// MockExchangeRateKeeper is an identity price oracle for tests: it returns the
// amount unchanged, which matches the native (COIN, uvna) Case A path where no
// conversion happens. Tests exercising TU/COIN/FIAT conversion set their own.
type MockExchangeRateKeeper struct{}

func (MockExchangeRateKeeper) GetPrice(_ context.Context, _ cstypes.PricingAssetType, _ string, _ cstypes.PricingAssetType, _ string, amount math.Int) (math.Int, error) {
	return amount, nil
}

// MockTrustDepositKeeper is a no-op mock satisfying x/cs / x/pp /
// trustDeposit-consumer interfaces in test wiring. Extracted from the
// pre-rename testutil/keeper/trustregistry.go.
type MockTrustDepositKeeper struct {
	BarredCorps map[uint64]bool
	// Rate is trust_deposit_rate; 0 when nil.
	Rate *math.LegacyDec
}

func (m *MockTrustDepositKeeper) CorporationBarred(_ context.Context, corpID uint64) (bool, error) {
	return m.BarredCorps[corpID], nil
}

func (m *MockTrustDepositKeeper) GetTrustDepositRate(_ sdk.Context) math.LegacyDec {
	if m.Rate != nil {
		return *m.Rate
	}
	return math.LegacyZeroDec()
}

func (m *MockTrustDepositKeeper) GetUserAgentRewardRate(_ sdk.Context) math.LegacyDec {
	v, _ := math.LegacyNewDecFromStr("0")
	return v
}

func (m *MockTrustDepositKeeper) GetWalletUserAgentRewardRate(_ sdk.Context) math.LegacyDec {
	v, _ := math.LegacyNewDecFromStr("0")
	return v
}

// MockDelegationKeeper is a mock implementation of the DelegationKeeper
// interface used by cs / perm / td / ec tests. By default it allows all
// delegate authorizations (ErrToReturn is nil). Set ErrToReturn to simulate
// authorization failures. Extracted from the pre-rename
// testutil/keeper/trustregistry.go.
type MockDelegationKeeper struct {
	ErrToReturn error

	DelegateSpendCalls []sdk.Coins

	// DebitAccount is the funding account ResolveDebitAccount returns, DebitErr its error.
	DebitAccount  sdk.AccAddress
	DebitErr      error
	DebitCalls    []sdk.Coins
	DebitMsgTypes []detypes.MsgType

	// Corporation ids received by CheckDelegateAuthorization and ConsumeDelegateSpend.
	DelegateAuthCorpIDs  []uint64
	DelegateSpendCorpIDs []uint64

	// Per-method overrides take precedence over ErrToReturn when non-nil, so a
	// test can fail one authorization path while another succeeds (e.g. force the
	// delegate path to fail to exercise the vs-operator delegation path).
	DelegateAuthErr   error
	VSOperatorAuthErr error
	FeeGrantErr       error
	SpendErr          error

	FeeGrantCheckCalls []uint64 // participant ids
	VSOACheckMsgTypes  []detypes.MsgType

	GrantVSOACalls  []GrantVSOACall
	RevokeVSOACalls []uint64 // participant ids
	SyncVSOACalls   []uint64 // participant ids
}

type GrantVSOACall struct {
	CorporationID uint64
	VsOperator    string
	Record        detypes.ParticipantAuthorizationRecord
}

func (m *MockDelegationKeeper) Reset() {
	m.DelegateAuthCorpIDs = nil
	m.DelegateSpendCorpIDs = nil
	m.FeeGrantCheckCalls = nil
	m.VSOACheckMsgTypes = nil
	m.GrantVSOACalls = nil
	m.RevokeVSOACalls = nil
	m.SyncVSOACalls = nil
}

func (m *MockDelegationKeeper) CheckDelegateAuthorization(_ context.Context, corporationID uint64, _ string, _ detypes.MsgType, _ time.Time) error {
	m.DelegateAuthCorpIDs = append(m.DelegateAuthCorpIDs, corporationID)
	if m.DelegateAuthErr != nil {
		return m.DelegateAuthErr
	}
	return m.ErrToReturn
}

func (m *MockDelegationKeeper) CheckVSOperatorAuthorizationOnParticipant(_ context.Context, _ uint64, _ string, _ uint64, msgType detypes.MsgType) error {
	m.VSOACheckMsgTypes = append(m.VSOACheckMsgTypes, msgType)
	if m.VSOperatorAuthErr != nil {
		return m.VSOperatorAuthErr
	}
	return m.ErrToReturn
}

func (m *MockDelegationKeeper) CheckVSOperatorFeeGrant(_ context.Context, participantID uint64) error {
	m.FeeGrantCheckCalls = append(m.FeeGrantCheckCalls, participantID)
	if m.FeeGrantErr != nil {
		return m.FeeGrantErr
	}
	return m.ErrToReturn
}

func (m *MockDelegationKeeper) ConsumeDelegateSpend(_ context.Context, corporationID uint64, _ string, _ detypes.MsgType, _ time.Time, amount sdk.Coins) error {
	m.DelegateSpendCorpIDs = append(m.DelegateSpendCorpIDs, corporationID)
	m.DelegateSpendCalls = append(m.DelegateSpendCalls, amount)
	if m.SpendErr != nil {
		return m.SpendErr
	}
	return m.ErrToReturn
}

func (m *MockDelegationKeeper) ResolveDebitAccount(_ context.Context, _ uint64, msgType detypes.MsgType, totals sdk.Coins) (sdk.AccAddress, error) {
	m.DebitCalls = append(m.DebitCalls, totals)
	m.DebitMsgTypes = append(m.DebitMsgTypes, msgType)
	return m.DebitAccount, m.DebitErr
}

func (m *MockDelegationKeeper) ConsumeRecordSpend(_ context.Context, _ uint64, _ string, _ uint64, _ sdk.Coins) error {
	if m.SpendErr != nil {
		return m.SpendErr
	}
	return m.ErrToReturn
}

func (m *MockDelegationKeeper) GrantVSOperatorAuthorization(_ context.Context, corporationID uint64, vsOperator string, record detypes.ParticipantAuthorizationRecord) error {
	m.GrantVSOACalls = append(m.GrantVSOACalls, GrantVSOACall{CorporationID: corporationID, VsOperator: vsOperator, Record: record})
	return m.ErrToReturn
}

func (m *MockDelegationKeeper) RevokeVSOperatorAuthorization(_ context.Context, participantID uint64) error {
	m.RevokeVSOACalls = append(m.RevokeVSOACalls, participantID)
	return m.ErrToReturn
}

func (m *MockDelegationKeeper) SyncVSOperatorAuthorization(_ context.Context, participantID uint64) error {
	m.SyncVSOACalls = append(m.SyncVSOACalls, participantID)
	return m.ErrToReturn
}
