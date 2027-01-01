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
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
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
	vs.Fee = math.NewInt(5_000_000)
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
		"creation_fee": "5000000", "funding_account": tkSigner, "now": "2026-03-01T12:00:00Z",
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

// A registration refused by MOD-VS (used vid, foreign VS account, unusable rate) aborts the creation.
func TestCreateCorporation_RegistrationRefused(t *testing.T) {
	for name, refuse := range map[string]func(*keepertest.VerifiableServiceFake){
		"identifier": func(vs *keepertest.VerifiableServiceFake) { vs.CheckErr = vstypes.ErrInvalidVsAccount },
		"fee":        func(vs *keepertest.VerifiableServiceFake) { vs.FeeErr = sdkerrors.ErrInsufficientFunds },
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

// The basic checks run in the spec's order, ngf_version last, then the creation fees of the fee checks.
func TestCreateCorporation_CheckOrder(t *testing.T) {
	vs := keepertest.NewVerifiableServiceFake()
	vs.CheckErr, vs.FeeErr = vstypes.ErrVidTaken, sdkerrors.ErrInsufficientFunds
	k, ctx := keepertest.CoKeeperWithVS(t, &mockDelegation{}, &mockGroup{policy: tkPolicy}, &mockGF{ngfVersion: 2}, vs)
	ms := keeper.NewMsgServerImpl(k)
	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.ErrorIs(t, err, vstypes.ErrVidTaken)

	vs.CheckErr = nil
	_, err = ms.CreateCorporation(ctx, validCreateMsg(t))
	require.ErrorIs(t, err, types.ErrNgfVersionNotInForce)
	require.Zero(t, vs.Fees)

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

var tkSignerAddr = sdk.MustAccAddressFromBech32(tkSigner)

// The signer pays corporation_creation_fee and gf_document_creation_fee to the
// pool when the corporation is created, and vs_creation_fee for the identifier.
func TestCreateCorporation_FeesPaidBySigner(t *testing.T) {
	vs := keepertest.NewVerifiableServiceFake()
	vs.Fee = math.NewInt(3)
	gf := &mockGF{docFee: math.NewInt(7)}
	rate, bank := keepertest.NewRateFake(), keepertest.NewBankFake()
	rate.Rate = 2
	bank.Fund(tkSignerAddr, 90)
	k, ctx := keepertest.CoKeeperWithFees(t, &mockDelegation{}, &mockGroup{policy: tkPolicy}, gf, vs, rate, bank)
	require.NoError(t, k.SetParams(ctx, types.NewParams(40)))

	_, err := keeper.NewMsgServerImpl(k).CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err)

	// corporation_creation_fee (40 x 2) and the document fee (7) to the pool, the identifier fee through x/vs
	require.Equal(t, []uint64{40}, rate.Priced)
	require.Equal(t, []keepertest.BankSend{{From: tkSignerAddr, Module: dstypes.ModuleName, Amount: sdk.NewCoins(sdk.NewInt64Coin("uvna", 87))}}, bank.Sends)
	require.Equal(t, math.NewInt(3), vs.Paid[1])
	require.Equal(t, tkSignerAddr, vs.Payers[1])
	attrs := eventAttrs(ctx, types.EventTypeCreateCorporation)
	require.Equal(t, "90", attrs["creation_fee"])
	require.Equal(t, tkSigner, attrs["funding_account"])
}

// The signer must be able to spend the sum of the fees, which is checked before the group exists.
func TestCreateCorporation_SignerMustCoverTheFees(t *testing.T) {
	vs := keepertest.NewVerifiableServiceFake()
	vs.Fee = math.NewInt(3)
	rate, bank := keepertest.NewRateFake(), keepertest.NewBankFake()
	bank.Fund(tkSignerAddr, 49)
	grp := &mockGroup{policy: tkPolicy}
	k, ctx := keepertest.CoKeeperWithFees(t, &mockDelegation{}, grp, &mockGF{docFee: math.NewInt(7)}, vs, rate, bank)
	require.NoError(t, k.SetParams(ctx, types.NewParams(40)))

	_, err := keeper.NewMsgServerImpl(k).CreateCorporation(ctx, validCreateMsg(t))
	require.ErrorIs(t, err, sdkerrors.ErrInsufficientFunds)
	require.Zero(t, grp.callsCnt)
	require.Empty(t, bank.Sends)

	bank.Fund(tkSignerAddr, 50)
	_, err = keeper.NewMsgServerImpl(k).CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err)
}

// A fee of 0 reads no rate; any other fee needs a usable one.
func TestCreateCorporation_RateOnlyWhenAFeeIsDue(t *testing.T) {
	for name, tc := range map[string]struct {
		coFee   uint64
		docFee  math.Int
		wantErr bool
	}{
		"no fee":          {docFee: math.ZeroInt()},
		"corporation fee": {coFee: 1, docFee: math.ZeroInt(), wantErr: true},
		"document fee":    {docFee: math.ZeroInt(), wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			rate, bank := keepertest.NewRateFake(), keepertest.NewBankFake()
			rate.Err = xrtypes.ErrExchangeRateExpired
			gf := &mockGF{docFee: tc.docFee}
			if name == "document fee" {
				gf.docFeeErr = xrtypes.ErrExchangeRateExpired
			}
			grp := &mockGroup{policy: tkPolicy}
			k, ctx := keepertest.CoKeeperWithFees(t, &mockDelegation{}, grp, gf, keepertest.NewVerifiableServiceFake(), rate, bank)
			require.NoError(t, k.SetParams(ctx, types.NewParams(tc.coFee)))
			_, err := keeper.NewMsgServerImpl(k).CreateCorporation(ctx, validCreateMsg(t))
			if tc.wantErr {
				require.ErrorIs(t, err, xrtypes.ErrExchangeRateExpired)
				require.Zero(t, grp.callsCnt)
				return
			}
			require.NoError(t, err)
			require.Empty(t, bank.Sends)
		})
	}
}

// Without a vid nothing is registered or priced: the sum leaves out vs_creation_fee.
func TestCreateCorporation_WithoutVid(t *testing.T) {
	vs := keepertest.NewVerifiableServiceFake()
	vs.Fee, vs.FeeErr = math.NewInt(3), errors.New("vs fee must not be priced")
	gf := &mockGF{docFee: math.NewInt(7)}
	rate, bank := keepertest.NewRateFake(), keepertest.NewBankFake()
	rate.Rate = 2
	bank.Fund(tkSignerAddr, 86)
	grp := &mockGroup{policy: tkPolicy}
	k, ctx := keepertest.CoKeeperWithFees(t, &mockDelegation{}, grp, gf, vs, rate, bank)
	ctx = ctx.WithBlockTime(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC))
	require.NoError(t, k.SetParams(ctx, types.NewParams(40)))
	ms := keeper.NewMsgServerImpl(k)
	msg := validCreateMsg(t)
	msg.Vid = ""

	// 40 x 2 + 7 = 87: the sum is checked before the group exists.
	_, err := ms.CreateCorporation(ctx, msg)
	require.ErrorIs(t, err, sdkerrors.ErrInsufficientFunds)
	require.Zero(t, grp.callsCnt)

	bank.Fund(tkSignerAddr, 87)
	resp, err := ms.CreateCorporation(ctx, msg)
	require.NoError(t, err)
	require.Zero(t, resp.VsId)
	require.Zero(t, vs.Checks)
	require.Zero(t, vs.Fees)
	require.Empty(t, vs.Owners)
	require.Equal(t, []keepertest.BankSend{{From: tkSignerAddr, Module: dstypes.ModuleName, Amount: sdk.NewCoins(sdk.NewInt64Coin("uvna", 87))}}, bank.Sends)

	co, err := k.GetCorporation(ctx, resp.CorporationId)
	require.NoError(t, err)
	require.Zero(t, co.VsId)
	require.Equal(t, map[string]string{
		"module": types.ModuleName, "corporation_id": "1", "policy_address": tkPolicy, "accepted_ngf_version": "1",
		"gfv_id": "10", "gfd_id": "20", "creation_fee": "87", "funding_account": tkSigner, "now": "2026-03-01T12:00:00Z",
	}, eventAttrs(ctx, types.EventTypeCreateCorporation))
}

// A corporation without a vid names an entry afterwards; the event of that update has no former entry.
func TestCreateCorporation_WithoutVidThenUpdate(t *testing.T) {
	vs := keepertest.NewVerifiableServiceFake()
	k, ctx := keepertest.CoKeeperWithVS(t, &mockDelegation{}, &mockGroup{policy: tkPolicy}, &mockGF{}, vs)
	ms := keeper.NewMsgServerImpl(k)
	msg := validCreateMsg(t)
	msg.Vid = ""
	_, err := ms.CreateCorporation(ctx, msg)
	require.NoError(t, err)

	// the entry is registered later, like Register Verifiable Service does
	_, err = vs.RegisterForCorporation(ctx, vstypes.CorporationView{Id: 1, PolicyAddress: tkPolicy}, tkSignerAddr, "did:example:1", "", math.ZeroInt())
	require.NoError(t, err)
	_, err = vs.RegisterForCorporation(ctx, vstypes.CorporationView{Id: 1, PolicyAddress: tkPolicy}, tkSignerAddr, "did:example:2", "", math.ZeroInt())
	require.NoError(t, err)

	ctx = ctx.WithEventManager(sdk.NewEventManager())
	_, err = ms.UpdateCorporation(ctx, &types.MsgUpdateCorporation{Corporation: tkPolicy, Signer: tkOp, VsId: 1})
	require.NoError(t, err)
	require.Equal(t, map[string]string{"module": types.ModuleName, "corporation_id": "1", "vs_id": "1"}, eventAttrs(ctx, types.EventTypeUpdateCorporation))
	co, err := k.GetCorporation(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, uint64(1), co.VsId)

	ctx = ctx.WithEventManager(sdk.NewEventManager())
	_, err = ms.UpdateCorporation(ctx, &types.MsgUpdateCorporation{Corporation: tkPolicy, Signer: tkOp, VsId: 2})
	require.NoError(t, err)
	require.Equal(t, "1", eventAttrs(ctx, types.EventTypeUpdateCorporation)["former_vs_id"])
}
