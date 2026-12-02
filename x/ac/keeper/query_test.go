package keeper_test

import (
	"bytes"
	"testing"
	"time"

	"cosmossdk.io/math"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/x/ac/keeper"
	"github.com/verana-labs/verana-node/x/ac/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func ids(as []types.Accreditation) []uint64 {
	out := make([]uint64, len(as))
	for i := range as {
		out[i] = as[i].Id
	}
	return out
}

func TestQueryParams(t *testing.T) {
	f := initFixture(t)
	qs := keeper.NewQueryServerImpl(f.keeper)

	resp, err := qs.Params(f.ctx, &types.QueryParamsRequest{})
	require.NoError(t, err)
	require.Equal(t, types.DefaultParams(), resp.Params)

	_, err = qs.Params(f.ctx, nil)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestGetAccreditation(t *testing.T) {
	f := initFixture(t)
	qs := keeper.NewQueryServerImpl(f.keeper)
	f.cs.algorithms[5] = "sha384"
	account := []byte("funding_account_____")
	digest := bytes.Repeat([]byte{7}, 48)

	r := validated(1, 5, tdtypes.AccreditationRole_ISSUER, unixAt(time.Hour))
	r.ValidatorAccreditationId = 4
	r.OnboardingFundingAccount = account
	r.OnboardingSummaryDigest = digest
	r.IssuanceFeeDiscount = 250_000_000_000_000_000
	r.VuaRewardRate = &types.Rate{Value: 1_000_000_000_000_000_000}
	id := f.add(t, r)

	resp, err := qs.GetAccreditation(f.ctx, &types.QueryGetAccreditationRequest{Id: id})
	require.NoError(t, err)
	a := resp.Accreditation
	accountStr, err := f.addressCodec.BytesToString(account)
	require.NoError(t, err)
	from, until := time.Unix(r.EffectiveFrom, 0).UTC(), time.Unix(r.EffectiveUntil, 0).UTC()
	one := math.LegacyOneDec()
	require.Equal(t, types.Accreditation{
		Id: id, SchemaId: 5, Role: tdtypes.AccreditationRole_ISSUER, VsId: 1,
		Created: testNow.Add(-2 * time.Hour), EffectiveFrom: &from, EffectiveUntil: &until,
		ValidatorAccreditationId:  4,
		OnboardingState:           types.OnboardingState_VALIDATED,
		OnboardingLastStateChange: testNow.Add(-2 * time.Hour),
		OnboardingFundingAccount:  accountStr,
		OnboardingSummaryDigest:   types.DigestSRI("sha384", digest),
		IssuanceFeeDiscount:       math.LegacyMustNewDecFromStr("0.25"),
		VerificationFeeDiscount:   math.LegacyZeroDec(),
		VuaRewardRate:             &one,
	}, a)

	testCases := []struct {
		name string
		req  *types.QueryGetAccreditationRequest
		code codes.Code
	}{
		{"nil request", nil, codes.InvalidArgument},
		{"id missing", &types.QueryGetAccreditationRequest{}, codes.InvalidArgument},
		{"unknown id", &types.QueryGetAccreditationRequest{Id: id + 1}, codes.NotFound},
	}
	for _, tc := range testCases {
		_, err := qs.GetAccreditation(f.ctx, tc.req)
		require.Equal(t, tc.code, status.Code(err), tc.name)
	}
}

func TestListAccreditations(t *testing.T) {
	f := initFixture(t)
	qs := keeper.NewQueryServerImpl(f.keeper)
	future := unixAt(time.Hour)

	issuerA := f.add(t, validated(1, 6, tdtypes.AccreditationRole_ISSUER, 0))
	rootB := f.add(t, validated(1, 5, tdtypes.AccreditationRole_ECOSYSTEM, 0))
	f.add(t, validated(2, 5, tdtypes.AccreditationRole_ISSUER, 0))
	notYet := validated(1, 5, tdtypes.AccreditationRole_ISSUER, 0)
	notYet.EffectiveFrom = future
	notYetID := f.add(t, notYet)
	issuerB := f.add(t, validated(1, 5, tdtypes.AccreditationRole_ISSUER, future))
	verifier := f.add(t, validated(1, 6, tdtypes.AccreditationRole_VERIFIER, 0))

	all := []uint64{issuerA, rootB, notYetID, issuerB, verifier}
	testCases := []struct {
		name string
		req  *types.QueryListAccreditationsRequest
		want []uint64
	}{
		{"by service, ordered by id", &types.QueryListAccreditationsRequest{VsId: 1}, all},
		{"by schema", &types.QueryListAccreditationsRequest{VsId: 1, SchemaId: 5}, []uint64{rootB, notYetID, issuerB}},
		{"by role", &types.QueryListAccreditationsRequest{VsId: 1, Role: tdtypes.AccreditationRole_ISSUER}, []uint64{issuerA, notYetID, issuerB}},
		{"by schema and role", &types.QueryListAccreditationsRequest{VsId: 1, SchemaId: 6, Role: tdtypes.AccreditationRole_VERIFIER}, []uint64{verifier}},
		{"only valid", &types.QueryListAccreditationsRequest{VsId: 1, OnlyValid: true}, []uint64{issuerA, rootB, issuerB, verifier}},
		{"size bound", &types.QueryListAccreditationsRequest{VsId: 1, ResponseMaxSize: 2}, all[:2]},
		{"size bound after the filter", &types.QueryListAccreditationsRequest{VsId: 1, OnlyValid: true, ResponseMaxSize: 3}, []uint64{issuerA, rootB, issuerB}},
		{"largest size", &types.QueryListAccreditationsRequest{VsId: 1, ResponseMaxSize: 1024}, all},
		{"unknown service", &types.QueryListAccreditationsRequest{VsId: 9}, []uint64{}},
	}
	for _, tc := range testCases {
		resp, err := qs.ListAccreditations(f.ctx, tc.req)
		require.NoError(t, err, tc.name)
		require.Equal(t, tc.want, ids(resp.Accreditations), tc.name)
	}

	t.Run("only valid leaves barred participations out", func(t *testing.T) {
		f.td.barredP[tdtypes.Participation{VsId: 1, SchemaId: 6, Role: tdtypes.AccreditationRole_ISSUER}] = true
		resp, err := qs.ListAccreditations(f.ctx, &types.QueryListAccreditationsRequest{VsId: 1, OnlyValid: true})
		require.NoError(t, err)
		require.Equal(t, []uint64{rootB, issuerB, verifier}, ids(resp.Accreditations))
		f.td.barredCo[10] = true
		resp, err = qs.ListAccreditations(f.ctx, &types.QueryListAccreditationsRequest{VsId: 1, OnlyValid: true})
		require.NoError(t, err)
		require.Empty(t, resp.Accreditations)
	})

	t.Run("default size", func(t *testing.T) {
		g := initFixture(t)
		for range 65 {
			g.add(t, validated(3, 5, tdtypes.AccreditationRole_ISSUER, 0))
		}
		resp, err := keeper.NewQueryServerImpl(g.keeper).ListAccreditations(g.ctx, &types.QueryListAccreditationsRequest{VsId: 3})
		require.NoError(t, err)
		require.Len(t, resp.Accreditations, 64)
	})

	for name, req := range map[string]*types.QueryListAccreditationsRequest{
		"nil request":       nil,
		"vs_id missing":     {SchemaId: 5},
		"size above bounds": {VsId: 1, ResponseMaxSize: 1025},
		"unknown role":      {VsId: 1, Role: 99},
	} {
		_, err := qs.ListAccreditations(f.ctx, req)
		require.Equal(t, codes.InvalidArgument, status.Code(err), name)
	}
}

func TestListAccreditationsLeavesOutAnUnknownID(t *testing.T) {
	f := initFixture(t)
	qs := keeper.NewQueryServerImpl(f.keeper)
	issuer := f.add(t, validated(1, 5, tdtypes.AccreditationRole_ISSUER, 0))
	p := tdtypes.Participation{VsId: 1, SchemaId: 5, Role: tdtypes.AccreditationRole_ISSUER}
	f.td.ids[p] = append(f.td.ids[p], 99)

	resp, err := qs.ListAccreditations(f.ctx, &types.QueryListAccreditationsRequest{VsId: 1})
	require.NoError(t, err)
	require.Equal(t, []uint64{issuer}, ids(resp.Accreditations))
}

func TestQueriesLeaveOutADueEntry(t *testing.T) {
	f := initFixture(t)
	qs := keeper.NewQueryServerImpl(f.keeper)
	due := f.add(t, validated(1, 5, tdtypes.AccreditationRole_ISSUER, unixAt(0)))
	current := f.add(t, validated(1, 5, tdtypes.AccreditationRole_VERIFIER, unixAt(time.Second)))

	_, err := qs.GetAccreditation(f.ctx, &types.QueryGetAccreditationRequest{Id: due})
	require.Equal(t, codes.NotFound, status.Code(err), "the sweep may not have reached it yet")
	_, err = qs.GetAccreditation(f.ctx, &types.QueryGetAccreditationRequest{Id: current})
	require.NoError(t, err)
	resp, err := qs.ListAccreditations(f.ctx, &types.QueryListAccreditationsRequest{VsId: 1})
	require.NoError(t, err)
	require.Equal(t, []uint64{current}, ids(resp.Accreditations))
}
