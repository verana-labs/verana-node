package journeys

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// nativeDenomPrice is P, the price of one base unit of native denom in minor units of the main fiat
// currency, from the genesis exchange rate at the ledger precision.
func nativeDenomPrice(ctx context.Context, client cosmosclient.Client) (math.LegacyDec, error) {
	fiat, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return math.LegacyDec{}, err
	}
	r, err := xrtypes.NewQueryClient(client.Context()).GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: fiat, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna"})
	if err != nil {
		return math.LegacyDec{}, err
	}
	return math.LegacyNewDecFromInt(math.NewIntWithDecimal(1, int(r.ExchangeRate.RateScale))).QuoTruncate(math.LegacyNewDecFromInt(math.NewIntFromUint64(r.ExchangeRate.Rate))), nil
}

// repayAmountOf is debt_fiat / P rounded up to a whole base unit.
func repayAmountOf(debtFiat, price math.LegacyDec) math.Int {
	q, r := new(big.Int).QuoRem(debtFiat.BigInt(), price.BigInt(), new(big.Int))
	if r.Sign() != 0 {
		q.Add(q, big.NewInt(1))
	}
	return math.NewIntFromBigInt(q)
}

// slashedFiatOf is fiat_cost × tu_amount / tu rounded down to the ledger precision.
func slashedFiatOf(fiatCost, tuAmount, tu math.LegacyDec) math.LegacyDec {
	n := new(big.Int).Mul(fiatCost.BigInt(), tuAmount.BigInt())
	return math.LegacyNewDecFromBigIntWithPrec(n.Quo(n, tu.BigInt()), math.LegacyPrecision)
}

// distributionPool is the distribution pool account.
func distributionPool() string {
	return sdk.MustBech32ifyAddressBytes(lib.GetAddressPrefix(), authtypes.NewModuleAddress(dstypes.ModuleName))
}

// transferred sums the uvna the transfer events of evs move to recipient, from sender unless it is empty.
func transferred(evs lib.Events, sender, recipient string) math.Int {
	sum := math.ZeroInt()
	for _, e := range evs.Of("transfer") {
		if e["recipient"] != recipient || (sender != "" && e["sender"] != sender) {
			continue
		}
		if coins, err := sdk.ParseCoinsNormalized(e["amount"]); err == nil {
			sum = sum.Add(coins.AmountOf("uvna"))
		}
	}
	return sum
}

// decAttr reads a decimal attribute, nil when absent or malformed.
func decAttr(e lib.Event, key string) math.LegacyDec {
	v, err := math.LegacyNewDecFromStr(e[key])
	if err != nil {
		return math.LegacyDec{}
	}
	return v
}

// intAttr reads an integer attribute, -1 when absent or malformed.
func intAttr(e lib.Event, key string) math.Int {
	v, ok := math.NewIntFromString(e[key])
	if !ok {
		return math.NewInt(-1)
	}
	return v
}

// tdAfterBoundary waits for the next epoch when the current one ends within margin: the boundary declines
// tu_peg_value, which the mint checks read after the transaction.
func tdAfterBoundary(ctx context.Context, client cosmosclient.Client, margin time.Duration) error {
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	now, err := lib.BlockTime(client, ctx)
	if err != nil || gp.EpochEnds.Sub(now) > margin {
		return err
	}
	fmt.Printf("waiting for the end of epoch %d at %s\n", gp.Epoch, gp.EpochEnds)
	return lib.WaitForBlockTime(client, ctx, gp.EpochEnds.Add(2*time.Second))
}

// RunTrustDepositSlashJourney covers the mint of trust units by an issuance, the network slash of a corporation's
// trust deposit by the council, its repayment, and the network exclusion.
func RunTrustDepositSlashJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureRegistrationDeposit(client, ctx); err != nil {
		return err
	}
	tdQ := tdtypes.NewQueryClient(client.Context())
	deposit := func(id uint64) tdtypes.TrustDeposit {
		r, err := tdQ.GetTrustDeposit(ctx, &tdtypes.QueryGetTrustDepositRequest{CorporationId: id})
		if err != nil {
			return tdtypes.TrustDeposit{}
		}
		return r.TrustDeposit
	}
	pool := distributionPool()
	// An issuance mints trust units to the issuer corporation.
	eco, err := lib.NewEcosystem(client, ctx, "td_e", nil, &actypes.MsgCreateRootAccreditation{IssuanceFees: 20_000_000})
	if err != nil {
		return err
	}
	x, err := lib.NewParticipant(client, ctx, "td_x", eco.ID, detypes.MsgType_MSG_TYPE_REPAY_SLASH)
	if err != nil {
		return err
	}
	params, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	fee := math.NewInt(20_000_000)
	debit := fee.Add(math.LegacyNewDecFromInt(fee).Mul(params.TrustDepositRate).TruncateInt())
	vsID, acct, acctAddr, err := x.NewVSAccount(client, ctx, "td_vs", lib.Uvna(debit), detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE)
	if err != nil {
		return err
	}
	if err := tdAfterBoundary(ctx, client, 30*time.Second); err != nil {
		return err
	}
	price, err := nativeDenomPrice(ctx, client)
	if err != nil {
		return err
	}
	evs, err := lib.Send(client, ctx, acct, &actypes.MsgRecordCredentialIssuance{Corporation: x.Policy, Signer: acctAddr, ExchangeId: lib.ExchangeID(),
		SchemaId: eco.SchemaID, IssuerVsId: vsID, CredentialDigest: lib.Digest(lib.Unique("td"))})
	if err != nil {
		return err
	}
	peg, err := tdQ.GetTrustDeposit(ctx, &tdtypes.QueryGetTrustDepositRequest{CorporationId: x.ID})
	if err != nil {
		return err
	}
	// [MOD-TD-MSG-1] each mint credits amount × P / tu_peg_value and routes amount to the pool.
	mints := evs.Of(tdtypes.EventTypeMintTrustUnits)
	mintedTu, mintedFiat, minted := math.LegacyZeroDec(), math.LegacyZeroDec(), math.ZeroInt()
	exact := len(mints) > 0
	// the trust units minted to each participation of x
	ofParticipation := map[tdtypes.QueryGetParticipationTrustDepositRequest][2]math.LegacyDec{}
	var participation tdtypes.QueryGetParticipationTrustDepositRequest
	for _, m := range mints {
		amount, fiat, tu, mintPeg := intAttr(m, tdtypes.AttributeKeyAmount), decAttr(m, tdtypes.AttributeKeyMintedFiat), decAttr(m, tdtypes.AttributeKeyMintedTu), decAttr(m, tdtypes.AttributeKeyTuPegValue)
		ok := amount.IsPositive() && !fiat.IsNil() && !tu.IsNil() && !mintPeg.IsNil() && fiat.Equal(price.MulInt(amount)) && tu.Equal(fiat.QuoTruncate(mintPeg)) && mintPeg.Equal(peg.TuPegValue)
		exact = exact && ok
		minted = minted.Add(amount.Abs())
		if m.Uint("corporation_id") == x.ID && ok {
			mintedTu, mintedFiat = mintedTu.Add(tu), mintedFiat.Add(fiat)
			participation = tdtypes.QueryGetParticipationTrustDepositRequest{VsId: m.Uint("vs_id"), SchemaId: m.Uint("schema_id"), Role: tdtypes.AccreditationRole(tdtypes.AccreditationRole_value[m["role"]])}
			sum := ofParticipation[participation]
			if sum[0].IsNil() {
				sum = [2]math.LegacyDec{math.LegacyZeroDec(), math.LegacyZeroDec()}
			}
			ofParticipation[participation] = [2]math.LegacyDec{sum[0].Add(tu), sum[1].Add(fiat)}
		}
	}
	c.Check("each mint is amount × P / tu_peg_value at the ledger precision", exact, mints)
	c.Check("the minted amounts reach the distribution pool", transferred(evs, "", pool).GTE(minted), transferred(evs, "", pool), " minted ", minted)
	td0 := deposit(x.ID)
	c.Check("issuer corporation holds trust units", td0.Tu.IsPositive() && td0.FiatCost.IsPositive(), td0)
	c.Check("its trust deposit holds exactly what was minted to it", td0.Tu.Equal(mintedTu) && td0.FiatCost.Equal(mintedFiat), td0, " minted ", mintedTu, " ", mintedFiat)
	for key, sum := range ofParticipation {
		d, err := tdQ.GetParticipationTrustDeposit(ctx, &key)
		c.Check("participation "+key.Role.String()+" of the mint holds its trust units", err == nil && d.ParticipationTrustDeposit.Tu.Equal(sum[0]) &&
			d.ParticipationTrustDeposit.FiatCost.Equal(sum[1]) && d.TuPegValue.Equal(peg.TuPegValue), err, d)
	}
	register := func() error {
		_, err := x.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
		return err
	}
	council := lib.CouncilAuthority()
	half := math.LegacyMustNewDecFromStr("0.5")

	_, err = x.Propose(client, ctx, &tdtypes.MsgSlashTrustDeposit{Signer: x.Policy, CorporationId: x.ID, Percent: half})
	c.Check("slash refused to a corporation", lib.ErrHas(err, "invalid signer"), err)
	res, err := lib.NetCouncil(client, ctx, "slash", &tdtypes.MsgSlashTrustDeposit{Signer: council, CorporationId: x.ID, Percent: half})
	if err != nil {
		return err
	}
	if !res.OK() {
		return c.Err()
	}
	slashed := td0.Tu.MulTruncate(half)
	slashedFiat := slashedFiatOf(td0.FiatCost, slashed, td0.Tu)
	td1 := deposit(x.ID)
	c.Check("council slashes half the trust units", td1.Tu.Equal(td0.Tu.Sub(slashed)) && td1.UnrepaidSlash.Equal(slashed) &&
		td1.UnrepaidFiat.IsPositive() && td1.SlashCount == 1 && !td1.Excluded, td1)
	c.Check("the debt is the mint-time cost basis of the slashed units", td1.UnrepaidFiat.Equal(slashedFiat) && td1.FiatCost.Equal(td0.FiatCost.Sub(slashedFiat)), td1)
	ev := res.Events.First(tdtypes.EventTypeSlashTrustDeposit)
	c.Check("slash event carries corporation_id, tu_amount, fiat_amount, exclude and now", ev.Uint("corporation_id") == x.ID &&
		ev[tdtypes.AttributeKeyTuAmount] == slashed.String() && ev[tdtypes.AttributeKeyFiatAmount] == slashedFiat.String() &&
		ev[tdtypes.AttributeKeyExclude] == "false" && ev["now"] != "", ev)
	c.Check("participation trust deposits untouched by a network slash", func() bool {
		d, err := tdQ.GetParticipationTrustDeposit(ctx, &participation)
		return err == nil && d.ParticipationTrustDeposit.Tu.Equal(ofParticipation[participation][0]) && d.ParticipationTrustDeposit.UnrepaidSlash.IsZero()
	}())
	c.Check("corporation with a network debt refused a service registration", lib.ErrHas(register(), "unrepaid slash"))

	if price, err = nativeDenomPrice(ctx, client); err != nil {
		return err
	}
	expected := repayAmountOf(td1.UnrepaidFiat, price)
	before := c.Balance(client, ctx, x.Policy)
	evs, err = x.Send(client, ctx, &tdtypes.MsgRepaySlash{Corporation: x.Policy, Signer: x.DelegateAddr})
	repay := evs.First(tdtypes.EventTypeRepaySlash)
	c.Check("delegate repays debt_fiat / P rounded up", err == nil && repay[tdtypes.AttributeKeyRepayAmount] == expected.String() &&
		repay[tdtypes.AttributeKeyFundingAccount] == x.Policy, err, repay, " expected ", expected)
	c.Check("repay event carries debt_tu and debt_fiat", repay[tdtypes.AttributeKeyDebtTu] == td1.UnrepaidSlash.String() &&
		repay[tdtypes.AttributeKeyDebtFiat] == td1.UnrepaidFiat.String() && repay.Uint("corporation_id") == x.ID, repay)
	c.Check("corporation paid the repayment", before.Sub(c.Balance(client, ctx, x.Policy)).Equal(expected), before.Sub(c.Balance(client, ctx, x.Policy)))
	c.Check("the repayment is transferred from the corporation to the distribution pool", transferred(evs, x.Policy, pool).Equal(expected), transferred(evs, x.Policy, pool))
	td2 := deposit(x.ID)
	c.Check("debt cleared, trust units and cost basis restored by the debt", td2.UnrepaidSlash.IsZero() && td2.UnrepaidFiat.IsZero() &&
		td2.Tu.Equal(td1.Tu.Add(td1.UnrepaidSlash)) && td2.FiatCost.Equal(td1.FiatCost.Add(td1.UnrepaidFiat)) && td2.SlashCount == 1, td2)
	_, err = x.Send(client, ctx, &tdtypes.MsgRepaySlash{Corporation: x.Policy, Signer: x.DelegateAddr})
	c.Check("nothing left to repay", lib.ErrHas(err, "no network debt"), err)
	c.Check("registration allowed again", register() == nil)

	// A slash with exclusion bars the corporation until the council lifts it.
	if err := lib.CouncilAct(client, ctx, "slash and exclude", &tdtypes.MsgSlashTrustDeposit{Signer: council, CorporationId: x.ID, Percent: math.LegacyMustNewDecFromStr("0.1"), Exclude: true}); err != nil {
		return err
	}
	td3 := deposit(x.ID)
	c.Check("slash with exclusion", td3.Excluded && td3.SlashCount == 2 && td3.UnrepaidSlash.IsPositive(), td3)
	_, err = x.Send(client, ctx, &tdtypes.MsgRepaySlash{Corporation: x.Policy, Signer: x.DelegateAddr})
	c.Check("repay while excluded", err == nil && deposit(x.ID).UnrepaidSlash.IsZero(), err)
	c.Check("repayment keeps the exclusion and the slash count", deposit(x.ID).Excluded && deposit(x.ID).SlashCount == 2, deposit(x.ID))
	c.Check("excluded corporation still refused", lib.ErrHas(register(), "is excluded"))
	res, err = lib.NetCouncil(client, ctx, "lift exclusion", &tdtypes.MsgSetCorporationExclusion{Signer: council, CorporationId: x.ID, Excluded: false})
	if err != nil {
		return err
	}
	ev = res.Events.First(tdtypes.EventTypeSetCorporationExclusion)
	c.Check("exclusion lifted", res.OK() && !deposit(x.ID).Excluded, res.Logs, deposit(x.ID))
	c.Check("exclusion event carries corporation_id, excluded and now", ev.Uint("corporation_id") == x.ID && ev[tdtypes.AttributeKeyExcluded] == "false" && ev["now"] != "", ev)
	c.Check("lifted corporation registers again", register() == nil)
	_, err = x.Propose(client, ctx, &tdtypes.MsgSetCorporationExclusion{Signer: x.Policy, CorporationId: x.ID, Excluded: true})
	c.Check("exclusion refused to a corporation", lib.ErrHas(err, "invalid signer"), err)
	return c.Err()
}
