package keeper_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/co/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

func TestQueryGetCorporation_Happy(t *testing.T) {
	grp := &mockGroup{policy: tkPolicy}
	gf := &mockGF{listResp: []gftypes.GovernanceFrameworkVersionWithDocs{{Id: 7, Version: 1}}}
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, grp, gf)
	ms := keeper.NewMsgServerImpl(k)
	qs := keeper.NewQueryServerImpl(k)

	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err)
	co, err := k.GetCorporation(ctx, 1)
	require.NoError(t, err)
	co.SponsorCorporationId = 4
	require.NoError(t, k.SetCorporation(ctx, co))

	resp, err := qs.GetCorporation(ctx, &types.QueryGetCorporationRequest{
		CorporationId:     1,
		ActiveGfOnly:      true,
		PreferredLanguage: "fr",
	})
	require.NoError(t, err)
	require.Equal(t, uint64(1), resp.Corporation.Id)
	require.Equal(t, tkPolicy, resp.Corporation.PolicyAddress)
	require.Equal(t, uint64(1), resp.Corporation.VsId)
	require.Equal(t, uint64(4), resp.Corporation.SponsorCorporationId)
	require.Len(t, resp.Corporation.Versions, 1)
	require.Equal(t, uint64(7), resp.Corporation.Versions[0].Id)

	require.Equal(t, uint32(1), resp.Corporation.AcceptedNgfVersion)
	require.Nil(t, resp.Corporation.AcceptanceDeadline)

	// Active-only flag, preferred lang and the corporation's language forwarded.
	require.True(t, gf.listArgs.activeOnly)
	require.Equal(t, "fr", gf.listArgs.preferredLang)
	require.Equal(t, "en", gf.listArgs.language)
	require.Equal(t, uint64(1), gf.listArgs.corpID)

	// An activation's deadline is returned.
	deadline := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, keeper.NewCoAsGFCorporationKeeper(k).SetActiveVersion(ctx, 1, 2, deadline))
	resp, err = qs.GetCorporation(ctx, &types.QueryGetCorporationRequest{CorporationId: 1})
	require.NoError(t, err)
	require.Equal(t, deadline, *resp.Corporation.AcceptanceDeadline)
}

func TestQueryGetCorporation_BadInputs(t *testing.T) {
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{}, &mockGF{})
	qs := keeper.NewQueryServerImpl(k)

	_, err := qs.GetCorporation(ctx, nil)
	require.Error(t, err)
	_, err = qs.GetCorporation(ctx, &types.QueryGetCorporationRequest{CorporationId: 0})
	require.Error(t, err)
	_, err = qs.GetCorporation(ctx, &types.QueryGetCorporationRequest{CorporationId: 999})
	require.Error(t, err) // not found
}

func TestQueryGetCorporation_PreferredLanguageBoundedBy17(t *testing.T) {
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{policy: tkPolicy}, &mockGF{})
	_, err := keeper.NewMsgServerImpl(k).CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err)
	qs := keeper.NewQueryServerImpl(k)

	_, err = qs.GetCorporation(ctx, &types.QueryGetCorporationRequest{CorporationId: 1, PreferredLanguage: strings.Repeat("a", 18)})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = qs.GetCorporation(ctx, &types.QueryGetCorporationRequest{CorporationId: 1, PreferredLanguage: strings.Repeat("a", 17)})
	require.NoError(t, err)
}
