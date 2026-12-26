package keeper

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/address"
	corestore "cosmossdk.io/core/store"
	"github.com/cosmos/cosmos-sdk/codec"

	"github.com/verana-labs/verana-node/x/di/types"
)

type Keeper struct {
	storeService corestore.KVStoreService
	cdc          codec.Codec
	addressCodec address.Codec
	// authority is the council account.
	authority []byte

	de types.DelegationKeeper
	co types.CorporationKeeper
	vs types.VerifiableServiceKeeper
	td types.TrustDepositKeeper
	cs types.CredentialSchemaKeeper
	ec types.EcosystemKeeper
	xr types.ExchangeRateKeeper
	bk types.BankKeeper
	ac *accreditationKeeperRef

	Schema      collections.Schema
	Params      collections.Item[types.Params]
	Digests     collections.Map[[]byte, types.DigestRecord]
	ExpiryQueue collections.KeySet[collections.Pair[uint64, []byte]]
}

func NewKeeper(
	storeService corestore.KVStoreService,
	cdc codec.Codec,
	addressCodec address.Codec,
	authority []byte,
	de types.DelegationKeeper,
	co types.CorporationKeeper,
	vs types.VerifiableServiceKeeper,
	td types.TrustDepositKeeper,
	cs types.CredentialSchemaKeeper,
	ec types.EcosystemKeeper,
	xr types.ExchangeRateKeeper,
	bk types.BankKeeper,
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
		de:           de,
		co:           co,
		vs:           vs,
		td:           td,
		cs:           cs,
		ec:           ec,
		xr:           xr,
		bk:           bk,
		ac:           &accreditationKeeperRef{K: notWiredAccreditationKeeper{}},

		Params: collections.NewItem(sb, types.ParamsKey, "params", codec.CollValue[types.Params](cdc)),
		Digests: collections.NewMap(sb, types.DigestKey, "digests",
			collections.BytesKey, codec.CollValue[types.DigestRecord](cdc)),
		ExpiryQueue: collections.NewKeySet(sb, types.ExpiryQueueKey, "expiry_queue",
			collections.PairKeyCodec(collections.Uint64Key, collections.BytesKey)),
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

// councilAccount is the council account as the address codec spells it;
// NewKeeper checked that it encodes.
func (k Keeper) councilAccount() string {
	s, _ := k.addressCodec.BytesToString(k.authority)
	return s
}

type accreditationKeeperRef struct{ K types.AccreditationKeeper }

// SetAccreditationKeeper wires the accreditation module after construction.
func (k Keeper) SetAccreditationKeeper(ac types.AccreditationKeeper) {
	k.ac.K = ac
}

type notWiredAccreditationKeeper struct{}

func (notWiredAccreditationKeeper) AccreditationContext(context.Context, uint64, time.Time) (types.AccreditationContext, bool, error) {
	return types.AccreditationContext{}, false, types.ErrAccreditationKeeperNotWired
}
