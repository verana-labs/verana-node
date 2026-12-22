package keeper_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	cdctypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/cosmos-group"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func anyDecisionPolicy(t *testing.T) *cdctypes.Any {
	t.Helper()
	a, err := cdctypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{
		Threshold: "1",
		Windows:   &group.DecisionPolicyWindows{VotingPeriod: 0},
	})
	require.NoError(t, err)
	return a
}

// Valid bech32 fixtures used by the keeper tests (deterministically generated).
const (
	tkSigner = "cosmos1hfyt5r4f3rnu5gqrgfwr4446zgn00gdj0nn7dx"
	tkMember = "cosmos1jpjwc8r9y5xqpj7q3w9c2qhda0ednjcmxvtna4"
	tkCorp   = "cosmos14wcc52lpsxwuxxhqjxrhvuumhm0xr6z247un93"
	tkOp     = "cosmos1fvz0kp4jfseea3zyduu78dd5yqcwrarwtxthjn"
	tkPolicy = "cosmos1uyy0v2yu28dayjljvwe5h8w6pa8l8mwlx6589y"
)

func validCreateMsg(t *testing.T) *types.MsgCreateCorporation {
	t.Helper()
	return &types.MsgCreateCorporation{
		Signer:         tkSigner,
		Members:        []types.Member{{Address: tkMember, Weight: "1"}},
		DecisionPolicy: anyDecisionPolicy(t),
		Vid:            "did:example:1",
		Language:       "en",
		DocUrl:         "https://example.com/cgf.pdf",
		DocDigestSri:   "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb",
		NgfVersion:     1,
	}
}

func eventAttrs(ctx sdk.Context, typ string) map[string]string {
	out := map[string]string{}
	for _, e := range ctx.EventManager().Events() {
		if e.Type == typ {
			for _, a := range e.Attributes {
				out[a.Key] = a.Value
			}
		}
	}
	return out
}

func TestCreateCorporation_Happy(t *testing.T) {
	grp := &mockGroup{policy: tkPolicy}
	gf := &mockGF{}
	vs := keepertest.NewVerifiableServiceFake()
	vs.Deposit = math.NewInt(5_000_000)
	k, ctx := keepertest.CoKeeperWithVS(t, &mockDelegation{}, grp, gf, vs)
	ctx = ctx.WithBlockTime(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC))
	ms := keeper.NewMsgServerImpl(k)

	msg := validCreateMsg(t)
	resp, err := ms.CreateCorporation(ctx, msg)
	require.NoError(t, err)
	require.Equal(t, uint64(1), resp.CorporationId)
	require.Equal(t, tkPolicy, resp.PolicyAddress)
	require.Equal(t, uint64(1), resp.VsId)

	require.Equal(t, 1, grp.callsCnt)
	require.True(t, grp.gotReq.GroupPolicyAsAdmin)
	require.Equal(t, msg.Signer, grp.gotReq.Admin)
	require.Len(t, grp.gotReq.Members, 1)
	require.Equal(t, tkMember, grp.gotReq.Members[0].Address)
	require.Equal(t, "1", grp.gotReq.Members[0].Weight)

	// The identifier is registered for the new corporation and paid by the signer.
	require.Equal(t, uint64(1), vs.Owners[1])
	require.Equal(t, msg.Vid, vs.Vids[1])
	require.Equal(t, sdk.MustAccAddressFromBech32(tkSigner), vs.Payers[1])

	require.Equal(t, 1, gf.createCalls)
	require.Equal(t, uint64(1), gf.createArgs.corpID)
	require.Equal(t, "en", gf.createArgs.language)
	require.Equal(t, msg.DocUrl, gf.createArgs.docURL)
	require.Equal(t, msg.DocDigestSri, gf.createArgs.docDigestSRI)

	co, err := k.GetCorporation(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, types.Corporation{
		Id: 1, PolicyAddress: tkPolicy, VsId: 1, Created: ctx.BlockTime().UTC(),
		Language: "en", ActiveVersion: 1, AcceptedNgfVersion: 1,
	}, co)
	id, err := k.CorporationByPolicyAddr.Get(ctx, sdk.MustAccAddressFromBech32(tkPolicy))
	require.NoError(t, err)
	require.Equal(t, uint64(1), id)

	require.Equal(t, map[string]string{
		"module": types.ModuleName, "corporation_id": "1", "policy_address": tkPolicy,
		"accepted_ngf_version": "1", "vs_id": "1", "vid": msg.Vid, "gfv_id": "10", "gfd_id": "20",
		"deposit": "5000000", "now": "2026-03-01T12:00:00Z",
	}, eventAttrs(ctx, types.EventTypeCreateCorporation))
}

// Run through a proposal, the event carries the message.
func TestCreateCorporation_EventMsgViaProposal(t *testing.T) {
	k, ctx := keepertest.CoKeeperWithVS(t, &mockDelegation{}, &mockGroup{policy: tkPolicy}, &mockGF{}, keepertest.NewVerifiableServiceFake())
	msg := validCreateMsg(t)
	msg.Signer = tkCorp
	_, err := keeper.NewMsgServerImpl(k).CreateCorporation(events.WithProposalPolicy(ctx, sdk.MustAccAddressFromBech32(tkCorp)), msg)
	require.NoError(t, err)
	attrs := eventAttrs(ctx, types.EventTypeCreateCorporation)
	require.Contains(t, attrs["msg"], `"signer":"`+tkCorp+`"`)
	require.Contains(t, attrs["msg"], `"vid":"did:example:1"`)
}

func TestCreateCorporation_ValidateBasicError(t *testing.T) {
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{}, &mockGF{})
	ms := keeper.NewMsgServerImpl(k)
	_, err := ms.CreateCorporation(ctx, &types.MsgCreateCorporation{}) // empty: bails out
	require.Error(t, err)
}

func TestCreateCorporation_GroupFailureIsPropagated(t *testing.T) {
	grp := &mockGroup{err: sdkerrors.ErrInvalidRequest.Wrap("group boom")}
	gf := &mockGF{}
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, grp, gf)
	ms := keeper.NewMsgServerImpl(k)

	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.ErrorContains(t, err, "group boom")
	space, code, _ := errorsmod.ABCIInfo(err, false)
	require.Equal(t, sdkerrors.ErrInvalidRequest.Codespace(), space)
	require.Equal(t, sdkerrors.ErrInvalidRequest.ABCICode(), code)
	_, err = k.GetCorporation(ctx, 1)
	require.Error(t, err)
	require.Equal(t, 0, gf.createCalls, "GF seed must not run when group creation failed")
}

func TestCreateCorporation_DuplicatePolicyAddress(t *testing.T) {
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{policy: tkPolicy}, &mockGF{})
	ms := keeper.NewMsgServerImpl(k)

	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err)

	// x/group hands back an already bound policy_address.
	msg2 := validCreateMsg(t)
	msg2.Vid = "did:example:2"
	_, err = ms.CreateCorporation(ctx, msg2)
	require.ErrorIs(t, err, types.ErrPolicyAddressAlreadyBound)
}

// A group policy account holds no key, so it cannot be the entry's VS account.
func TestCreateCorporation_VsAccountIsPolicyAddress(t *testing.T) {
	vs := keepertest.NewVerifiableServiceFake()
	k, ctx := keepertest.CoKeeperWithVS(t, &mockDelegation{}, &mockGroup{policy: tkPolicy}, &mockGF{}, vs)
	for _, spelling := range []string{tkPolicy, strings.ToUpper(tkPolicy)} {
		msg := validCreateMsg(t)
		msg.VsAccount = spelling
		_, err := keeper.NewMsgServerImpl(k).CreateCorporation(ctx, msg)
		require.ErrorIs(t, err, vstypes.ErrInvalidVsAccount)
	}
	require.Empty(t, vs.Owners)
}

// The vid is checked before the group exists, so a taken vid wins over a policy VS account.
func TestCreateCorporation_VidCheckedBeforeGroup(t *testing.T) {
	vs := keepertest.NewVerifiableServiceFake()
	vs.CheckErr = vstypes.ErrVidTaken
	grp := &mockGroup{policy: tkPolicy}
	k, ctx := keepertest.CoKeeperWithVS(t, &mockDelegation{}, grp, &mockGF{}, vs)
	msg := validCreateMsg(t)
	msg.VsAccount = tkPolicy
	_, err := keeper.NewMsgServerImpl(k).CreateCorporation(ctx, msg)
	require.ErrorIs(t, err, vstypes.ErrVidTaken)
	require.Zero(t, grp.callsCnt)
	require.Equal(t, 1, vs.Checks)
}

func TestCreateCorporation_VsAccountRegistered(t *testing.T) {
	vs := keepertest.NewVerifiableServiceFake()
	k, ctx := keepertest.CoKeeperWithVS(t, &mockDelegation{}, &mockGroup{policy: tkPolicy}, &mockGF{}, vs)
	msg := validCreateMsg(t)
	msg.VsAccount = strings.ToUpper(tkOp)
	_, err := keeper.NewMsgServerImpl(k).CreateCorporation(ctx, msg)
	require.NoError(t, err)
	require.Equal(t, uint64(1), vs.Owners[1])
	require.Empty(t, vs.Configs, "no configuration without vs_account_msg_types")
	require.Equal(t, tkOp, eventAttrs(ctx, types.EventTypeCreateCorporation)["vs_account"])
}

// The VS account configuration is set on the new entry once the corporation exists.
func TestCreateCorporation_VsAccountConfig(t *testing.T) {
	vs := keepertest.NewVerifiableServiceFake()
	k, ctx := keepertest.CoKeeperWithVS(t, &mockDelegation{}, &mockGroup{policy: tkPolicy}, &mockGF{}, vs)
	period := time.Hour
	msg := validCreateMsg(t)
	msg.VsAccount = tkOp
	msg.VsAccountMsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER}
	msg.VsAccountSpendLimit = sdk.NewCoins(sdk.NewInt64Coin("uvna", 7))
	msg.VsAccountPeriod = &period
	msg.VsAccountFeeSpendLimit = sdk.NewCoins(sdk.NewInt64Coin("uvna", 3))
	_, err := keeper.NewMsgServerImpl(k).CreateCorporation(ctx, msg)
	require.NoError(t, err)
	require.Equal(t, msg.VsAccountConfig(), vs.Configs[1])
}

// A registration refused by MOD-VS (used vid, foreign VS account, unpaid deposit, stale rate) aborts the creation.
func TestCreateCorporation_RegistrationRefused(t *testing.T) {
	for name, refuse := range map[string]func(*keepertest.VerifiableServiceFake){
		"identifier": func(vs *keepertest.VerifiableServiceFake) { vs.CheckErr = vstypes.ErrInvalidVsAccount },
		"deposit":    func(vs *keepertest.VerifiableServiceFake) { vs.DepositErr = sdkerrors.ErrInsufficientFunds },
	} {
		t.Run(name, func(t *testing.T) {
			vs := keepertest.NewVerifiableServiceFake()
			refuse(vs)
			gf := &mockGF{}
			grp := &mockGroup{policy: tkPolicy}
			k, ctx := keepertest.CoKeeperWithVS(t, &mockDelegation{}, grp, gf, vs)
			_, err := keeper.NewMsgServerImpl(k).CreateCorporation(ctx, validCreateMsg(t))
			require.Error(t, err)
			require.Zero(t, grp.callsCnt)
			require.Zero(t, gf.createCalls)
		})
	}
}

// The basic checks run in the spec's order, ngf_version last, then the deposit of the fee checks.
func TestCreateCorporation_CheckOrder(t *testing.T) {
	vs := keepertest.NewVerifiableServiceFake()
	vs.CheckErr, vs.DepositErr = vstypes.ErrVidTaken, sdkerrors.ErrInsufficientFunds
	k, ctx := keepertest.CoKeeperWithVS(t, &mockDelegation{}, &mockGroup{policy: tkPolicy}, &mockGF{ngfVersion: 2}, vs)
	ms := keeper.NewMsgServerImpl(k)
	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.ErrorIs(t, err, vstypes.ErrVidTaken)

	vs.CheckErr = nil
	_, err = ms.CreateCorporation(ctx, validCreateMsg(t))
	require.ErrorIs(t, err, types.ErrNgfVersionNotInForce)
	require.Zero(t, vs.DepositChecks)

	msg := validCreateMsg(t)
	msg.NgfVersion = 2
	_, err = ms.CreateCorporation(ctx, msg)
	require.ErrorIs(t, err, sdkerrors.ErrInsufficientFunds)
}

func TestCreateCorporation_NgfVersionMustBeInForce(t *testing.T) {
	grp := &mockGroup{policy: tkPolicy}
	gf := &mockGF{ngfVersion: 3}
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, grp, gf)
	ms := keeper.NewMsgServerImpl(k)

	for _, v := range []uint32{2, 4} {
		msg := validCreateMsg(t)
		msg.NgfVersion = v
		_, err := ms.CreateCorporation(ctx, msg)
		require.ErrorIs(t, err, types.ErrNgfVersionNotInForce)
	}
	require.Zero(t, grp.callsCnt, "x/group must not be called for a wrong ngf_version")

	msg := validCreateMsg(t)
	msg.NgfVersion = 3
	_, err := ms.CreateCorporation(ctx, msg)
	require.NoError(t, err)
	co, err := k.GetCorporation(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, uint32(3), co.AcceptedNgfVersion)
	require.Nil(t, co.AcceptanceDeadline)
}

func TestCreateCorporation_NoNetworkVersionInForce(t *testing.T) {
	gf := &mockGF{ngfVersionErr: errors.New("no network version")}
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{policy: tkPolicy}, gf)
	_, err := keeper.NewMsgServerImpl(k).CreateCorporation(ctx, validCreateMsg(t))
	require.ErrorContains(t, err, "no network version")
}

func TestCreateCorporation_GFSeedFailureBubblesUp(t *testing.T) {
	gf := &mockGF{createErr: errors.New("gf boom")}
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{policy: tkPolicy}, gf)
	_, err := keeper.NewMsgServerImpl(k).CreateCorporation(ctx, validCreateMsg(t))
	require.ErrorContains(t, err, "gf boom")
}
