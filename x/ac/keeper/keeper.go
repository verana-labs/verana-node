package keeper

import (
	"fmt"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/address"
	corestore "cosmossdk.io/core/store"
	"github.com/cosmos/cosmos-sdk/codec"

	"github.com/verana-labs/verana-node/x/ac/types"
)

type Keeper struct {
	storeService corestore.KVStoreService
	cdc          codec.Codec
	addressCodec address.Codec
	// authority is the council account.
	authority []byte

	td   types.TrustDepositKeeper
	cs   types.CredentialSchemaKeeper
	vs   types.VerifiableServiceKeeper
	co   types.CorporationKeeper
	de   types.DelegationKeeper
	ec   types.EcosystemKeeper
	bank types.BankKeeper
	auth types.AccountKeeper
	gf   types.GovernanceFrameworkKeeper
	xr   types.ExchangeRateKeeper
	di   types.DigestKeeper

	Schema         collections.Schema
	Params         collections.Item[types.Params]
	Accreditations collections.Map[uint64, types.AccreditationRecord]
	NextID         collections.Sequence
	ExpiryQueue    collections.KeySet[collections.Pair[uint64, uint64]]
}

func NewKeeper(
	storeService corestore.KVStoreService,
	cdc codec.Codec,
	addressCodec address.Codec,
	authority []byte,
	td types.TrustDepositKeeper,
	cs types.CredentialSchemaKeeper,
	vs types.VerifiableServiceKeeper,
	co types.CorporationKeeper,
	de types.DelegationKeeper,
	ec types.EcosystemKeeper,
	bank types.BankKeeper,
	auth types.AccountKeeper,
	gf types.GovernanceFrameworkKeeper,
	xr types.ExchangeRateKeeper,
	di types.DigestKeeper,
) Keeper {
	if _, err := addressCodec.BytesToString(authority); err != nil {
		panic(fmt.Sprintf("invalid authority address %s: %s", authority, err))
	}

	sb := collections.NewSchemaBuilder(storeService)
	k := Keeper{
		storeService: storeService,
		cdc:          cdc,
		addressCodec: addressCodec,
		authority:    authority,
		td:           td,
		cs:           cs,
		vs:           vs,
		co:           co,
		de:           de,
		ec:           ec,
		bank:         bank,
		auth:         auth,
		gf:           gf,
		xr:           xr,
		di:           di,

		Params: collections.NewItem(sb, types.ParamsKey, "params", codec.CollValue[types.Params](cdc)),
		Accreditations: collections.NewMap(sb, types.AccreditationKey, "accreditation",
			collections.Uint64Key, codec.CollValue[types.AccreditationRecord](cdc)),
		NextID: collections.NewSequence(sb, types.NextAccreditationIDKey, "next_accreditation_id"),
		ExpiryQueue: collections.NewKeySet(sb, types.ExpiryQueueKey, "expiry_queue",
			collections.PairKeyCodec(collections.Uint64Key, collections.Uint64Key)),
	}

	schema, err := sb.Build()
	if err != nil {
		panic(err)
	}
	k.Schema = schema

	return k
}

// GetAuthority returns the module's authority.
func (k Keeper) GetAuthority() []byte {
	return k.authority
}
