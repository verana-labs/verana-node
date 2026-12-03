package keeper

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	stdmath "math"
	"slices"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	"github.com/verana-labs/verana-node/x/vs/types"
)

func vidKey(vid string) []byte {
	h := sha256.Sum256([]byte(vid))
	return h[:]
}

// GetVerifiableService returns entry id, the owner lookup of [VID ownership].
func (k Keeper) GetVerifiableService(ctx context.Context, id uint64) (types.VerifiableService, error) {
	r, err := k.getRecord(ctx, id)
	if err != nil {
		return types.VerifiableService{}, err
	}
	return r.VerifiableService(k.addressCodec, id)
}

// GetVerifiableServiceCorporationID returns the corporation that owns entry vsID.
func (k Keeper) GetVerifiableServiceCorporationID(ctx context.Context, vsID uint64) (uint64, error) {
	r, err := k.getRecord(ctx, vsID)
	return r.CorporationId, err
}

func (k Keeper) getRecord(ctx context.Context, id uint64) (types.VerifiableServiceRecord, error) {
	r, err := k.VerifiableServices.Get(ctx, id)
	if errors.Is(err, collections.ErrNotFound) {
		return r, errorsmod.Wrapf(types.ErrVerifiableServiceNotFound, "id %d", id)
	}
	return r, err
}

// ownedRecord loads entry id, which corporationID MUST own.
func (k Keeper) ownedRecord(ctx context.Context, id, corporationID uint64) (types.VerifiableServiceRecord, error) {
	r, err := k.getRecord(ctx, id)
	if err != nil {
		return r, err
	}
	if r.CorporationId != corporationID {
		return r, errorsmod.Wrapf(types.ErrNotOwner, "entry %d is not owned by corporation %d", id, corporationID)
	}
	return r, nil
}

// checkVidFree fails when vid is the current vid of an entry.
func (k Keeper) checkVidFree(ctx context.Context, vid string) error {
	taken, err := k.ByVid.Has(ctx, vidKey(vid))
	if err != nil {
		return err
	}
	if taken {
		return errorsmod.Wrapf(types.ErrVidTaken, "%q", vid)
	}
	return nil
}

// checkVsAccount runs the vs_account checks of [MOD-VS-MSG-1-2-1].
func (k Keeper) checkVsAccount(ctx context.Context, co types.CorporationView, account sdk.AccAddress) error {
	policy, err := k.addressCodec.StringToBytes(co.PolicyAddress)
	if err != nil {
		return err
	}
	if bytes.Equal(policy, account) {
		return errorsmod.Wrap(types.ErrInvalidVsAccount, "vs_account must not be the corporation's policy_address")
	}
	delegated, err := k.deKeeper.HasDelegateAuthorization(ctx, co.Id, account)
	if err != nil {
		return err
	}
	if delegated {
		return errorsmod.Wrapf(types.ErrInvalidVsAccount, "%s holds a delegate authorization of corporation %d", account, co.Id)
	}
	owner, found, err := k.VsAccountCorporation(ctx, account)
	if err != nil {
		return err
	}
	if found && owner != co.Id {
		return errorsmod.Wrapf(types.ErrInvalidVsAccount, "%s is the VS account of corporation %d", account, owner)
	}
	return nil
}

// VsAccountCorporation returns the corporation account serves; one VS account serves one corporation.
func (k Keeper) VsAccountCorporation(ctx context.Context, account sdk.AccAddress) (uint64, bool, error) {
	iter, err := k.ByVsAccount.Iterate(ctx, collections.NewPrefixedPairRange[sdk.AccAddress, uint64](account))
	if err != nil {
		return 0, false, err
	}
	defer iter.Close()
	if !iter.Valid() {
		return 0, false, nil
	}
	key, err := iter.Key()
	if err != nil {
		return 0, false, err
	}
	r, err := k.getRecord(ctx, key.K2())
	if err != nil {
		return 0, false, err
	}
	return r.CorporationId, true, nil
}

// registrationDeposit is the native value of vs_registration_deposit at the rate
// of the block; the genesis exchange rate must be enabled and not expired.
func (k Keeper) registrationDeposit(ctx context.Context) (math.Int, error) {
	params, err := k.Params.Get(ctx)
	if err != nil {
		return math.Int{}, err
	}
	return k.nativeDeposit(ctx, params.VsRegistrationDeposit)
}

// EcosystemCreationDeposit is the native value of ecosystem_creation_deposit at the block rate.
func (k Keeper) EcosystemCreationDeposit(ctx context.Context) (math.Int, error) {
	params, err := k.Params.Get(ctx)
	if err != nil {
		return math.Int{}, err
	}
	return k.nativeDeposit(ctx, params.EcosystemCreationDeposit)
}

// VidRotationMaxTransition is the longest transition an identifier change may grant.
func (k Keeper) VidRotationMaxTransition(ctx context.Context) (time.Duration, error) {
	params, err := k.Params.Get(ctx)
	if err != nil {
		return 0, err
	}
	return params.VidRotationMaxTransition, nil
}

// nativeDeposit prices a deposit in main fiat minor units, refusing a stale or disabled genesis rate.
func (k Keeper) nativeDeposit(ctx context.Context, fiat uint64) (math.Int, error) {
	if _, _, err := k.xrKeeper.GenesisRate(ctx); err != nil {
		return math.Int{}, errorsmod.Wrap(err, "genesis exchange rate")
	}
	return k.xrKeeper.GetPrice(ctx, cstypes.PricingAssetType_FIAT, k.tdRef.K.MainFiatCurrency(ctx),
		cstypes.PricingAssetType_COIN, tdtypes.BondDenom, math.NewIntFromUint64(fiat))
}

// checkRegistration runs the checks a new entry of co needs.
func (k Keeper) checkRegistration(ctx context.Context, co types.CorporationView, vid string, account sdk.AccAddress) error {
	if err := k.checkVidFree(ctx, vid); err != nil {
		return err
	}
	if len(account) == 0 {
		return nil
	}
	return k.checkVsAccount(ctx, co, account)
}

// configure applies cfg to entry id through [MOD-DE-MSG-5] and writes it on r,
// whose vs_account the caller sets to account.
func (k Keeper) configure(ctx context.Context, corporationID, id uint64, r *types.VerifiableServiceRecord, account sdk.AccAddress, cfg *detypes.VSAccountConfig) error {
	view, err := r.View(k.addressCodec, id)
	if err != nil {
		return err
	}
	cfg.VsAccount = account.String()
	if err := k.deKeeper.SetVSAccountAuthorization(ctx, corporationID, &view, cfg); err != nil {
		return err
	}
	r.SetConfig(cfg)
	return nil
}

// sameConfig reports whether cfg equals the configuration of entry id, its
// budget's spend limit included.
func (k Keeper) sameConfig(ctx context.Context, id uint64, r *types.VerifiableServiceRecord, cfg *detypes.VSAccountConfig) (bool, error) {
	var next types.VerifiableServiceRecord
	next.SetConfig(cfg)
	if !slices.Equal(r.MsgTypes, next.MsgTypes) || r.Period != next.Period || !r.FeeSpendLimit.Equal(next.FeeSpendLimit) {
		return false, nil
	}
	b, _, err := k.GetVsAccountBudget(ctx, id)
	if err != nil {
		return false, err
	}
	return b.SpendLimit.Equal(cfg.SpendLimit), nil
}

// register pays deposit from payer to the distribution pool and creates the
// entry, with the VS account configuration cfg when it is not nil.
func (k Keeper) register(ctx context.Context, corporationID uint64, payer sdk.AccAddress, deposit math.Int, vid string, account sdk.AccAddress, cfg *detypes.VSAccountConfig) (uint64, error) {
	last, err := k.NextID.Peek(ctx)
	if err != nil {
		return 0, err
	}
	// The last id stays below MaxUint64, so the exported next id does not wrap.
	if last >= stdmath.MaxUint64-1 {
		return 0, errorsmod.Wrap(types.ErrInvalidRequest, "verifiable service id counter is exhausted")
	}
	id := last + 1
	if err := k.NextID.Set(ctx, id); err != nil {
		return 0, err
	}
	if deposit.IsPositive() {
		if err := k.bankKeeper.SendCoinsFromAccountToModule(ctx, payer, dstypes.ModuleName,
			sdk.NewCoins(sdk.NewCoin(tdtypes.BondDenom, deposit))); err != nil {
			return 0, err
		}
	}
	r := types.VerifiableServiceRecord{
		CorporationId: corporationID,
		Vid:           vid,
		VsAccount:     account,
		Created:       sdk.UnwrapSDKContext(ctx).BlockTime().Unix(),
	}
	if cfg != nil {
		if err := k.configure(ctx, corporationID, id, &r, account, cfg); err != nil {
			return 0, err
		}
	}
	if err := k.VerifiableServices.Set(ctx, id, r); err != nil {
		return 0, err
	}
	if err := k.ByVid.Set(ctx, vidKey(vid), id); err != nil {
		return 0, err
	}
	if len(account) > 0 {
		if err := k.ByVsAccount.Set(ctx, collections.Join(account, id)); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// RegisterForCorporation registers the identifier of a corporation being created
// [MOD-CO-MSG-1-3]: the deposit is paid by payer, and the caller's event carries
// the entry. It returns the entry id and the native deposit.
func (k Keeper) RegisterForCorporation(ctx context.Context, co types.CorporationView, payer sdk.AccAddress, vid, vsAccount string) (uint64, math.Int, error) {
	if err := types.ValidateVid(vid); err != nil {
		return 0, math.Int{}, err
	}
	account, err := k.optionalAccount(vsAccount)
	if err != nil {
		return 0, math.Int{}, err
	}
	if err := k.checkRegistration(ctx, co, vid, account); err != nil {
		return 0, math.Int{}, err
	}
	deposit, err := k.registrationDeposit(ctx)
	if err != nil {
		return 0, math.Int{}, err
	}
	id, err := k.register(ctx, co.Id, payer, deposit, vid, account, nil)
	return id, deposit, err
}

func (k Keeper) optionalAccount(s string) (sdk.AccAddress, error) {
	if s == "" {
		return nil, nil
	}
	bz, err := k.addressCodec.StringToBytes(s)
	if err != nil {
		return nil, errorsmod.Wrapf(types.ErrInvalidVsAccount, "%s", err)
	}
	return bz, nil
}
