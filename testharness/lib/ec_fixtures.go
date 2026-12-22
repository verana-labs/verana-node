package lib

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// EcSchemaDoc returns a valid JSON Schema object titled title, as a map to adjust before EcJSON.
func EcSchemaDoc(title string) map[string]any {
	return map[string]any{
		"$schema":     "https://json-schema.org/draft/2020-12/schema",
		"title":       title,
		"description": title + " credential",
		"type":        "object",
		"properties": map[string]any{
			"credentialSubject": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":   map[string]any{"type": "string", "format": "uri"},
					"name": map[string]any{"type": "string", "minLength": 1, "maxLength": 256},
				},
				"required": []any{"id"},
			},
		},
	}
}

// EcJSON returns v marshalled as JSON.
func EcJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// EcSchemaMsg returns a valid Create Credential Schema message for ecosystem ecoID signed by the delegate of c:
// a SERVICE schema presented on request, W3C JSON-LD anchored by digest, open onboarding, priced in uvna,
// no validity period.
func EcSchemaMsg(c *Corporation, ecoID uint64) *cstypes.MsgCreateCredentialSchema {
	none := func() *cstypes.OptionalUInt32 { return &cstypes.OptionalUInt32{Value: 0} }
	msg := &cstypes.MsgCreateCredentialSchema{
		Corporation: c.Policy, Signer: c.DelegateAddr, EcosystemId: ecoID,
		JsonSchema:                                 EcJSON(EcSchemaDoc(fmt.Sprintf("Credential%d", time.Now().UnixNano()))),
		IssuerGrantorAccreditationValidityPeriod:   none(),
		VerifierGrantorAccreditationValidityPeriod: none(),
		IssuerAccreditationValidityPeriod:          none(),
		VerifierAccreditationValidityPeriod:        none(),
		HolderAccreditationValidityPeriod:          none(),
		IssuerOnboardingMode:                       uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN),
		VerifierOnboardingMode:                     uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN),
		HolderOnboardingMode:                       uint32(cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS),
		PricingAssetType:                           uint32(cstypes.PricingAssetType_COIN),
		PricingAsset:                               "uvna",
		DigestAlgorithm:                            "sha384",
	}
	setServiceDeclarations(msg)
	return msg
}

// EcSendSchema sends msg through the delegate of c and returns the id of the new schema.
func EcSendSchema(client cosmosclient.Client, ctx context.Context, c *Corporation, msg *cstypes.MsgCreateCredentialSchema) (uint64, Events, error) {
	evs, err := c.Send(client, ctx, msg)
	if err != nil {
		return 0, evs, err
	}
	id, err := evs.First(cstypes.EventTypeCreateCredentialSchema).ID("schema_id")
	return id, evs, err
}

// EcCouncilProposal has every council seat of the keyring vote yes on msgs, executes the proposal and
// returns its executor result with the logs and the events of the execution.
func EcCouncilProposal(client cosmosclient.Client, ctx context.Context, title string, msgs ...sdk.Msg) (group.ProposalExecutorResult, string, Events, error) {
	id, evs, _, err := CouncilDecide(client, ctx, title, msgs...)
	if err != nil {
		return 0, "", nil, err
	}
	exec := evs.First("cosmos.group.v1.EventExec")
	switch exec["result"] {
	case group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String():
		return group.PROPOSAL_EXECUTOR_RESULT_SUCCESS, exec["logs"], evs, nil
	case group.PROPOSAL_EXECUTOR_RESULT_FAILURE.String():
		return group.PROPOSAL_EXECUTOR_RESULT_FAILURE, exec["logs"], evs, nil
	}
	return 0, "", nil, fmt.Errorf("council proposal %d never ran: %s", id, exec["result"])
}

// EcRestURL is the REST API of the node: NODE_REST, else NODE_RPC on port 1317.
func EcRestURL() string {
	if v := os.Getenv("NODE_REST"); v != "" {
		return strings.TrimSuffix(v, "/")
	}
	u, err := url.Parse(os.Getenv("NODE_RPC"))
	if err != nil || u.Host == "" {
		return "http://localhost:1317"
	}
	return u.Scheme + "://" + u.Hostname() + ":1317"
}

// EcRestGet GETs path of the REST API and returns the status, the content type and the body.
func EcRestGet(ctx context.Context, path string) (int, string, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, EcRestURL()+path, nil)
	if err != nil {
		return 0, "", nil, err
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return 0, "", nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), body, err
}

// EcModuleAddress returns the bech32 account of module name.
func EcModuleAddress(name string) string {
	return sdk.MustBech32ifyAddressBytes(addressPrefix, authtypes.NewModuleAddress(name))
}

// EcCreationDeposit is ecosystem_creation_deposit priced in the native denom at the block rate.
func EcCreationDeposit(client cosmosclient.Client, ctx context.Context) (math.Int, error) {
	p, err := vstypes.NewQueryClient(client.Context()).Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil {
		return math.Int{}, err
	}
	if p.Params.EcosystemCreationDeposit == 0 {
		return math.ZeroInt(), nil
	}
	fiat, err := MainFiatCurrency(client, ctx)
	if err != nil {
		return math.Int{}, err
	}
	return NativePrice(client, ctx, cstypes.PricingAssetType_FIAT, fiat, math.NewIntFromUint64(p.Params.EcosystemCreationDeposit))
}

// EcTransferred reports whether evs hold a bank transfer of amount from sender to recipient.
func EcTransferred(evs Events, sender, recipient string, amount sdk.Coins) bool {
	for _, e := range evs.Of("transfer") {
		if e["sender"] == sender && e["recipient"] == recipient && e["amount"] == amount.String() {
			return true
		}
	}
	return false
}

// EcController creates corporation name with an ecosystem of its own; its delegate may create, update and
// archive the schemas of the ecosystem, and send msgTypes.
func EcController(client cosmosclient.Client, ctx context.Context, name string, msgTypes ...detypes.MsgType) (*Corporation, uint64, error) {
	c, err := NewCorporation(client, ctx, name, append([]detypes.MsgType{
		detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM,
		detypes.MsgType_MSG_TYPE_CREATE_CREDENTIAL_SCHEMA,
		detypes.MsgType_MSG_TYPE_UPDATE_CREDENTIAL_SCHEMA,
		detypes.MsgType_MSG_TYPE_ARCHIVE_CREDENTIAL_SCHEMA,
	}, msgTypes...)...)
	if err != nil {
		return nil, 0, err
	}
	eco, err := c.CreateEcosystem(client, ctx)
	return c, eco, err
}

// EcChainID returns the chain id of the node.
func EcChainID(client cosmosclient.Client, ctx context.Context) (string, error) {
	s, err := client.RPC.Status(ctx)
	if err != nil {
		return "", err
	}
	return s.NodeInfo.Network, nil
}

// EcCanonical returns the JCS form the registry stores for schema doc as schema id of chain: doc with its
// $id set, keys sorted, no whitespace. doc holds no string that JSON escapes differently from JCS.
func EcCanonical(doc map[string]any, chain string, id uint64) string {
	d := make(map[string]any, len(doc)+1)
	for k, v := range doc {
		d[k] = v
	}
	d["$id"] = fmt.Sprintf("vpr:verana:%s:cs:%d", chain, id)
	return EcJSON(d)
}

// EcGetSchema returns schema id, failing the journey when the query fails.
func (c *Checks) EcGetSchema(client cosmosclient.Client, ctx context.Context, id uint64) cstypes.CredentialSchema {
	r, err := cstypes.NewQueryClient(client.Context()).GetCredentialSchema(ctx, &cstypes.QueryGetCredentialSchemaRequest{Id: id})
	if err != nil {
		c.Check("query credential schema", false, err)
		return cstypes.CredentialSchema{}
	}
	return r.Schema
}
