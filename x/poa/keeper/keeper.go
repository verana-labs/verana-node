package keeper

import (
	"context"
	"errors"
	"fmt"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/address"
	corestore "cosmossdk.io/core/store"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/query"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	"github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/x/poa/types"
)

type Keeper struct {
	authority    string
	cdc          codec.Codec
	addressCodec address.Codec
	staking      types.StakingKeeper
	slashing     types.SlashingKeeper
	consensus    types.ConsensusKeeper
	corporations types.CorporationKeeper
	groups       types.GroupKeeper
	router       types.MessageRouter

	Schema collections.Schema
	Holds  collections.Map[sdk.ValAddress, types.ValidatorHold]
}

func NewKeeper(storeService corestore.KVStoreService, authority string, cdc codec.Codec, addressCodec address.Codec, sk types.StakingKeeper, slk types.SlashingKeeper, consensus types.ConsensusKeeper, ck types.CorporationKeeper, gk types.GroupKeeper, router types.MessageRouter) Keeper {
	if _, err := addressCodec.StringToBytes(authority); err != nil {
		panic(fmt.Sprintf("invalid poa authority %q: %v", authority, err))
	}
	sb := collections.NewSchemaBuilder(storeService)
	k := Keeper{
		authority: authority, cdc: cdc, addressCodec: addressCodec, staking: sk, slashing: slk, consensus: consensus, corporations: ck, groups: gk, router: router,
		Holds: collections.NewMap(sb, types.HoldsKey, "holds", sdk.ValAddressKey, codec.CollValue[types.ValidatorHold](cdc)),
	}
	schema, err := sb.Build()
	if err != nil {
		panic(err)
	}
	k.Schema = schema
	return k
}

func (k Keeper) GetAuthority() string { return k.authority }

func (k Keeper) CouncilGroupID(ctx context.Context) (uint64, error) {
	res, err := k.groups.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: k.authority})
	if err != nil {
		return 0, fmt.Errorf("no council group policy at %s: %w", k.authority, err)
	}
	return res.Info.GroupId, nil
}

func (k Keeper) IsCouncilMember(ctx context.Context, addr string) (bool, error) {
	addr, err := k.canonical(addr)
	if err != nil {
		return false, err
	}
	members, err := k.CouncilMembers(ctx)
	if err != nil {
		return false, err
	}
	for _, m := range members {
		if m == addr {
			return true, nil
		}
	}
	return false, nil
}

func (k Keeper) CouncilMembers(ctx context.Context) ([]string, error) {
	groupID, err := k.CouncilGroupID(ctx)
	if err != nil {
		return nil, err
	}
	res, err := k.groups.GroupMembers(ctx, &group.QueryGroupMembersRequest{GroupId: groupID, Pagination: &query.PageRequest{Limit: 1000}})
	if err != nil {
		return nil, err
	}
	// x/group stores a member address as sent; bech32 has two letter cases
	out := make([]string, 0, len(res.Members))
	for _, m := range res.Members {
		addr, err := k.canonical(m.Member.Address)
		if err != nil {
			return nil, err
		}
		out = append(out, addr)
	}
	return out, nil
}

func (k Keeper) ValidatorBond(ctx context.Context) (sdk.Coin, error) {
	params, err := k.staking.GetParams(ctx)
	if err != nil {
		return sdk.Coin{}, err
	}
	return types.ValidatorBond(params.BondDenom), nil
}

// seatedValidators counts records that still hold the bond; removed ones linger at zero until both their unbonding and their hold end.
func (k Keeper) seatedValidators(ctx context.Context) (int, error) {
	validators, err := k.staking.GetAllValidators(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, v := range validators {
		if v.Tokens.IsPositive() {
			n++
		}
	}
	return n, nil
}

func (k Keeper) hasActiveValidator(ctx context.Context, addr string) (bool, error) {
	acc, err := k.addressCodec.StringToBytes(addr)
	if err != nil {
		return false, err
	}
	v, err := k.staking.GetValidator(ctx, sdk.ValAddress(acc))
	if errors.Is(err, stakingtypes.ErrNoValidatorFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return v.Tokens.IsPositive(), nil
}
