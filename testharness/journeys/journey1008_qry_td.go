package journeys

import (
	"context"
	"fmt"

	"cosmossdk.io/math"
	gogoproto "github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func init() {
	Register(Journey{ID: 1008, Area: "qry", Name: "Queries: Get Trust Deposit, Get Participation Trust Deposit, Get Ecosystem Bar", Run: RunQryTrustDepositsJourney})
}

// RunQryTrustDepositsJourney covers Get Trust Deposit [MOD-TD-QRY-1], Get Participation Trust Deposit [MOD-TD-QRY-4] and
// Get Ecosystem Bar [MOD-TD-QRY-5] on the deposits a validated onboarding mints, through a slash, its repayment and an exclusion.
func RunQryTrustDepositsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	tdQ := tdtypes.NewQueryClient(client.Context())
	gp0, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	e, err := lib.NewEcosystem(client, ctx, lib.Unique("qtd"), func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
	}, &actypes.MsgCreateRootAccreditation{ValidationFees: lib.QryRootValidationFees}, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING,
		detypes.MsgType_MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT, detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, lib.Unique("qtd_a"), e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_REPAY_SLASH)
	if err != nil {
		return err
	}
	entry, err := lib.QryStart(client, ctx, a, tdtypes.AccreditationRole_ISSUER, e.RootID)
	if err != nil {
		return err
	}
	if err := lib.QryValidate(client, ctx, e.Corporation, entry, 0, 0, 0, math.LegacyZeroDec(), math.LegacyZeroDec()); err != nil {
		return err
	}
	gp1, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	params, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	tdGet := func(id string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/td/v1/get", lib.QryParams("corporation_id", id))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	ptdGet := func(kv ...string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/td/v1/deposit/get", lib.QryParams(kv...))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	barGet := func(eco, corp string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/td/v1/bar/get", lib.QryParams("ecosystem_id", eco, "corporation_id", corp))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	dec := func(r *lib.QryResponse, path string) math.LegacyDec {
		d, err := math.LegacyNewDecFromStr(r.Str(path))
		if err != nil {
			return math.LegacyNewDec(-1)
		}
		return d
	}
	aID, vs, schema := fmt.Sprint(a.ID), fmt.Sprint(a.VsID), fmt.Sprint(e.SchemaID)
	participation := []string{"vs_id", vs, "schema_id", schema, "role", "ISSUER"}

	// Get Trust Deposit [MOD-TD-QRY-1].
	td := tdGet(aID)
	c.Check("Get Trust Deposit: 200 JSON", td.OK(), td)
	err = lib.QrySameAsGRPC(client, ctx, td, func(ctx context.Context) (gogoproto.Message, error) {
		return tdQ.GetTrustDeposit(ctx, &tdtypes.QueryGetTrustDepositRequest{CorporationId: a.ID})
	})
	c.Check("Get Trust Deposit: REST equals gRPC", err == nil, err)
	kinds := map[string]string{"trust_deposit.corporation_id": "u64", "trust_deposit.tu": "dec", "trust_deposit.fiat_cost": "dec",
		"trust_deposit.unrepaid_slash": "dec", "trust_deposit.unrepaid_fiat": "dec", "trust_deposit.slash_count": "u32", "trust_deposit.excluded": "bool",
		"tu_peg_value": "dec"}
	c.Check("Get Trust Deposit: field encodings", len(lib.QryKinds(td.JSON, kinds)) == 0, lib.QryKinds(td.JSON, kinds))
	c.Check("Get Trust Deposit: snake_case keys", len(lib.QryNonSnake(td.JSON)) == 0, lib.QryNonSnake(td.JSON))
	peg := dec(td, "tu_peg_value")
	c.Check("Get Trust Deposit: the corporation, trust units, no debt, not excluded", td.U64("trust_deposit.corporation_id") == a.ID &&
		dec(td, "trust_deposit.tu").IsPositive() && dec(td, "trust_deposit.unrepaid_slash").IsZero() && dec(td, "trust_deposit.unrepaid_fiat").IsZero() &&
		td.U64("trust_deposit.slash_count") == 0 && td.At("trust_deposit.excluded") == false, td)
	c.Check("Get Trust Deposit: tu_peg_value positive, not above tu_peg_value_genesis", peg.IsPositive() && peg.LTE(params.TuPegValueGenesis), peg)

	// Get Participation Trust Deposit [MOD-TD-QRY-4].
	ptd := ptdGet(participation...)
	c.Check("Get Participation Trust Deposit: 200 JSON", ptd.OK(), ptd)
	err = lib.QrySameAsGRPC(client, ctx, ptd, func(ctx context.Context) (gogoproto.Message, error) {
		return tdQ.GetParticipationTrustDeposit(ctx, &tdtypes.QueryGetParticipationTrustDepositRequest{VsId: a.VsID, SchemaId: e.SchemaID, Role: tdtypes.AccreditationRole_ISSUER})
	})
	c.Check("Get Participation Trust Deposit: REST equals gRPC", err == nil, err)
	pkinds := map[string]string{"participation_trust_deposit.vs_id": "u64", "participation_trust_deposit.schema_id": "u64", "participation_trust_deposit.role": "enum",
		"participation_trust_deposit.tu": "dec", "participation_trust_deposit.fiat_cost": "dec", "participation_trust_deposit.unrepaid_slash": "dec",
		"participation_trust_deposit.unrepaid_fiat": "dec", "participation_trust_deposit.slash_count": "u32", "participation_trust_deposit.excluded": "bool",
		"participation_trust_deposit.accreditation_ids": "u64s", "tu_peg_value": "dec"}
	c.Check("Get Participation Trust Deposit: field encodings", len(lib.QryKinds(ptd.JSON, pkinds)) == 0, lib.QryKinds(ptd.JSON, pkinds))
	c.Check("Get Participation Trust Deposit: snake_case keys", len(lib.QryNonSnake(ptd.JSON)) == 0, lib.QryNonSnake(ptd.JSON))
	c.Check("Get Participation Trust Deposit: the key and its current entry", ptd.U64("participation_trust_deposit.vs_id") == a.VsID &&
		ptd.U64("participation_trust_deposit.schema_id") == e.SchemaID && ptd.Str("participation_trust_deposit.role") == "ISSUER" &&
		qryEqualIDs(lib.QryU64s(ptd.At("participation_trust_deposit.accreditation_ids")), []uint64{entry}), ptd)
	tu0, fiat0 := dec(ptd, "participation_trust_deposit.tu"), dec(ptd, "participation_trust_deposit.fiat_cost")
	c.Check("Trust Deposit tu + unrepaid_slash is the sum over its participations (one)", dec(td, "trust_deposit.tu").Add(dec(td, "trust_deposit.unrepaid_slash")).Equal(tu0) &&
		dec(td, "trust_deposit.fiat_cost").Add(dec(td, "trust_deposit.unrepaid_fiat")).Equal(fiat0), td, ptd)
	c.Check("fiat_cost is at least tu × tu_peg_value (the peg only declines)", fiat0.GTE(tu0.Mul(peg)), fiat0, " < ", tu0.Mul(peg))
	r := ptdGet("vs_id", vs, "schema_id", schema, "role", "1")
	c.Check("Get Participation Trust Deposit: the role as its number", r.OK() && lib.QryDiff(r.JSON, ptd.JSON, "") == "", r)
	xrg, err := xrtypes.NewQueryClient(client.Context()).GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{BaseAssetType: cstypes.PricingAssetType_FIAT,
		BaseAsset: params.MainFiatCurrency, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: tdtypes.BondDenom})
	if err != nil {
		return err
	}
	if gp0.Epoch == gp1.Epoch && xrg.ExchangeRate.Updated.Before(gp0.EpochEnds.Add(-params.EpochLength)) {
		// The applicant's deposit-bound amount, minted at validation [MOD-AC-MSG-3-3], [MOD-TD-MSG-1-3].
		amount := math.LegacyNewDec(lib.QryRootValidationFees).Mul(params.TrustDepositRate).TruncateInt()
		fiat := math.LegacyNewDecFromInt(amount).Mul(math.LegacyNewDecFromInt(math.NewIntWithDecimal(1, int(xrg.ExchangeRate.RateScale)))).
			Quo(math.LegacyNewDecFromInt(math.NewIntFromUint64(xrg.ExchangeRate.Rate)))
		tu := fiat.Quo(peg)
		ulp := math.LegacyNewDecWithPrec(1, 18)
		c.Check("participation fiat_cost is the minted amount × P(now)", fiat0.Sub(fiat).Abs().LTE(ulp), fiat0, " != ", fiat)
		c.Check("participation tu is minted_fiat / tu_peg_value", tu0.Sub(tu).Abs().LTE(ulp), tu0, " != ", tu)
	}
	ctd := tdGet(fmt.Sprint(e.Corporation.ID))
	cptd := ptdGet("vs_id", fmt.Sprint(e.VsID), "schema_id", schema, "role", "ECOSYSTEM")
	c.Check("the validator's deposit-bound share minted to the root's participation", ctd.OK() && cptd.OK() && dec(cptd, "participation_trust_deposit.tu").IsPositive() &&
		qryEqualIDs(lib.QryU64s(cptd.At("participation_trust_deposit.accreditation_ids")), []uint64{e.RootID}), ctd, cptd)

	// Not found and invalid parameters.
	r = tdGet(lib.QryMaxU64)
	c.Check("Get Trust Deposit of a corporation without one: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	_, err = tdQ.GetTrustDeposit(ctx, &tdtypes.QueryGetTrustDepositRequest{CorporationId: 1<<64 - 1})
	c.Check("Get Trust Deposit not found: gRPC NotFound", qryCode(err) == codes.NotFound, err)
	r = tdGet("x")
	c.Check("Get Trust Deposit corporation_id not a number: 400", r.Refused(400, int(codes.InvalidArgument)), r)
	r = ptdGet("vs_id", vs, "schema_id", schema, "role", "VERIFIER")
	c.Check("Get Participation Trust Deposit of another role: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	for _, bad := range []struct {
		name string
		kv   []string
	}{
		{"without a role", []string{"vs_id", vs, "schema_id", schema}},
		{"without a schema", []string{"vs_id", vs, "role", "ISSUER"}},
		{"without a service", []string{"schema_id", schema, "role", "ISSUER"}},
		{"an unknown role name", []string{"vs_id", vs, "schema_id", schema, "role", "OWNER"}},
		{"an unknown role number", []string{"vs_id", vs, "schema_id", schema, "role", "42"}},
	} {
		r := ptdGet(bad.kv...)
		c.Check("Get Participation Trust Deposit "+bad.name+": 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	}
	_, err = tdQ.GetParticipationTrustDeposit(ctx, &tdtypes.QueryGetParticipationTrustDepositRequest{VsId: a.VsID, SchemaId: e.SchemaID, Role: tdtypes.AccreditationRole(42)})
	c.Check("Get Participation Trust Deposit an unknown role: gRPC InvalidArgument", qryCode(err) == codes.InvalidArgument, err)
	r = barGet(fmt.Sprint(e.ID), aID)
	c.Check("Get Ecosystem Bar of a corporation without barred participations: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	r = barGet("x", aID)
	c.Check("Get Ecosystem Bar ecosystem_id not a number: 400", r.Refused(400, int(codes.InvalidArgument)), r)

	// An ecosystem slash opens a debt and bars the participation [MOD-TD-QRY-5].
	half := math.LegacyMustNewDecFromStr("0.5")
	_, err = e.Send(client, ctx, &actypes.MsgSlashParticipationTrustDeposit{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: a.VsID, SchemaId: e.SchemaID,
		Role: tdtypes.AccreditationRole_ISSUER, Percent: half})
	c.Check("controller slashes half of the participation", err == nil, err)
	ptd = ptdGet(participation...)
	td = tdGet(aID)
	tu1, fiat1 := dec(ptd, "participation_trust_deposit.tu"), dec(ptd, "participation_trust_deposit.fiat_cost")
	slashed, owed := dec(ptd, "participation_trust_deposit.unrepaid_slash"), dec(ptd, "participation_trust_deposit.unrepaid_fiat")
	c.Check("slashed participation: tu less half, the debt in unrepaid_slash, slash_count 1", tu1.Equal(tu0.Sub(tu0.MulTruncate(half))) && slashed.Equal(tu0.Sub(tu1)) &&
		ptd.U64("participation_trust_deposit.slash_count") == 1 && ptd.At("participation_trust_deposit.excluded") == false, ptd)
	c.Check("slashed participation: the cost basis moved to unrepaid_fiat", owed.IsPositive() && fiat1.Add(owed).Equal(fiat0), fiat1, " + ", owed, " != ", fiat0)
	c.Check("slashed participation: its entry revoked", ptd.Len("participation_trust_deposit.accreditation_ids") == 0, ptd)
	c.Check("Trust Deposit follows the participation, no network debt", dec(td, "trust_deposit.tu").Equal(tu1) && dec(td, "trust_deposit.unrepaid_slash").IsZero() &&
		td.U64("trust_deposit.slash_count") == 0, td)
	bar := barGet(fmt.Sprint(e.ID), aID)
	c.Check("Get Ecosystem Bar: 200 JSON", bar.OK(), bar)
	err = lib.QrySameAsGRPC(client, ctx, bar, func(ctx context.Context) (gogoproto.Message, error) {
		return tdQ.GetEcosystemBar(ctx, &tdtypes.QueryGetEcosystemBarRequest{EcosystemId: e.ID, CorporationId: a.ID})
	})
	c.Check("Get Ecosystem Bar: REST equals gRPC", err == nil, err)
	bkinds := map[string]string{"ecosystem_bar.ecosystem_id": "u64", "ecosystem_bar.corporation_id": "u64", "ecosystem_bar.participations.0.vs_id": "u64",
		"ecosystem_bar.participations.0.schema_id": "u64", "ecosystem_bar.participations.0.role": "enum"}
	c.Check("Get Ecosystem Bar: field encodings", len(lib.QryKinds(bar.JSON, bkinds)) == 0, lib.QryKinds(bar.JSON, bkinds))
	c.Check("Get Ecosystem Bar: snake_case keys", len(lib.QryNonSnake(bar.JSON)) == 0, lib.QryNonSnake(bar.JSON))
	c.Check("Get Ecosystem Bar: the key and the barred participation", bar.U64("ecosystem_bar.ecosystem_id") == e.ID && bar.U64("ecosystem_bar.corporation_id") == a.ID &&
		bar.Len("ecosystem_bar.participations") == 1 && bar.U64("ecosystem_bar.participations.0.vs_id") == a.VsID &&
		bar.U64("ecosystem_bar.participations.0.schema_id") == e.SchemaID && bar.Str("ecosystem_bar.participations.0.role") == "ISSUER", bar)
	r = barGet(fmt.Sprint(e.ID), fmt.Sprint(e.Corporation.ID))
	c.Check("Get Ecosystem Bar of another corporation: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)

	// Repayment restores the trust units and lifts the bar.
	_, err = a.Send(client, ctx, &tdtypes.MsgRepaySlash{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: a.VsID, SchemaId: e.SchemaID, Role: tdtypes.AccreditationRole_ISSUER})
	c.Check("the owner repays the debt", err == nil, err)
	ptd = ptdGet(participation...)
	c.Check("repaid participation: no debt, trust units restored, slash_count kept", dec(ptd, "participation_trust_deposit.unrepaid_slash").IsZero() &&
		dec(ptd, "participation_trust_deposit.unrepaid_fiat").IsZero() && dec(ptd, "participation_trust_deposit.tu").Equal(tu0) &&
		dec(ptd, "participation_trust_deposit.fiat_cost").Equal(fiat0) && ptd.U64("participation_trust_deposit.slash_count") == 1, ptd)
	r = barGet(fmt.Sprint(e.ID), aID)
	c.Check("Get Ecosystem Bar after repayment: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)

	// An exclusion bars the participation too.
	exclude := func(on bool) error {
		_, err := e.Send(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: a.VsID, SchemaId: e.SchemaID,
			Role: tdtypes.AccreditationRole_ISSUER, Excluded: on})
		return err
	}
	c.Check("controller excludes the participation", exclude(true) == nil)
	ptd = ptdGet(participation...)
	bar = barGet(fmt.Sprint(e.ID), aID)
	c.Check("excluded participation: excluded true, listed by the bar", ptd.At("participation_trust_deposit.excluded") == true && bar.OK() &&
		bar.Len("ecosystem_bar.participations") == 1 && bar.U64("ecosystem_bar.participations.0.vs_id") == a.VsID, ptd, bar)
	c.Check("controller lifts the exclusion", exclude(false) == nil)
	r = barGet(fmt.Sprint(e.ID), aID)
	c.Check("Get Ecosystem Bar once lifted: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	return c.Err()
}
