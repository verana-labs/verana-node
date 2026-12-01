package ante_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/testutil"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"
	protov2 "google.golang.org/protobuf/proto"

	"github.com/verana-labs/verana-node/x/de/ante"
)

var (
	signer  = sdk.AccAddress("signer______________")
	corp    = sdk.AccAddress("corp_policy_________")
	sponsor = sdk.AccAddress("sponsor_policy______")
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

func (s sponsors) FeeSponsor(_ context.Context, granter sdk.AccAddress) (sdk.AccAddress, error) {
	return s.of[granter.String()], s.err
}

type feeTx struct {
	fee            sdk.Coins
	payer, granter sdk.AccAddress
}

func (feeTx) GetMsgs() []sdk.Msg                                  { return nil }
func (feeTx) GetMsgsV2() ([]protov2.Message, error)               { return nil, nil }
func (feeTx) GetGas() uint64                                      { return 100_000 }
func (tx feeTx) GetFee() sdk.Coins                                { return tx.fee }
func (tx feeTx) FeePayer() []byte                                 { return tx.payer }
func (tx feeTx) FeeGranter() []byte                               { return tx.granter }
func noop(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) { return ctx, nil }

func coins(uvna, uatom int64) sdk.Coins {
	return sdk.NewCoins(sdk.NewInt64Coin("uvna", uvna), sdk.NewInt64Coin("uatom", uatom))
}

func TestDeductFeeDecorator(t *testing.T) {
	fee := coins(10, 2)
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
			key := storetypes.NewKVStoreKey("ante_test")
			ctx := testutil.DefaultContextWithDB(t, key, storetypes.NewTransientStoreKey("transient_ante_test")).Ctx.WithBlockHeight(1)
			before := map[string]sdk.Coins{signer.String(): b[signer.String()], corp.String(): b[corp.String()], sponsor.String(): b[sponsor.String()]}

			d := ante.NewDeductFeeDecorator(accounts{}, b, a, sp, nil)
			_, err := d.AnteHandle(ctx, feeTx{fee: fee, payer: signer, granter: tc.granter}, false, noop)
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
			var payer string
			for _, ev := range ctx.EventManager().Events() {
				if v, ok := ev.GetAttribute(sdk.AttributeKeyFeePayer); ok {
					payer = v.Value
				}
			}
			require.Equal(t, tc.wantPayer.String(), payer)
			if tc.wantPayer.Equals(sponsor) {
				require.True(t, a[allowanceKey(sponsor, corp)].IsZero(), "the sponsor allowance pays")
				require.True(t, a[allowanceKey(corp, signer)].IsZero(), "the corporation allowance is checked too")
			} else if tc.sponsorFee != nil {
				require.Equal(t, tc.sponsorFee, a[allowanceKey(sponsor, corp)], "the sponsor allowance is untouched")
			}
		})
	}
}
