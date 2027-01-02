package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/cosmos-sdk/x/authz"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/verana-labs/cosmos-group"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// GenesisState of the blockchain is represented here as a map of raw json
// messages key'd by a identifier string.
// The identifier is used to determine which module genesis information belongs
// to so it may be appropriately routed during init chain.
// Within this application default genesis information is retrieved from
// the ModuleBasicManager which populates json from each BasicModule
// object provided to it during init.
type GenesisState map[string]json.RawMessage

// BlockMaxGas is the consensus block gas limit of a first genesis, the limit v0.10.7 set on the v4 networks.
const BlockMaxGas int64 = 100_000_000

// requiredNumbers are the number parameters every genesis state names [GLO]: 0 is a value of most of them.
var requiredNumbers = []struct{ module, key string }{
	{cotypes.ModuleName, "corporation_creation_fee"},
	{ectypes.ModuleName, "ecosystem_creation_fee"},
	{cstypes.ModuleName, "credential_schema_creation_fee"},
	{gftypes.ModuleName, "gf_document_creation_fee"},
	{ditypes.ModuleName, "digest_creation_fee"},
	{vstypes.ModuleName, "vs_creation_fee"},
	{vstypes.ModuleName, "vs_max_published_credentials"},
	{vstypes.ModuleName, "vs_max_document_size"},
}

// checkRequiredNumbers refuses a genesis state in which one of them is absent or is not a number from 0 up. The check
// reads the raw JSON, because an absent field would otherwise decode as 0.
func checkRequiredNumbers(state GenesisState) error {
	for _, f := range requiredNumbers {
		var gs struct {
			Params map[string]json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(state[f.module], &gs); err != nil {
			return errorsmod.Wrapf(sdkerrors.ErrInvalidRequest, "genesis state of %s: %s must be present: %v", f.module, f.key, err)
		}
		raw, ok := gs.Params[f.key]
		if !ok || string(raw) == "null" {
			return errorsmod.Wrapf(sdkerrors.ErrInvalidRequest, "genesis state of %s: params.%s must be present", f.module, f.key)
		}
		if _, err := strconv.ParseUint(strings.Trim(string(raw), `"`), 10, 64); err != nil {
			return errorsmod.Wrapf(sdkerrors.ErrInvalidRequest, "genesis state of %s: params.%s must be a number greater than or equal to 0, got %s", f.module, f.key, raw)
		}
	}
	return nil
}

// namesVprID reports whether the genesis state names vpr_id: the first genesis may leave it to be derived from its chain
// id, an export carries it whatever chain id it takes.
func namesVprID(appState []byte) (bool, error) {
	var state map[string]struct {
		NetworkGovernance struct {
			VprID string `json:"vpr_id"`
		} `json:"network_governance"`
	}
	if err := json.Unmarshal(appState, &state); err != nil {
		return false, err
	}
	return state[gftypes.ModuleName].NetworkGovernance.VprID != "", nil
}

// prepareGenesis runs before every module's genesis: it refuses a genesis state without every required number, an export
// without the time of its last block or a genesis time before it, and drops the x/feegrant allowances and x/authz grants
// that expire by the genesis time, which their modules cannot import.
func (app *App) prepareGenesis(ctx sdk.Context, req *abci.RequestInitChain) error {
	var state GenesisState
	if err := json.Unmarshal(req.AppStateBytes, &state); err != nil {
		return err
	}
	if err := checkRequiredNumbers(state); err != nil {
		return err
	}
	now := ctx.BlockTime()
	if bz, ok := state[tdtypes.ModuleName]; ok {
		var td tdtypes.GenesisState
		if err := app.appCodec.UnmarshalJSON(bz, &td); err != nil {
			return err
		}
		// an export below height 2 is left to finishGenesis, which refuses the height
		if td.NetworkGasPriceNative != nil && req.InitialHeight > 1 && (td.LastBlockTime == nil || td.LastBlockTime.IsZero()) {
			return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "an exported genesis carries last_block_time, the time of the last block of the exported state")
		}
		if td.LastBlockTime != nil && now.Before(*td.LastBlockTime) {
			return errorsmod.Wrapf(sdkerrors.ErrInvalidRequest, "genesis_time %s is before last_block_time %s, the time of the last block of the exported state",
				now.Format(time.RFC3339Nano), td.LastBlockTime.Format(time.RFC3339Nano))
		}
	}
	allowances, err := app.dropExpiredAllowances(state, now)
	if err != nil {
		return err
	}
	grants, err := app.dropExpiredGrants(state, now)
	if err != nil {
		return err
	}
	if allowances+grants == 0 {
		return nil
	}
	app.Logger().Info("dropped fee allowances and authz grants that expire at or before the genesis time", "allowances", allowances, "grants", grants)
	req.AppStateBytes, err = json.Marshal(state)
	return err
}

// dropExpiredAllowances drops the x/feegrant allowances that expire by now and returns their number.
func (app *App) dropExpiredAllowances(state GenesisState, now time.Time) (int, error) {
	bz, ok := state[feegrant.ModuleName]
	if !ok {
		return 0, nil
	}
	var fg feegrant.GenesisState
	if err := app.appCodec.UnmarshalJSON(bz, &fg); err != nil {
		return 0, err
	}
	kept := make([]feegrant.Grant, 0, len(fg.Allowances))
	for _, g := range fg.Allowances {
		allowance, err := g.GetGrant()
		if err != nil {
			return 0, err
		}
		exp, err := allowance.ExpiresAt()
		if err != nil {
			return 0, err
		}
		if exp == nil || exp.After(now) {
			kept = append(kept, g)
		}
	}
	dropped := len(fg.Allowances) - len(kept)
	if dropped == 0 {
		return 0, nil
	}
	fg.Allowances = kept
	var err error
	state[feegrant.ModuleName], err = app.appCodec.MarshalJSON(&fg)
	return dropped, err
}

// dropExpiredGrants drops the x/authz grants that expire by now and returns their number.
func (app *App) dropExpiredGrants(state GenesisState, now time.Time) (int, error) {
	bz, ok := state[authz.ModuleName]
	if !ok {
		return 0, nil
	}
	var az authz.GenesisState
	if err := app.appCodec.UnmarshalJSON(bz, &az); err != nil {
		return 0, err
	}
	kept := make([]authz.GrantAuthorization, 0, len(az.Authorization))
	for _, g := range az.Authorization {
		if g.Expiration == nil || g.Expiration.After(now) {
			kept = append(kept, g)
		}
	}
	dropped := len(az.Authorization) - len(kept)
	if dropped == 0 {
		return 0, nil
	}
	az.Authorization = kept
	var err error
	state[authz.ModuleName], err = app.appCodec.MarshalJSON(&az)
	return dropped, err
}

// finishGenesis runs after every module's genesis. A genesis that carries network_gas_price_native is an export [TUG],
// which starts above height 1.
func (app *App) finishGenesis(ctx sdk.Context, namedVprID bool) error {
	if err := app.createModuleAccounts(ctx); err != nil {
		return err
	}
	exported, err := app.TrustdepositKeeper.NetworkGasPriceNative.Has(ctx)
	if err != nil {
		return err
	}
	if exported && ctx.BlockHeight() <= 1 {
		return errorsmod.Wrap(sdkerrors.ErrInvalidHeight, "a genesis that carries network_gas_price_native is an export, whose initial_height is above 1")
	}
	if err := app.TrustdepositKeeper.InitNetworkGasPriceNative(ctx); err != nil {
		return err
	}
	if err := app.assertGenesisCouncil(ctx, exported); err != nil {
		return err
	}
	if err := app.assertGenesisReferences(ctx); err != nil {
		return err
	}
	if err := app.assertGenesisVerifiableServices(ctx); err != nil {
		return err
	}
	if err := app.assertGenesisEntities(ctx); err != nil {
		return err
	}
	if exported {
		if !namedVprID {
			return errorsmod.Wrap(gftypes.ErrInvalidVprID, "an exported genesis carries vpr_id")
		}
		return app.assertExportedGenesis(ctx)
	}
	return app.assertFirstGenesis(ctx)
}

// createModuleAccounts creates every module account, so that a plain send cannot leave a base account at one.
func (app *App) createModuleAccounts(ctx sdk.Context) error {
	for _, p := range moduleAccPerms {
		acc := app.AccountKeeper.GetAccount(ctx, authtypes.NewModuleAddress(p.Account))
		if acc == nil {
			app.AccountKeeper.GetModuleAccount(ctx, p.Account)
			continue
		}
		macc, ok := acc.(sdk.ModuleAccountI)
		if !ok || macc.GetName() != p.Account ||
			!slices.Equal(slices.Sorted(slices.Values(macc.GetPermissions())), slices.Sorted(slices.Values(p.Permissions))) {
			return fmt.Errorf("the account at %s is not the %s module account with permissions %v", acc.GetAddress(), p.Account, p.Permissions)
		}
	}
	return nil
}

// assertGenesisReferences checks what any genesis resolves: corporations' own vs_id (when set) and admin, ecosystems'
// vs_id, the NGF in force and no acceptance of a later version.
func (app *App) assertGenesisReferences(ctx sdk.Context) error {
	if err := app.CoKeeper.WalkCorporations(ctx, func(co cotypes.Corporation) (bool, error) {
		if err := app.assertCorporationAdmin(ctx, co); err != nil {
			return true, err
		}
		if co.VsId == 0 {
			return false, nil
		}
		owner, err := app.VsKeeper.GetVerifiableServiceCorporationID(ctx, co.VsId)
		if err != nil {
			return true, fmt.Errorf("corporation %d: vs_id %d: %w", co.Id, co.VsId, err)
		}
		if owner != co.Id {
			return true, fmt.Errorf("corporation %d: vs_id %d is owned by corporation %d", co.Id, co.VsId, owner)
		}
		return false, nil
	}); err != nil {
		return err
	}
	if err := app.EcosystemKeeper.Ecosystem.Walk(ctx, nil, func(id uint64, e ectypes.EcosystemRecord) (bool, error) {
		if _, err := app.VsKeeper.GetVerifiableServiceCorporationID(ctx, e.VsId); err != nil {
			return true, fmt.Errorf("ecosystem %d: vs_id %d: %w", id, e.VsId, err)
		}
		return false, nil
	}); err != nil {
		return err
	}
	inForce, err := app.GfKeeper.NetworkGFVersionInForce(ctx)
	if err != nil {
		return err
	}
	return app.CoKeeper.WalkCorporations(ctx, func(co cotypes.Corporation) (bool, error) {
		if co.AcceptedNgfVersion > inForce {
			return true, errorsmod.Wrapf(gftypes.ErrInvalidVersion, "corporation %d: accepted_ngf_version %d is above version %d of the network governance framework in force",
				co.Id, co.AcceptedNgfVersion, inForce)
		}
		return false, nil
	})
}

// assertExportedGenesis checks that the next epoch can price gas [NET-FEE-1] and that nothing was minted.
func (app *App) assertExportedGenesis(ctx sdk.Context) error {
	if _, _, err := app.XrKeeper.LastGenesisRate(ctx); err != nil {
		return fmt.Errorf("the genesis exchange rate entry is required: %w", err)
	}
	supply, total := app.nativeSupply(ctx)
	if supply.GT(total) {
		return fmt.Errorf("%s supply %s exceeds vna_total_supply %s", tdtypes.BondDenom, supply, total)
	}
	return nil
}

// assertFirstGenesis checks what the first genesis of a network holds [GLO, TUG, XRG, NGG, GCO].
func (app *App) assertFirstGenesis(ctx sdk.Context) error {
	td := app.TrustdepositKeeper
	pending, err := td.PendingTuDecayRate.Has(ctx)
	if err != nil {
		return err
	}
	closed, err := td.LastClosedEpoch.Has(ctx)
	if err != nil {
		return err
	}
	origin, err := td.EpochOrigin.Get(ctx)
	if err != nil {
		return err
	}
	peg, err := td.TuPegValue.Get(ctx)
	if err != nil {
		return err
	}
	vprID, err := app.GfKeeper.VprID(ctx)
	if err != nil {
		return err
	}
	if want, err := gftypes.VprIDFromChainID(ctx.ChainID()); err != nil || vprID != want {
		return errorsmod.Wrapf(gftypes.ErrInvalidVprID, "the vpr_id of a first genesis is its chain id without the -<n> ending, %q, got %q", want, vprID)
	}
	if pending || closed || origin != ctx.BlockTime().Unix() || !peg.Equal(td.GetParams(ctx).TuPegValueGenesis) {
		return errors.New("a first genesis starts the index: tu_peg_value is tu_peg_value_genesis, no tu_decay_rate is pending, no epoch is closed and epoch_origin is the genesis time")
	}
	if supply, total := app.nativeSupply(ctx); !supply.Equal(total) {
		return fmt.Errorf("%s supply %s is not vna_total_supply %s", tdtypes.BondDenom, supply, total)
	}
	if err := app.XrKeeper.CheckFirstGenesis(ctx); err != nil {
		return err
	}
	updated, err := app.XrKeeper.GenesisRateUpdated(ctx)
	if err != nil {
		return err
	}
	if updated.After(ctx.BlockTime()) {
		return errorsmod.Wrapf(xrtypes.ErrInvalidRequest, "the genesis exchange rate entry is updated at %s, after the genesis time", updated)
	}
	if block := app.GetConsensusParams(ctx).Block; block == nil || block.MaxGas <= 0 {
		return errorsmod.Wrap(sdkerrors.ErrInvalidGasLimit, "a first genesis sets consensus block max_gas above 0")
	}
	if err := app.assertNoDistributionCounters(ctx); err != nil {
		return err
	}

	ng, err := app.GfKeeper.NetworkGovernance.Get(ctx)
	if err != nil {
		return err
	}
	if len(ng.NetworkGovernanceFrameworkVersions) != 1 {
		return fmt.Errorf("network_governance_framework_versions must list only version 1 of the network governance framework, got %v", ng.NetworkGovernanceFrameworkVersions)
	}
	if ng.NgfAcceptanceDeadline != nil {
		return errors.New("ngf_acceptance_deadline of a first genesis is null")
	}
	ngf, err := app.GfKeeper.GFVersion.Get(ctx, ng.NetworkGovernanceFrameworkVersions[0])
	if err != nil {
		return err
	}
	if err := app.assertGenesisVersion(ctx, ngf); err != nil {
		return fmt.Errorf("the network governance framework %w", err)
	}
	if err := app.assertNoPlaceholderDocument(ctx, ngf.Id); err != nil {
		return err
	}

	return app.CoKeeper.WalkCorporations(ctx, func(co cotypes.Corporation) (bool, error) {
		err := app.assertGenesisCorporation(ctx, co)
		return err != nil, err
	})
}

// assertGenesisCorporation checks that a genesis corporation is complete and can pass proposals [GCO, NGG].
func (app *App) assertGenesisCorporation(ctx sdk.Context, co cotypes.Corporation) error {
	if co.ActiveVersion != 1 || co.AcceptedNgfVersion != 1 {
		return fmt.Errorf("corporation %d must have active_version 1 and accepted_ngf_version 1", co.Id)
	}
	if co.VsId == 0 {
		return fmt.Errorf("corporation %d must have a vs_id", co.Id)
	}
	policy, err := app.GroupKeeper.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: co.PolicyAddress})
	if err != nil {
		return err
	}
	decision, err := policy.Info.GetDecisionPolicy()
	if err != nil {
		return err
	}
	if err := checkCorporationWindows(decision); err != nil {
		return fmt.Errorf("corporation %d: %w", co.Id, err)
	}
	id, err := app.GfKeeper.GFVersionByCorporation.Get(ctx, collections.Join(co.Id, uint32(1)))
	if errors.Is(err, collections.ErrNotFound) {
		return fmt.Errorf("corporation %d has no governance framework version 1", co.Id)
	}
	if err != nil {
		return err
	}
	gfv, err := app.GfKeeper.GFVersion.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := app.assertGenesisVersion(ctx, gfv); err != nil {
		return fmt.Errorf("governance framework of corporation %d %w", co.Id, err)
	}
	return nil
}

// assertCorporationAdmin checks that the policy address administers its own group and group policy.
func (app *App) assertCorporationAdmin(ctx sdk.Context, co cotypes.Corporation) error {
	policy, err := app.GroupKeeper.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: co.PolicyAddress})
	if err != nil {
		return fmt.Errorf("corporation %d has no group policy: %w", co.Id, err)
	}
	info, err := app.GroupKeeper.GroupInfo(ctx, &group.QueryGroupInfoRequest{GroupId: policy.Info.GroupId})
	if err != nil {
		return err
	}
	if !app.isPolicy(policy.Info.Admin, co.PolicyAddress) || !app.isPolicy(info.Info.Admin, co.PolicyAddress) {
		return fmt.Errorf("corporation %d must administer its own group and group policy", co.Id)
	}
	return nil
}

// assertGenesisVersion checks that gfv is a version 1, active since the genesis time in whole seconds, with a document.
func (app *App) assertGenesisVersion(ctx sdk.Context, gfv gftypes.GovernanceFrameworkVersion) error {
	if gfv.Version != 1 || gfv.ActiveSince == nil || !gfv.ActiveSince.Equal(ctx.BlockTime().Truncate(time.Second)) {
		return errors.New("must be version 1, active since the genesis time")
	}
	documented := false
	if err := app.GfKeeper.GFDocumentByGFVLang.Walk(ctx, collections.NewPrefixedPairRange[uint64, string](gfv.Id),
		func(collections.Pair[uint64, string], uint64) (bool, error) {
			documented = true
			return true, nil
		}); err != nil {
		return err
	}
	if !documented {
		return errors.New("has no document")
	}
	return nil
}

// isPolicy reports whether admin is the address policy, in any spelling.
func (app *App) isPolicy(admin, policy string) bool {
	a, err := app.AccountKeeper.AddressCodec().StringToBytes(admin)
	if err != nil {
		return false
	}
	p, err := app.AccountKeeper.AddressCodec().StringToBytes(policy)
	return err == nil && bytes.Equal(a, p)
}

// assertNoDistributionCounters checks that a first genesis has measured no block.
func (app *App) assertNoDistributionCounters(ctx sdk.Context) error {
	counted := false
	if err := app.DsKeeper.ValidatorBlocks.Walk(ctx, nil, func(sdk.ValAddress, dstypes.ValidatorBlocks) (bool, error) {
		counted = true
		return true, nil
	}); err != nil {
		return err
	}
	blocks, err := app.DsKeeper.EpochBlocks.Get(ctx)
	if err != nil && !errors.Is(err, collections.ErrNotFound) {
		return err
	}
	unmeasured, err := app.DsKeeper.UnmeasuredBlock.Has(ctx)
	if err != nil {
		return err
	}
	if counted || blocks > 0 || unmeasured {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "a first genesis holds no validator_blocks, epoch_blocks 0 and unmeasured_block false")
	}
	return nil
}

// assertNoPlaceholderDocument refuses the default document of the network governance framework, or one whose digest
// is that of empty content.
func (app *App) assertNoPlaceholderDocument(ctx sdk.Context, gfvID uint64) error {
	return app.GfKeeper.GFDocumentByGFVLang.Walk(ctx, collections.NewPrefixedPairRange[uint64, string](gfvID),
		func(_ collections.Pair[uint64, string], id uint64) (bool, error) {
			doc, err := app.GfKeeper.GFDocument.Get(ctx, id)
			if err != nil {
				return true, err
			}
			if doc.Url == gftypes.DefaultNGFDocURL {
				return true, errorsmod.Wrapf(gftypes.ErrInvalidURL, "the network governance framework document is the placeholder %s", doc.Url)
			}
			if doc.DigestSri == gftypes.DefaultNGFDocDigestSRI {
				return true, errorsmod.Wrapf(gftypes.ErrInvalidDigestSRI, "the network governance framework document %s has the digest of empty content", doc.Url)
			}
			return false, nil
		})
}

// nativeSupply returns the supply of the native denom and vna_total_supply.
func (app *App) nativeSupply(ctx sdk.Context) (math.Int, math.Int) {
	return app.BankKeeper.GetSupply(ctx, tdtypes.BondDenom).Amount, math.NewIntFromUint64(app.TrustdepositKeeper.GetParams(ctx).VnaTotalSupply)
}
