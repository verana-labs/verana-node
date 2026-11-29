package keeper

import (
	"context"
	"errors"
	"fmt"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"

	"cosmossdk.io/core/store"
	"cosmossdk.io/log/v2"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/td/types"
)

type (
	Keeper struct {
		cdc          codec.BinaryCodec
		storeService store.KVStoreService
		logger       log.Logger

		// the address capable of executing a MsgUpdateParams message. Typically, this
		// should be the council account.
		authority string
		// state — keyed by corporation_id (uint64)
		TrustDeposit       collections.Map[uint64, types.TrustDeposit]
		Dust               collections.Item[string] // Accumulated fractional yield (stored as string)
		PendingTuDecayRate collections.Item[math.LegacyDec]
		ShareValue         collections.Item[math.LegacyDec]
		TuPegValue         collections.Item[math.LegacyDec]
		// Unix seconds
		EpochOrigin     collections.Item[int64]
		LastClosedEpoch collections.Item[uint64]
		// network_gas_price_native of the current epoch (NET-FEE-1)
		NetworkGasPriceNative collections.Item[math.LegacyDec]
		// external keeper
		bankKeeper         types.BankKeeper
		delegationKeeper   types.DelegationKeeper
		coKeeper           types.CorporationKeeper
		xrKeeper           types.ExchangeRateKeeper
		distributionKeeper types.DistributionKeeper
	}
)

func NewKeeper(
	cdc codec.BinaryCodec,
	storeService store.KVStoreService,
	logger log.Logger,
	authority string,
	bankKeeper types.BankKeeper,
	delegationKeeper types.DelegationKeeper,
	coKeeper types.CorporationKeeper,
	xrKeeper types.ExchangeRateKeeper,
	distributionKeeper types.DistributionKeeper,
) Keeper {
	sb := collections.NewSchemaBuilder(storeService)

	if _, err := sdk.AccAddressFromBech32(authority); err != nil {
		panic(fmt.Sprintf("invalid authority address: %s", authority))
	}

	return Keeper{
		cdc:                   cdc,
		storeService:          storeService,
		authority:             authority,
		logger:                logger,
		TrustDeposit:          collections.NewMap(sb, types.TrustDepositKey, "trust_deposit", collections.Uint64Key, codec.CollValue[types.TrustDeposit](cdc)),
		Dust:                  collections.NewItem(sb, types.DustKey, "dust", collections.StringValue),
		PendingTuDecayRate:    collections.NewItem(sb, types.PendingTuDecayRateKey, "pending_tu_decay_rate", sdk.LegacyDecValue),
		ShareValue:            collections.NewItem(sb, types.ShareValueKey, "share_value", sdk.LegacyDecValue),
		TuPegValue:            collections.NewItem(sb, types.TuPegValueKey, "tu_peg_value", types.TuValue),
		EpochOrigin:           collections.NewItem(sb, types.EpochOriginKey, "epoch_origin", types.TsValue),
		LastClosedEpoch:       collections.NewItem(sb, types.LastClosedEpochKey, "last_closed_epoch", types.U64Value),
		NetworkGasPriceNative: collections.NewItem(sb, types.NetworkGasPriceNativeKey, "network_gas_price_native", types.TuValue),
		bankKeeper:            bankKeeper,
		delegationKeeper:      delegationKeeper,
		coKeeper:              coKeeper,
		xrKeeper:              xrKeeper,
		distributionKeeper:    distributionKeeper,
	}
}

// GetAuthority returns the module's authority.
func (k Keeper) GetAuthority() string {
	return k.authority
}

// Logger returns a module-specific logger.
func (k Keeper) Logger() log.Logger {
	return k.logger.With("module", fmt.Sprintf("x/%s", types.ModuleName))
}

// GetTrustDepositMap returns the TrustDeposit collections.Map for migration purposes.
func (k Keeper) GetTrustDepositMap() collections.Map[uint64, types.TrustDeposit] {
	return k.TrustDeposit
}

// HasUnrepaidSlash reports whether the corporation's trust deposit carries an
// unrepaid network slash. A missing entry means no slash.
func (k Keeper) HasUnrepaidSlash(ctx sdk.Context, corporationID uint64) (bool, error) {
	td, err := k.TrustDeposit.Get(ctx, corporationID)
	if errors.Is(err, collections.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return td.SlashedDeposit > td.RepaidDeposit, nil
}

// resolveCorporationID resolves a corporation policy_address (account) to its
// registered Corporation id. Trust deposits are keyed by corporation_id, but the
// account is still needed for bank transfers, so callers pass the account and use
// the returned id only as the storage key. The account need not be the
// message's corporation, so no GF-CHECK-1 runs here.
func (k Keeper) resolveCorporationID(ctx sdk.Context, account string) (uint64, error) {
	co, err := k.coKeeper.GetCorporationByPolicyAddress(ctx, account)
	if err != nil {
		return 0, err
	}
	return co.Id, nil
}

func (k Keeper) GetTrustDepositRate(ctx sdk.Context) math.LegacyDec {
	params := k.GetParams(ctx)
	return params.TrustDepositRate
}

// GetUserAgentRewardRate serves the v4 session fees, which v5 prices with vua_reward_rate.
func (k Keeper) GetUserAgentRewardRate(ctx sdk.Context) math.LegacyDec {
	return k.GetParams(ctx).VuaRewardRate
}

// GetWalletUserAgentRewardRate serves the v4 session fees, which v5 prices with vua_reward_rate.
func (k Keeper) GetWalletUserAgentRewardRate(ctx sdk.Context) math.LegacyDec {
	return k.GetParams(ctx).VuaRewardRate
}

// GetTrustDepositShareValue returns the v4 share value, 1 unless set. Genesis does not carry it.
func (k Keeper) GetTrustDepositShareValue(ctx context.Context) math.LegacyDec {
	v, err := k.ShareValue.Get(ctx)
	if err != nil {
		return math.LegacyOneDec()
	}
	return v
}

// SetTrustDepositShareValue sets the v4 share value.
func (k Keeper) SetTrustDepositShareValue(ctx context.Context, v math.LegacyDec) error {
	return k.ShareValue.Set(ctx, v)
}
