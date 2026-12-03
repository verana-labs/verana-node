package journeys

import (
	"context"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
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

// RunTrustDepositSlashJourney covers the network slash of a corporation's trust deposit by the
// council, its repayment, and the network exclusion.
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
	if _, err := lib.Send(client, ctx, acct, &actypes.MsgRecordCredentialIssuance{Corporation: x.Policy, Signer: acctAddr, ExchangeId: lib.ExchangeID(),
		SchemaId: eco.SchemaID, IssuerVsId: vsID, CredentialDigest: lib.Digest(lib.Unique("td"))}); err != nil {
		return err
	}
	register := func() error {
		_, err := x.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
		return err
	}
	council := lib.CouncilAuthority()
	half := math.LegacyMustNewDecFromStr("0.5")
	td0 := deposit(x.ID)
	c.Check("issuer corporation holds trust units", td0.Tu.IsPositive() && td0.FiatCost.IsPositive(), td0)

	_, err = x.Propose(client, ctx, &tdtypes.MsgSlashTrustDeposit{Signer: x.Policy, CorporationId: x.ID, Percent: half})
	c.Check("slash refused to a corporation", lib.ErrHas(err, "invalid signer"), err)
	if err := lib.CouncilAct(client, ctx, "slash", &tdtypes.MsgSlashTrustDeposit{Signer: council, CorporationId: x.ID, Percent: half}); err != nil {
		return err
	}
	slashed := td0.Tu.MulTruncate(half)
	td1 := deposit(x.ID)
	c.Check("council slashes half the trust units", td1.Tu.Equal(td0.Tu.Sub(slashed)) && td1.UnrepaidSlash.Equal(slashed) &&
		td1.UnrepaidFiat.IsPositive() && td1.SlashCount == 1 && !td1.Excluded, td1)
	c.Check("corporation with a network debt refused a service registration", lib.ErrHas(register(), "unrepaid slash"))

	price, err := nativeDenomPrice(ctx, client)
	if err != nil {
		return err
	}
	expected := td1.UnrepaidFiat.Quo(price).Ceil().TruncateInt()
	before := c.Balance(client, ctx, x.Policy)
	evs, err := x.Send(client, ctx, &tdtypes.MsgRepaySlash{Corporation: x.Policy, Signer: x.DelegateAddr})
	repay := evs.First(tdtypes.EventTypeRepaySlash)
	c.Check("delegate repays debt_fiat / P rounded up", err == nil && repay[tdtypes.AttributeKeyRepayAmount] == expected.String() &&
		repay[tdtypes.AttributeKeyFundingAccount] == x.Policy, err, repay, " expected ", expected)
	c.Check("corporation paid the repayment", before.Sub(c.Balance(client, ctx, x.Policy)).Equal(expected), before.Sub(c.Balance(client, ctx, x.Policy)))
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
	c.Check("excluded corporation still refused", lib.ErrHas(register(), "is excluded"))
	if err := lib.CouncilAct(client, ctx, "lift exclusion", &tdtypes.MsgSetCorporationExclusion{Signer: council, CorporationId: x.ID, Excluded: false}); err != nil {
		return err
	}
	c.Check("exclusion lifted", !deposit(x.ID).Excluded, deposit(x.ID))
	c.Check("lifted corporation registers again", register() == nil)
	_, err = x.Propose(client, ctx, &tdtypes.MsgSetCorporationExclusion{Signer: x.Policy, CorporationId: x.ID, Excluded: true})
	c.Check("exclusion refused to a corporation", lib.ErrHas(err, "invalid signer"), err)
	return c.Err()
}
