package keeper_test

import (
	"context"
	"errors"
	"time"

	"cosmossdk.io/math"
	"github.com/verana-labs/cosmos-group"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

// mockDelegation lets a test pre-program AUTHZ-CHECK-1 results.
// Default zero value returns nil from CheckDelegateAuthorization (auth granted).
type mockDelegation struct {
	err        error
	calls      int
	gotCorpID  uint64
	gotMsgType detypes.MsgType
	// sponsorships holds the live (sponsor, sponsored) pairs.
	sponsorships map[[2]uint64]bool
}

func (m *mockDelegation) SponsorshipLive(_ context.Context, sponsorID, sponsoredID uint64) (bool, error) {
	return m.sponsorships[[2]uint64{sponsorID, sponsoredID}], nil
}

func (m *mockDelegation) CheckDelegateAuthorization(_ context.Context, corporationID uint64, _ string, msgType detypes.MsgType, _ time.Time) error {
	m.calls++
	m.gotCorpID = corporationID
	m.gotMsgType = msgType
	return m.err
}

// mockGroup simulates x/group's CreateGroupWithPolicy. The default zero value
// returns (tkPolicy, nil); set policy/err to override.
type mockGroup struct {
	policy   string
	groupID  uint64
	err      error
	gotReq   *group.MsgCreateGroupWithPolicy
	callsCnt int
}

func (m *mockGroup) CreateGroupWithPolicy(_ context.Context, req *group.MsgCreateGroupWithPolicy) (*group.MsgCreateGroupWithPolicyResponse, error) {
	m.callsCnt++
	m.gotReq = req
	if m.err != nil {
		return nil, m.err
	}
	addr := m.policy
	if addr == "" {
		addr = tkPolicy
	}
	gid := m.groupID
	if gid == 0 {
		gid = 1
	}
	return &group.MsgCreateGroupWithPolicyResponse{GroupId: gid, GroupPolicyAddress: addr}, nil
}

// mockGF captures calls to MOD-GF cross-module surface.
// `listResp` is returned by ListVersionsByCorporation; `createErr` short-circuits
// the seed call.
type mockGF struct {
	createErr  error
	createArgs struct {
		corpID                         uint64
		language, docURL, docDigestSRI string
	}
	createCalls int

	listResp []gftypes.GovernanceFrameworkVersionWithDocs
	listErr  error
	listArgs struct {
		corpID        uint64
		language      string
		activeVersion uint32
		activeOnly    bool
		preferredLang string
	}
	listCalls int

	ngfErr   error
	ngfCalls int
	ngfCo    gftypes.CorporationView
	ngfNow   time.Time

	ngfVersion    uint32
	ngfVersionErr error

	// docFee is the native value of gf_document_creation_fee.
	docFee    math.Int
	docFeeErr error
}

func (m *mockGF) DocumentCreationFee(context.Context) (math.Int, error) {
	if m.docFee.IsNil() {
		return math.ZeroInt(), m.docFeeErr
	}
	return m.docFee, m.docFeeErr
}

func (m *mockGF) NetworkGFVersionInForce(context.Context) (uint32, error) {
	if m.ngfVersion == 0 {
		return 1, m.ngfVersionErr
	}
	return m.ngfVersion, m.ngfVersionErr
}

func (m *mockGF) CheckNetworkGFAcceptance(_ context.Context, co gftypes.CorporationView, now time.Time) error {
	m.ngfCalls++
	m.ngfCo = co
	m.ngfNow = now
	return m.ngfErr
}

// CreateInitialGFVersionForCorporation returns gfv id 10 and gfd id 20.
func (m *mockGF) CreateInitialGFVersionForCorporation(_ context.Context, corpID uint64, language, docURL, docDigestSRI string) (uint64, uint64, error) {
	m.createCalls++
	m.createArgs.corpID = corpID
	m.createArgs.language = language
	m.createArgs.docURL = docURL
	m.createArgs.docDigestSRI = docDigestSRI
	return 10, 20, m.createErr
}

func (m *mockGF) ListVersionsByCorporation(_ context.Context, corpID uint64, language string, activeVersion uint32, activeOnly bool, preferredLang string) ([]gftypes.GovernanceFrameworkVersionWithDocs, error) {
	m.listCalls++
	m.listArgs.corpID = corpID
	m.listArgs.language = language
	m.listArgs.activeVersion = activeVersion
	m.listArgs.activeOnly = activeOnly
	m.listArgs.preferredLang = preferredLang
	return m.listResp, m.listErr
}

// errAuthDenied is a convenience for tests that want to simulate DE denial.
var errAuthDenied = errors.New("authorization denied")

// Compile-time interface assertions.
var (
	_ cotypes.DelegationKeeper = (*mockDelegation)(nil)
	_ cotypes.GroupKeeper      = (*mockGroup)(nil)
	_ cotypes.GFKeeper         = (*mockGF)(nil)
)
