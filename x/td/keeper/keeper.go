package keeper

import (
	"fmt"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"

	"cosmossdk.io/core/store"
	"cosmossdk.io/log/v2"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	"github.com/verana-labs/verana-node/x/td/types"
)

type (
	Keeper struct {
		cdc          codec.Codec
		storeService store.KVStoreService
		logger       log.Logger

		// the address capable of executing a MsgUpdateParams message. Typically, this
		// should be the council account.
		authority string
		// state
		TrustDeposit              collections.Map[uint64, types.TrustDeposit]
		ParticipationTrustDeposit collections.Map[[]byte, types.ParticipationTrustDeposit]
		EcosystemBar              collections.Map[collections.Pair[uint64, uint64], types.EcosystemBar]
		PendingTuDecayRate        collections.Item[math.LegacyDec]
		TuPegValue                collections.Item[math.LegacyDec]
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
		cs                 *credentialSchemaKeeperRef
		vs                 *verifiableServiceKeeperRef
	}
)

type credentialSchemaKeeperRef struct{ K types.CredentialSchemaKeeper }

type verifiableServiceKeeperRef struct{ K types.VerifiableServiceKeeper }

// unwired stands in for a keeper the app has not set.
type unwired string

func (u unwired) GetCredentialSchemaById(sdk.Context, uint64) (cstypes.CredentialSchema, error) {
	panic(string(u))
}

func NewKeeper(
	cdc codec.Codec,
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
		cdc:                       cdc,
		storeService:              storeService,
		authority:                 authority,
		logger:                    logger,
		TrustDeposit:              collections.NewMap(sb, types.TrustDepositKey, "trust_deposit", collections.Uint64Key, types.TrustDepositValue),
		ParticipationTrustDeposit: collections.NewMap(sb, types.ParticipationTrustDepositKey, "participation_trust_deposit", collections.BytesKey, types.ParticipationTrustDepositValue),
		EcosystemBar:              collections.NewMap(sb, types.EcosystemBarKey, "ecosystem_bar", collections.PairKeyCodec(collections.Uint64Key, collections.Uint64Key), types.EcosystemBarValue),
		PendingTuDecayRate:        collections.NewItem(sb, types.PendingTuDecayRateKey, "pending_tu_decay_rate", types.TuValue),
		TuPegValue:                collections.NewItem(sb, types.TuPegValueKey, "tu_peg_value", types.TuValue),
		EpochOrigin:               collections.NewItem(sb, types.EpochOriginKey, "epoch_origin", types.TsValue),
		LastClosedEpoch:           collections.NewItem(sb, types.LastClosedEpochKey, "last_closed_epoch", types.U64Value),
		NetworkGasPriceNative:     collections.NewItem(sb, types.NetworkGasPriceNativeKey, "network_gas_price_native", types.TuValue),
		bankKeeper:                bankKeeper,
		delegationKeeper:          delegationKeeper,
		coKeeper:                  coKeeper,
		xrKeeper:                  xrKeeper,
		distributionKeeper:        distributionKeeper,
		cs:                        &credentialSchemaKeeperRef{K: unwired("x/td: SetCredentialSchemaKeeper was not called")},
		vs:                        &verifiableServiceKeeperRef{K: noVerifiableServiceKeeper{}},
	}
}

// SetCredentialSchemaKeeper wires x/cs once both keepers exist.
func (k Keeper) SetCredentialSchemaKeeper(cs types.CredentialSchemaKeeper) {
	k.cs.K = cs
}

// SetVerifiableServiceKeeper wires x/vs once both keepers exist.
func (k Keeper) SetVerifiableServiceKeeper(vs types.VerifiableServiceKeeper) {
	k.vs.K = vs
}

// GetAuthority returns the module's authority.
func (k Keeper) GetAuthority() string {
	return k.authority
}

// Logger returns a module-specific logger.
func (k Keeper) Logger() log.Logger {
	return k.logger.With("module", fmt.Sprintf("x/%s", types.ModuleName))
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
