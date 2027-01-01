package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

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
	Register(Journey{ID: 402, Area: "td", Name: "Trust deposit parameters and the network gas price query", Run: RunTdParamsJourney, Needs: []string{"council"}})
}

// cappedMsgs lists every VPR message and the group messages max_gas_per_msg_type must price.
var cappedMsgs = []sdk.Msg{
	&actypes.MsgUpdateParams{}, &actypes.MsgCreateRootAccreditation{}, &actypes.MsgSetAccreditationEffectiveUntil{}, &actypes.MsgRevokeAccreditation{},
	&actypes.MsgSelfCreateAccreditation{}, &actypes.MsgSlashParticipationTrustDeposit{}, &actypes.MsgSetParticipationExclusion{}, &actypes.MsgTriggerResolver{},
	&actypes.MsgStartOnboarding{}, &actypes.MsgRenewOnboarding{}, &actypes.MsgValidateOnboarding{}, &actypes.MsgWithdrawOnboardingRequest{},
	&actypes.MsgRecordCredentialIssuance{}, &actypes.MsgRecordCredentialPresentation{},
	&cotypes.MsgUpdateParams{}, &cotypes.MsgCreateCorporation{}, &cotypes.MsgUpdateCorporation{}, &cotypes.MsgSetSponsor{},
	&cstypes.MsgUpdateParams{}, &cstypes.MsgCreateCredentialSchema{}, &cstypes.MsgUpdateCredentialSchema{}, &cstypes.MsgArchiveCredentialSchema{},
	&detypes.MsgUpdateParams{}, &detypes.MsgGrantDelegateAuthorization{}, &detypes.MsgRevokeDelegateAuthorization{}, &detypes.MsgGrantSponsorship{}, &detypes.MsgRevokeSponsorship{},
	&ditypes.MsgUpdateParams{}, &ditypes.MsgStoreDigest{}, &ditypes.MsgRevokeDigest{}, &dstypes.MsgUpdateParams{},
	&ectypes.MsgUpdateParams{}, &ectypes.MsgCreateEcosystem{}, &ectypes.MsgUpdateEcosystem{}, &ectypes.MsgArchiveEcosystem{},
	&gftypes.MsgUpdateParams{}, &gftypes.MsgAddGovernanceFrameworkDocument{}, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{},
	&gftypes.MsgAcceptGovernanceFrameworkVersion{}, &gftypes.MsgAcceptCorporationGovernanceFramework{},
	&poatypes.MsgAddValidator{}, &poatypes.MsgRemoveValidator{}, &poatypes.MsgSelfRemoveValidator{},
	&tdtypes.MsgUpdateParams{}, &tdtypes.MsgSlashTrustDeposit{}, &tdtypes.MsgRepaySlash{}, &tdtypes.MsgSetCorporationExclusion{},
	&vstypes.MsgUpdateParams{}, &vstypes.MsgRegisterVerifiableService{}, &vstypes.MsgUpdateVerifiableService{}, &vstypes.MsgRotateVerifiableIdentifier{},
	&xrtypes.MsgUpdateParams{}, &xrtypes.MsgCreateExchangeRate{}, &xrtypes.MsgUpdateExchangeRate{}, &xrtypes.MsgRescaleExchangeRate{}, &xrtypes.MsgSetExchangeRateState{},
	&xrtypes.MsgGrantExchangeRateAuthorization{}, &xrtypes.MsgRevokeExchangeRateAuthorization{},
	&group.MsgSubmitProposal{}, &group.MsgVote{}, &group.MsgExec{}, &group.MsgWithdrawProposal{}, &group.MsgLeaveGroup{}, &group.MsgUpdateGroupMembers{},
}

// tdParamsCopy returns p with its own max_gas_per_msg_type.
func tdParamsCopy(p tdtypes.Params) tdtypes.Params {
	p.MaxGasPerMsgType = append([]tdtypes.MaxGasEntry(nil), p.MaxGasPerMsgType...)
	return p
}

// RunTdParamsJourney covers List Module Parameters, Get Network Gas Price and Update Module Parameters of the trust
// deposit module: a valid change applied then restored, tu_decay_rate stored as the pending rate, the immutable
// parameters and the out-of-range values refused.
func RunTdParamsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	council := lib.CouncilAuthority()
	tdQ := tdtypes.NewQueryClient(client.Context())
	params := func() (tdtypes.Params, *math.LegacyDec, error) {
		r, err := tdQ.Params(ctx, &tdtypes.QueryParamsRequest{})
		if err != nil {
			return tdtypes.Params{}, nil, err
		}
		return r.Params, r.PendingTuDecayRate, nil
	}
	orig, pending, err := params()
	if err != nil {
		return err
	}
	c.Check("parameters are valid", orig.Validate() == nil, orig)
	now, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	c.Check("gas price query returns network_gas_price and max_gas_per_msg_type", gp.NetworkGasPrice.Equal(orig.NetworkGasPrice) &&
		fmt.Sprint(gp.MaxGasPerMsgType) == fmt.Sprint(orig.MaxGasPerMsgType), gp)
	// a block may be committed between the two reads
	c.Check("the current epoch ends after the block time, at most epoch_length later", gp.EpochEnds.After(now) &&
		!gp.EpochEnds.After(now.Add(orig.EpochLength+10*time.Second)), gp.EpochEnds, " block time ", now)
	c.Check("network_gas_price_native is positive", gp.NetworkGasPriceNative.IsPositive(), gp.NetworkGasPriceNative)
	caps := map[string]uint64{}
	for _, e := range orig.MaxGasPerMsgType {
		caps[e.MsgTypeUrl] = e.MaxGas
	}
	var missing []string
	for _, m := range cappedMsgs {
		if caps[sdk.MsgTypeURL(m)] == 0 {
			missing = append(missing, sdk.MsgTypeURL(m))
		}
	}
	c.Check("max_gas_per_msg_type prices every VPR message and the group messages", len(missing) == 0, missing)

	outsider, outsiderAddr, err := lib.Account(client, ctx, lib.Unique("td_outsider"))
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, outsider, &tdtypes.MsgUpdateParams{Signer: outsiderAddr, Params: orig, Keys: []string{"trust_deposit_rate"}})
	c.Check("update refused to a signer other than the council", lib.ErrIs(err, tdtypes.ErrInvalidSigner), err)

	// A valid change: rates, one gas cap and a pending tu_decay_rate. An epoch boundary would apply the pending
	// rate before the restore, so the change starts in an epoch with enough time left.
	if left := gp.EpochEnds.Sub(now); left < 90*time.Second && orig.EpochLength >= 90*time.Second {
		fmt.Printf("waiting for the end of epoch %d at %s\n", gp.Epoch, gp.EpochEnds)
		if err := lib.WaitForBlockTime(client, ctx, gp.EpochEnds.Add(2*time.Second)); err != nil {
			return err
		}
		if orig, pending, err = params(); err != nil {
			return err
		}
		if gp, err = lib.NetworkGasPrice(client, ctx); err != nil {
			return err
		}
	}
	changed := tdParamsCopy(orig)
	changed.TrustDepositRate = orig.TrustDepositRate.Add(math.LegacyMustNewDecFromStr("0.01"))
	if changed.TrustDepositRate.GT(math.LegacyOneDec()) {
		changed.TrustDepositRate = orig.TrustDepositRate.Sub(math.LegacyMustNewDecFromStr("0.01"))
	}
	changed.VuaRewardRate = orig.VuaRewardRate.QuoInt64(2)
	digestURL := sdk.MsgTypeURL(&ditypes.MsgStoreDigest{})
	for i, e := range changed.MaxGasPerMsgType {
		if e.MsgTypeUrl == digestURL {
			changed.MaxGasPerMsgType[i].MaxGas = e.MaxGas + 1000
		}
	}
	newRate := orig.TuDecayRate.Add(math.LegacyMustNewDecFromStr("0.001"))
	if newRate.GT(tdtypes.MaxTuDecayRate) {
		newRate = orig.TuDecayRate.Sub(math.LegacyMustNewDecFromStr("0.001"))
	}
	changed.TuDecayRate = newRate
	keys := []string{"trust_deposit_rate", "vua_reward_rate", "max_gas_per_msg_type", tdtypes.ParamTuDecayRate}
	// withRate is orig carrying rate as the tu_decay_rate to send.
	withRate := func(rate math.LegacyDec) tdtypes.Params {
		p := tdParamsCopy(orig)
		p.TuDecayRate = rate
		return p
	}
	restored := false
	defer func() {
		if restored {
			return
		}
		rctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		rate := orig.TuDecayRate
		if pending != nil {
			rate = *pending
		}
		if res, err := lib.NetCouncil(client, rctx, "restore the trust deposit parameters", &tdtypes.MsgUpdateParams{Signer: council, Params: withRate(rate), Keys: keys}); err != nil || !res.OK() {
			fmt.Printf("❌ restore the trust deposit parameters: %v %s\n", err, res.Logs)
		}
	}()
	res, err := lib.NetCouncil(client, ctx, "change the trust deposit parameters", &tdtypes.MsgUpdateParams{Signer: council, Params: changed, Keys: keys})
	if err != nil {
		return err
	}
	ev := res.Events.First(tdtypes.EventTypeUpdateModuleParameters)
	c.Check("the council updates the parameters", res.OK(), res.Logs)
	c.Check("event carries the module, the message and the pending rate", ev["module"] == tdtypes.ModuleName && ev["msg"] != "" &&
		ev[tdtypes.AttributeKeyPendingTuDecayRate] == newRate.String(), ev)
	got, gotPending, err := params()
	c.Check("query returns the new rates and gas cap", err == nil && got.TrustDepositRate.Equal(changed.TrustDepositRate) &&
		got.VuaRewardRate.Equal(changed.VuaRewardRate) && fmt.Sprint(got.MaxGasPerMsgType) == fmt.Sprint(changed.MaxGasPerMsgType), err, got)
	gp2, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	if gp2.Epoch == gp.Epoch {
		c.Check("tu_decay_rate in force unchanged, the new rate pending", got.TuDecayRate.Equal(orig.TuDecayRate) && gotPending != nil && gotPending.Equal(newRate), got.TuDecayRate, " pending ", gotPending)
		c.Check("network_gas_price_native unchanged within the epoch", gp2.NetworkGasPriceNative.Equal(gp.NetworkGasPriceNative), gp2.NetworkGasPriceNative)
	}
	c.Check("the gas price query returns the new gas cap at once", fmt.Sprint(gp2.MaxGasPerMsgType) == fmt.Sprint(changed.MaxGasPerMsgType), gp2.MaxGasPerMsgType)

	// Restore: the rate in force stays (an epoch boundary may have applied the pending rate), the original one is pending if it differs.
	origRate := orig.TuDecayRate
	if pending != nil {
		origRate = *pending
	}
	res, err = lib.NetCouncil(client, ctx, "restore the trust deposit parameters", &tdtypes.MsgUpdateParams{Signer: council, Params: withRate(origRate), Keys: keys})
	if err != nil {
		return err
	}
	got, gotPending, err = params()
	cur := got
	restore := withRate(cur.TuDecayRate)
	restored = err == nil && res.OK() && got.Equal(restore)
	if cur.TuDecayRate.Equal(origRate) {
		restored = restored && gotPending == nil
	} else {
		restored = restored && gotPending != nil && gotPending.Equal(origRate)
	}
	c.Check("the council restores the parameters; a pending rate equal to the rate in force is cleared", restored, res.Logs, err, got, " pending ", gotPending)
	restored = restored || res.OK()

	// Out-of-range values and the immutable parameters are refused.
	base, _, err := params()
	if err != nil {
		return err
	}
	with := func(set func(*tdtypes.Params)) tdtypes.Params {
		p := tdParamsCopy(base)
		set(&p)
		return p
	}
	tooHigh := tdtypes.MaxTuDecayRate.Add(math.LegacyNewDecWithPrec(1, 18))
	inPlace := base.TuDecayRate.Add(math.LegacyMustNewDecFromStr("0.0005"))
	if inPlace.GT(tdtypes.MaxTuDecayRate) {
		inPlace = base.TuDecayRate.Sub(math.LegacyMustNewDecFromStr("0.0005"))
	}
	invalid := []struct {
		name   string
		params tdtypes.Params
		keys   []string
		want   []string
	}{
		{"main_fiat_currency immutable", with(func(p *tdtypes.Params) {
			p.MainFiatCurrency = "EUR"
			if base.MainFiatCurrency == "EUR" {
				p.MainFiatCurrency = "USD"
			}
		}), []string{"main_fiat_currency"}, []string{tdtypes.ErrImmutableParam.Error(), "main_fiat_currency"}},
		{"tu_peg_value_genesis immutable", with(func(p *tdtypes.Params) { p.TuPegValueGenesis = p.TuPegValueGenesis.MulInt64(10) }), []string{"tu_peg_value_genesis"},
			[]string{tdtypes.ErrImmutableParam.Error(), "tu_peg_value_genesis"}},
		{"epoch_length immutable", with(func(p *tdtypes.Params) { p.EpochLength += time.Minute }), []string{"epoch_length"},
			[]string{tdtypes.ErrImmutableParam.Error(), "epoch_length"}},
		{"vna_total_supply immutable", with(func(p *tdtypes.Params) { p.VnaTotalSupply++ }), []string{"vna_total_supply"},
			[]string{tdtypes.ErrImmutableParam.Error(), "vna_total_supply"}},
		{"trust_deposit_rate above 1 refused", with(func(p *tdtypes.Params) { p.TrustDepositRate = math.LegacyMustNewDecFromStr("1.000000000000000001") }),
			[]string{"trust_deposit_rate"}, []string{tdtypes.ErrInvalidParams.Error(), "trust_deposit_rate"}},
		{"negative vua_reward_rate refused", with(func(p *tdtypes.Params) { p.VuaRewardRate = math.LegacyMustNewDecFromStr("-0.01") }),
			[]string{"vua_reward_rate"}, []string{tdtypes.ErrInvalidParams.Error(), "vua_reward_rate"}},
		{"an update naming no key refused", with(func(p *tdtypes.Params) { p.TuDecayRate = inPlace }), nil,
			[]string{tdtypes.ErrInvalidParams.Error(), "keys must name at least one parameter"}},
		{"an unknown key refused", base, []string{"pending_tu_decay_rate"}, []string{tdtypes.ErrInvalidParams.Error(), "unknown parameter"}},
		{"a key named twice refused", base, []string{"trust_deposit_rate", "trust_deposit_rate"}, []string{tdtypes.ErrInvalidParams.Error(), "named twice"}},
		{"pending tu_decay_rate above 0.01 refused", with(func(p *tdtypes.Params) { p.TuDecayRate = tooHigh }), []string{tdtypes.ParamTuDecayRate},
			[]string{tdtypes.ErrInvalidParams.Error(), "tu_decay_rate"}},
		{"network_gas_price 0 refused", with(func(p *tdtypes.Params) { p.NetworkGasPrice = math.LegacyZeroDec() }), []string{"network_gas_price"},
			[]string{tdtypes.ErrInvalidParams.Error(), "network_gas_price"}},
		{"max_gas_per_msg_type value 0 refused", with(func(p *tdtypes.Params) { p.MaxGasPerMsgType[0].MaxGas = 0 }), []string{"max_gas_per_msg_type"},
			[]string{tdtypes.ErrInvalidParams.Error(), "max_gas_per_msg_type"}},
		{"max_gas_per_msg_type without a VPR message refused", with(func(p *tdtypes.Params) { p.MaxGasPerMsgType = p.MaxGasPerMsgType[1:] }),
			[]string{"max_gas_per_msg_type"}, []string{tdtypes.ErrInvalidParams.Error(), "max_gas_per_msg_type must list"}},
	}
	proposals := make([][]sdk.Msg, len(invalid))
	for i, v := range invalid {
		proposals[i] = []sdk.Msg{&tdtypes.MsgUpdateParams{Signer: council, Params: v.params, Keys: v.keys}}
	}
	results, err := lib.NetCouncilBatch(client, ctx, "invalid trust deposit parameters", proposals...)
	if err != nil {
		return err
	}
	for i, v := range invalid {
		c.Check(v.name, results[i].Refused(v.want...), results[i].Logs)
	}
	after, _, err := params()
	c.Check("refused updates leave the parameters unchanged", err == nil && after.Equal(base), err, after)
	return c.Err()
}
