package keeper

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/address"
	corestore "cosmossdk.io/core/store"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/vs/types"
)

// corpKeeperRef and tdKeeperRef are shared by every copy of Keeper so that the
// keepers wired after construction reach the msg and query servers.
type corpKeeperRef struct {
	K types.CorporationKeeper
}

type tdKeeperRef struct {
	K types.TrustDepositKeeper
}

type Keeper struct {
	storeService corestore.KVStoreService
	cdc          codec.Codec
	addressCodec address.Codec
	// authority is the council account.
	authority []byte

	bankKeeper types.BankKeeper
	deKeeper   types.DelegationKeeper
	xrKeeper   types.ExchangeRateKeeper
	corpRef    *corpKeeperRef
	tdRef      *tdKeeperRef

	Schema             collections.Schema
	Params             collections.Item[types.Params]
	VerifiableServices collections.Map[uint64, types.VerifiableServiceRecord]
	// ByVid maps sha256(vid) to the entry whose current vid it is.
	ByVid       collections.Map[[]byte, uint64]
	ByVsAccount collections.KeySet[collections.Pair[sdk.AccAddress, uint64]]
	NextID      collections.Sequence
	// Budgets holds the VsAccountBudget of an entry, keyed by vs_id.
	Budgets collections.Map[uint64, types.VsAccountBudgetRecord]
}

func NewKeeper(
	storeService corestore.KVStoreService,
	cdc codec.Codec,
	addressCodec address.Codec,
	authority []byte,
	bankKeeper types.BankKeeper,
	deKeeper types.DelegationKeeper,
	xrKeeper types.ExchangeRateKeeper,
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
		bankKeeper:   bankKeeper,
		deKeeper:     deKeeper,
		xrKeeper:     xrKeeper,
		corpRef:      &corpKeeperRef{K: StubCorporationKeeper{}},
		tdRef:        &tdKeeperRef{K: StubTrustDepositKeeper{}},

		Params: collections.NewItem(sb, types.ParamsKey, "params", codec.CollValue[types.Params](cdc)),
		VerifiableServices: collections.NewMap(sb, types.VerifiableServiceKey, "verifiable_service",
			collections.Uint64Key, codec.CollValue[types.VerifiableServiceRecord](cdc)),
		ByVid: collections.NewMap(sb, types.VerifiableServiceByVidKey, "verifiable_service_by_vid",
			collections.BytesKey, collections.Uint64Value),
		ByVsAccount: collections.NewKeySet(sb, types.VerifiableServiceByVsAccountKey, "verifiable_service_by_vs_account",
			collections.PairKeyCodec(sdk.AccAddressKey, collections.Uint64Key)),
		NextID: collections.NewSequence(sb, types.NextVerifiableServiceIDKey, "next_verifiable_service_id"),
		Budgets: collections.NewMap(sb, types.VsAccountBudgetKey, "vs_account_budget",
			collections.Uint64Key, codec.CollValue[types.VsAccountBudgetRecord](cdc)),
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

// SetCorporationKeeper wires MOD-CO once both keepers exist.
func (k Keeper) SetCorporationKeeper(c types.CorporationKeeper) {
	k.corpRef.K = c
}

// SetTrustDepositKeeper wires the keeper owning main_fiat_currency.
func (k Keeper) SetTrustDepositKeeper(td types.TrustDepositKeeper) {
	k.tdRef.K = td
}

// councilAccount is the council account as the address codec spells it;
// NewKeeper checked that it encodes.
func (k Keeper) councilAccount() string {
	s, _ := k.addressCodec.BytesToString(k.authority)
	return s
}

// VsAccountFeePeriod returns GlobalVariables.vs_account_fee_period.
func (k Keeper) VsAccountFeePeriod(ctx context.Context) (time.Duration, error) {
	params, err := k.Params.Get(ctx)
	if err != nil {
		return 0, err
	}
	return params.VsAccountFeePeriod, nil
}
