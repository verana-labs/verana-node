package journeys

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	icahosttypes "github.com/cosmos/ibc-go/v11/modules/apps/27-interchain-accounts/host/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func init() {
	Register(Journey{ID: 950, Area: "net", Name: "Update Module Parameters of every module through the council", Run: RunNetModuleParamsJourney, Needs: []string{"council"}})
}

// moduleParams holds the parameters of the modules that own some, td aside.
type moduleParams struct {
	co cotypes.Params
	de detypes.Params
	di ditypes.Params
	ec ectypes.Params
	gf gftypes.Params
	cs cstypes.Params
	ac actypes.Params
	vs vstypes.Params
	xr xrtypes.Params
	ds dstypes.Params
}

func queryModuleParams(ctx context.Context, client cosmosclient.Client) (moduleParams, error) {
	var p moduleParams
	cctx := client.Context()
	co, err := cotypes.NewQueryClient(cctx).Params(ctx, &cotypes.QueryParamsRequest{})
	if err != nil {
		return p, err
	}
	de, err := detypes.NewQueryClient(cctx).Params(ctx, &detypes.QueryParamsRequest{})
	if err != nil {
		return p, err
	}
	di, err := ditypes.NewQueryClient(cctx).Params(ctx, &ditypes.QueryParamsRequest{})
	if err != nil {
		return p, err
	}
	ec, err := ectypes.NewQueryClient(cctx).Params(ctx, &ectypes.QueryParamsRequest{})
	if err != nil {
		return p, err
	}
	gf, err := gftypes.NewQueryClient(cctx).Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return p, err
	}
	cs, err := cstypes.NewQueryClient(cctx).Params(ctx, &cstypes.QueryParamsRequest{})
	if err != nil {
		return p, err
	}
	ac, err := actypes.NewQueryClient(cctx).Params(ctx, &actypes.QueryParamsRequest{})
	if err != nil {
		return p, err
	}
	vs, err := vstypes.NewQueryClient(cctx).Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil {
		return p, err
	}
	xr, err := xrtypes.NewQueryClient(cctx).Params(ctx, &xrtypes.QueryParamsRequest{})
	if err != nil {
		return p, err
	}
	ds, err := lib.NetDsParams(client, ctx)
	if err != nil {
		return p, err
	}
	return moduleParams{co: co.Params, de: de.Params, di: di.Params, ec: ec.Params, gf: gf.Params, cs: cs.Params, ac: ac.Params, vs: vs.Params, xr: xr.Params, ds: ds}, nil
}

func (p moduleParams) equal(q moduleParams) bool {
	return p.co.Equal(&q.co) && p.de.Equal(&q.de) && p.di.Equal(&q.di) && p.ec.Equal(&q.ec) && p.gf.Equal(&q.gf) && p.cs.Equal(&q.cs) && p.ac.Equal(&q.ac) && p.vs.Equal(&q.vs) && p.xr.Equal(&q.xr) && p.ds.Equal(&q.ds)
}

// updates returns the Update Module Parameters messages setting p.
func (p moduleParams) updates(council string) []sdk.Msg {
	return []sdk.Msg{
		&cotypes.MsgUpdateParams{Signer: council, Params: p.co, Keys: lib.CoParamKeys},
		&detypes.MsgUpdateParams{Signer: council, Params: p.de, Keys: lib.DeParamKeys},
		&ditypes.MsgUpdateParams{Signer: council, Params: p.di, Keys: lib.DiParamKeys},
		&ectypes.MsgUpdateParams{Signer: council, Params: p.ec, Keys: lib.EcParamKeys},
		&gftypes.MsgUpdateParams{Signer: council, Params: p.gf, Keys: lib.GfParamKeys},
		&cstypes.MsgUpdateParams{Signer: council, Params: p.cs, Keys: lib.CsParamKeys},
		&actypes.MsgUpdateParams{Signer: council, Params: p.ac, Keys: lib.AcParamKeys},
		&vstypes.MsgUpdateParams{Signer: council, Params: p.vs, Keys: lib.VsParamKeys},
		&xrtypes.MsgUpdateParams{Signer: council, Params: p.xr, Keys: lib.XrParamKeys},
		&dstypes.MsgUpdateParams{Signer: council, Params: p.ds, Keys: lib.DsParamKeys},
	}
}

// RunNetModuleParamsJourney covers Update Module Parameters and the parameters query of co, de, di, ec, gf, cs, ac, vs,
// xr and ds (td in journey 402): refused to a signer other than the council, a valid change applied then restored,
// an invalid value refused.
func RunNetModuleParamsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	council := lib.CouncilAuthority()

	orig, err := queryModuleParams(ctx, client)
	if err != nil {
		return err
	}
	c.Check("co, de, di, ec, gf, cs, ac, vs, xr and ds parameters are valid", orig.co.Validate() == nil && orig.de.Validate() == nil && orig.di.Validate() == nil && orig.ec.Validate() == nil && orig.gf.Validate() == nil && orig.cs.Validate() == nil && orig.ac.Validate() == nil &&
		orig.vs.Validate() == nil && orig.xr.Validate() == nil && orig.ds.Validate() == nil, orig)
	td, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}

	// A signer other than the council is refused by every module.
	outsider, outsiderAddr, err := lib.Account(client, ctx, lib.Unique("net_outsider"))
	if err != nil {
		return err
	}
	for _, m := range []struct {
		module string
		msg    sdk.Msg
		want   interface{ Error() string }
	}{
		{"co", &cotypes.MsgUpdateParams{Signer: outsiderAddr, Params: orig.co, Keys: lib.CoParamKeys}, cotypes.ErrInvalidSigner},
		{"de", &detypes.MsgUpdateParams{Signer: outsiderAddr, Params: orig.de, Keys: lib.DeParamKeys}, detypes.ErrInvalidSigner},
		{"di", &ditypes.MsgUpdateParams{Signer: outsiderAddr, Params: orig.di, Keys: lib.DiParamKeys}, ditypes.ErrInvalidSigner},
		{"ec", &ectypes.MsgUpdateParams{Signer: outsiderAddr, Params: orig.ec, Keys: lib.EcParamKeys}, ectypes.ErrInvalidSigner},
		{"gf", &gftypes.MsgUpdateParams{Signer: outsiderAddr, Params: orig.gf, Keys: lib.GfParamKeys}, gftypes.ErrInvalidSigner},
		{"cs", &cstypes.MsgUpdateParams{Signer: outsiderAddr, Params: orig.cs, Keys: lib.CsParamKeys}, cstypes.ErrInvalidSigner},
		{"ac", &actypes.MsgUpdateParams{Signer: outsiderAddr, Params: orig.ac, Keys: lib.AcParamKeys}, actypes.ErrInvalidSigner},
		{"td", &tdtypes.MsgUpdateParams{Signer: outsiderAddr, Params: *td, Keys: []string{"trust_deposit_rate"}}, tdtypes.ErrInvalidSigner},
		{"vs", &vstypes.MsgUpdateParams{Signer: outsiderAddr, Params: orig.vs, Keys: lib.VsParamKeys}, vstypes.ErrInvalidSigner},
		{"xr", &xrtypes.MsgUpdateParams{Signer: outsiderAddr, Params: orig.xr, Keys: lib.XrParamKeys}, xrtypes.ErrInvalidSigner},
		{"ds", &dstypes.MsgUpdateParams{Signer: outsiderAddr, Params: orig.ds, Keys: lib.DsParamKeys}, dstypes.ErrInvalidSigner},
	} {
		_, err := lib.Send(client, ctx, outsider, m.msg)
		c.Check(m.module+" Update Module Parameters refused to a signer other than the council", lib.ErrHas(err, m.want.Error()), err)
	}

	// One proposal changes a parameter of each module, each message carrying only the values it names; the next
	// restores them.
	changed := orig
	changed.co.CorporationCreationFee++
	changed.de.VsAccountFeePeriod += time.Hour
	changed.di.DigestCreationFee++
	changed.ec.EcosystemCreationFee++
	changed.gf.GfAcceptanceGraceMin += time.Hour
	changed.gf.GfDocumentCreationFee++
	changed.cs.CredentialSchemaCreationFee++
	changed.vs.VsCreationFee++
	changed.cs.CredentialSchemaSchemaMaxSize++
	changed.ac.AccreditationMaxEntriesPerParticipation = 9
	if orig.ac.AccreditationMaxEntriesPerParticipation == 9 {
		changed.ac.AccreditationMaxEntriesPerParticipation = 10
	}
	changed.vs.VidRotationMaxTransition += time.Hour
	changed.xr.TwapWindow += time.Minute
	changed.ds.VnaHolderMaxYieldRate = orig.ds.VnaHolderMaxYieldRate.Add(math.LegacyMustNewDecFromStr("0.01"))
	changed.ds.UnbondingPeriod += time.Hour
	zero := math.LegacyZeroDec()
	res, err := lib.NetCouncil(client, ctx, "change a parameter of each module",
		&cotypes.MsgUpdateParams{Signer: council, Params: changed.co, Keys: lib.CoParamKeys},
		&detypes.MsgUpdateParams{Signer: council, Params: changed.de, Keys: lib.DeParamKeys},
		&ditypes.MsgUpdateParams{Signer: council, Params: changed.di, Keys: lib.DiParamKeys},
		&ectypes.MsgUpdateParams{Signer: council, Params: changed.ec, Keys: lib.EcParamKeys},
		&gftypes.MsgUpdateParams{Signer: council, Params: gftypes.Params{GfAcceptanceGraceMin: changed.gf.GfAcceptanceGraceMin, GfDocumentCreationFee: changed.gf.GfDocumentCreationFee}, Keys: lib.GfParamKeys},
		&cstypes.MsgUpdateParams{Signer: council, Params: cstypes.Params{CredentialSchemaCreationFee: changed.cs.CredentialSchemaCreationFee, CredentialSchemaSchemaMaxSize: changed.cs.CredentialSchemaSchemaMaxSize},
			Keys: []string{"credential_schema_creation_fee", "credential_schema_schema_max_size"}},
		&actypes.MsgUpdateParams{Signer: council, Params: changed.ac, Keys: lib.AcParamKeys},
		&vstypes.MsgUpdateParams{Signer: council, Params: vstypes.Params{VsCreationFee: changed.vs.VsCreationFee, VidRotationMaxTransition: changed.vs.VidRotationMaxTransition},
			Keys: lib.VsParamKeys},
		&xrtypes.MsgUpdateParams{Signer: council, Params: changed.xr, Keys: lib.XrParamKeys},
		&dstypes.MsgUpdateParams{Signer: council, Params: dstypes.Params{ValidatorNodeBudget: zero, ValidatorTargetUptime: zero, ValidatorMinUptime: zero,
			CouncilBudget: zero, FoundationBudget: zero, VnaHolderMaxYieldRate: changed.ds.VnaHolderMaxYieldRate, UnbondingPeriod: changed.ds.UnbondingPeriod},
			Keys: []string{"vna_holder_max_yield_rate", "unbonding_period"}})
	if err != nil {
		return err
	}
	var modules []string
	for _, e := range res.Events {
		if (e["@type"] == gftypes.EventTypeUpdateModuleParameters || e["@type"] == actypes.EventTypeUpdateModuleParameters) && strings.Contains(e["msg"], council) {
			modules = append(modules, e["module"])
		}
	}
	sort.Strings(modules)
	c.Check("the council changes co, de, di, ec, gf, cs, ac, vs, xr and ds at once", res.OK(), res.Logs)
	c.Check("each module reports its update with the message", strings.Join(modules, ",") == "ac,co,cs,de,di,ds,ec,gf,vs,xr", modules)
	now, err := queryModuleParams(ctx, client)
	c.Check("parameters queries return the new values, the parameters not named unchanged", err == nil && now.equal(changed), err, now)

	res, err = lib.NetCouncil(client, ctx, "restore the parameters", orig.updates(council)...)
	if err != nil {
		return err
	}
	now, err = queryModuleParams(ctx, client)
	c.Check("the council restores the parameters", res.OK() && err == nil && now.equal(orig), res.Logs, err, now)

	// Invalid values are refused, each in its own proposal.
	feeCollector := sdk.MustBech32ifyAddressBytes(lib.GetAddressPrefix(), authtypes.NewModuleAddress(authtypes.FeeCollectorName))
	invalid := []struct {
		name string
		msg  sdk.Msg
		want []string
	}{
		{"co refuses an update naming no key", &cotypes.MsgUpdateParams{Signer: council, Params: orig.co},
			[]string{cotypes.ErrInvalidParams.Error(), "keys must name at least one parameter"}},
		{"ec refuses a key of another module", &ectypes.MsgUpdateParams{Signer: council, Params: orig.ec, Keys: []string{"corporation_creation_fee"}},
			[]string{ectypes.ErrInvalidParams.Error(), "unknown parameter"}},
		{"de refuses a key of another module", &detypes.MsgUpdateParams{Signer: council, Params: orig.de, Keys: []string{"vs_creation_fee"}},
			[]string{detypes.ErrInvalidParams.Error(), "unknown parameter"}},
		{"di refuses a key named twice", &ditypes.MsgUpdateParams{Signer: council, Params: orig.di, Keys: []string{"digest_creation_fee", "digest_creation_fee"}},
			[]string{ditypes.ErrInvalidParams.Error(), "named twice"}},
		{"gf_acceptance_grace_min 0 refused", &gftypes.MsgUpdateParams{Signer: council, Params: gftypes.Params{}, Keys: lib.GfParamKeys},
			[]string{gftypes.ErrInvalidParams.Error(), "gf_acceptance_grace_min"}},
		{"an update naming no key refused", &gftypes.MsgUpdateParams{Signer: council, Params: orig.gf},
			[]string{gftypes.ErrInvalidParams.Error(), "keys must name at least one parameter"}},
		{"an update naming an unknown key refused", &cstypes.MsgUpdateParams{Signer: council, Params: orig.cs, Keys: []string{"credential_schema_max_size"}},
			[]string{cstypes.ErrInvalidParams.Error(), "unknown parameter"}},
		{"an update naming a key twice refused", &vstypes.MsgUpdateParams{Signer: council, Params: orig.vs, Keys: []string{"vs_creation_fee", "vs_creation_fee"}},
			[]string{vstypes.ErrInvalidParams.Error(), "named twice"}},
		{"credential_schema_schema_max_size 0 refused", func() sdk.Msg {
			p := orig.cs
			p.CredentialSchemaSchemaMaxSize = 0
			return &cstypes.MsgUpdateParams{Signer: council, Params: p, Keys: []string{"credential_schema_schema_max_size"}}
		}(), []string{cstypes.ErrInvalidParams.Error(), "credential_schema_schema_max_size"}},
		{"credential_schema_holder_accreditation_validity_period_max_days 0 refused", func() sdk.Msg {
			p := orig.cs
			p.CredentialSchemaHolderAccreditationValidityPeriodMaxDays = 0
			return &cstypes.MsgUpdateParams{Signer: council, Params: p, Keys: []string{"credential_schema_holder_accreditation_validity_period_max_days"}}
		}(), []string{cstypes.ErrInvalidParams.Error(), "holder_accreditation_validity_period_max_days"}},
		{"accreditation_max_entries_per_participation 1 refused", &actypes.MsgUpdateParams{Signer: council, Params: actypes.Params{AccreditationMaxEntriesPerParticipation: 1}, Keys: lib.AcParamKeys},
			[]string{actypes.ErrInvalidParams.Error(), "accreditation_max_entries_per_participation"}},
		{"accreditation_max_entries_per_participation 65 refused", &actypes.MsgUpdateParams{Signer: council, Params: actypes.Params{AccreditationMaxEntriesPerParticipation: 65}, Keys: lib.AcParamKeys},
			[]string{actypes.ErrInvalidParams.Error(), "accreditation_max_entries_per_participation"}},
		{"vid_rotation_max_transition 0 refused", func() sdk.Msg {
			p := orig.vs
			p.VidRotationMaxTransition = 0
			return &vstypes.MsgUpdateParams{Signer: council, Params: p, Keys: []string{"vid_rotation_max_transition"}}
		}(), []string{vstypes.ErrInvalidParams.Error(), "vid_rotation_max_transition"}},
		{"vs_account_fee_period 0 refused", func() sdk.Msg {
			p := orig.de
			p.VsAccountFeePeriod = 0
			return &detypes.MsgUpdateParams{Signer: council, Params: p, Keys: lib.DeParamKeys}
		}(), []string{detypes.ErrInvalidParams.Error(), "vs_account_fee_period"}},
		{"twap_window 0 refused", &xrtypes.MsgUpdateParams{Signer: council, Params: xrtypes.Params{}, Keys: lib.XrParamKeys}, []string{xrtypes.ErrInvalidParams.Error(), "twap_window"}},
		{"validator_min_uptime above validator_target_uptime refused", func() sdk.Msg {
			p := orig.ds
			p.ValidatorMinUptime = p.ValidatorTargetUptime.Add(math.LegacyMustNewDecFromStr("0.001"))
			return &dstypes.MsgUpdateParams{Signer: council, Params: p, Keys: []string{"validator_min_uptime"}}
		}(), []string{dstypes.ErrInvalidParams.Error(), "validator_min_uptime"}},
		{"negative council_budget refused", func() sdk.Msg {
			p := orig.ds
			p.CouncilBudget = math.LegacyNewDec(-1)
			return &dstypes.MsgUpdateParams{Signer: council, Params: p, Keys: []string{"council_budget"}}
		}(), []string{dstypes.ErrInvalidParams.Error(), "council_budget"}},
		{"foundation_account that cannot receive funds refused", func() sdk.Msg {
			p := orig.ds
			p.FoundationAccount = feeCollector
			return &dstypes.MsgUpdateParams{Signer: council, Params: p, Keys: []string{"foundation_account"}}
		}(), []string{dstypes.ErrInvalidParams.Error(), "foundation_account"}},
		{"foundation_account the distribution pool refused", &dstypes.MsgUpdateParams{Signer: council,
			Params: dstypes.Params{ValidatorNodeBudget: zero, ValidatorTargetUptime: zero, ValidatorMinUptime: zero, CouncilBudget: zero, FoundationBudget: zero,
				VnaHolderMaxYieldRate: zero, FoundationAccount: sdk.MustBech32ifyAddressBytes(lib.GetAddressPrefix(), authtypes.NewModuleAddress(dstypes.ModuleName))},
			Keys: []string{"foundation_account"}}, []string{dstypes.ErrInvalidParams.Error(), "must not be the distribution pool"}},
	}
	proposals := make([][]sdk.Msg, len(invalid))
	for i, v := range invalid {
		proposals[i] = []sdk.Msg{v.msg}
	}
	results, err := lib.NetCouncilBatch(client, ctx, "invalid module parameters", proposals...)
	if err != nil {
		return err
	}
	for i, v := range invalid {
		c.Check(v.name, results[i].Refused(v.want...), results[i].Logs)
	}
	// The interchain accounts host may allow no VPR message and not every message: the council's proposal is refused at submission.
	voters, err := lib.CouncilVoters(client, ctx)
	if err != nil {
		return err
	}
	for name, allow := range map[string]string{"a VPR message": "/verana.co.v1.MsgCreateCorporation", "every message": icahosttypes.AllowAllHostMsgs} {
		_, err := lib.SubmitCouncilProposal(client, ctx, voters[0], "ica host", "ica host", &icahosttypes.MsgUpdateParams{Signer: council,
			Params: icahosttypes.Params{HostEnabled: true, AllowMessages: []string{allow}}})
		c.Check("an interchain accounts host allowing "+name+" refused", lib.ErrHas(err, poatypes.ErrICAHostAllowList.Error(), allow), err)
	}
	now, err = queryModuleParams(ctx, client)
	if !c.Check("refused updates leave the parameters unchanged", err == nil && now.equal(orig), err, fmt.Sprint(now)) && err == nil {
		if _, err := lib.NetCouncil(client, ctx, "restore the parameters", orig.updates(council)...); err != nil {
			return err
		}
	}
	return c.Err()
}
