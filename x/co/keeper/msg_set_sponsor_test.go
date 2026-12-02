package keeper_test

import (
	"errors"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/co/types"
)

const tkPolicy2 = "cosmos1z7z43tkdpkzddxw5t3krh8jjx8amghmhacdj6u"

// sponsorFixture creates corporation 1 (tkPolicy) and corporation 2 (tkPolicy2).
func sponsorFixture(t *testing.T, del *mockDelegation, gf *mockGF) (keeper.Keeper, sdk.Context, types.MsgServer) {
	t.Helper()
	grp := &mockGroup{policy: tkPolicy}
	k, ctx := keepertest.CoKeeper(t, del, grp, gf)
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

// ofProposal marks ctx as the execution of a proposal of policy, as the router does.
func ofProposal(ctx sdk.Context, policy string) sdk.Context {
	return events.WithProposalPolicy(ctx, sdk.MustAccAddressFromBech32(policy))
}

func TestSetSponsor_ElectAndClear(t *testing.T) {
	del := &mockDelegation{sponsorships: map[[2]uint64]bool{{2, 1}: true}}
	k, ctx, ms := sponsorFixture(t, del, &mockGF{})

	_, err := ms.SetSponsor(ofProposal(ctx, tkPolicy), &types.MsgSetSponsor{Signer: tkPolicy, SponsorCorporationId: 2})
	require.NoError(t, err)
	co, err := k.GetCorporation(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, uint64(2), co.SponsorCorporationId)
	attrs := eventAttrs(ctx, types.EventTypeSetSponsor)
	require.Equal(t, "1", attrs["corporation_id"])
	require.Contains(t, attrs["msg"], `"sponsor_corporation_id":"2"`)

	_, err = ms.SetSponsor(ofProposal(ctx, tkPolicy), &types.MsgSetSponsor{Signer: tkPolicy})
	require.NoError(t, err)
	co, err = k.GetCorporation(ctx, 1)
	require.NoError(t, err)
	require.Zero(t, co.SponsorCorporationId)
}

func TestSetSponsor_Refused(t *testing.T) {
	gfErr := errors.New("network framework not accepted")
	tests := []struct {
		name    string
		msg     types.MsgSetSponsor
		gfErr   error
		wantErr error
	}{
		{"signer is not a corporation", types.MsgSetSponsor{Signer: tkOp, SponsorCorporationId: 2}, nil, types.ErrCorporationNotRegistered},
		{"GF-CHECK-1", types.MsgSetSponsor{Signer: tkPolicy, SponsorCorporationId: 2}, gfErr, gfErr},
		{"itself", types.MsgSetSponsor{Signer: tkPolicy, SponsorCorporationId: 1}, nil, types.ErrInvalidSponsor},
		{"unknown sponsor", types.MsgSetSponsor{Signer: tkPolicy, SponsorCorporationId: 7}, nil, types.ErrInvalidSponsor},
		{"no active sponsorship", types.MsgSetSponsor{Signer: tkPolicy2, SponsorCorporationId: 1}, nil, types.ErrInvalidSponsor},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// every pair but (1, 2) is live, so only the check under test can refuse
			del := &mockDelegation{sponsorships: map[[2]uint64]bool{{2, 1}: true, {1, 1}: true, {7, 1}: true}}
			gf := &mockGF{}
			k, ctx, ms := sponsorFixture(t, del, gf)
			gf.ngfErr = tc.gfErr
			_, err := ms.SetSponsor(ofProposal(ctx, tc.msg.Signer), &tc.msg)
			require.ErrorIs(t, err, tc.wantErr)
			for _, id := range []uint64{1, 2} {
				co, err := k.GetCorporation(ctx, id)
				require.NoError(t, err)
				require.Zero(t, co.SponsorCorporationId)
			}
		})
	}
}

func TestSetSponsor_OnlyThroughOwnProposal(t *testing.T) {
	del := &mockDelegation{sponsorships: map[[2]uint64]bool{{2, 1}: true}}
	k, ctx, ms := sponsorFixture(t, del, &mockGF{})
	msg := &types.MsgSetSponsor{Signer: tkPolicy, SponsorCorporationId: 2}

	for name, ctx := range map[string]sdk.Context{
		"outside a proposal":                ctx,
		"in a proposal with no policy":      events.WithProposal(ctx),
		"in another corporation's proposal": ofProposal(ctx, tkPolicy2),
	} {
		_, err := ms.SetSponsor(ctx, msg)
		require.ErrorIs(t, err, sdkerrors.ErrUnauthorized, name)
		require.ErrorContains(t, err, "must be executed through a proposal of "+tkPolicy, name)
	}
	co, err := k.GetCorporation(ctx, 1)
	require.NoError(t, err)
	require.Zero(t, co.SponsorCorporationId)

	_, err = ms.SetSponsor(ofProposal(ctx, tkPolicy), msg)
	require.NoError(t, err)
}
