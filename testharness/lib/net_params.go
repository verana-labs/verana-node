package lib

import (
	"context"
	"fmt"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	dstypes "github.com/verana-labs/verana-node/x/ds/types"
)

// NetDsParams reads the distribution parameters from the module store: the module has no parameters query.
func NetDsParams(client cosmosclient.Client, ctx context.Context) (dstypes.Params, error) {
	var p dstypes.Params
	res, err := client.RPC.ABCIQuery(ctx, "/store/"+dstypes.StoreKey+"/key", dstypes.ParamsKey.Bytes())
	if err != nil {
		return p, err
	}
	if res.Response.Code != 0 || len(res.Response.Value) == 0 {
		return p, fmt.Errorf("ds params: code %d %s", res.Response.Code, res.Response.Log)
	}
	err = client.Context().Codec.Unmarshal(res.Response.Value, &p)
	return p, err
}

// The keys each module's Update Module Parameters accepts: an update writes only the parameters it names.
var (
	CoParamKeys = []string{"corporation_creation_fee"}
	EcParamKeys = []string{"ecosystem_creation_fee"}
	GfParamKeys = []string{"gf_acceptance_grace_min", "gf_document_creation_fee"}
	CsParamKeys = []string{"credential_schema_creation_fee", "credential_schema_schema_max_size",
		"credential_schema_issuer_grantor_accreditation_validity_period_max_days",
		"credential_schema_verifier_grantor_accreditation_validity_period_max_days",
		"credential_schema_issuer_accreditation_validity_period_max_days",
		"credential_schema_verifier_accreditation_validity_period_max_days",
		"credential_schema_holder_accreditation_validity_period_max_days",
		"credential_schema_presentation_validity_period_max_days"}
	AcParamKeys = []string{"accreditation_max_entries_per_participation"}
	DeParamKeys = []string{"vs_account_fee_period"}
	DiParamKeys = []string{"digest_creation_fee"}
	VsParamKeys = []string{"vs_creation_fee", "vid_rotation_max_transition", "vs_max_published_credentials", "vs_max_document_size"}
	XrParamKeys = []string{"twap_window"}
	DsParamKeys = []string{"validator_node_budget", "validator_target_uptime", "validator_min_uptime", "council_budget", "foundation_budget",
		"foundation_account", "vna_holder_max_yield_rate", "unbonding_period", "bonding_enabled"}
)
