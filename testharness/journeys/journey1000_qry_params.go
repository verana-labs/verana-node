package journeys

import (
	"context"
	"fmt"
	"slices"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	gogoproto "github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	"github.com/verana-labs/verana-node/util/iso4217"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func init() {
	Register(Journey{ID: 1000, Area: "qry", Name: "Queries: module parameters, council and network gas price", Run: RunQryParamsJourney})
}

// RunQryParamsJourney covers the List Module Parameters query of every module, Council and Get Network Gas Price,
// over REST and gRPC: the spec's parameter groups, their encodings and their values.
func RunQryParamsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	cctx := client.Context()
	type paramsCase struct {
		mod   string
		keys  []string
		kinds map[string]string
		grpc  func(context.Context) (gogoproto.Message, error)
	}
	cases := []paramsCase{
		{"ac", []string{"accreditation_max_entries_per_participation"}, map[string]string{"params.accreditation_max_entries_per_participation": "u32"},
			func(ctx context.Context) (gogoproto.Message, error) {
				return actypes.NewQueryClient(cctx).Params(ctx, &actypes.QueryParamsRequest{})
			}},
		{"co", []string{"corporation_creation_fee"}, map[string]string{"params.corporation_creation_fee": "u64"},
			func(ctx context.Context) (gogoproto.Message, error) {
				return cotypes.NewQueryClient(cctx).Params(ctx, &cotypes.QueryParamsRequest{})
			}},
		{"cs", []string{"credential_schema_creation_fee", "credential_schema_holder_accreditation_validity_period_max_days", "credential_schema_issuer_accreditation_validity_period_max_days",
			"credential_schema_issuer_grantor_accreditation_validity_period_max_days", "credential_schema_presentation_validity_period_max_days",
			"credential_schema_schema_max_size", "credential_schema_verifier_accreditation_validity_period_max_days",
			"credential_schema_verifier_grantor_accreditation_validity_period_max_days"},
			map[string]string{"params.credential_schema_creation_fee": "u64", "params.credential_schema_schema_max_size": "u64", "params.credential_schema_issuer_grantor_accreditation_validity_period_max_days": "u32",
				"params.credential_schema_verifier_grantor_accreditation_validity_period_max_days": "u32", "params.credential_schema_issuer_accreditation_validity_period_max_days": "u32",
				"params.credential_schema_verifier_accreditation_validity_period_max_days": "u32", "params.credential_schema_holder_accreditation_validity_period_max_days": "u32",
				"params.credential_schema_presentation_validity_period_max_days": "u32"},
			func(ctx context.Context) (gogoproto.Message, error) {
				return cstypes.NewQueryClient(cctx).Params(ctx, &cstypes.QueryParamsRequest{})
			}},
		{"de", []string{"vs_account_fee_period"}, map[string]string{"params.vs_account_fee_period": "dur"},
			func(ctx context.Context) (gogoproto.Message, error) {
				return detypes.NewQueryClient(cctx).Params(ctx, &detypes.QueryParamsRequest{})
			}},
		{"di", []string{"digest_creation_fee"}, map[string]string{"params.digest_creation_fee": "u64"},
			func(ctx context.Context) (gogoproto.Message, error) {
				return ditypes.NewQueryClient(cctx).Params(ctx, &ditypes.QueryParamsRequest{})
			}},
		{"ec", []string{"ecosystem_creation_fee"}, map[string]string{"params.ecosystem_creation_fee": "u64"},
			func(ctx context.Context) (gogoproto.Message, error) {
				return ectypes.NewQueryClient(cctx).Params(ctx, &ectypes.QueryParamsRequest{})
			}},
		{"gf", []string{"gf_acceptance_grace_min", "gf_document_creation_fee"}, map[string]string{"params.gf_acceptance_grace_min": "dur", "params.gf_document_creation_fee": "u64",
			"council_account": "addr", "network_governance_framework_versions": "u64s", "ngf_acceptance_deadline": "time?", "ngf_version": "u32", "vpr_id": "str"},
			func(ctx context.Context) (gogoproto.Message, error) {
				return gftypes.NewQueryClient(cctx).Params(ctx, &gftypes.QueryParamsRequest{})
			}},
		{"td", []string{"epoch_length", "main_fiat_currency", "max_gas_per_msg_type", "network_gas_price", "trust_deposit_rate", "tu_decay_rate",
			"tu_peg_value_genesis", "vna_total_supply", "vua_reward_rate"},
			map[string]string{"params.trust_deposit_rate": "dec", "params.main_fiat_currency": "str", "params.tu_peg_value_genesis": "dec", "params.tu_decay_rate": "dec",
				"params.epoch_length": "dur", "params.vua_reward_rate": "dec", "params.vna_total_supply": "u64", "params.network_gas_price": "dec",
				"params.max_gas_per_msg_type.0.msg_type_url": "str", "params.max_gas_per_msg_type.0.max_gas": "u64", "pending_tu_decay_rate": "dec?"},
			func(ctx context.Context) (gogoproto.Message, error) {
				return tdtypes.NewQueryClient(cctx).Params(ctx, &tdtypes.QueryParamsRequest{})
			}},
		{"vs", []string{"vid_rotation_max_transition", "vs_creation_fee", "vs_max_document_size", "vs_max_published_credentials"},
			map[string]string{"params.vs_creation_fee": "u64", "params.vid_rotation_max_transition": "dur", "params.vs_max_published_credentials": "u64", "params.vs_max_document_size": "u64"},
			func(ctx context.Context) (gogoproto.Message, error) {
				return vstypes.NewQueryClient(cctx).Params(ctx, &vstypes.QueryParamsRequest{})
			}},
		{"xr", []string{"twap_window"}, map[string]string{"params.twap_window": "dur"},
			func(ctx context.Context) (gogoproto.Message, error) {
				return xrtypes.NewQueryClient(cctx).Params(ctx, &xrtypes.QueryParamsRequest{})
			}},
	}
	answers := map[string]*lib.QryResponse{}
	for _, pc := range cases {
		r, err := lib.QryGet(ctx, "/"+pc.mod+"/v1/params", nil)
		if err != nil {
			return err
		}
		answers[pc.mod] = r
		c.Check(pc.mod+" params: 200 JSON over REST", r.OK(), r)
		keys := lib.QryKeys(r.At("params"))
		want := slices.Clone(pc.keys)
		slices.Sort(want)
		c.Check(pc.mod+" params: exactly the spec's parameter group", slices.Equal(keys, want), keys, " != ", want)
		c.Check(pc.mod+" params: field encodings", len(lib.QryKinds(r.JSON, pc.kinds)) == 0, lib.QryKinds(r.JSON, pc.kinds))
		c.Check(pc.mod+" params: snake_case keys", len(lib.QryNonSnake(r.JSON)) == 0, lib.QryNonSnake(r.JSON))
		err = lib.QrySameAsGRPC(client, ctx, r, pc.grpc)
		c.Check(pc.mod+" params: REST equals gRPC", err == nil, err)
	}

	// Trust deposit values [MOD-TD-QRY-2], GLO.
	td := answers["td"]
	fiat := td.Str("params.main_fiat_currency")
	exp, iso := iso4217.MinorUnits(fiat)
	peg, _ := math.LegacyNewDecFromStr(td.Str("params.tu_peg_value_genesis"))
	c.Check("main_fiat_currency is an ISO-4217 code", iso, fiat)
	c.Check("tu_peg_value_genesis is 10^e of the main fiat currency", iso && peg.Equal(math.LegacyNewDecFromInt(math.NewIntWithDecimal(1, int(exp)))), peg)
	for _, k := range []string{"trust_deposit_rate", "tu_decay_rate", "vua_reward_rate"} {
		d, err := math.LegacyNewDecFromStr(td.Str("params." + k))
		c.Check(k+" is a rate in [0, 1]", err == nil && !d.IsNegative() && d.LTE(math.LegacyOneDec()), td.Str("params."+k))
	}
	epochLength, err := time.ParseDuration(td.Str("params.epoch_length"))
	c.Check("epoch_length is positive", err == nil && epochLength > 0, td.Str("params.epoch_length"))
	twap, err := time.ParseDuration(answers["xr"].Str("params.twap_window"))
	c.Check("twap_window is strictly positive", err == nil && twap > 0, twap)
	grace, err := time.ParseDuration(answers["gf"].Str("params.gf_acceptance_grace_min"))
	c.Check("gf_acceptance_grace_min is positive", err == nil && grace > 0, grace)
	feePeriod, err := time.ParseDuration(answers["de"].Str("params.vs_account_fee_period"))
	c.Check("vs_account_fee_period is positive", err == nil && feePeriod > 0, feePeriod)
	vprID := answers["gf"].Str("vpr_id")
	c.Check("vpr_id is the identifier of the chain", vprID != "", vprID)

	// Network governance group [MOD-GF-QRY-3-1]: ngf_version is the last listed version whose active_since is set.
	gf := answers["gf"]
	ids := lib.QryU64s(gf.At("network_governance_framework_versions"))
	var inForce uint32
	for _, id := range ids {
		v, err := gftypes.NewQueryClient(cctx).GetGovernanceFrameworkVersion(lib.QryAtHeight(ctx, gf.Height), &gftypes.QueryGetGovernanceFrameworkVersionRequest{Id: id})
		c.Check(fmt.Sprintf("network version %d is a version of no ecosystem and no corporation", id), err == nil && v.Version.EcosystemId == 0 && v.Version.CorporationId == 0, err)
		if err == nil && v.Version.ActiveSince != nil {
			inForce = v.Version.Version
		}
	}
	c.Check("network framework versions listed", len(ids) > 0, ids)
	c.Check("ngf_version is the version in force", inForce > 0 && lib.QryU64(gf.At("ngf_version")) == uint64(inForce), gf.At("ngf_version"), " != ", inForce)

	// Council: the council account, its group and seats.
	council, err := lib.QryGet(ctx, "/poa/v1/council", nil)
	if err != nil {
		return err
	}
	c.Check("council: 200 JSON over REST", council.OK(), council)
	kinds := map[string]string{"authority": "addr", "group_id": "u64", "members.0": "addr"}
	c.Check("council: field encodings", len(lib.QryKinds(council.JSON, kinds)) == 0, lib.QryKinds(council.JSON, kinds))
	c.Check("council: snake_case keys", len(lib.QryNonSnake(council.JSON)) == 0, lib.QryNonSnake(council.JSON))
	err = lib.QrySameAsGRPC(client, ctx, council, func(ctx context.Context) (gogoproto.Message, error) {
		return poatypes.NewQueryClient(cctx).Council(ctx, &poatypes.QueryCouncilRequest{})
	})
	c.Check("council: REST equals gRPC", err == nil, err)
	c.Check("council authority is gf council_account", council.Str("authority") == gf.Str("council_account") && council.Str("authority") == lib.CouncilAuthority(),
		council.Str("authority"), " != ", gf.Str("council_account"))
	gq := group.NewQueryClient(cctx)
	at := lib.QryAtHeight(ctx, council.Height)
	info, err := gq.GroupPolicyInfo(at, &group.QueryGroupPolicyInfoRequest{Address: council.Str("authority")})
	c.Check("council group_id is the group of the council policy", err == nil && info.Info.GroupId == council.U64("group_id"), err)
	var groupMembers []string
	if gm, err := gq.GroupMembers(at, &group.QueryGroupMembersRequest{GroupId: council.U64("group_id")}); err == nil {
		for _, m := range gm.Members {
			groupMembers = append(groupMembers, m.Member.Address)
		}
	}
	members := qryStrings(council.At("members"))
	slices.Sort(groupMembers)
	sortedMembers := slices.Clone(members)
	slices.Sort(sortedMembers)
	c.Check("council members are the members of its group", len(members) >= 1 && slices.Equal(sortedMembers, groupMembers), members, " != ", groupMembers)
	for _, m := range members {
		_, err := gq.GroupPolicyInfo(at, &group.QueryGroupPolicyInfoRequest{Address: m})
		c.Check("council member "+m+" is a group policy account", err == nil, err)
	}
	sq := stakingtypes.NewQueryClient(cctx)
	bonded := func(addr string) bool {
		bz, err := sdk.GetFromBech32(addr, "verana")
		if err != nil {
			return false
		}
		v, err := sq.Validator(at, &stakingtypes.QueryValidatorRequest{ValidatorAddr: sdk.MustBech32ifyAddressBytes("veranavaloper", bz)})
		return err == nil && v.Validator.IsBonded()
	}
	without := qryStrings(council.At("members_without_validator"))
	for _, m := range members {
		c.Check("members_without_validator lists "+m+" iff it has no bonded validator", slices.Contains(without, m) == !bonded(m))
	}
	for _, m := range without {
		c.Check("members_without_validator are members", slices.Contains(members, m), m)
	}
	for _, v := range qryStrings(council.At("validators_without_seat")) {
		c.Check("validators_without_seat are validators without a seat", !slices.Contains(members, v) && lib.QryKind(v, "addr"), v)
	}

	// Get Network Gas Price [MOD-TD-QRY-3], NET-FEE-1.
	gp, err := lib.QryGet(ctx, "/td/v1/gas-price", nil)
	if err != nil {
		return err
	}
	c.Check("gas price: 200 JSON over REST", gp.OK(), gp)
	kinds = map[string]string{"network_gas_price": "dec", "network_gas_price_native": "dec", "epoch": "u64", "epoch_ends": "time",
		"max_gas_per_msg_type.0.msg_type_url": "str", "max_gas_per_msg_type.0.max_gas": "u64"}
	c.Check("gas price: field encodings", len(lib.QryKinds(gp.JSON, kinds)) == 0, lib.QryKinds(gp.JSON, kinds))
	c.Check("gas price: snake_case keys", len(lib.QryNonSnake(gp.JSON)) == 0, lib.QryNonSnake(gp.JSON))
	err = lib.QrySameAsGRPC(client, ctx, gp, func(ctx context.Context) (gogoproto.Message, error) {
		return tdtypes.NewQueryClient(cctx).GetNetworkGasPrice(ctx, &tdtypes.QueryGetNetworkGasPriceRequest{})
	})
	c.Check("gas price: REST equals gRPC", err == nil, err)
	tdNow, err := tdtypes.NewQueryClient(cctx).Params(lib.QryAtHeight(ctx, gp.Height), &tdtypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	price, _ := math.LegacyNewDecFromStr(gp.Str("network_gas_price"))
	native, _ := math.LegacyNewDecFromStr(gp.Str("network_gas_price_native"))
	c.Check("network_gas_price is GlobalVariables.network_gas_price", price.Equal(tdNow.Params.NetworkGasPrice), price, " != ", tdNow.Params.NetworkGasPrice)
	same := gp.Len("max_gas_per_msg_type") == len(tdNow.Params.MaxGasPerMsgType)
	for i, e := range tdNow.Params.MaxGasPerMsgType {
		same = same && gp.Str(fmt.Sprintf("max_gas_per_msg_type.%d.msg_type_url", i)) == e.MsgTypeUrl &&
			gp.U64(fmt.Sprintf("max_gas_per_msg_type.%d.max_gas", i)) == e.MaxGas
	}
	c.Check("max_gas_per_msg_type is GlobalVariables.max_gas_per_msg_type", same)
	c.Check("network_gas_price_native is positive", native.IsPositive(), native)
	block, err := client.RPC.Block(ctx, &gp.Height)
	if err != nil {
		return err
	}
	ends := lib.QryTime(gp.At("epoch_ends"))
	start := ends.Add(-tdNow.Params.EpochLength)
	c.Check("epoch_ends is the end of the epoch holding the block", !block.Block.Time.Before(start) && block.Block.Time.Before(ends), block.Block.Time, " not in [", start, ", ", ends, ")")
	xrg, err := xrtypes.NewQueryClient(cctx).GetExchangeRate(lib.QryAtHeight(ctx, gp.Height), &xrtypes.QueryGetExchangeRateRequest{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: fiat, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: tdtypes.BondDenom})
	if err != nil {
		return err
	}
	if gp.U64("epoch") == 0 && !xrg.ExchangeRate.Updated.After(start) {
		scale := math.LegacyNewDecFromInt(math.NewIntWithDecimal(1, int(xrg.ExchangeRate.RateScale)))
		want := tdNow.Params.NetworkGasPrice.MulInt(math.NewIntFromUint64(xrg.ExchangeRate.Rate)).Quo(scale)
		c.Check("network_gas_price_native is network_gas_price × rate / 10^rate_scale in the first epoch", native.Sub(want).Abs().LTE(math.LegacyNewDecWithPrec(1, 18)),
			native, " != ", want)
	} else {
		fmt.Printf("ℹ️  epoch %d, rate updated %s: the first-epoch price formula is not checked\n", gp.U64("epoch"), xrg.ExchangeRate.Updated)
	}
	return c.Err()
}

// qryStrings reads a JSON array of strings.
func qryStrings(v any) []string {
	a, _ := v.([]any)
	out := make([]string, 0, len(a))
	for _, x := range a {
		s, _ := x.(string)
		out = append(out, s)
	}
	return out
}
