package keeper_test

import (
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/co/types"
)

const tkPolicy2 = "cosmos1z7z43tkdpkzddxw5t3krh8jjx8amghmhacdj6u"

// sponsorFixture creates corporation 1 (tkPolicy) and corporation 2 (tkPolicy2).
func sponsorFixture(t *testing.T, del *mockDelegation) (keeper.Keeper, sdk.Context, types.MsgServer) {
	t.Helper()
	grp := &mockGroup{policy: tkPolicy}
	k, ctx := keepertest.CoKeeper(t, del, grp, &mockGF{})
	ms := keeper.NewMsgServerImpl(k)
	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err)
	grp.policy = tkPolicy2
	msg := validCreateMsg(t)
	msg.Vid = "did:example:2"
	_, err = ms.CreateCorporation(ctx, msg)
	require.NoError(t, err)
	return k, ctx.WithEventManager(sdk.NewEventManager()), ms
}

func TestSetSponsor_ElectAndClear(t *testing.T) {
	del := &mockDelegation{sponsorships: map[[2]uint64]bool{{2, 1}: true}}
	k, ctx, ms := sponsorFixture(t, del)

	_, err := ms.SetSponsor(ctx, &types.MsgSetSponsor{Signer: tkPolicy, SponsorCorporationId: 2})
	require.NoError(t, err)
	co, err := k.GetCorporation(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, uint64(2), co.SponsorCorporationId)
	attrs := eventAttrs(ctx, types.EventTypeSetSponsor)
	require.Equal(t, "1", attrs["corporation_id"])
	require.Contains(t, attrs["msg"], `"sponsor_corporation_id":"2"`)

	_, err = ms.SetSponsor(ctx, &types.MsgSetSponsor{Signer: tkPolicy})
	require.NoError(t, err)
	co, err = k.GetCorporation(ctx, 1)
	require.NoError(t, err)
	require.Zero(t, co.SponsorCorporationId)
}

func TestSetSponsor_Refused(t *testing.T) {
	tests := []struct {
		name    string
		msg     types.MsgSetSponsor
		wantErr error
	}{
		{"signer is not a corporation", types.MsgSetSponsor{Signer: tkOp, SponsorCorporationId: 2}, types.ErrCorporationNotRegistered},
		{"itself", types.MsgSetSponsor{Signer: tkPolicy, SponsorCorporationId: 1}, types.ErrInvalidSponsor},
		{"unknown sponsor", types.MsgSetSponsor{Signer: tkPolicy, SponsorCorporationId: 7}, types.ErrInvalidSponsor},
		{"no active sponsorship", types.MsgSetSponsor{Signer: tkPolicy2, SponsorCorporationId: 1}, types.ErrInvalidSponsor},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			del := &mockDelegation{sponsorships: map[[2]uint64]bool{{2, 1}: true}}
			k, ctx, ms := sponsorFixture(t, del)
			_, err := ms.SetSponsor(ctx, &tc.msg)
			require.ErrorIs(t, err, tc.wantErr)
			for _, id := range []uint64{1, 2} {
				co, err := k.GetCorporation(ctx, id)
				require.NoError(t, err)
				require.Zero(t, co.SponsorCorporationId)
			}
		})
	}
}
