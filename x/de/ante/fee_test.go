package ante_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/testutil"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/cosmos-group"
	protov2 "google.golang.org/protobuf/proto"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	"github.com/verana-labs/verana-node/x/de/ante"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

var (
	signer  = sdk.AccAddress("signer______________")
	corp    = sdk.AccAddress("corp_policy_________")
	sponsor = sdk.AccAddress("sponsor_policy______")
	other   = sdk.AccAddress("other_policy_________")
)

type accounts struct{}

func (accounts) GetAccount(_ context.Context, addr sdk.AccAddress) sdk.AccountI {
	return authtypes.NewBaseAccountWithAddress(addr)
}

func (accounts) GetModuleAddress(name string) sdk.AccAddress { return authtypes.NewModuleAddress(name) }

type bank map[string]sdk.Coins

func (b bank) SpendableCoin(_ context.Context, addr sdk.AccAddress, denom string) sdk.Coin {
	return sdk.NewCoin(denom, b[addr.String()].AmountOf(denom))
}

func (b bank) SendCoinsFromAccountToModule(_ context.Context, from sdk.AccAddress, _ string, amt sdk.Coins) error {
	left, neg := b[from.String()].SafeSub(amt...)
	if neg {
		return fmt.Errorf("%s cannot pay %s", from, amt)
	}
	b[from.String()] = left
	return nil
}

// allowances holds what each (granter, grantee) allowance can still pay.
type allowances map[string]sdk.Coins

func allowanceKey(granter, grantee sdk.AccAddress) string {
	return granter.String() + "/" + grantee.String()
}

func (a allowances) UseGrantedFees(_ context.Context, granter, grantee sdk.AccAddress, fee sdk.Coins, _ []sdk.Msg) error {
	left, ok := a[allowanceKey(granter, grantee)]
	if !ok {
		return errors.New("fee-grant not found")
	}
	rest, neg := left.SafeSub(fee...)
	if neg {
		return errors.New("fee limit exceeded")
	}
	a[allowanceKey(granter, grantee)] = rest
	return nil
}

type sponsors struct {
	of  map[string]sdk.AccAddress
	err error
}

// the corporations are corp (id 1) and other (id 2)
func (sponsors) FeeCorporation(_ context.Context, granter sdk.AccAddress) (detypes.CorporationView, bool, error) {
	switch granter.String() {
	case corp.String():
		return detypes.CorporationView{Id: 1, PolicyAddress: granter.String()}, true, nil
	case other.String():
		return detypes.CorporationView{Id: 2, PolicyAddress: granter.String()}, true, nil
	}
	return detypes.CorporationView{}, false, nil
}

func (s sponsors) FeeSponsor(_ context.Context, co detypes.CorporationView) (sdk.AccAddress, error) {
	return s.of[co.PolicyAddress], s.err
}

type feeTx struct {
	fee            sdk.Coins
	payer, granter sdk.AccAddress
	msgs           []sdk.Msg
}

func (tx feeTx) GetMsgs() []sdk.Msg                               { return tx.msgs }
func (feeTx) GetMsgsV2() ([]protov2.Message, error)               { return nil, nil }
func (feeTx) GetGas() uint64                                      { return 100_000 }
func (tx feeTx) GetFee() sdk.Coins                                { return tx.fee }
func (tx feeTx) FeePayer() []byte                                 { return tx.payer }
func (tx feeTx) FeeGranter() []byte                               { return tx.granter }
func noop(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) { return ctx, nil }

func coins(uvna, uatom int64) sdk.Coins {
	return sdk.NewCoins(sdk.NewInt64Coin("uvna", uvna), sdk.NewInt64Coin("uatom", uatom))
}

// requiredFee stands for the network fee checker: it returns the required fee, whatever the tx declares.
func requiredFee(fee sdk.Coins) ante.TxFeeChecker {
	return func(_ sdk.Context, _ sdk.FeeTx, _ bool) (sdk.Coins, error) { return fee, nil }
}

func newCtx(t *testing.T) sdk.Context {
	key := storetypes.NewKVStoreKey("ante_test")
	return testutil.DefaultContextWithDB(t, key, storetypes.NewTransientStoreKey("transient_ante_test")).Ctx.WithBlockHeight(1)
}

func txAttr(ctx sdk.Context, key string) string {
	var v string
	for _, ev := range ctx.EventManager().Events() {
		if a, ok := ev.GetAttribute(key); ok {
			v = a.Value
		}
	}
	return v
}

func TestNewDeductFeeDecoratorNeedsAFeeChecker(t *testing.T) {
	require.Panics(t, func() { ante.NewDeductFeeDecorator(nil, nil, nil, nil, nil, nil) })
}

func TestDeductFeeDecorator(t *testing.T) {
	fee := coins(10, 2)
	// the tx declares more than the required fee: only the required fee is deducted and drawn
	declared := coins(1000, 20)
	cases := []struct {
		name       string
		granter    sdk.AccAddress
		sponsorBal sdk.Coins
		sponsorFee sdk.Coins
		sponsorErr error
		corpFee    sdk.Coins
		corpBal    sdk.Coins
		wantPayer  sdk.AccAddress
		wantErr    error
	}{
		{name: "no granter", wantPayer: signer},
		{name: "signer as granter", granter: signer, wantPayer: signer},
		{name: "no sponsor", granter: corp, corpFee: fee, wantPayer: corp},
		{name: "sponsor pays", granter: corp, corpFee: fee, sponsorBal: fee, sponsorFee: fee, wantPayer: sponsor},
		{name: "sponsor short in one denom", granter: corp, corpFee: fee, sponsorBal: coins(100, 1), sponsorFee: fee, wantPayer: corp},
		{name: "sponsor allowance short", granter: corp, corpFee: fee, sponsorBal: fee, sponsorFee: coins(10, 1), wantPayer: corp},
		{name: "corporation allowance refuses", granter: corp, corpFee: coins(9, 2), sponsorBal: fee, sponsorFee: fee, wantErr: errors.New("does not allow to pay fees")},
		{name: "sponsor lookup fails", granter: corp, corpFee: fee, sponsorErr: errors.New("store"), wantErr: errors.New("store")},
		{name: "nobody can pay", granter: corp, corpFee: fee, corpBal: coins(10, 1), sponsorBal: coins(1, 1), sponsorFee: fee, wantErr: sdkerrors.ErrInsufficientFunds},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := bank{signer.String(): fee, corp.String(): fee, sponsor.String(): tc.sponsorBal}
			if tc.corpBal != nil {
				b[corp.String()] = tc.corpBal
			}
			a := allowances{}
			if tc.corpFee != nil {
				a[allowanceKey(corp, signer)] = tc.corpFee
			}
			if tc.sponsorFee != nil {
				a[allowanceKey(sponsor, corp)] = tc.sponsorFee
			}
			sp := sponsors{of: map[string]sdk.AccAddress{}, err: tc.sponsorErr}
			if tc.sponsorBal != nil {
				sp.of[corp.String()] = sponsor
			}
			ctx := newCtx(t)
			before := map[string]sdk.Coins{signer.String(): b[signer.String()], corp.String(): b[corp.String()], sponsor.String(): b[sponsor.String()]}

			d := ante.NewDeductFeeDecorator(accounts{}, b, a, sp, nil, requiredFee(fee))
			_, err := d.AnteHandle(ctx, feeTx{fee: declared, payer: signer, granter: tc.granter}, false, noop)
			if tc.wantErr != nil {
				require.ErrorContains(t, err, tc.wantErr.Error())
				return
			}
			require.NoError(t, err)
			for addr, bal := range before {
				want := bal
				if addr == tc.wantPayer.String() {
					want = bal.Sub(fee...)
				}
				require.Equal(t, want.String(), b[addr].String(), addr)
			}
			require.Equal(t, tc.wantPayer.String(), txAttr(ctx, sdk.AttributeKeyFeePayer))
			require.Equal(t, fee.String(), txAttr(ctx, sdk.AttributeKeyFee))
			if tc.wantPayer.Equals(sponsor) {
				require.True(t, a[allowanceKey(sponsor, corp)].IsZero(), "the sponsor allowance pays")
				require.True(t, a[allowanceKey(corp, signer)].IsZero(), "the corporation allowance is checked too")
			} else if tc.sponsorFee != nil {
				require.Equal(t, tc.sponsorFee, a[allowanceKey(sponsor, corp)], "the sponsor allowance is untouched")
			}
			if tc.wantPayer.Equals(corp) {
				require.True(t, a[allowanceKey(corp, signer)].IsZero(), "the corporation allowance pays the required fee")
			}
		})
	}
}

// A refused fee charges no one and draws no allowance.
func TestDeductFeeDecorator_CheckerRefuses(t *testing.T) {
	fee := coins(10, 2)
	for _, granter := range []sdk.AccAddress{nil, corp} {
		b := bank{signer.String(): fee, corp.String(): fee, sponsor.String(): fee}
		a := allowances{allowanceKey(corp, signer): fee, allowanceKey(sponsor, corp): fee}
		sp := sponsors{of: map[string]sdk.AccAddress{corp.String(): sponsor}}
		refuse := func(_ sdk.Context, _ sdk.FeeTx, _ bool) (sdk.Coins, error) {
			return nil, sdkerrors.ErrInsufficientFee.Wrap("below the required fee")
		}
		d := ante.NewDeductFeeDecorator(accounts{}, b, a, sp, nil, refuse)
		_, err := d.AnteHandle(newCtx(t), feeTx{fee: coins(1, 0), payer: signer, granter: granter}, false, noop)
		require.ErrorIs(t, err, sdkerrors.ErrInsufficientFee)
		for _, addr := range []sdk.AccAddress{signer, corp, sponsor} {
			require.Equal(t, fee.String(), b[addr.String()].String(), addr)
		}
		require.Equal(t, fee, a[allowanceKey(corp, signer)])
		require.Equal(t, fee, a[allowanceKey(sponsor, corp)])
	}
}

// Simulation passes simulate to the checker, debits a payer that can pay as delivery does, and
// refuses no payer for lack of funds.
func TestDeductFeeDecorator_Simulate(t *testing.T) {
	fee := coins(10, 2)
	cases := []struct {
		name       string
		granter    sdk.AccAddress
		bal        sdk.Coins
		sponsorBal sdk.Coins
		wantPayer  sdk.AccAddress
		debited    bool
	}{
		{name: "self-paid", bal: fee, wantPayer: signer, debited: true},
		{name: "self-paid without funds", wantPayer: signer},
		{name: "fee-granted", granter: corp, bal: fee, wantPayer: corp, debited: true},
		{name: "fee-granted without funds", granter: corp, wantPayer: corp},
		{name: "sponsored", granter: corp, sponsorBal: fee, wantPayer: sponsor, debited: true},
		{name: "sponsor without funds", granter: corp, sponsorBal: coins(1, 1), wantPayer: corp},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := bank{signer.String(): nil, corp.String(): nil, sponsor.String(): tc.sponsorBal}
			if tc.granter == nil {
				b[signer.String()] = tc.bal
			} else {
				b[corp.String()] = tc.bal
			}
			a := allowances{allowanceKey(corp, signer): fee, allowanceKey(sponsor, corp): fee}
			sp := sponsors{of: map[string]sdk.AccAddress{}}
			if tc.sponsorBal != nil {
				sp.of[corp.String()] = sponsor
			}
			before := map[string]sdk.Coins{signer.String(): b[signer.String()], corp.String(): b[corp.String()], sponsor.String(): b[sponsor.String()]}
			var simulated bool
			checker := func(_ sdk.Context, _ sdk.FeeTx, simulate bool) (sdk.Coins, error) {
				simulated = simulate
				return fee, nil
			}
			ctx := newCtx(t)

			d := ante.NewDeductFeeDecorator(accounts{}, b, a, sp, nil, checker)
			_, err := d.AnteHandle(ctx, feeTx{fee: nil, payer: signer, granter: tc.granter}, true, noop)
			require.NoError(t, err)
			require.True(t, simulated)
			for addr, bal := range before {
				want := bal
				if tc.debited && addr == tc.wantPayer.String() {
					want = bal.Sub(fee...)
				}
				require.Equal(t, want.String(), b[addr].String(), addr)
			}
			require.Equal(t, tc.wantPayer.String(), txAttr(ctx, sdk.AttributeKeyFeePayer))
		})
	}
}

// groups holds the policy of each proposal and the group of each policy.
type groups struct {
	proposals map[uint64]string
	policies  map[string]uint64
}

func (g groups) GroupPolicyInfo(_ context.Context, req *group.QueryGroupPolicyInfoRequest) (*group.QueryGroupPolicyInfoResponse, error) {
	id, ok := g.policies[req.Address]
	if !ok {
		return nil, errors.New("group policy not found")
	}
	return &group.QueryGroupPolicyInfoResponse{Info: &group.GroupPolicyInfo{Address: req.Address, GroupId: id}}, nil
}

func (g groups) Proposal(_ context.Context, req *group.QueryProposalRequest) (*group.QueryProposalResponse, error) {
	policy, ok := g.proposals[req.ProposalId]
	if !ok {
		return nil, errors.New("proposal not found")
	}
	return &group.QueryProposalResponse{Proposal: &group.Proposal{Id: req.ProposalId, GroupPolicyAddress: policy}}, nil
}

// A corporation pays only for the messages that act for it, whoever the sponsor is and whatever the allowance.
func TestDeductFeeDecorator_OwnMessages(t *testing.T) {
	fee := coins(10, 2)
	g := groups{
		proposals: map[uint64]string{1: corp.String(), 2: other.String()},
		policies:  map[string]uint64{corp.String(): 10, other.String(): 20},
	}
	own := &detypes.MsgGrantDelegateAuthorization{Corporation: corp.String()}
	foreign := &detypes.MsgGrantDelegateAuthorization{Corporation: other.String()}
	cases := []struct {
		name    string
		granter sdk.AccAddress
		msgs    []sdk.Msg
		refused bool
	}{
		{name: "own message", msgs: []sdk.Msg{own}},
		{name: "own message in upper case", msgs: []sdk.Msg{&detypes.MsgGrantDelegateAuthorization{Corporation: strings.ToUpper(corp.String())}}},
		{name: "several own messages", msgs: []sdk.Msg{own, own}},
		{name: "message of another corporation", msgs: []sdk.Msg{foreign}, refused: true},
		{name: "own and another corporation", msgs: []sdk.Msg{own, foreign}, refused: true},
		{name: "another corporation and own", msgs: []sdk.Msg{foreign, own}, refused: true},
		{name: "no corporation field", msgs: []sdk.Msg{&cotypes.MsgCreateCorporation{Signer: signer.String()}}, refused: true},
		{name: "message of another module", msgs: []sdk.Msg{&banktypes.MsgSend{FromAddress: corp.String()}}, refused: true},
		{name: "accept framework of itself", msgs: []sdk.Msg{&gftypes.MsgAcceptCorporationGovernanceFramework{CorporationId: 1}}},
		{name: "accept framework of another", msgs: []sdk.Msg{&gftypes.MsgAcceptCorporationGovernanceFramework{CorporationId: 2}}, refused: true},
		{name: "proposal of its policy", msgs: []sdk.Msg{&group.MsgSubmitProposal{GroupPolicyAddress: corp.String()}}},
		{name: "proposal of another policy", msgs: []sdk.Msg{&group.MsgSubmitProposal{GroupPolicyAddress: other.String()}}, refused: true},
		{name: "vote on its proposal", msgs: []sdk.Msg{&group.MsgVote{ProposalId: 1}}},
		{name: "vote on another proposal", msgs: []sdk.Msg{&group.MsgVote{ProposalId: 2}}, refused: true},
		{name: "vote on no proposal", msgs: []sdk.Msg{&group.MsgVote{ProposalId: 3}}, refused: true},
		{name: "exec its proposal", msgs: []sdk.Msg{&group.MsgExec{ProposalId: 1}}},
		{name: "exec another proposal", msgs: []sdk.Msg{&group.MsgExec{ProposalId: 2}}, refused: true},
		{name: "withdraw its proposal", msgs: []sdk.Msg{&group.MsgWithdrawProposal{ProposalId: 1}}},
		{name: "withdraw another proposal", msgs: []sdk.Msg{&group.MsgWithdrawProposal{ProposalId: 2}}, refused: true},
		{name: "leave its group", msgs: []sdk.Msg{&group.MsgLeaveGroup{GroupId: 10}}},
		{name: "leave another group", msgs: []sdk.Msg{&group.MsgLeaveGroup{GroupId: 20}}, refused: true},
		{name: "create a group", msgs: []sdk.Msg{&group.MsgCreateGroup{Admin: signer.String()}}, refused: true},
		{name: "update its group", msgs: []sdk.Msg{&group.MsgUpdateGroupMembers{GroupId: 10}}, refused: true},
		{name: "messages of a proposal are not examined", msgs: []sdk.Msg{&group.MsgSubmitProposal{
			GroupPolicyAddress: corp.String(),
			Messages:           []*codectypes.Any{{TypeUrl: "/verana.de.v1.MsgGrantDelegateAuthorization"}},
		}}},
		{name: "no message", msgs: nil},
		{name: "granter is not a corporation", granter: signer, msgs: []sdk.Msg{foreign, &banktypes.MsgSend{}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			granter := tc.granter
			if granter == nil {
				granter = corp
			}
			b := bank{signer.String(): fee, corp.String(): fee, sponsor.String(): fee}
			a := allowances{allowanceKey(corp, signer): fee, allowanceKey(sponsor, corp): fee, allowanceKey(signer, signer): fee}
			sp := sponsors{of: map[string]sdk.AccAddress{corp.String(): sponsor}}
			d := ante.NewDeductFeeDecorator(accounts{}, b, a, sp, g, requiredFee(fee))
			ctx := newCtx(t)
			payer := signer
			if tc.granter != nil {
				payer = other
				a[allowanceKey(signer, other)] = fee
				b[other.String()] = fee
			}
			_, err := d.AnteHandle(ctx, feeTx{fee: fee, payer: payer, granter: granter, msgs: tc.msgs}, false, noop)
			if !tc.refused {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, detypes.ErrFeeMsgNotForCorporation)
			for _, addr := range []sdk.AccAddress{signer, corp, sponsor} {
				require.Equal(t, fee.String(), b[addr.String()].String(), addr)
			}
			require.Equal(t, fee, a[allowanceKey(corp, signer)], "no allowance is used")
			require.Equal(t, fee, a[allowanceKey(sponsor, corp)], "no allowance is used")
		})
	}
}

// The rule also binds a draw by simulation.
func TestDeductFeeDecorator_OwnMessagesSimulate(t *testing.T) {
	fee := coins(10, 2)
	b := bank{corp.String(): fee}
	a := allowances{allowanceKey(corp, signer): fee}
	d := ante.NewDeductFeeDecorator(accounts{}, b, a, sponsors{}, groups{}, requiredFee(fee))
	msgs := []sdk.Msg{&detypes.MsgGrantDelegateAuthorization{Corporation: other.String()}}
	_, err := d.AnteHandle(newCtx(t), feeTx{fee: fee, payer: signer, granter: corp, msgs: msgs}, true, noop)
	require.ErrorIs(t, err, detypes.ErrFeeMsgNotForCorporation)
	require.Equal(t, fee, a[allowanceKey(corp, signer)])
}
