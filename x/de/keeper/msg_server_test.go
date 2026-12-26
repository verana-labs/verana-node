package keeper_test

import (
	"strings"
	"testing"
	"time"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	feegrant "github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/de/keeper"
	"github.com/verana-labs/verana-node/x/de/types"
)

func setupMsgServer(t *testing.T) (*fixture, types.MsgServer, sdk.Context) {
	t.Helper()
	f := initFixture(t)
	ctx := sdk.UnwrapSDKContext(f.ctx)
	return f, keeper.NewMsgServerImpl(f.keeper), ctx
}

func acc(s string) string { return sdk.AccAddress([]byte(s)).String() }

// testCorpID is the id mockCorpKeeper resolves every corporation account to.
const testCorpID uint64 = 1

const (
	mtEcosystem = types.MsgType_MSG_TYPE_CREATE_ECOSYSTEM
	mtSchema    = types.MsgType_MSG_TYPE_CREATE_CREDENTIAL_SCHEMA
	mtIssuance  = types.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE
)

func TestMsgServer(t *testing.T) {
	_, ms, ctx := setupMsgServer(t)
	require.NotNil(t, ms)
	require.NotNil(t, ctx)
}

// ---------------------------------------------------------------------------
// [MOD-DE-MSG-1/2] Fee allowance (internal keeper methods, by corporation_id)
// ---------------------------------------------------------------------------

func TestGrantAndRevokeFeeAllowance(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	k := f.keeper
	grantee := acc("grantee_____________")
	corpID := uint64(7)
	msgTypes := []types.MsgType{mtEcosystem}

	require.NoError(t, k.GrantFeeAllowance(ctx, corpID, grantee, msgTypes, nil, nil, nil))
	fg, err := k.FeeGrants.Get(ctx, collections.Join(corpID, grantee))
	require.NoError(t, err)
	require.Equal(t, corpID, fg.GrantorCorporationId)
	require.Equal(t, grantee, fg.Grantee)
	require.Equal(t, msgTypes, fg.MsgTypes)

	// Update in place with new msg types.
	require.NoError(t, k.GrantFeeAllowance(ctx, corpID, grantee, []types.MsgType{mtSchema}, nil, nil, nil))
	fg, err = k.FeeGrants.Get(ctx, collections.Join(corpID, grantee))
	require.NoError(t, err)
	require.Equal(t, []types.MsgType{mtSchema}, fg.MsgTypes)

	require.NoError(t, k.RevokeFeeAllowance(ctx, corpID, grantee))
	has, err := k.FeeGrants.Has(ctx, collections.Join(corpID, grantee))
	require.NoError(t, err)
	require.False(t, has)
}

func TestGrantFeeAllowance_TypeURLs(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	grantee := acc("grantee_____________")
	mts := []types.MsgType{
		types.MsgType_MSG_TYPE_REPAY_SLASH,
		mtEcosystem,
		types.MsgType_MSG_TYPE_UPDATE_CORPORATION,
	}
	require.NoError(t, f.keeper.GrantFeeAllowance(ctx, 7, grantee, mts, nil, nil, nil))

	fg, err := f.keeper.FeeGrants.Get(ctx, collections.Join(uint64(7), grantee))
	require.NoError(t, err)
	require.Equal(t, mts, fg.MsgTypes)

	a, ok := slot(f, 7, grantee).(*feegrant.AllowedMsgAllowance)
	require.True(t, ok)
	require.Equal(t, []string{
		"/verana.td.v1.MsgRepaySlash",
		"/verana.ec.v1.MsgCreateEcosystem",
		"/verana.co.v1.MsgUpdateCorporation",
	}, a.AllowedMessages)
}

func TestFeeAllowance_Validation(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	k := f.keeper
	grantee := acc("grantee_____________")

	require.ErrorIs(t, k.GrantFeeAllowance(ctx, 1, grantee, []types.MsgType{types.MsgType_MSG_TYPE_UNSPECIFIED}, nil, nil, nil), types.ErrInvalidMsgType)
	require.ErrorIs(t, k.GrantFeeAllowance(ctx, 1, grantee, nil, nil, nil, nil), types.ErrInvalidMsgType)

	mts := []types.MsgType{mtEcosystem}
	now := ctx.BlockTime()
	exp := now.Add(time.Hour)
	period, zero := time.Hour, time.Duration(0)
	require.ErrorIs(t, k.GrantFeeAllowance(ctx, 1, grantee, mts, &now, nil, nil), types.ErrExpirationInPast)
	require.ErrorIs(t, k.GrantFeeAllowance(ctx, 1, grantee, mts, nil, sdk.Coins{sdk.NewInt64Coin("uvna", 0)}, nil), types.ErrInvalidSpendLimit)
	require.ErrorContains(t, k.GrantFeeAllowance(ctx, 1, grantee, mts, &exp, uvna(1), &zero), "positive duration")
	require.ErrorContains(t, k.GrantFeeAllowance(ctx, 1, grantee, mts, nil, uvna(1), &period), "expiration must be specified")
	require.False(t, hasFeeGrant(t, f, ctx, 1, grantee))
	require.Nil(t, slot(f, 1, grantee))

	require.ErrorContains(t, k.RevokeFeeAllowance(ctx, 0, grantee), "grantor_corporation_id")
	require.ErrorContains(t, k.RevokeFeeAllowance(ctx, 1, ""), "grantee")
	// no-op when absent
	require.NoError(t, k.RevokeFeeAllowance(ctx, 1, acc("absent______________")))
}

// ---------------------------------------------------------------------------
// [MOD-DE-MSG-3/4] Grant / Revoke Delegate Authorization (msg server)
// ---------------------------------------------------------------------------

func TestGrantDelegateAuthorization_NewAndUpdate(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	qs := keeper.NewQueryServerImpl(f.keeper)
	corporation := acc("corp________________")
	grantee := acc("grantee_____________")
	spend := uvna(100)

	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
		AuthzSpendLimit: spend,
	})
	require.NoError(t, err)

	// The key fields are stored in the key only; no acceptance at grant.
	key := collections.Join(testCorpID, sdk.MustAccAddressFromBech32(grantee))
	stored, err := f.keeper.DelegateAuthorizations.Get(ctx, key)
	require.NoError(t, err)
	require.Zero(t, stored.CorporationId)
	require.Empty(t, stored.Delegate)
	require.Zero(t, stored.AcceptedCgfVersion)

	// The delegate accepts and spends; a re-grant keeps the acceptance and
	// restarts the budget.
	stored.AcceptedCgfVersion = 3
	stored.RemainingSpend = uvna(1)
	require.NoError(t, f.keeper.DelegateAuthorizations.Set(ctx, key, stored))

	_, err = ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: strings.ToUpper(grantee), MsgTypes: []types.MsgType{mtSchema},
		AuthzSpendLimit: spend,
	})
	require.NoError(t, err)

	got, err := qs.GetDelegateAuthorization(ctx, &types.QueryGetDelegateAuthorizationRequest{CorporationId: testCorpID, Delegate: grantee})
	require.NoError(t, err)
	require.Equal(t, types.DelegateAuthorization{
		CorporationId: testCorpID, Delegate: grantee, MsgTypes: []types.MsgType{mtSchema},
		SpendLimit: spend, RemainingSpend: spend, AcceptedCgfVersion: 3,
	}, got.DelegateAuthorization)
}

// [MOD-DE-MSG-3-4] the period is stored only with a spend limit.
func TestGrantDelegateAuthorization_PeriodWithoutLimit(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	corporation := acc("corp________________")
	grantee := acc("grantee_____________")
	exp := ctx.BlockTime().Add(time.Hour)
	period := time.Hour

	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
		Expiration: &exp, AuthzSpendLimitPeriod: &period,
	})
	require.NoError(t, err)

	stored, err := f.keeper.DelegateAuthorizations.Get(ctx, collections.Join(testCorpID, sdk.MustAccAddressFromBech32(grantee)))
	require.NoError(t, err)
	require.Nil(t, stored.Period)
	require.True(t, stored.Expiration.Equal(exp))
}

// [MOD-DE-MSG-3-4] feegrant_spend_limit switches the fee allowance, which also
// covers AcceptCorporationGovernanceFramework once that message exists.
func TestGrantDelegateAuthorization_FeeAllowance(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	corporation := acc("corp________________")
	grantee := acc("grantee_____________")
	exp := ctx.BlockTime().Add(time.Hour)

	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
		Expiration: &exp, FeegrantSpendLimit: uvna(10),
	})
	require.NoError(t, err)
	fg, err := f.keeper.FeeGrants.Get(ctx, collections.Join(testCorpID, grantee))
	require.NoError(t, err)
	want := []types.MsgType{mtEcosystem}
	if cgf := types.MsgType_MSG_TYPE_ACCEPT_CORPORATION_GOVERNANCE_FRAMEWORK; len(cgf.URLs()) > 0 {
		want = append(want, cgf)
	}
	require.Equal(t, want, fg.MsgTypes)
	require.Equal(t, uvna(10), fg.SpendLimit)
	require.True(t, fg.Expiration.Equal(exp))
	require.Len(t, f.feegrants.grants, 1)

	_, err = ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
	})
	require.NoError(t, err)
	has, err := f.keeper.FeeGrants.Has(ctx, collections.Join(testCorpID, grantee))
	require.NoError(t, err)
	require.False(t, has)
	require.Empty(t, f.feegrants.grants)
}

// [MOD-DE-MSG-3-4] the fee allowance also pays the delegate's CGF acceptance.
func TestGrantDelegateAuthorization_FeeAllowancePaysCGFAcceptance(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	corporation := acc("corp________________")
	grantee := acc("grantee_____________")
	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
		FeegrantSpendLimit: uvna(10),
	})
	require.NoError(t, err)

	fg, err := f.keeper.FeeGrants.Get(ctx, collections.Join(testCorpID, grantee))
	require.NoError(t, err)
	require.Equal(t, []types.MsgType{mtEcosystem, types.MsgType_MSG_TYPE_ACCEPT_CORPORATION_GOVERNANCE_FRAMEWORK}, fg.MsgTypes)

	a, ok := slot(f, testCorpID, grantee).(*feegrant.AllowedMsgAllowance)
	require.True(t, ok)
	require.Equal(t, []string{
		"/verana.ec.v1.MsgCreateEcosystem",
		"/verana.gf.v1.MsgAcceptCorporationGovernanceFramework",
	}, a.AllowedMessages)

	da, err := f.keeper.DelegateAuthorizations.Get(ctx, collections.Join(testCorpID, sdk.MustAccAddressFromBech32(grantee)))
	require.NoError(t, err)
	require.Equal(t, []types.MsgType{mtEcosystem}, da.MsgTypes)
}

// [MOD-DE-MSG-3-2] grantee MUST NOT be the policy_address of a corporation co sponsors.
func TestGrantDelegateAuthorization_SponsoredGrantee(t *testing.T) {
	sponsored := corpPolicyAddr(sponsoredID)
	grant := func(grantee string) *types.MsgGrantDelegateAuthorization {
		return &types.MsgGrantDelegateAuthorization{
			Corporation: sponsorPolicy, Signer: sponsorPolicy, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem}, FeegrantSpendLimit: uvna(10),
		}
	}
	for name, grantee := range map[string]string{"policy address": sponsored, "upper case": strings.ToUpper(sponsored)} {
		t.Run(name, func(t *testing.T) {
			f, ms, ctx := setupMsgServer(t)
			setSponsorship(t, f, ctx, types.Sponsorship{SponsorCorporationId: testCorpID, SponsoredCorporationId: sponsoredID})
			_, err := ms.GrantDelegateAuthorization(ctx, grant(grantee))
			require.ErrorIs(t, err, types.ErrSponsorshipSlotTaken)
			require.Empty(t, f.feegrants.grants)
		})
	}

	f, ms, ctx := setupMsgServer(t)
	setSponsorship(t, f, ctx, types.Sponsorship{SponsorCorporationId: sponsorID, SponsoredCorporationId: sponsoredID})
	_, err := ms.GrantDelegateAuthorization(ctx, grant(sponsored))
	require.NoError(t, err)
}

// [MOD-DE-MSG-3] The delegate path: a delegate authorized for the de grant
// message can grant on the corporation's behalf; an unauthorized one cannot.
func TestGrantDelegateAuthorization_DelegatePath(t *testing.T) {
	_, ms, ctx := setupMsgServer(t)
	corporation := acc("corp________________")
	delegate := acc("delegate____________")
	grantee := acc("grantee_____________")

	// Corp authorizes the delegate for the de grant message (group-proposal
	// path): the event carries the message.
	grant := &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: delegate,
		MsgTypes: []types.MsgType{types.MsgType_MSG_TYPE_GRANT_DELEGATE_AUTHORIZATION, types.MsgType_MSG_TYPE_REVOKE_DELEGATE_AUTHORIZATION},
	}
	_, err := ms.GrantDelegateAuthorization(ctx, grant)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, ctx, types.EventTypeGrantDelegateAuthorization, grant)

	// The authorized delegate grants to a third party on the corporation's behalf.
	_, err = ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: delegate, Grantee: grantee,
		MsgTypes: []types.MsgType{mtEcosystem},
	})
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, ctx, types.EventTypeGrantDelegateAuthorization, nil)

	_, err = ms.RevokeDelegateAuthorization(ctx, &types.MsgRevokeDelegateAuthorization{Corporation: corporation, Signer: delegate, Grantee: grantee})
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, ctx, types.EventTypeRevokeDelegateAuthorization, nil)
	revoke := &types.MsgRevokeDelegateAuthorization{Corporation: corporation, Signer: corporation, Grantee: delegate}
	_, err = ms.RevokeDelegateAuthorization(ctx, revoke)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, ctx, types.EventTypeRevokeDelegateAuthorization, revoke)
	_, err = ms.GrantDelegateAuthorization(ctx, grant)
	require.NoError(t, err)

	// A delegate does not grant to itself, in either bech32 spelling.
	for _, self := range []string{delegate, strings.ToUpper(delegate)} {
		_, err = ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
			Corporation: corporation, Signer: delegate, Grantee: self,
			MsgTypes: []types.MsgType{mtEcosystem},
		})
		require.ErrorIs(t, err, types.ErrGranteeIsSigner)
	}

	_, err = ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: delegate, Grantee: "verana1invalid", MsgTypes: []types.MsgType{mtEcosystem},
	})
	require.ErrorIs(t, err, sdkerrors.ErrInvalidAddress)

	// An unauthorized delegate is rejected by AUTHZ-CHECK-1.
	stranger := acc("stranger____________")
	_, err = ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: stranger, Grantee: grantee,
		MsgTypes: []types.MsgType{mtEcosystem},
	})
	require.Error(t, err)
}

// [MOD-DE-MSG-3-2] / [MOD-DE-MSG-4-2] the group-proposal path is signer ==
// corporation; an empty signer is not a path.
func TestGrantDelegateAuthorization_EmptySigner(t *testing.T) {
	_, ms, ctx := setupMsgServer(t)
	corporation := acc("corp________________")
	grantee := acc("grantee_____________")

	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
	})
	require.ErrorIs(t, err, types.ErrAuthzNotFound)

	_, err = ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
	})
	require.NoError(t, err)

	_, err = ms.RevokeDelegateAuthorization(ctx, &types.MsgRevokeDelegateAuthorization{
		Corporation: corporation, Grantee: grantee,
	})
	require.ErrorIs(t, err, types.ErrAuthzNotFound)
}

// [MOD-DE-MSG-3-2] grantee MUST NOT be the corporation's own policy_address.
func TestGrantDelegateAuthorization_OwnPolicyAddress(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	corporation := acc("corp________________")
	delegate := acc("delegate____________")

	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: delegate,
		MsgTypes: []types.MsgType{types.MsgType_MSG_TYPE_GRANT_DELEGATE_AUTHORIZATION},
	})
	require.NoError(t, err)

	for name, msg := range map[string]*types.MsgGrantDelegateAuthorization{
		"group proposal": {Corporation: corporation, Signer: corporation, Grantee: corporation},
		"with feegrant":  {Corporation: corporation, Signer: corporation, Grantee: corporation, FeegrantSpendLimit: uvna(10)},
		"delegate path":  {Corporation: corporation, Signer: delegate, Grantee: corporation},
		"upper case":     {Corporation: corporation, Signer: corporation, Grantee: strings.ToUpper(corporation), FeegrantSpendLimit: uvna(10)},
	} {
		t.Run(name, func(t *testing.T) {
			msg.MsgTypes = []types.MsgType{mtEcosystem}
			require.NoError(t, msg.ValidateBasic())
			_, err := ms.GrantDelegateAuthorization(ctx, msg)
			require.ErrorIs(t, err, types.ErrOwnPolicyAddress)

			has, err := f.keeper.DelegateAuthorizations.Has(ctx, collections.Join(testCorpID, sdk.MustAccAddressFromBech32(msg.Grantee)))
			require.NoError(t, err)
			require.False(t, has)
			require.Empty(t, f.feegrants.grants)
		})
	}
}

// [MOD-DE-MSG-3-2] grantee MUST NOT be the policy_address of a corporation the
// corporation sponsors.
func TestGrantDelegateAuthorization_SponsoredPolicyAddress(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	corporation := acc("corp________________")
	grant := func(grantee string) error {
		_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
			Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
		})
		return err
	}

	require.NoError(t, grant(corpPolicyAddr(2)))
	setSponsorship(t, f, ctx, types.Sponsorship{SponsorCorporationId: testCorpID, SponsoredCorporationId: 2})
	require.ErrorIs(t, grant(corpPolicyAddr(2)), types.ErrSponsorshipSlotTaken)
	require.ErrorIs(t, grant(strings.ToUpper(corpPolicyAddr(2))), types.ErrSponsorshipSlotTaken)

	// Another sponsor's sponsorship does not count.
	setSponsorship(t, f, ctx, types.Sponsorship{SponsorCorporationId: 9, SponsoredCorporationId: 3})
	require.NoError(t, grant(corpPolicyAddr(3)))
}

func TestRevokeDelegateAuthorization(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	qs := keeper.NewQueryServerImpl(f.keeper)
	corporation := acc("corp________________")
	grantee := acc("grantee_____________")

	_, err := ms.GrantDelegateAuthorization(ctx, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
		FeegrantSpendLimit: uvna(10),
	})
	require.NoError(t, err)

	_, err = ms.RevokeDelegateAuthorization(ctx, &types.MsgRevokeDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: strings.ToUpper(grantee),
	})
	require.NoError(t, err)
	list, err := qs.ListDelegateAuthorizations(ctx, &types.QueryListDelegateAuthorizationsRequest{CorporationId: testCorpID})
	require.NoError(t, err)
	require.Empty(t, list.DelegateAuthorizations)
	has, err := f.keeper.FeeGrants.Has(ctx, collections.Join(testCorpID, grantee))
	require.NoError(t, err)
	require.False(t, has)
	require.Empty(t, f.feegrants.grants)

	// Revoking a missing entry aborts.
	_, err = ms.RevokeDelegateAuthorization(ctx, &types.MsgRevokeDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: grantee,
	})
	require.ErrorIs(t, err, types.ErrDelegateAuthzNotFound)
}

// A fee grant imported in upper case is revoked with its delegate authorization.
func TestRevokeDelegateAuthorization_ImportedFeeGrant(t *testing.T) {
	f, ms, ctx := setupMsgServer(t)
	corporation := acc("corp________________")
	delegate := acc("delegate____________")
	require.NoError(t, f.keeper.InitGenesis(ctx, types.GenesisState{
		Params:                 types.DefaultParams(),
		DelegateAuthorizations: []types.DelegateAuthorization{{CorporationId: testCorpID, Delegate: delegate, MsgTypes: []types.MsgType{mtEcosystem}}},
		FeeGrants: []types.FeeGrant{{GrantorCorporationId: testCorpID, Grantee: strings.ToUpper(delegate), MsgTypes: []types.MsgType{mtEcosystem},
			SpendLimit: uvna(10), RemainingSpend: uvna(10)}},
	}))
	granter := sdk.MustAccAddressFromBech32(corpPolicyAddr(testCorpID))
	require.NoError(t, f.feegrants.GrantAllowance(ctx, granter, sdk.MustAccAddressFromBech32(delegate), &feegrant.BasicAllowance{SpendLimit: uvna(10)}))

	_, err := ms.RevokeDelegateAuthorization(ctx, &types.MsgRevokeDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: delegate,
	})
	require.NoError(t, err)
	got, err := f.keeper.ExportGenesis(ctx)
	require.NoError(t, err)
	require.Empty(t, got.FeeGrants)
	require.Empty(t, f.feegrants.grants)
}

// The events carry the entry key, and the message parameters on the group path
// and inside any proposal.
func TestDelegateAuthorization_Events(t *testing.T) {
	_, ms, ctx := setupMsgServer(t)
	corporation := acc("corp________________")
	delegate := acc("delegate____________")
	grantee := acc("grantee_____________")

	attrs := func(ctx sdk.Context, eventType string) map[string]string {
		evs := ctx.EventManager().Events()
		require.NotEmpty(t, evs)
		ev := evs[len(evs)-1]
		require.Equal(t, eventType, ev.Type)
		m := map[string]string{}
		for _, a := range ev.Attributes {
			m[a.Key] = a.Value
		}
		return m
	}
	fresh := func() sdk.Context { return ctx.WithEventManager(sdk.NewEventManager()) }

	c := fresh()
	_, err := ms.GrantDelegateAuthorization(c, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: strings.ToUpper(delegate),
		MsgTypes: []types.MsgType{types.MsgType_MSG_TYPE_GRANT_DELEGATE_AUTHORIZATION, types.MsgType_MSG_TYPE_REVOKE_DELEGATE_AUTHORIZATION},
	})
	require.NoError(t, err)
	got := attrs(c, types.EventTypeGrantDelegateAuthorization)
	require.Equal(t, types.ModuleName, got["module"])
	require.Equal(t, "1", got["corporation_id"])
	require.Equal(t, delegate, got["delegate"])
	require.Contains(t, got["msg"], `"msg_types":["MSG_TYPE_GRANT_DELEGATE_AUTHORIZATION","MSG_TYPE_REVOKE_DELEGATE_AUTHORIZATION"]`)

	c = fresh()
	_, err = ms.GrantDelegateAuthorization(c, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: delegate, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
	})
	require.NoError(t, err)
	got = attrs(c, types.EventTypeGrantDelegateAuthorization)
	require.Equal(t, grantee, got["delegate"])
	require.NotContains(t, got, "msg")

	// A delegate that is a group policy account runs inside its own proposal.
	c = events.WithProposal(fresh())
	_, err = ms.GrantDelegateAuthorization(c, &types.MsgGrantDelegateAuthorization{
		Corporation: corporation, Signer: delegate, Grantee: grantee, MsgTypes: []types.MsgType{mtEcosystem},
	})
	require.NoError(t, err)
	got = attrs(c, types.EventTypeGrantDelegateAuthorization)
	require.Contains(t, got["msg"], `"grantee":"`+grantee+`"`)

	c = fresh()
	_, err = ms.RevokeDelegateAuthorization(c, &types.MsgRevokeDelegateAuthorization{
		Corporation: corporation, Signer: delegate, Grantee: grantee,
	})
	require.NoError(t, err)
	got = attrs(c, types.EventTypeRevokeDelegateAuthorization)
	require.Equal(t, types.ModuleName, got["module"])
	require.Equal(t, "1", got["corporation_id"])
	require.Equal(t, grantee, got["delegate"])
	require.NotContains(t, got, "msg")

	c = fresh()
	_, err = ms.RevokeDelegateAuthorization(c, &types.MsgRevokeDelegateAuthorization{
		Corporation: corporation, Signer: corporation, Grantee: delegate,
	})
	require.NoError(t, err)
	got = attrs(c, types.EventTypeRevokeDelegateAuthorization)
	require.Equal(t, delegate, got["delegate"])
	require.Contains(t, got["msg"], `"grantee":"`+delegate+`"`)
}

// [MOD-DE-QRY-1] lists one corporation's entries by key prefix, up to
// response_max_size.
func TestListDelegateAuthorizations(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	qs := keeper.NewQueryServerImpl(f.keeper)
	set := func(corpID uint64, delegate string) {
		require.NoError(t, f.keeper.DelegateAuthorizations.Set(ctx,
			collections.Join(corpID, sdk.MustAccAddressFromBech32(delegate)),
			types.DelegateAuthorization{MsgTypes: []types.MsgType{mtEcosystem}}))
	}
	set(1, acc("delegate_a__________"))
	set(2, acc("delegate_b__________"))
	set(2, acc("delegate_c__________"))
	set(3, acc("delegate_d__________"))

	list, err := qs.ListDelegateAuthorizations(ctx, &types.QueryListDelegateAuthorizationsRequest{CorporationId: 2})
	require.NoError(t, err)
	require.Len(t, list.DelegateAuthorizations, 2)
	for _, da := range list.DelegateAuthorizations {
		require.Equal(t, uint64(2), da.CorporationId)
	}
	require.ElementsMatch(t, []string{acc("delegate_b__________"), acc("delegate_c__________")},
		[]string{list.DelegateAuthorizations[0].Delegate, list.DelegateAuthorizations[1].Delegate})

	list, err = qs.ListDelegateAuthorizations(ctx, &types.QueryListDelegateAuthorizationsRequest{CorporationId: 2, ResponseMaxSize: 1})
	require.NoError(t, err)
	require.Len(t, list.DelegateAuthorizations, 1)

	list, err = qs.ListDelegateAuthorizations(ctx, &types.QueryListDelegateAuthorizationsRequest{CorporationId: 9})
	require.NoError(t, err)
	require.Empty(t, list.DelegateAuthorizations)

	for _, req := range []*types.QueryListDelegateAuthorizationsRequest{
		nil, {}, {CorporationId: 2, ResponseMaxSize: 1025},
	} {
		_, err = qs.ListDelegateAuthorizations(ctx, req)
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	}
}

// ---------------------------------------------------------------------------
// [MOD-DE-QRY-3] Get Delegate Authorization
// ---------------------------------------------------------------------------

func TestQueriesNotFound(t *testing.T) {
	f, _, ctx := setupMsgServer(t)
	qs := keeper.NewQueryServerImpl(f.keeper)
	_, err := qs.GetDelegateAuthorization(ctx, &types.QueryGetDelegateAuthorizationRequest{CorporationId: testCorpID, Delegate: acc("grantee_____________")})
	require.Equal(t, codes.NotFound, status.Code(err))
	for _, req := range []*types.QueryGetDelegateAuthorizationRequest{
		nil, {Delegate: acc("grantee_____________")}, {CorporationId: testCorpID}, {CorporationId: testCorpID, Delegate: "x"},
	} {
		_, err = qs.GetDelegateAuthorization(ctx, req)
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	}
}
