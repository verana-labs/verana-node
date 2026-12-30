package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
)

// RateFake prices a creation fee at Rate native units per minor fiat unit; a
// fee of 0 costs 0 and reads no rate, any other fails with Err when it is set.
type RateFake struct {
	Rate int64
	Err  error
	// Priced lists the fees of every call, in minor fiat units.
	Priced []uint64
}

func NewRateFake() *RateFake { return &RateFake{Rate: 1} }

func (f *RateFake) CreationFee(_ context.Context, fiat uint64) (math.Int, error) {
	f.Priced = append(f.Priced, fiat)
	if fiat == 0 {
		return math.ZeroInt(), nil
	}
	if f.Err != nil {
		return math.Int{}, f.Err
	}
	return math.NewIntFromUint64(fiat).MulRaw(f.Rate), nil
}

// BankSend is a transfer to a module account.
type BankSend struct {
	From   sdk.AccAddress
	Module string
	Amount sdk.Coins
}

// BankFake holds the spendable balances of accounts; an account without one
// can spend Unlimited or nothing. It records the transfers to module accounts.
type BankFake struct {
	Balances  map[string]math.Int
	Unlimited bool
	SendErr   error
	Sends     []BankSend
}

func NewBankFake() *BankFake { return &BankFake{Balances: map[string]math.Int{}} }

// Fund sets what addr can spend.
func (b *BankFake) Fund(addr sdk.AccAddress, amount int64) {
	b.Balances[addr.String()] = math.NewInt(amount)
}

func (b *BankFake) SpendableCoin(_ context.Context, addr sdk.AccAddress, denom string) sdk.Coin {
	if bal, ok := b.Balances[addr.String()]; ok {
		return sdk.NewCoin(denom, bal)
	}
	if b.Unlimited {
		return sdk.NewCoin(denom, math.NewInt(1_000_000_000_000))
	}
	return sdk.NewCoin(denom, math.ZeroInt())
}

func (b *BankFake) SendCoinsFromAccountToModule(ctx context.Context, from sdk.AccAddress, module string, amt sdk.Coins) error {
	if b.SendErr != nil {
		return b.SendErr
	}
	for _, c := range amt {
		if spendable := b.SpendableCoin(ctx, from, c.Denom); spendable.Amount.LT(c.Amount) {
			return errorsmod.Wrapf(sdkerrors.ErrInsufficientFunds, "%s can spend %s, not %s", from, spendable, c)
		}
		if bal, ok := b.Balances[from.String()]; ok {
			b.Balances[from.String()] = bal.Sub(c.Amount)
		}
	}
	b.Sends = append(b.Sends, BankSend{From: from, Module: module, Amount: amt})
	return nil
}

// Sent is the total sent to module.
func (b *BankFake) Sent(module string) sdk.Coins {
	total := sdk.NewCoins()
	for _, s := range b.Sends {
		if s.Module == module {
			total = total.Add(s.Amount...)
		}
	}
	return total
}
