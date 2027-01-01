package keeper

import (
	"time"

	"cosmossdk.io/collections"
	cerrors "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/gf/types"
)

func (k Keeper) InitGenesis(ctx sdk.Context, gs types.GenesisState) error {
	if err := gs.Validate(); err != nil {
		return err
	}
	if err := k.SetParams(ctx, gs.Params); err != nil {
		return err
	}
	// [NGG, GCO] Version 1 of the network framework and of each corporation's
	// framework is created and active at genesis time unless the genesis sets
	// those times; an export keeps them.
	var genesisNGF uint64
	if ids := gs.NetworkGovernance.NetworkGovernanceFrameworkVersions; len(ids) > 0 {
		genesisNGF = ids[0]
	}
	atGenesis := gs.AtGenesis()
	genesisTime := ctx.BlockTime()
	now := genesisTime.Truncate(time.Second)
	// the genesis time is stored in whole seconds; any other time must be whole seconds
	inSeconds := func(t time.Time) (time.Time, error) {
		if t.Equal(genesisTime) {
			return now, nil
		}
		if t.Nanosecond() != 0 {
			return t, types.ErrInvalidVersion.Wrapf("%s is neither whole seconds nor the genesis time", t.Format(time.RFC3339Nano))
		}
		return t, nil
	}
	var maxGFV, maxGFD uint64
	for _, gfv := range gs.Versions {
		if atGenesis[gfv.Id] {
			if gfv.Created.IsZero() {
				gfv.Created = now
			}
			if gfv.ActiveSince == nil {
				gfv.ActiveSince = &now
			} else if gfv.Id == genesisNGF && gfv.ActiveSince.After(genesisTime) {
				return types.ErrInvalidVersion.Wrapf("version 1 of the network governance framework is active since %s, after the genesis time %s", gfv.ActiveSince, genesisTime)
			}
			created, err := inSeconds(gfv.Created)
			if err != nil {
				return cerrors.Wrapf(err, "gfv %d", gfv.Id)
			}
			activeSince, err := inSeconds(*gfv.ActiveSince)
			if err != nil {
				return cerrors.Wrapf(err, "gfv %d", gfv.Id)
			}
			gfv.Created, gfv.ActiveSince = created, &activeSince
		}
		if err := k.GFVersion.Set(ctx, gfv.Id, gfv); err != nil {
			return err
		}
		switch {
		case gfv.EcosystemId > 0:
			if err := k.GFVersionByEcosystem.Set(ctx, collections.Join(gfv.EcosystemId, gfv.Version), gfv.Id); err != nil {
				return err
			}
		case gfv.CorporationId > 0:
			if err := k.GFVersionByCorporation.Set(ctx, collections.Join(gfv.CorporationId, gfv.Version), gfv.Id); err != nil {
				return err
			}
		}
		if gfv.Id > maxGFV {
			maxGFV = gfv.Id
		}
	}
	for _, gfd := range gs.Documents {
		if atGenesis[gfd.GfvId] {
			if gfd.Created.IsZero() {
				gfd.Created = now
			}
			created, err := inSeconds(gfd.Created)
			if err != nil {
				return cerrors.Wrapf(err, "gfd %d", gfd.Id)
			}
			gfd.Created = created
		}
		if err := k.GFDocument.Set(ctx, gfd.Id, gfd); err != nil {
			return err
		}
		if err := k.GFDocumentByGFVLang.Set(ctx, collections.Join(gfd.GfvId, types.LanguageKey(gfd.Language)), gfd.Id); err != nil {
			return err
		}
		if gfd.Id > maxGFD {
			maxGFD = gfd.Id
		}
	}
	if maxGFV < gs.GfvCounter {
		maxGFV = gs.GfvCounter
	}
	if maxGFD < gs.GfdCounter {
		maxGFD = gs.GfdCounter
	}
	if err := k.Counter.Set(ctx, "gfv", maxGFV); err != nil {
		return err
	}
	if err := k.Counter.Set(ctx, "gfd", maxGFD); err != nil {
		return err
	}
	// the first genesis leaves vpr_id empty: it is the chain id without its -<n> ending; an export carries it
	if gs.NetworkGovernance.VprId == "" {
		vprID, err := types.VprIDFromChainID(ctx.ChainID())
		if err != nil {
			return err
		}
		gs.NetworkGovernance.VprId = vprID
	}
	if err := k.NetworkGovernance.Set(ctx, gs.NetworkGovernance); err != nil {
		return err
	}
	for _, acc := range gs.EcosystemAcceptances {
		if err := k.setEcosystemAcceptance(ctx, acc); err != nil {
			return err
		}
	}
	return nil
}

func (k Keeper) ExportGenesis(ctx sdk.Context) *types.GenesisState {
	gs := &types.GenesisState{
		Params: k.GetParams(ctx),
	}
	if err := k.GFVersion.Walk(ctx, nil, func(_ uint64, gfv types.GovernanceFrameworkVersion) (bool, error) {
		gs.Versions = append(gs.Versions, gfv)
		return false, nil
	}); err != nil {
		panic(err)
	}
	if err := k.GFDocument.Walk(ctx, nil, func(_ uint64, gfd types.GovernanceFrameworkDocument) (bool, error) {
		gs.Documents = append(gs.Documents, gfd)
		return false, nil
	}); err != nil {
		panic(err)
	}
	if c, err := k.Counter.Get(ctx, "gfv"); err == nil {
		gs.GfvCounter = c
	} else {
		for _, gfv := range gs.Versions {
			if gfv.Id > gs.GfvCounter {
				gs.GfvCounter = gfv.Id
			}
		}
	}
	if c, err := k.Counter.Get(ctx, "gfd"); err == nil {
		gs.GfdCounter = c
	} else {
		for _, gfd := range gs.Documents {
			if gfd.Id > gs.GfdCounter {
				gs.GfdCounter = gfd.Id
			}
		}
	}
	ng, err := k.getNetworkGovernance(ctx)
	if err != nil {
		panic(err)
	}
	gs.NetworkGovernance = ng
	if err := k.EcosystemAcceptances.Walk(ctx, nil, func(key collections.Pair[uint64, uint64], acc types.EcosystemAcceptance) (bool, error) {
		acc.EcosystemId, acc.CorporationId = key.K1(), key.K2()
		gs.EcosystemAcceptances = append(gs.EcosystemAcceptances, acc)
		return false, nil
	}); err != nil {
		panic(err)
	}
	return gs
}
