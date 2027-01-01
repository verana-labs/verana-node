package lib

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// ExPool is the distribution pool account: it receives every deposit-bound amount and every network fee.
func ExPool() string {
	return sdk.MustBech32ifyAddressBytes(addressPrefix, authtypes.NewModuleAddress(dstypes.ModuleName))
}

// ExPrice is P(now), the main fiat minor units one native base unit is worth: 10^rate_scale / rate of the
// genesis exchange rate, at ledger precision.
func ExPrice(client cosmosclient.Client, ctx context.Context) (math.LegacyDec, error) {
	fiat, err := MainFiatCurrency(client, ctx)
	if err != nil {
		return math.LegacyDec{}, err
	}
	r, err := xrtypes.NewQueryClient(client.Context()).GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: fiat, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: tdtypes.BondDenom,
	})
	if err != nil {
		return math.LegacyDec{}, fmt.Errorf("genesis exchange rate: %w", err)
	}
	scale := math.LegacyNewDecFromInt(math.NewIntWithDecimal(1, int(r.ExchangeRate.RateScale)))
	return scale.QuoTruncate(math.LegacyNewDecFromInt(math.NewIntFromUint64(r.ExchangeRate.Rate))), nil
}

// ExMinted is the minted_fiat and minted_tu of a deposit-bound amount ([MOD-TD-MSG-1-3]).
func ExMinted(amount math.Int, price, peg math.LegacyDec) (fiat, tu math.LegacyDec) {
	fiat = price.MulInt(amount)
	return fiat, fiat.QuoTruncate(peg)
}

// ExFloor is v × r rounded down to an integer.
func ExFloor(v math.Int, r math.LegacyDec) math.Int {
	return math.LegacyNewDecFromInt(v).Mul(r).TruncateInt()
}

// ExDec parses a decimal attribute, zero when absent.
func ExDec(s string) math.LegacyDec {
	d, err := math.LegacyNewDecFromStr(s)
	if err != nil {
		return math.LegacyZeroDec()
	}
	return d
}

// ExInt parses an integer attribute, zero when absent.
func ExInt(s string) math.Int {
	v, ok := math.NewIntFromString(s)
	if !ok {
		return math.ZeroInt()
	}
	return v
}

// ExMint is a mint_trust_units event.
type ExMint struct {
	CorporationID uint64
	Part          tdtypes.Participation
	Amount        math.Int
	Tu, Fiat, Peg math.LegacyDec
}

// ExMints returns the mint_trust_units events of evs.
func ExMints(evs Events) []ExMint {
	var out []ExMint
	for _, e := range evs.Of(tdtypes.EventTypeMintTrustUnits) {
		out = append(out, ExMint{
			CorporationID: e.Uint("corporation_id"),
			Part:          tdtypes.Participation{VsId: e.Uint("vs_id"), SchemaId: e.Uint("schema_id"), Role: tdtypes.AccreditationRole(tdtypes.AccreditationRole_value[e["role"]])},
			Amount:        ExInt(e[tdtypes.AttributeKeyAmount]),
			Tu:            ExDec(e[tdtypes.AttributeKeyMintedTu]),
			Fiat:          ExDec(e[tdtypes.AttributeKeyMintedFiat]),
			Peg:           ExDec(e[tdtypes.AttributeKeyTuPegValue]),
		})
	}
	return out
}

// ExTransferred sums the denom moved by the messages of evs from sender to recipient; the fee deduction is left out.
func ExTransferred(evs Events, sender, recipient, denom string) math.Int {
	sum := math.ZeroInt()
	for _, e := range evs.Of(banktypes.EventTypeTransfer) {
		if _, inMsg := e["msg_index"]; !inMsg || e["sender"] != sender || e["recipient"] != recipient {
			continue
		}
		coins, err := sdk.ParseCoinsNormalized(e["amount"])
		if err == nil {
			sum = sum.Add(coins.AmountOf(denom))
		}
	}
	return sum
}

// ExFee is the network fee the transaction of evs paid.
func ExFee(evs Events) math.Int {
	for _, e := range evs.Of("tx") {
		if fee, ok := e["fee"]; ok {
			coins, err := sdk.ParseCoinsNormalized(fee)
			if err == nil {
				return coins.AmountOf(tdtypes.BondDenom)
			}
		}
	}
	return math.ZeroInt()
}

// ExParticipation returns deposit(p) and the tu_peg_value of the query, a nil deposit when it does not exist.
func ExParticipation(client cosmosclient.Client, ctx context.Context, p tdtypes.Participation) (*tdtypes.ParticipationTrustDeposit, math.LegacyDec, error) {
	r, err := tdtypes.NewQueryClient(client.Context()).GetParticipationTrustDeposit(ctx, &tdtypes.QueryGetParticipationTrustDepositRequest{VsId: p.VsId, SchemaId: p.SchemaId, Role: p.Role})
	if status.Code(err) == codes.NotFound {
		return nil, math.LegacyZeroDec(), nil
	}
	if err != nil {
		return nil, math.LegacyZeroDec(), err
	}
	return &r.ParticipationTrustDeposit, r.TuPegValue, nil
}

// ExTrustDeposit returns the trust deposit of corporation id, nil when it has none.
func ExTrustDeposit(client cosmosclient.Client, ctx context.Context, id uint64) (*tdtypes.TrustDeposit, error) {
	r, err := tdtypes.NewQueryClient(client.Context()).GetTrustDeposit(ctx, &tdtypes.QueryGetTrustDepositRequest{CorporationId: id})
	if status.Code(err) == codes.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r.TrustDeposit, nil
}

// ExEcosystemBar returns EcosystemBar[(eco, corp)], nil when the corporation is not barred in the ecosystem.
func ExEcosystemBar(client cosmosclient.Client, ctx context.Context, eco, corp uint64) (*tdtypes.EcosystemBar, error) {
	r, err := tdtypes.NewQueryClient(client.Context()).GetEcosystemBar(ctx, &tdtypes.QueryGetEcosystemBarRequest{EcosystemId: eco, CorporationId: corp})
	if status.Code(err) == codes.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r.EcosystemBar, nil
}

// ExBarLists reports whether bar lists exactly parts, in any order.
func ExBarLists(bar *tdtypes.EcosystemBar, parts ...tdtypes.Participation) bool {
	if len(parts) == 0 {
		return bar == nil
	}
	if bar == nil || len(bar.Participations) != len(parts) {
		return false
	}
	for _, p := range parts {
		found := false
		for _, q := range bar.Participations {
			found = found || q == p
		}
		if !found {
			return false
		}
	}
	return true
}

// ExBalances holds the balances of accounts.
type ExBalances map[string]sdk.Coins

// ExSnapshot returns the balances of addrs.
func ExSnapshot(client cosmosclient.Client, ctx context.Context, addrs ...string) (ExBalances, error) {
	out := ExBalances{}
	q := banktypes.NewQueryClient(client.Context())
	for _, a := range addrs {
		if a == "" {
			continue
		}
		r, err := q.AllBalances(ctx, &banktypes.QueryAllBalancesRequest{Address: a})
		if err != nil {
			return nil, fmt.Errorf("balances of %s: %w", a, err)
		}
		out[a] = r.Balances
	}
	return out, nil
}

// ExDelta is the signed change of the denom balance of addr from before to after.
func ExDelta(before, after ExBalances, addr, denom string) math.Int {
	return after[addr].AmountOf(denom).Sub(before[addr].AmountOf(denom))
}

// ExLedgers returns the deposits of parts that exist.
func ExLedgers(client cosmosclient.Client, ctx context.Context, parts ...tdtypes.Participation) (map[tdtypes.Participation]tdtypes.ParticipationTrustDeposit, error) {
	out := map[tdtypes.Participation]tdtypes.ParticipationTrustDeposit{}
	for _, p := range parts {
		d, _, err := ExParticipation(client, ctx, p)
		if err != nil {
			return nil, err
		}
		if d != nil {
			out[p] = *d
		}
	}
	return out, nil
}

// ExPricing is the pricing asset of a schema.
type ExPricing struct {
	Type  cstypes.PricingAssetType
	Asset string
}

// ExNative is pricing in the native denom.
var ExNative = ExPricing{Type: cstypes.PricingAssetType_COIN, Asset: tdtypes.BondDenom}

// ExBeneficiary is an entry an exchange pays: its fee attribute (issuance_fees or verification_fees), its
// participation and the account it is credited to.
type ExBeneficiary struct {
	ID      uint64
	Fee     uint64
	Part    tdtypes.Participation
	Account string
}

// ExShare is what one beneficiary receives ([MOD-AC-MSG-17-4] step 1).
type ExShare struct {
	ExBeneficiary
	Priced    math.Int  // the fee after the discount, in the pricing asset
	Native    math.Int  // its value in native denom
	Deposit   math.Int  // payee_trust_deposit, equal to payer_trust_deposit
	ToAccount sdk.Coins // payee_fees_to_account
	Reward    math.Int  // vua_reward_portion
}

// ExSettlement is what [MOD-AC-MSG-17] moves for one exchange.
type ExSettlement struct {
	Shares        []ExShare
	PayerDeposit  math.Int
	Reward        math.Int // the VUA reward paid
	RewardDeposit math.Int
	Totals        sdk.Coins // debited from the payer's funding account
}

// ExSettle computes the settlement of an exchange priced in pricing, with the payer's discount, trust_deposit_rate
// rate and the vua_rate of a VUA issuer entry that is paid (nil for none or a barred one).
func ExSettle(client cosmosclient.Client, ctx context.Context, pricing ExPricing, discount, rate math.LegacyDec, vuaRate *math.LegacyDec, bens ...ExBeneficiary) (*ExSettlement, error) {
	s := &ExSettlement{PayerDeposit: math.ZeroInt(), Reward: math.ZeroInt(), RewardDeposit: math.ZeroInt(), Totals: sdk.NewCoins()}
	native := pricing == ExNative
	for _, b := range bens {
		if b.Fee == 0 {
			continue
		}
		sh := ExShare{ExBeneficiary: b, Priced: ExFloor(math.NewIntFromUint64(b.Fee), math.LegacyOneDec().Sub(discount)), Reward: math.ZeroInt(), ToAccount: sdk.NewCoins()}
		sh.Native = sh.Priced
		if !native && sh.Priced.IsPositive() {
			v, err := NativePrice(client, ctx, pricing.Type, pricing.Asset, sh.Priced)
			if err != nil {
				return nil, err
			}
			sh.Native = v
		}
		sh.Deposit = ExFloor(sh.Native, rate)
		switch {
		case native:
			sh.ToAccount = Uvna(sh.Native.Sub(sh.Deposit))
		case pricing.Type == cstypes.PricingAssetType_COIN:
			sh.ToAccount = sdk.NewCoins(sdk.NewCoin(pricing.Asset, sh.Priced.Sub(ExFloor(sh.Priced, rate))))
		}
		if vuaRate != nil {
			sh.Reward = ExFloor(sh.Native, *vuaRate)
		}
		s.PayerDeposit = s.PayerDeposit.Add(sh.Deposit)
		s.Reward = s.Reward.Add(sh.Reward)
		s.Totals = s.Totals.Add(sh.ToAccount...).Add(Uvna(sh.Deposit.MulRaw(2))...)
		s.Shares = append(s.Shares, sh)
	}
	if s.Reward.IsPositive() {
		s.RewardDeposit = ExFloor(s.Reward, rate)
		s.Totals = s.Totals.Add(Uvna(s.Reward)...)
	}
	return s, nil
}

// String is the settlement in one line, for the journey log.
func (s *ExSettlement) String() string {
	parts := make([]string, 0, len(s.Shares)+2)
	for _, sh := range s.Shares {
		parts = append(parts, fmt.Sprintf("#%d fee %s → %s + deposit %s", sh.ID, sh.Priced, sh.ToAccount, sh.Deposit))
	}
	if s.Reward.IsPositive() {
		parts = append(parts, fmt.Sprintf("vua %s (deposit %s)", s.Reward, s.RewardDeposit))
	}
	return fmt.Sprintf("totals %s, payer deposit %s: %s", s.Totals, s.PayerDeposit, strings.Join(parts, "; "))
}

// ExSettled checks what the exchange of evs moved against s: every account's change between before and after
// (the funder debited the totals, each beneficiary credited its share, the VUA issuer vua its reward net of its
// deposit), the deposit-bound amounts sent to the pool, and one mint per deposit at the price of a trust unit.
// It returns the mints of the exchange.
func (c *Checks) ExSettled(name string, s *ExSettlement, evs Events, funder string, payer tdtypes.Participation, vua *ExBeneficiary, price math.LegacyDec, before, after ExBalances) []ExMint {
	want := map[string]sdk.Coins{}
	debit := map[string]sdk.Coins{funder: s.Totals}
	for _, sh := range s.Shares {
		want[sh.Account] = want[sh.Account].Add(sh.ToAccount...)
	}
	if vua != nil && s.Reward.IsPositive() {
		want[vua.Account] = want[vua.Account].Add(Uvna(s.Reward.Sub(s.RewardDeposit))...)
	}
	accounts := map[string]bool{funder: true}
	for a := range want {
		accounts[a] = true
	}
	if vua != nil {
		accounts[vua.Account] = true
	}
	denoms := map[string]bool{tdtypes.BondDenom: true}
	for _, co := range s.Totals {
		denoms[co.Denom] = true
	}
	ok, detail := true, []string{}
	for a := range accounts {
		for d := range denoms {
			exp := want[a].AmountOf(d).Sub(debit[a].AmountOf(d))
			if got := ExDelta(before, after, a, d); !got.Equal(exp) {
				ok = false
				detail = append(detail, fmt.Sprintf("%s %s: %s, expected %s", a, d, got, exp))
			}
		}
	}
	c.Check(name+": every account moved by the exact settlement", ok, strings.Join(detail, "; "))

	wantPool := s.PayerDeposit.MulRaw(2).Add(s.RewardDeposit)
	gotPool := ExTransferred(evs, funder, ExPool(), tdtypes.BondDenom)
	c.Check(name+": the deposit-bound amounts go to the distribution pool", gotPool.Equal(wantPool), gotPool, " expected ", wantPool)

	mints := ExMints(evs)
	wantMint := map[tdtypes.Participation]math.Int{}
	add := func(p tdtypes.Participation, v math.Int) {
		if !v.IsPositive() {
			return
		}
		if cur, ok := wantMint[p]; ok {
			wantMint[p] = cur.Add(v)
			return
		}
		wantMint[p] = v
	}
	for _, sh := range s.Shares {
		add(sh.Part, sh.Deposit)
	}
	add(payer, s.PayerDeposit)
	if vua != nil {
		add(vua.Part, s.RewardDeposit)
	}
	gotMint := map[tdtypes.Participation]math.Int{}
	exact := true
	for _, m := range mints {
		if cur, ok := gotMint[m.Part]; ok {
			gotMint[m.Part] = cur.Add(m.Amount)
		} else {
			gotMint[m.Part] = m.Amount
		}
		fiat, tu := ExMinted(m.Amount, price, m.Peg)
		exact = exact && m.Peg.IsPositive() && m.Fiat.Equal(fiat) && m.Tu.Equal(tu)
	}
	same := len(gotMint) == len(wantMint)
	for p, v := range wantMint {
		same = same && gotMint[p].Equal(v)
	}
	c.Check(name+": each deposit minted to its participation", same, exMintString(gotMint), " expected ", exMintString(wantMint))
	c.Check(name+": minted_fiat = amount × P and minted_tu = minted_fiat / tu_peg_value", (len(mints) > 0) == wantPool.IsPositive() && exact, mints)
	return mints
}

func exMintString(m map[tdtypes.Participation]math.Int) string {
	out := make([]string, 0, len(m))
	for p, v := range m {
		out = append(out, fmt.Sprintf("%s=%s", p.String(), v))
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

// ExLedgerMoved checks that each participation of mints gained the trust units and cost basis minted to it.
func (c *Checks) ExLedgerMoved(name string, mints []ExMint, before, after map[tdtypes.Participation]tdtypes.ParticipationTrustDeposit) {
	tu, fiat := map[tdtypes.Participation]math.LegacyDec{}, map[tdtypes.Participation]math.LegacyDec{}
	for _, m := range mints {
		if _, ok := tu[m.Part]; !ok {
			tu[m.Part], fiat[m.Part] = math.LegacyZeroDec(), math.LegacyZeroDec()
		}
		tu[m.Part], fiat[m.Part] = tu[m.Part].Add(m.Tu), fiat[m.Part].Add(m.Fiat)
	}
	ok, detail := true, []string{}
	for p := range tu {
		b, a := before[p], after[p]
		if b.Tu.IsNil() {
			b.Tu, b.FiatCost = math.LegacyZeroDec(), math.LegacyZeroDec()
		}
		if a.Tu.IsNil() || !a.Tu.Sub(b.Tu).Equal(tu[p]) || !a.FiatCost.Sub(b.FiatCost).Equal(fiat[p]) {
			ok = false
			detail = append(detail, fmt.Sprintf("%s: tu %s→%s fiat %s→%s, minted %s/%s", p.String(), b.Tu, a.Tu, b.FiatCost, a.FiatCost, tu[p], fiat[p]))
		}
	}
	c.Check(name+": each participation ledger gained what was minted to it", ok, strings.Join(detail, "; "))
}

// ExIDs returns the ids of accreditations in order.
func ExIDs(accs []actypes.Accreditation) []uint64 {
	out := make([]uint64, len(accs))
	for i, a := range accs {
		out[i] = a.Id
	}
	return out
}

// ExBeneficiaries runs Find Beneficiaries and returns the ids it lists, or the error.
func ExBeneficiaries(client cosmosclient.Client, ctx context.Context, req *actypes.QueryFindBeneficiariesRequest) ([]uint64, error) {
	r, err := actypes.NewQueryClient(client.Context()).FindBeneficiaries(ctx, req)
	if err != nil {
		return nil, err
	}
	return ExIDs(r.Accreditations), nil
}

// ExSameIDs reports whether got lists exactly want, in any order.
func ExSameIDs(got []uint64, want ...uint64) bool {
	if len(got) != len(want) {
		return false
	}
	a, b := append([]uint64(nil), got...), append([]uint64(nil), want...)
	sort.Slice(a, func(i, j int) bool { return a[i] < a[j] })
	sort.Slice(b, func(i, j int) bool { return b[i] < b[j] })
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ExOnboard has applicant start onboarding as role under validator entry validatorID for its service entry vsID,
// declaring vuaRate when not nil, and the validator's delegate validate it with the terms of v (fees, discounts,
// window). It returns the entry id.
func ExOnboard(client cosmosclient.Client, ctx context.Context, applicant, validator *Corporation, role tdtypes.AccreditationRole, validatorID, vsID uint64, vuaRate *math.LegacyDec, v *actypes.MsgValidateOnboarding) (uint64, error) {
	id, err := ExStartOnboarding(client, ctx, applicant, role, validatorID, vsID, vuaRate)
	if err != nil {
		return 0, err
	}
	msg := actypes.MsgValidateOnboarding{Corporation: validator.Policy, Signer: validator.DelegateAddr, Id: id,
		IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()}
	if v != nil {
		msg.EffectiveUntil, msg.ValidationFees, msg.IssuanceFees, msg.VerificationFees = v.EffectiveUntil, v.ValidationFees, v.IssuanceFees, v.VerificationFees
		if !v.IssuanceFeeDiscount.IsNil() {
			msg.IssuanceFeeDiscount = v.IssuanceFeeDiscount
		}
		if !v.VerificationFeeDiscount.IsNil() {
			msg.VerificationFeeDiscount = v.VerificationFeeDiscount
		}
	}
	if _, err := validator.Send(client, ctx, &msg); err != nil {
		return id, fmt.Errorf("validate onboarding %d: %w", id, err)
	}
	return id, nil
}

// ExStartOnboarding has applicant start onboarding as role under validator entry validatorID for its service entry
// vsID; it returns the pending entry.
func ExStartOnboarding(client cosmosclient.Client, ctx context.Context, applicant *Corporation, role tdtypes.AccreditationRole, validatorID, vsID uint64, vuaRate *math.LegacyDec) (uint64, error) {
	evs, err := applicant.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: applicant.Policy, Signer: applicant.DelegateAddr, Role: role,
		ValidatorAccreditationId: validatorID, VsId: vsID, VuaRewardRate: vuaRate})
	if err != nil {
		return 0, fmt.Errorf("start onboarding: %w", err)
	}
	return evs.First(actypes.EventTypeStartOnboarding).ID("accreditation_id")
}

// ExAccreditation returns entry id, nil when it does not exist.
func ExAccreditation(client cosmosclient.Client, ctx context.Context, id uint64) (*actypes.Accreditation, error) {
	r, err := actypes.NewQueryClient(client.Context()).GetAccreditation(ctx, &actypes.QueryGetAccreditationRequest{Id: id})
	if status.Code(err) == codes.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r.Accreditation, nil
}

// ExBudget returns the remaining operation budget of service entry vsID, nil when it has none.
func ExBudget(client cosmosclient.Client, ctx context.Context, vsID uint64) (sdk.Coins, error) {
	r, err := vstypes.NewQueryClient(client.Context()).GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: vsID})
	if err != nil {
		return nil, err
	}
	if r.Budget == nil {
		return nil, nil
	}
	return sdk.NewCoins(r.Budget.RemainingSpend...), nil
}

// ExRecorder records exchanges and checks their settlement.
type ExRecorder struct {
	C      *Checks
	Client cosmosclient.Client
	Ctx    context.Context
	Price  math.LegacyDec
}

// Record has acct send msg, an exchange whose funding account is funder and whose service entry payerVS pays as
// participation payer, and checks it against s: balances, pool, mints, ledgers and the budget of payerVS. vua is
// the VUA issuer entry paid, if any. A refusal fails the journey.
func (r *ExRecorder) Record(name string, acct cosmosaccount.Account, msg sdk.Msg, s *ExSettlement, funder string, payerVS uint64, payer tdtypes.Participation, vua *ExBeneficiary) Events {
	accounts, parts := []string{funder}, []tdtypes.Participation{payer}
	for _, sh := range s.Shares {
		accounts, parts = append(accounts, sh.Account), append(parts, sh.Part)
	}
	if vua != nil {
		accounts, parts = append(accounts, vua.Account), append(parts, vua.Part)
	}
	before, err1 := ExSnapshot(r.Client, r.Ctx, accounts...)
	ledgers, err2 := ExLedgers(r.Client, r.Ctx, parts...)
	budget, err3 := ExBudget(r.Client, r.Ctx, payerVS)
	if !r.C.Check(name+": read the state before", err1 == nil && err2 == nil && err3 == nil, err1, err2, err3) {
		return nil
	}
	fmt.Printf("    %s: %s\n", name, s)
	evs, err := Send(r.Client, r.Ctx, acct, msg)
	if !r.C.Check(name, err == nil, err) {
		return evs
	}
	after, err1 := ExSnapshot(r.Client, r.Ctx, accounts...)
	ledgersAfter, err2 := ExLedgers(r.Client, r.Ctx, parts...)
	budgetAfter, err3 := ExBudget(r.Client, r.Ctx, payerVS)
	if !r.C.Check(name+": read the state after", err1 == nil && err2 == nil && err3 == nil, err1, err2, err3) {
		return evs
	}
	mints := r.C.ExSettled(name, s, evs, funder, payer, vua, r.Price, before, after)
	r.C.ExLedgerMoved(name, mints, ledgers, ledgersAfter)
	if budget != nil {
		used, neg := budget.SafeSub(budgetAfter...)
		r.C.Check(name+": the VS account budget is consumed by the totals", !neg && used.Equal(s.Totals), used, " expected ", s.Totals)
	}
	return evs
}
