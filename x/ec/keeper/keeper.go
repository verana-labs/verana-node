package keeper

import (
	"context"
	"errors"
	"fmt"
	"math"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/store"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/log/v2"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/ec/types"
)

// Keeper holds MOD-ES state: the Ecosystem entity and its id counter. GFV/GFD
// storage lives in x/gf.
type Keeper struct {
	cdc          codec.Codec
	storeService store.KVStoreService
	logger       log.Logger
	authority    string

	Schema    collections.Schema
	Params    collections.Item[types.Params]
	Ecosystem collections.Map[uint64, types.EcosystemRecord]
	Counter   collections.Map[string, uint64]

	bankKeeper       types.BankKeeper
	delegationKeeper types.DelegationKeeper
	coKeeper         types.CorporationKeeper
	gfKeeper         types.GFKeeper
	vsKeeper         types.VerifiableServiceKeeper
	xrKeeper         types.ExchangeRateKeeper
}

func NewKeeper(
	cdc codec.Codec,
	storeService store.KVStoreService,
	logger log.Logger,
	authority string,
	bankKeeper types.BankKeeper,
	delegationKeeper types.DelegationKeeper,
	coKeeper types.CorporationKeeper,
	gfKeeper types.GFKeeper,
	vsKeeper types.VerifiableServiceKeeper,
	xrKeeper types.ExchangeRateKeeper,
) Keeper {
	if _, err := sdk.AccAddressFromBech32(authority); err != nil {
		panic(fmt.Sprintf("invalid authority address: %s", authority))
	}

	sb := collections.NewSchemaBuilder(storeService)
	k := Keeper{
		cdc:              cdc,
		storeService:     storeService,
		logger:           logger,
		authority:        authority,
		Params:           collections.NewItem(sb, types.ParamsKey, "params", codec.CollValue[types.Params](cdc)),
		Ecosystem:        collections.NewMap(sb, types.EcosystemKey, "ecosystem", collections.Uint64Key, codec.CollValue[types.EcosystemRecord](cdc)),
		Counter:          collections.NewMap(sb, types.CounterKey, "counter", collections.StringKey, collections.Uint64Value),
		bankKeeper:       bankKeeper,
		delegationKeeper: delegationKeeper,
		coKeeper:         coKeeper,
		gfKeeper:         gfKeeper,
		vsKeeper:         vsKeeper,
		xrKeeper:         xrKeeper,
	}
	schema, err := sb.Build()
	if err != nil {
		panic(err)
	}
	k.Schema = schema
	return k
}

func (k Keeper) GetAuthority() string { return k.authority }

// GetEcosystem returns the API form of ecosystem id.
func (k Keeper) GetEcosystem(ctx context.Context, id uint64) (types.Ecosystem, error) {
	r, err := k.Ecosystem.Get(ctx, id)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return types.Ecosystem{}, errorsmod.Wrapf(types.ErrEcosystemNotFound, "id %d", id)
		}
		return types.Ecosystem{}, err
	}
	return r.Ecosystem(id), nil
}

// EcosystemCorporationID is ecosystem.corporation_id: the owner of the ecosystem's identifier entry.
func (k Keeper) EcosystemCorporationID(ctx context.Context, id uint64) (uint64, error) {
	ec, err := k.GetEcosystem(ctx, id)
	if err != nil {
		return 0, err
	}
	return k.vsKeeper.GetVerifiableServiceCorporationID(ctx, ec.VsId)
}

func (k Keeper) setEcosystem(ctx context.Context, e *types.Ecosystem) error {
	return k.Ecosystem.Set(ctx, e.Id, e.Record())
}

func (k Keeper) Logger() log.Logger {
	return k.logger.With("module", fmt.Sprintf("x/%s", types.ModuleName))
}

// GetNextID allocates the next id for a given entity_type and persists the
// updated counter. Mirrors the MOD-CO pattern.
func (k Keeper) GetNextID(ctx context.Context, entityType string) (uint64, error) {
	cur, err := k.Counter.Get(ctx, entityType)
	if err != nil && !errors.Is(err, collections.ErrNotFound) {
		return 0, errorsmod.Wrap(err, "read counter")
	}
	if cur == math.MaxUint64 {
		return 0, errorsmod.Wrapf(types.ErrInvalidSubject, "%s id counter is exhausted", entityType)
	}
	next := cur + 1
	if err := k.Counter.Set(ctx, entityType, next); err != nil {
		return 0, errorsmod.Wrap(err, "set counter")
	}
	return next, nil
}
