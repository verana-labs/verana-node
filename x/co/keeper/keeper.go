package keeper

import (
	"context"
	"errors"
	"fmt"
	"math"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/store"
	"cosmossdk.io/log/v2"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/co/types"
)

type Keeper struct {
	cdc          codec.Codec
	storeService store.KVStoreService
	logger       log.Logger
	authority    string

	Schema                  collections.Schema
	Params                  collections.Item[types.Params]
	Corporations            collections.Map[uint64, types.CorporationRecord]
	CorporationByPolicyAddr collections.Map[[]byte, uint64]
	Counter                 collections.Map[string, uint64]

	delegationKeeper types.DelegationKeeper
	groupKeeper      types.GroupKeeper
	gfKeeper         types.GFKeeper
	vsKeeper         types.VerifiableServiceKeeper
	xrKeeper         types.ExchangeRateKeeper
	bankKeeper       types.BankKeeper
}

func NewKeeper(
	cdc codec.Codec,
	storeService store.KVStoreService,
	logger log.Logger,
	authority string,
	delegationKeeper types.DelegationKeeper,
	groupKeeper types.GroupKeeper,
	gfKeeper types.GFKeeper,
	vsKeeper types.VerifiableServiceKeeper,
	xrKeeper types.ExchangeRateKeeper,
	bankKeeper types.BankKeeper,
) Keeper {
	if _, err := sdk.AccAddressFromBech32(authority); err != nil {
		panic(fmt.Sprintf("invalid authority address: %s", authority))
	}

	sb := collections.NewSchemaBuilder(storeService)
	k := Keeper{
		cdc:                     cdc,
		storeService:            storeService,
		logger:                  logger,
		authority:               authority,
		Params:                  collections.NewItem(sb, types.ParamsKey, "params", codec.CollValue[types.Params](cdc)),
		Corporations:            collections.NewMap(sb, types.CorporationKey, "corporations", collections.Uint64Key, codec.CollValue[types.CorporationRecord](cdc)),
		CorporationByPolicyAddr: collections.NewMap(sb, types.CorporationByPolicyAddressKey, "corporation_by_policy_addr", collections.BytesKey, collections.Uint64Value),
		Counter:                 collections.NewMap(sb, types.CounterKey, "counter", collections.StringKey, collections.Uint64Value),

		delegationKeeper: delegationKeeper,
		groupKeeper:      groupKeeper,
		gfKeeper:         gfKeeper,
		vsKeeper:         vsKeeper,
		xrKeeper:         xrKeeper,
		bankKeeper:       bankKeeper,
	}

	schema, err := sb.Build()
	if err != nil {
		panic(err)
	}
	k.Schema = schema
	return k
}

func (k Keeper) GetAuthority() string { return k.authority }

func (k Keeper) Logger() log.Logger {
	return k.logger.With("module", "x/"+types.ModuleName)
}

func (k Keeper) GetNextID(ctx sdk.Context, entityType string) (uint64, error) {
	current, err := k.Counter.Get(ctx, entityType)
	if err != nil {
		if !errors.Is(err, collections.ErrNotFound) {
			return 0, fmt.Errorf("failed to read counter: %w", err)
		}
		current = 0
	}
	// the counter stays below MaxUint64, which genesis refuses
	if current >= math.MaxUint64-1 {
		return 0, types.ErrIDCounterExhausted.Wrapf("%s id counter", entityType)
	}
	next := current + 1
	if err := k.Counter.Set(ctx, entityType, next); err != nil {
		return 0, fmt.Errorf("failed to set counter: %w", err)
	}
	return next, nil
}

// GetCorporation returns the Corporation entry of id.
func (k Keeper) GetCorporation(ctx context.Context, id uint64) (types.Corporation, error) {
	r, err := k.Corporations.Get(ctx, id)
	if err != nil {
		return types.Corporation{}, err
	}
	return r.Corporation(id), nil
}

// SetCorporation persists co. The policy_address index is written once, at creation.
func (k Keeper) SetCorporation(ctx context.Context, co types.Corporation) error {
	r, err := co.Record()
	if err != nil {
		return err
	}
	return k.Corporations.Set(ctx, co.Id, r)
}

// WalkCorporations calls fn for every Corporation entry, by id.
func (k Keeper) WalkCorporations(ctx context.Context, fn func(types.Corporation) (bool, error)) error {
	return k.Corporations.Walk(ctx, nil, func(id uint64, r types.CorporationRecord) (bool, error) {
		return fn(r.Corporation(id))
	})
}
