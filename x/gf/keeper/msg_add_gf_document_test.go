package keeper_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	cerrors "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/gf/keeper"
	"github.com/verana-labs/verana-node/x/gf/types"
)

const (
	testCorp     = "cosmos14wcc52lpsxwuxxhqjxrhvuumhm0xr6z247un93"
	testDelegate = "cosmos1fvz0kp4jfseea3zyduu78dd5yqcwrarwtxthjn"
	testDigest   = "sha384-MzNNbQTWCSUSi0bbz7dbua+RcENv7C6FvlmYJ1Y+I727HsPOHdzwELMYO9Mz68M2"
	testURL      = "https://example.com/gf-v1.html"
)

// mockDelegation implements types.DelegationKeeper.
type mockDelegation struct{ err error }

func (m mockDelegation) CheckDelegateAuthorization(_ context.Context, _ uint64, _ string, _ detypes.MsgType, _ time.Time) error {
	return m.err
}

func (m mockDelegation) ConsumeDelegateSpend(context.Context, uint64, string, detypes.MsgType, time.Time, sdk.Coins) error {
	return m.err
}

func (m mockDelegation) ResolveDebitAccount(context.Context, uint64, detypes.MsgType, sdk.Coins) (sdk.AccAddress, error) {
	return nil, m.err
}

func (m mockDelegation) HasDelegateAuthorization(_ context.Context, _ uint64, _ sdk.AccAddress) (bool, error) {
	return m.err == nil, nil
}

func (m mockDelegation) SetDelegateAcceptedCGFVersion(_ context.Context, _ uint64, _ string, _ uint32) error {
	return m.err
}

// recordingDelegation records the AUTHZ-CHECK-1 calls and the acceptances it receives.
type recordingDelegation struct {
	calls       int
	gotCorpID   uint64
	gotMsgType  detypes.MsgType
	missing     bool
	accepted    uint32
	acceptedBy  string
	acceptedFor uint64

	// payer is the funding account ResolveDebitAccount returns, debitErr its error.
	payer        sdk.AccAddress
	debitErr     error
	debitMsgType detypes.MsgType
	debitTotals  sdk.Coins
	debitCorpID  uint64
	spendCalls   int
	spent        sdk.Coins
}

func (m *recordingDelegation) ConsumeDelegateSpend(_ context.Context, _ uint64, _ string, _ detypes.MsgType, _ time.Time, amount sdk.Coins) error {
	m.spendCalls++
	m.spent = amount
	return nil
}

func (m *recordingDelegation) ResolveDebitAccount(_ context.Context, corporationID uint64, msgType detypes.MsgType, totals sdk.Coins) (sdk.AccAddress, error) {
	m.debitCorpID, m.debitMsgType, m.debitTotals = corporationID, msgType, totals
	return m.payer, m.debitErr
}

func (m *recordingDelegation) CheckDelegateAuthorization(_ context.Context, corporationID uint64, _ string, msgType detypes.MsgType, _ time.Time) error {
	m.calls++
	m.gotCorpID = corporationID
	m.gotMsgType = msgType
	return nil
}

func (m *recordingDelegation) HasDelegateAuthorization(_ context.Context, _ uint64, _ sdk.AccAddress) (bool, error) {
	return !m.missing, nil
}

func (m *recordingDelegation) SetDelegateAcceptedCGFVersion(_ context.Context, corporationID uint64, delegate string, version uint32) error {
	if m.missing {
		return detypes.ErrAuthzNotFound
	}
	m.accepted, m.acceptedBy, m.acceptedFor = version, delegate, corporationID
	return nil
}

// mockEcosystem implements types.EcosystemKeeper.
type mockEcosystem struct {
	view     types.EcosystemView
	found    bool
	err      error
	setFn    func(uint64, uint32) error
	deadline time.Time
	gotID    uint64
}

func (m *mockEcosystem) GetEcosystemView(_ context.Context, id uint64) (types.EcosystemView, bool, error) {
	m.gotID = id
	return m.view, m.found, m.err
}
func (m *mockEcosystem) SetEcosystemActiveVersion(_ context.Context, id uint64, v uint32, deadline time.Time) error {
	m.deadline = deadline
	if m.setFn != nil {
		return m.setFn(id, v)
	}
	return nil
}

// mockCorporation implements types.CorporationKeeper.
type mockCorporation struct {
	view     types.CorporationView
	found    bool
	setFn    func(uint64, uint32) error
	deadline time.Time
	// gfCheck1Err fails GF-CHECK-1, which only ResolveSigner runs.
	gfCheck1Err error
	acceptedNgf uint32
}

func (m *mockCorporation) ResolveSigner(_ context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	if !m.found {
		return types.CorporationView{}, false, cotypes.ErrCorporationNotRegistered
	}
	if m.gfCheck1Err != nil {
		return types.CorporationView{}, false, m.gfCheck1Err
	}
	return m.view, signer == corporation, nil
}

func (m *mockCorporation) GetCorporationByPolicyAddress(_ context.Context, _ string) (types.CorporationView, error) {
	if !m.found {
		return types.CorporationView{}, cotypes.ErrCorporationNotRegistered
	}
	return m.view, nil
}
func (m *mockCorporation) GetByID(_ context.Context, _ uint64) (types.CorporationView, bool) {
	return m.view, m.found
}
func (m *mockCorporation) SetActiveVersion(_ context.Context, id uint64, v uint32, deadline time.Time) error {
	m.deadline = deadline
	if m.setFn != nil {
		return m.setFn(id, v)
	}
	return nil
}
func (m *mockCorporation) SetAcceptedNgfVersion(_ context.Context, _ uint64, v uint32) error {
	m.acceptedNgf = v
	return nil
}

func validMsg(corp, op string, ecoID uint64, version uint32) *types.MsgAddGovernanceFrameworkDocument {
	return &types.MsgAddGovernanceFrameworkDocument{
		Corporation:  corp,
		Signer:       op,
		EcosystemId:  ecoID,
		DocLanguage:  "en",
		DocUrl:       testURL,
		DocDigestSri: testDigest,
		Version:      version,
	}
}

func TestAddGovernanceFrameworkDocument(t *testing.T) {
	t.Run("MOD-GF-MSG-1: happy path adds GFV+GFD to Corporation subject", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en", ActiveVersion: 0},
			found: true,
		}
		eco := &mockEcosystem{}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, eco, corp)
		ms := keeper.NewMsgServerImpl(k)

		now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
		ctx = ctx.WithBlockTime(now)

		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.NoError(t, err)

		var gfvCount int
		_ = k.GFVersion.Walk(ctx, nil, func(_ uint64, gfv types.GovernanceFrameworkVersion) (bool, error) {
			gfvCount++
			require.Equal(t, uint64(1), gfv.CorporationId)
			require.Zero(t, gfv.EcosystemId)
			require.Equal(t, uint32(1), gfv.Version)
			require.Nil(t, gfv.ActiveSince, "draft version is null until activation")
			return false, nil
		})
		require.Equal(t, 1, gfvCount)

		attrs := eventAttrs(ctx, types.EventTypeAddGovernanceFrameworkDocument)
		require.Equal(t, "1", attrs["corporation_id"])
		require.Equal(t, "1", attrs[types.AttributeKeyGFVersionID])
		require.Equal(t, "1", attrs[types.AttributeKeyGFDocID])
		require.NotContains(t, attrs, "msg")
	})

	t.Run("AUTHZ-CHECK-5 runs GF-CHECK-1", func(t *testing.T) {
		corp := &mockCorporation{view: types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en"}, found: true, gfCheck1Err: types.ErrGFNotAccepted}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, corp)
		_, err := keeper.NewMsgServerImpl(k).AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.ErrorIs(t, err, types.ErrGFNotAccepted)
	})

	t.Run("MOD-GF-MSG-1-2-1: AUTHZ-CHECK-1 failure aborts", func(t *testing.T) {
		corp := &mockCorporation{view: types.CorporationView{Id: 1, PolicyAddress: testCorp}, found: true}
		eco := &mockEcosystem{}
		k, ctx := keepertest.GfKeeperWithDelegation(t,
			mockDelegation{err: cerrors.Wrap(sdkerrors.ErrUnauthorized, "unauthorized")},
			eco, corp,
		)
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.Error(t, err)
	})

	t.Run("MOD-GF-MSG-1-2-1: group-proposal path skips AUTHZ-CHECK-1 and carries the message", func(t *testing.T) {
		corp := &mockCorporation{view: types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en"}, found: true}
		k, ctx := keepertest.GfKeeperWithDelegation(t,
			mockDelegation{err: cerrors.Wrap(sdkerrors.ErrUnauthorized, "unauthorized")},
			&mockEcosystem{}, corp,
		)
		_, err := keeper.NewMsgServerImpl(k).AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testCorp, 0, 1))
		require.NoError(t, err)

		attrs := eventAttrs(ctx, types.EventTypeAddGovernanceFrameworkDocument)
		require.Equal(t, "1", attrs["corporation_id"])
		require.Contains(t, attrs["msg"], `"signer":"`+testCorp+`"`)
	})

	t.Run("MOD-GF-MSG-1-2-1: ecosystem not controlled by signer aborts", func(t *testing.T) {
		// AUTHZ-CHECK-5 resolves signing corp to co.id = 1; ecosystem #1's CorporationID = 999 (different) → not controlled.
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en", ActiveVersion: 0},
			found: true,
		}
		eco := &mockEcosystem{
			view:  types.EcosystemView{Id: 1, CorporationID: 999, Language: "en"},
			found: true,
		}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, eco, corp)
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 1, 1))
		require.ErrorIs(t, err, types.ErrSubjectNotControlled)
	})

	t.Run("MOD-GF-MSG-1-2-1: version must be > active_version", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en", ActiveVersion: 2},
			found: true,
		}
		eco := &mockEcosystem{}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, eco, corp)
		ms := keeper.NewMsgServerImpl(k)
		// Set up a v1 first so MaxV becomes 1 and v2 attempt fails on active_version check.
		_, _ = ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		_, _ = ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 2))
		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 2))
		require.ErrorIs(t, err, types.ErrInvalidVersion)
	})

	t.Run("MOD-GF-MSG-1-3: replaces existing GFD for same language", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en", ActiveVersion: 0},
			found: true,
		}
		eco := &mockEcosystem{}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, eco, corp)
		ms := keeper.NewMsgServerImpl(k)

		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.NoError(t, err)

		updated := validMsg(testCorp, testDelegate, 0, 1)
		updated.DocUrl = "https://example.com/gf-v1-updated.html"
		_, err = ms.AddGovernanceFrameworkDocument(ctx, updated)
		require.NoError(t, err)

		var gfdCount int
		_ = k.GFDocument.Walk(ctx, nil, func(_ uint64, d types.GovernanceFrameworkDocument) (bool, error) {
			gfdCount++
			require.Equal(t, "https://example.com/gf-v1-updated.html", d.Url)
			return false, nil
		})
		require.Equal(t, 1, gfdCount, "GFD count must be 1 — same-language doc must be replaced, not appended")
	})

	t.Run("MOD-GF-MSG-1-3: replaces existing GFD for same language in another case", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en", ActiveVersion: 0},
			found: true,
		}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, corp)
		ms := keeper.NewMsgServerImpl(k)

		for i, lang := range []string{"en-US", "EN-us", "en-us"} {
			msg := validMsg(testCorp, testDelegate, 0, 1)
			msg.DocLanguage = lang
			msg.DocUrl = fmt.Sprintf("https://example.com/gf-v1-%d.html", i)
			_, err := ms.AddGovernanceFrameworkDocument(ctx, msg)
			require.NoError(t, err)
		}

		var docs []types.GovernanceFrameworkDocument
		_ = k.GFDocument.Walk(ctx, nil, func(_ uint64, d types.GovernanceFrameworkDocument) (bool, error) {
			docs = append(docs, d)
			return false, nil
		})
		require.Len(t, docs, 1)
		require.Equal(t, "en-US", docs[0].Language)
		require.Equal(t, "https://example.com/gf-v1-2.html", docs[0].Url)
	})

	t.Run("MOD-GF-MSG-1-3: created timestamps are whole seconds", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en", ActiveVersion: 0},
			found: true,
		}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, corp)
		ms := keeper.NewMsgServerImpl(k)
		ctx = ctx.WithBlockTime(time.Date(2026, 5, 20, 12, 0, 0, 604667968, time.UTC))
		want := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)

		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.NoError(t, err)

		gfv, err := k.GFVersion.Get(ctx, 1)
		require.NoError(t, err)
		require.Equal(t, want, gfv.Created.UTC())
		gfd, err := k.GFDocument.Get(ctx, 1)
		require.NoError(t, err)
		require.Equal(t, want, gfd.Created.UTC())
	})

	t.Run("MOD-GF-MSG-1-2-1: ecosystem not found aborts", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en"},
			found: true,
		}
		eco := &mockEcosystem{found: false} // GetEcosystemView returns (zero, false)
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, eco, corp)
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 42, 1))
		require.ErrorIs(t, err, types.ErrSubjectNotFound)

		// a failed ecosystem lookup is returned as it is, not as a missing subject
		lookupErr := errors.New("service entry lookup failed")
		eco = &mockEcosystem{err: lookupErr}
		k, ctx = keepertest.GfKeeperWithDelegation(t, mockDelegation{}, eco, corp)
		_, err = keeper.NewMsgServerImpl(k).AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 42, 1))
		require.ErrorIs(t, err, lookupErr)
		require.NotErrorIs(t, err, types.ErrSubjectNotFound)
	})

	t.Run("AUTHZ-CHECK-5: unregistered corporation aborts before AUTHZ-CHECK-1", func(t *testing.T) {
		corp := &mockCorporation{found: false}
		del := &recordingDelegation{}
		k, ctx := keepertest.GfKeeperWithDelegation(t, del, &mockEcosystem{}, corp)
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.ErrorIs(t, err, cotypes.ErrCorporationNotRegistered)
		require.Zero(t, del.calls)
	})

	t.Run("AUTHZ-CHECK-1 gets the resolved corporation id", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 7, PolicyAddress: testCorp, Language: "en"},
			found: true,
		}
		del := &recordingDelegation{}
		k, ctx := keepertest.GfKeeperWithDelegation(t, del, &mockEcosystem{}, corp)
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.NoError(t, err)
		require.Equal(t, 1, del.calls)
		require.Equal(t, uint64(7), del.gotCorpID)
	})

	t.Run("MOD-GF-MSG-1-1: ValidateBasic rejects malformed Msg before AUTHZ-CHECK", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en"},
			found: true,
		}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, corp)
		ms := keeper.NewMsgServerImpl(k)
		bad := validMsg(testCorp, testDelegate, 0, 1)
		bad.DocUrl = "not a url"
		_, err := ms.AddGovernanceFrameworkDocument(ctx, bad)
		require.ErrorIs(t, err, types.ErrInvalidURL)
	})

	t.Run("MOD-GF-MSG-1-3: target version exists (in-place update of existing GFV)", func(t *testing.T) {
		// Verify the maxVersionFor `hasTarget=true` branch: passing the same
		// version twice does NOT mint a new GFV id; it reuses the existing one
		// and just upserts the document.
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en"},
			found: true,
		}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, corp)
		ms := keeper.NewMsgServerImpl(k)

		// Add v1 with "en" doc.
		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.NoError(t, err)
		// Add a SECOND v1 with "fr" doc — should reuse the same GFV.
		frMsg := validMsg(testCorp, testDelegate, 0, 1)
		frMsg.DocLanguage = "fr"
		frMsg.DocUrl = "https://example.com/v1-fr.html"
		_, err = ms.AddGovernanceFrameworkDocument(ctx, frMsg)
		require.NoError(t, err)

		var gfvCount, gfdCount int
		_ = k.GFVersion.Walk(ctx, nil, func(_ uint64, _ types.GovernanceFrameworkVersion) (bool, error) {
			gfvCount++
			return false, nil
		})
		_ = k.GFDocument.Walk(ctx, nil, func(_ uint64, _ types.GovernanceFrameworkDocument) (bool, error) {
			gfdCount++
			return false, nil
		})
		require.Equal(t, 1, gfvCount, "v1 must be reused, not duplicated")
		require.Equal(t, 2, gfdCount, "two language docs must coexist under the same GFV")
	})

	t.Run("MOD-GF-MSG-1-3: ecosystem subject creates GFV with ecosystem_id set", func(t *testing.T) {
		// AUTHZ-CHECK-5 resolves message's corporation to co.id = 1; ecosystem #7 is controlled by corp id 1.
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en", ActiveVersion: 0},
			found: true,
		}
		eco := &mockEcosystem{
			view:  types.EcosystemView{Id: 7, CorporationID: 1, Language: "en"},
			found: true,
		}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, eco, corp)
		ms := keeper.NewMsgServerImpl(k)

		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 7, 1))
		require.NoError(t, err)

		_ = k.GFVersion.Walk(ctx, nil, func(_ uint64, gfv types.GovernanceFrameworkVersion) (bool, error) {
			require.Equal(t, uint64(7), gfv.EcosystemId)
			require.Equal(t, uint64(0), gfv.CorporationId)
			return false, nil
		})
	})
}
