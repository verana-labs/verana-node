package keeper_test

import (
	"errors"
	"testing"
	"time"

	cerrors "cosmossdk.io/errors"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	"github.com/verana-labs/verana-node/x/gf/keeper"
	"github.com/verana-labs/verana-node/x/gf/types"
)

func TestIncreaseActiveGovernanceFrameworkVersion(t *testing.T) {
	t.Run("MOD-GF-MSG-2: happy path activates next version for Corporation", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en", ActiveVersion: 0},
			found: true,
		}
		var newActive uint32
		corp.setFn = func(_ uint64, v uint32) error { newActive = v; return nil }

		eco := &mockEcosystem{}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, eco, corp)
		ms := keeper.NewMsgServerImpl(k)

		now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
		ctx = ctx.WithBlockTime(now)

		// Setup: add a v1 GFV+GFD via MSG-1 (active_version stays 0).
		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.NoError(t, err)

		// Now bump active_version 0 → 1.
		_, err = ms.IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			AcceptanceGrace: types.DefaultGfAcceptanceGraceMin,
			Corporation:     testCorp,
			Signer:          testDelegate,
			EcosystemId:     0,
		})
		require.NoError(t, err)
		require.Equal(t, uint32(1), newActive)
		require.Equal(t, now.Add(types.DefaultGfAcceptanceGraceMin), corp.deadline)

		attrs := eventAttrs(ctx, types.EventTypeIncreaseActiveGovernanceFrameworkVersion)
		require.Equal(t, "1", attrs["corporation_id"])
		require.Equal(t, "1", attrs[types.AttributeKeyGFVersionID])
		require.Equal(t, "1", attrs[types.AttributeKeyVersion])
		require.Equal(t, now.Format(time.RFC3339), attrs[types.AttributeKeyActiveSince])
		require.Equal(t, now.Add(types.DefaultGfAcceptanceGraceMin).Format(time.RFC3339), attrs[types.AttributeKeyAcceptanceDeadline])
		require.NotContains(t, attrs, "ecosystem_id")
		require.NotContains(t, attrs, "msg")

		// GFV active_since should now be set.
		_ = k.GFVersion.Walk(ctx, nil, func(_ uint64, gfv types.GovernanceFrameworkVersion) (bool, error) {
			require.NotNil(t, gfv.ActiveSince)
			require.Equal(t, now, *gfv.ActiveSince)
			return false, nil
		})
	})

	t.Run("the group-proposal path carries the message in the events", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en", ActiveVersion: 0},
			found: true,
		}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, corp)
		ms := keeper.NewMsgServerImpl(k)

		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.NoError(t, err)
		keepertest.RequireEventMsg(t, ctx, types.EventTypeAddGovernanceFrameworkDocument, nil)

		add := validMsg(testCorp, testCorp, 0, 1)
		add.DocLanguage = "fr"
		_, err = ms.AddGovernanceFrameworkDocument(ctx, add)
		require.NoError(t, err)
		keepertest.RequireEventMsg(t, ctx, types.EventTypeAddGovernanceFrameworkDocument, add)

		increase := &types.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: testCorp, Signer: testCorp, AcceptanceGrace: types.DefaultGfAcceptanceGraceMin}
		_, err = ms.IncreaseActiveGovernanceFrameworkVersion(ctx, increase)
		require.NoError(t, err)
		keepertest.RequireEventMsg(t, ctx, types.EventTypeIncreaseActiveGovernanceFrameworkVersion, increase)
	})

	t.Run("MOD-GF-MSG-2-2-1: aborts when no next-version GFV exists", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en", ActiveVersion: 0},
			found: true,
		}
		eco := &mockEcosystem{}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, eco, corp)
		ms := keeper.NewMsgServerImpl(k)

		// No MSG-1 first — nothing to activate.
		_, err := ms.IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			AcceptanceGrace: types.DefaultGfAcceptanceGraceMin,
			Corporation:     testCorp,
			Signer:          testDelegate,
		})
		require.ErrorIs(t, err, types.ErrNoActivatableVersion)
	})

	t.Run("MOD-GF-MSG-2-2-1: aborts when default-language doc missing", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en", ActiveVersion: 0},
			found: true,
		}
		eco := &mockEcosystem{}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, eco, corp)
		ms := keeper.NewMsgServerImpl(k)

		// MSG-1 adds an "fr" doc — default language is "en".
		_, err := ms.AddGovernanceFrameworkDocument(ctx, &types.MsgAddGovernanceFrameworkDocument{
			Corporation:  testCorp,
			Signer:       testDelegate,
			EcosystemId:  0,
			DocLanguage:  "fr",
			DocUrl:       testURL,
			DocDigestSri: testDigest,
			Version:      1,
		})
		require.NoError(t, err)

		_, err = ms.IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			AcceptanceGrace: types.DefaultGfAcceptanceGraceMin,
			Corporation:     testCorp,
			Signer:          testDelegate,
		})
		require.ErrorIs(t, err, types.ErrMissingDefaultLang)
	})

	t.Run("MOD-GF-MSG-2-2-1: the default-language doc matches in another case", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en-us", ActiveVersion: 0},
			found: true,
		}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, corp)
		ms := keeper.NewMsgServerImpl(k)

		add := validMsg(testCorp, testDelegate, 0, 1)
		add.DocLanguage = "EN-US"
		_, err := ms.AddGovernanceFrameworkDocument(ctx, add)
		require.NoError(t, err)

		_, err = ms.IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			AcceptanceGrace: types.DefaultGfAcceptanceGraceMin,
			Corporation:     testCorp,
			Signer:          testDelegate,
		})
		require.NoError(t, err)
	})

	t.Run("MOD-GF-MSG-2-3: active_since is a whole second", func(t *testing.T) {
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
		_, err = ms.IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			AcceptanceGrace: types.DefaultGfAcceptanceGraceMin,
			Corporation:     testCorp,
			Signer:          testDelegate,
		})
		require.NoError(t, err)

		gfv, err := k.GFVersion.Get(ctx, 1)
		require.NoError(t, err)
		require.NotNil(t, gfv.ActiveSince)
		require.Equal(t, want, gfv.ActiveSince.UTC())
		require.Equal(t, want.Add(types.DefaultGfAcceptanceGraceMin), corp.deadline)
	})

	t.Run("MOD-GF-MSG-2-1: ValidateBasic rejects missing corporation", func(t *testing.T) {
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			AcceptanceGrace: types.DefaultGfAcceptanceGraceMin,
			Corporation:     "",
			Signer:          testDelegate,
		})
		require.Error(t, err)
	})

	t.Run("MOD-GF-MSG-2-2-1: AUTHZ-CHECK-1 failure aborts before subject resolution", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en"},
			found: true,
		}
		k, ctx := keepertest.GfKeeperWithDelegation(t,
			mockDelegation{err: cerrors.Wrap(sdkerrors.ErrUnauthorized, "unauthorized")},
			&mockEcosystem{}, corp,
		)
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			AcceptanceGrace: types.DefaultGfAcceptanceGraceMin,
			Corporation:     testCorp,
			Signer:          testDelegate,
		})
		require.Error(t, err)
	})

	t.Run("MOD-GF-MSG-2-2-1: group-proposal path skips AUTHZ-CHECK-1 and carries the message", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en"},
			found: true,
		}
		k, ctx := keepertest.GfKeeperWithDelegation(t,
			mockDelegation{err: cerrors.Wrap(sdkerrors.ErrUnauthorized, "unauthorized")},
			&mockEcosystem{}, corp,
		)
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testCorp, 0, 1))
		require.NoError(t, err)
		_, err = ms.IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			AcceptanceGrace: types.DefaultGfAcceptanceGraceMin,
			Corporation:     testCorp,
			Signer:          testCorp,
		})
		require.NoError(t, err)

		attrs := eventAttrs(ctx, types.EventTypeIncreaseActiveGovernanceFrameworkVersion)
		require.Equal(t, "1", attrs["corporation_id"])
		require.Contains(t, attrs["msg"], `"signer":"`+testCorp+`"`)
	})

	t.Run("AUTHZ-CHECK-5 runs GF-CHECK-1", func(t *testing.T) {
		corp := &mockCorporation{view: types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en"}, found: true, gfCheck1Err: types.ErrGFNotAccepted}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, corp)
		_, err := keeper.NewMsgServerImpl(k).IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			Corporation: testCorp, Signer: testDelegate, AcceptanceGrace: types.DefaultGfAcceptanceGraceMin,
		})
		require.ErrorIs(t, err, types.ErrGFNotAccepted)
	})

	t.Run("AUTHZ-CHECK-5: unregistered corporation aborts before AUTHZ-CHECK-1", func(t *testing.T) {
		corp := &mockCorporation{found: false}
		del := &recordingDelegation{}
		k, ctx := keepertest.GfKeeperWithDelegation(t, del, &mockEcosystem{}, corp)
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			AcceptanceGrace: types.DefaultGfAcceptanceGraceMin,
			Corporation:     testCorp,
			Signer:          testDelegate,
		})
		require.ErrorIs(t, err, cotypes.ErrCorporationNotRegistered)
		require.Zero(t, del.calls)
	})

	t.Run("MOD-GF-MSG-2-2-1: ecosystem not controlled by signer aborts", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en"},
			found: true,
		}
		eco := &mockEcosystem{
			view:  types.EcosystemView{Id: 5, CorporationID: 999, Language: "en", ActiveVersion: 0},
			found: true,
		}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, eco, corp)
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			AcceptanceGrace: types.DefaultGfAcceptanceGraceMin,
			Corporation:     testCorp,
			Signer:          testDelegate,
			EcosystemId:     5,
		})
		require.ErrorIs(t, err, types.ErrSubjectNotControlled)
	})

	t.Run("MOD-GF-MSG-2-3: SetActiveVersion error from CorporationKeeper propagates", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en", ActiveVersion: 0},
			found: true,
			setFn: func(_ uint64, _ uint32) error {
				return errors.New("forced setter failure")
			},
		}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, corp)
		ms := keeper.NewMsgServerImpl(k)
		ctx = ctx.WithBlockTime(time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC))

		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.NoError(t, err)

		_, err = ms.IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			AcceptanceGrace: types.DefaultGfAcceptanceGraceMin,
			Corporation:     testCorp,
			Signer:          testDelegate,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "forced setter failure")
	})

	t.Run("MOD-GF-MSG-2-3: SetEcosystemActiveVersion error from EcosystemKeeper propagates", func(t *testing.T) {
		corp := &mockCorporation{
			view:  types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en"},
			found: true,
		}
		eco := &mockEcosystem{
			view:  types.EcosystemView{Id: 7, CorporationID: 1, Language: "en", ActiveVersion: 0},
			found: true,
			setFn: func(_ uint64, _ uint32) error {
				return errors.New("forced eco setter failure")
			},
		}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, eco, corp)
		ms := keeper.NewMsgServerImpl(k)
		ctx = ctx.WithBlockTime(time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC))

		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 7, 1))
		require.NoError(t, err)

		_, err = ms.IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			AcceptanceGrace: types.DefaultGfAcceptanceGraceMin,
			Corporation:     testCorp,
			Signer:          testDelegate,
			EcosystemId:     7,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "forced eco setter failure")
	})

	t.Run("MOD-GF-MSG-2-3: ecosystem activation opens the grace period and emits it", func(t *testing.T) {
		corp := &mockCorporation{view: types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en"}, found: true}
		eco := &mockEcosystem{view: types.EcosystemView{Id: 7, CorporationID: 1, Language: "en"}, found: true}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, eco, corp)
		ms := keeper.NewMsgServerImpl(k)
		now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
		ctx = ctx.WithBlockTime(now)
		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 7, 1))
		require.NoError(t, err)

		grace := 2 * types.DefaultGfAcceptanceGraceMin
		_, err = ms.IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			Corporation: testCorp, Signer: testDelegate, EcosystemId: 7, AcceptanceGrace: grace,
		})
		require.NoError(t, err)
		require.Equal(t, now.Add(grace), eco.deadline)

		attrs := eventAttrs(ctx, types.EventTypeIncreaseActiveGovernanceFrameworkVersion)
		require.Equal(t, "7", attrs["ecosystem_id"])
		require.Equal(t, "1", attrs[types.AttributeKeyVersion])
		require.Equal(t, now.Format(time.RFC3339), attrs[types.AttributeKeyActiveSince])
		require.Equal(t, now.Add(grace).Format(time.RFC3339), attrs[types.AttributeKeyAcceptanceDeadline])
	})

	t.Run("MOD-GF-MSG-2-2-1: acceptance_grace under gf_acceptance_grace_min aborts", func(t *testing.T) {
		corp := &mockCorporation{view: types.CorporationView{Id: 1, PolicyAddress: testCorp, Language: "en"}, found: true}
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, corp)
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.AddGovernanceFrameworkDocument(ctx, validMsg(testCorp, testDelegate, 0, 1))
		require.NoError(t, err)

		_, err = ms.IncreaseActiveGovernanceFrameworkVersion(ctx, &types.MsgIncreaseActiveGovernanceFrameworkVersion{
			Corporation: testCorp, Signer: testDelegate, AcceptanceGrace: types.DefaultGfAcceptanceGraceMin - time.Second,
		})
		require.ErrorIs(t, err, types.ErrAcceptanceGraceTooShort)
	})
}
