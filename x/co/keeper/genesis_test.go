package keeper_test

import (
	"strings"
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/co/types"
)

func TestGenesis_InitExport_RoundTrip(t *testing.T) {
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{}, &mockGF{})

	deadline := time.Unix(50, 0).UTC()
	gs := types.GenesisState{
		Params: types.DefaultParams(),
		Corporations: []types.Corporation{
			{Id: 1, PolicyAddress: tkPolicy, VsId: 3, Created: time.Unix(1, 0).UTC(), Language: "en", ActiveVersion: 1, AcceptedNgfVersion: 1},
			{Id: 2, PolicyAddress: tkPolicy2, VsId: 4, Created: time.Unix(2, 0).UTC(), Language: "fr", ActiveVersion: 2, AcceptedNgfVersion: 1,
				AcceptanceDeadline: &deadline, SponsorCorporationId: 1},
		},
		CorporationCounter: 5,
	}
	require.NoError(t, k.InitGenesis(ctx, gs))

	id, err := k.CorporationByPolicyAddr.Get(ctx, sdk.MustAccAddressFromBech32(tkPolicy2))
	require.NoError(t, err)
	require.Equal(t, uint64(2), id)

	require.Equal(t, &gs, k.ExportGenesis(ctx))
}

func TestInitGenesis_RefusesWhatValidateRefuses(t *testing.T) {
	corp := func(id uint64, policy string) types.Corporation {
		return types.Corporation{Id: id, PolicyAddress: policy, VsId: id, Created: time.Unix(100, 0).UTC(), Language: "en", ActiveVersion: 1, AcceptedNgfVersion: 1}
	}
	for name, tc := range map[string]struct {
		corps   []types.Corporation
		wantErr error
	}{
		"one policy in two spellings": {[]types.Corporation{corp(1, tkPolicy), corp(2, strings.ToUpper(tkPolicy))}, types.ErrPolicyAddressAlreadyBound},
		"vs_id 0":                     {[]types.Corporation{func() types.Corporation { c := corp(1, tkPolicy); c.VsId = 0; return c }()}, types.ErrInvalidVsID},
		"accepted_ngf_version 0":      {[]types.Corporation{func() types.Corporation { c := corp(1, tkPolicy); c.AcceptedNgfVersion = 0; return c }()}, types.ErrInvalidAcceptedNgfVersion},
		"sub-second created":          {[]types.Corporation{func() types.Corporation { c := corp(1, tkPolicy); c.Created = time.Unix(100, 5e8); return c }()}, types.ErrInvalidTimestamp},
		"counter below highest id":    {[]types.Corporation{corp(3, tkPolicy)}, types.ErrInvalidCounter},
	} {
		t.Run(name, func(t *testing.T) {
			k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{}, &mockGF{})
			err := k.InitGenesis(ctx, types.GenesisState{Params: types.DefaultParams(), Corporations: tc.corps, CorporationCounter: 2})
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}
