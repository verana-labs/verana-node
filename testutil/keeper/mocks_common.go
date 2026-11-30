package keeper

import (
	"context"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"

	detypes "github.com/verana-labs/verana-node/x/de/types"
)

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

	// DelegateAuthErr takes precedence over ErrToReturn when non-nil.
	DelegateAuthErr error
}

func (m *MockDelegationKeeper) CheckDelegateAuthorization(_ context.Context, corporationID uint64, _ string, _ detypes.MsgType, _ time.Time) error {
	m.DelegateAuthCorpIDs = append(m.DelegateAuthCorpIDs, corporationID)
	if m.DelegateAuthErr != nil {
		return m.DelegateAuthErr
	}
	return m.ErrToReturn
}

func (m *MockDelegationKeeper) ConsumeDelegateSpend(_ context.Context, corporationID uint64, _ string, _ detypes.MsgType, _ time.Time, amount sdk.Coins) error {
	m.DelegateSpendCorpIDs = append(m.DelegateSpendCorpIDs, corporationID)
	m.DelegateSpendCalls = append(m.DelegateSpendCalls, amount)
	return m.ErrToReturn
}

func (m *MockDelegationKeeper) ResolveDebitAccount(_ context.Context, _ uint64, msgType detypes.MsgType, totals sdk.Coins) (sdk.AccAddress, error) {
	m.DebitCalls = append(m.DebitCalls, totals)
	m.DebitMsgTypes = append(m.DebitMsgTypes, msgType)
	return m.DebitAccount, m.DebitErr
}
