package keeper

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	errorsmod "cosmossdk.io/errors"

	"cosmossdk.io/collections"

	"cosmossdk.io/core/store"
	"cosmossdk.io/log/v2"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/cs/types"
)

type (
	Keeper struct {
		cdc          codec.Codec
		storeService store.KVStoreService
		logger       log.Logger

		// the address capable of executing a MsgUpdateParams message. Typically, this
		// should be the council account.
		authority        string
		ecosystemKeeper  types.EcosystemKeeper
		coKeeper         types.CorporationKeeper
		delegationKeeper types.DelegationKeeper
		xrKeeper         types.ExchangeRateKeeper
		bankKeeper       types.BankKeeper
		vprKeeper        types.VprKeeper

		Schema           collections.Schema
		CredentialSchema collections.Map[uint64, types.CredentialSchemaRecord]
		Counter          collections.Map[string, uint64]
	}
)

func NewKeeper(
	cdc codec.Codec,
	storeService store.KVStoreService,
	logger log.Logger,
	authority string,
	ecosystemKeeper types.EcosystemKeeper,
	coKeeper types.CorporationKeeper,
	delegationKeeper types.DelegationKeeper,
	xrKeeper types.ExchangeRateKeeper,
	bankKeeper types.BankKeeper,
	vprKeeper types.VprKeeper,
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
		ecosystemKeeper:  ecosystemKeeper,
		coKeeper:         coKeeper,
		delegationKeeper: delegationKeeper,
		xrKeeper:         xrKeeper,
		bankKeeper:       bankKeeper,
		vprKeeper:        vprKeeper,

		// Initialize collections
		CredentialSchema: collections.NewMap(
			sb,
			types.CredentialSchemaKey,
			"credential_schema",
			collections.Uint64Key,
			codec.CollValue[types.CredentialSchemaRecord](cdc),
		),
		Counter: collections.NewMap(
			sb,
			types.CounterKey,
			"counter",
			collections.StringKey,
			collections.Uint64Value,
		),
	}

	schema, err := sb.Build()
	if err != nil {
		panic(err)
	}
	k.Schema = schema

	return k
}

// GetAuthority returns the module's authority.
func (k Keeper) GetAuthority() string {
	return k.authority
}

// Logger returns a module-specific logger.
func (k Keeper) Logger() log.Logger {
	return k.logger.With("module", fmt.Sprintf("x/%s", types.ModuleName))
}

// GetCredentialSchemaById returns the credential schema with id.
func (k Keeper) GetCredentialSchemaById(ctx sdk.Context, id uint64) (types.CredentialSchema, error) {
	r, err := k.CredentialSchema.Get(ctx, id)
	if errors.Is(err, collections.ErrNotFound) {
		return types.CredentialSchema{}, errorsmod.Wrapf(types.ErrCredentialSchemaNotFound, "credential schema %d", id)
	}
	if err != nil {
		return types.CredentialSchema{}, err
	}
	return r.CredentialSchema(id), nil
}

// SetCredentialSchema stores cs under its id.
func (k Keeper) SetCredentialSchema(ctx context.Context, cs types.CredentialSchema) error {
	r, err := cs.Record()
	if err != nil {
		return err
	}
	return k.CredentialSchema.Set(ctx, cs.Id, r)
}

// ImportCredentialSchema stores cs as exported: its json_schema is kept byte for byte and must carry the $id of its id
// in this VPR.
func (k Keeper) ImportCredentialSchema(ctx context.Context, cs types.CredentialSchema) error {
	vprID, err := k.vprKeeper.VprID(ctx)
	if err != nil {
		return err
	}
	if err := types.CheckSchemaID(cs.JsonSchema, vprID, cs.Id); err != nil {
		return errorsmod.Wrap(types.ErrInvalidJSONSchema, err.Error())
	}
	return k.SetCredentialSchema(ctx, cs)
}

// AddRootAccreditation appends accreditationID to the root_accreditation_ids of
// schemaID; x/ac bounds the list per MOD-AC-MSG-7-2-4.
func (k Keeper) AddRootAccreditation(ctx context.Context, schemaID, accreditationID uint64) error {
	r, err := k.CredentialSchema.Get(ctx, schemaID)
	if err != nil {
		return errorsmod.Wrapf(types.ErrCredentialSchemaNotFound, "credential schema %d", schemaID)
	}
	if slices.Contains(r.RootAccreditationIds, accreditationID) {
		return errorsmod.Wrapf(types.ErrRootAccreditations, "accreditation %d is already a root of credential schema %d", accreditationID, schemaID)
	}
	r.RootAccreditationIds = append(r.RootAccreditationIds, accreditationID)
	return k.CredentialSchema.Set(ctx, schemaID, r)
}

// RemoveRootAccreditation removes accreditationID from the root_accreditation_ids of schemaID.
func (k Keeper) RemoveRootAccreditation(ctx context.Context, schemaID, accreditationID uint64) error {
	r, err := k.CredentialSchema.Get(ctx, schemaID)
	if err != nil {
		return errorsmod.Wrapf(types.ErrCredentialSchemaNotFound, "credential schema %d", schemaID)
	}
	i := slices.Index(r.RootAccreditationIds, accreditationID)
	if i < 0 {
		return errorsmod.Wrapf(types.ErrRootAccreditations, "accreditation %d is not a root of credential schema %d", accreditationID, schemaID)
	}
	r.RootAccreditationIds = slices.Delete(r.RootAccreditationIds, i, i+1)
	return k.CredentialSchema.Set(ctx, schemaID, r)
}

func (k Keeper) GetNextID(ctx sdk.Context, entityType string) (uint64, error) {
	currentID, err := k.Counter.Get(ctx, entityType)
	if err != nil {
		if !errors.Is(err, collections.ErrNotFound) {
			return 0, errorsmod.Wrap(err, "failed to read counter")
		}
		currentID = 0
	}
	// the counter stays below MaxUint64, which genesis refuses
	if currentID >= math.MaxUint64-1 {
		return 0, errorsmod.Wrapf(types.ErrIDCounterExhausted, "%s id counter", entityType)
	}

	nextID := currentID + 1
	err = k.Counter.Set(ctx, entityType, nextID)
	if err != nil {
		return 0, errorsmod.Wrap(err, "failed to set counter")
	}

	return nextID, nil
}
