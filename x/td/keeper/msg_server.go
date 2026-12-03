package keeper

import (
	"context"
	"fmt"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/td/types"
)

type msgServer struct {
	Keeper
}

// NewMsgServerImpl returns an implementation of the MsgServer interface
// for the provided Keeper.
func NewMsgServerImpl(keeper Keeper) types.MsgServer {
	return &msgServer{Keeper: keeper}
}

var _ types.MsgServer = msgServer{}

// authorize runs AUTHZ-CHECK-5 (with GF-CHECK-1), then AUTHZ-CHECK-1 for a
// delegate signer, and returns the resolved corporation id and whether the
// signer is on the group-proposal path.
func (ms msgServer) authorize(ctx sdk.Context, corporation, signer string, msgType detypes.MsgType) (uint64, bool, error) {
	if ms.Keeper.delegationKeeper == nil {
		return 0, false, fmt.Errorf("delegation keeper is required for delegate authorization")
	}
	co, group, err := ms.Keeper.coKeeper.ResolveSigner(ctx, corporation, signer)
	if err != nil || group {
		return co.Id, group, err
	}
	if err := ms.Keeper.delegationKeeper.CheckDelegateAuthorization(ctx, co.Id, signer, msgType, ctx.BlockTime()); err != nil {
		return 0, false, errorsmod.Wrap(err, "authorization check failed")
	}
	return co.Id, false, nil
}

// SlashTrustDeposit is [MOD-TD-MSG-5].
func (ms msgServer) SlashTrustDeposit(goCtx context.Context, msg *types.MsgSlashTrustDeposit) (*types.MsgSlashTrustDepositResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	if err := council.CheckSigner(ms.GetAuthority(), msg.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}
	if msg.Percent.IsNil() || !msg.Percent.IsPositive() || msg.Percent.GT(math.LegacyOneDec()) {
		return nil, errorsmod.Wrapf(types.ErrInvalidAmount, "percent must be greater than 0 and at most 1: %s", msg.Percent)
	}
	td, found, err := ms.getTrustDeposit(ctx, msg.CorporationId)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errorsmod.Wrapf(types.ErrTrustDepositNotFound, "corporation %d", msg.CorporationId)
	}
	if !td.Tu.IsPositive() {
		return nil, errorsmod.Wrapf(types.ErrInsufficientTrustDeposit, "corporation %d holds no trust units", msg.CorporationId)
	}

	tuAmount := td.Tu.MulTruncate(msg.Percent)
	if tuAmount.IsZero() {
		return nil, errorsmod.Wrapf(types.ErrInvalidAmount, "slashing %s of %s trust units rounds to 0", msg.Percent, td.Tu)
	}
	fiatAmount := types.SlashedFiat(td.FiatCost, tuAmount, td.Tu)
	td.Tu, td.FiatCost = td.Tu.Sub(tuAmount), td.FiatCost.Sub(fiatAmount)
	td.UnrepaidSlash, td.UnrepaidFiat = td.UnrepaidSlash.Add(tuAmount), td.UnrepaidFiat.Add(fiatAmount)
	td.SlashCount++
	td.Excluded = td.Excluded || msg.Exclude
	if err := ms.TrustDeposit.Set(ctx, msg.CorporationId, td); err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeSlashTrustDeposit).
		Uint(events.AttrCorporationID, msg.CorporationId).
		Dec(types.AttributeKeyTuAmount, tuAmount).
		Dec(types.AttributeKeyFiatAmount, fiatAmount).
		Bool(types.AttributeKeyExclude, msg.Exclude).
		Time(events.AttrNow, ctx.BlockTime())
	if err := ev.Msg(ctx, false, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)
	return &types.MsgSlashTrustDepositResponse{}, nil
}

// RepaySlash is [MOD-TD-MSG-6].
func (ms msgServer) RepaySlash(goCtx context.Context, msg *types.MsgRepaySlash) (*types.MsgRepaySlashResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	const msgType = detypes.MsgType_MSG_TYPE_REPAY_SLASH
	corporationID, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, msgType)
	if err != nil {
		return nil, err
	}

	td, tdFound, err := ms.getTrustDeposit(ctx, corporationID)
	if err != nil {
		return nil, err
	}
	p, onParticipation := msg.Participation()
	var d types.ParticipationTrustDeposit
	if onParticipation {
		var found bool
		if d, found, err = ms.getParticipation(ctx, p); err != nil {
			return nil, err
		}
		if !found {
			return nil, errorsmod.Wrap(types.ErrParticipationTrustDepositNotFound, p.String())
		}
		owner, err := ms.serviceCorporation(ctx, p.VsId)
		if err != nil {
			return nil, err
		}
		if owner != corporationID {
			return nil, errorsmod.Wrapf(types.ErrParticipationOfAnotherCorporation, "VerifiableService[%d] belongs to corporation %d", p.VsId, owner)
		}
		if !d.UnrepaidSlash.IsPositive() {
			return nil, errorsmod.Wrap(types.ErrNoDebt, p.String())
		}
		if !tdFound {
			return nil, errorsmod.Wrapf(types.ErrTrustDepositNotFound, "corporation %d", corporationID)
		}
	} else if !tdFound || !td.UnrepaidSlash.IsPositive() {
		return nil, errorsmod.Wrapf(types.ErrNoDebt, "corporation %d has no network debt", corporationID)
	}
	debtTu, debtFiat := td.UnrepaidSlash, td.UnrepaidFiat
	if onParticipation {
		debtTu, debtFiat = d.UnrepaidSlash, d.UnrepaidFiat
	}
	price, _, err := ms.tuPrices(ctx)
	if err != nil {
		return nil, err
	}

	amount := repayAmount(debtFiat, price)
	var source sdk.AccAddress
	if amount.IsPositive() {
		coins := sdk.NewCoins(sdk.NewCoin(types.BondDenom, amount))
		if source, err = ms.delegationKeeper.ResolveDebitAccount(ctx, corporationID, msgType, coins); err != nil {
			return nil, err
		}
		if !group {
			if err := ms.delegationKeeper.ConsumeDelegateSpend(ctx, corporationID, msg.Signer, msgType, ctx.BlockTime(), coins); err != nil {
				return nil, err
			}
		}
		if err := ms.bankKeeper.SendCoinsFromAccountToModule(ctx, source, dstypes.ModuleName, coins); err != nil {
			return nil, err
		}
	}

	td.Tu, td.FiatCost = td.Tu.Add(debtTu), td.FiatCost.Add(debtFiat)
	var change *types.BarChange
	if onParticipation {
		d.Tu, d.FiatCost = d.Tu.Add(debtTu), d.FiatCost.Add(debtFiat)
		d.UnrepaidSlash, d.UnrepaidFiat = d.UnrepaidSlash.Sub(debtTu), d.UnrepaidFiat.Sub(debtFiat)
		if change, err = ms.setParticipationBarred(ctx, d, corporationID); err != nil {
			return nil, err
		}
	} else {
		td.UnrepaidSlash, td.UnrepaidFiat = td.UnrepaidSlash.Sub(debtTu), td.UnrepaidFiat.Sub(debtFiat)
	}
	if err := ms.TrustDeposit.Set(ctx, corporationID, td); err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeRepaySlash).Uint(events.AttrCorporationID, corporationID)
	if onParticipation {
		ev.Uint(events.AttrVsID, p.VsId).Uint(events.AttrSchemaID, p.SchemaId).Enum(events.AttrRole, p.Role)
	}
	ev.Dec(types.AttributeKeyDebtTu, debtTu).Dec(types.AttributeKeyDebtFiat, debtFiat).Time(events.AttrNow, ctx.BlockTime())
	if amount.IsPositive() {
		ev.Int(types.AttributeKeyRepayAmount, amount).Addr(types.AttributeKeyFundingAccount, source)
	}
	change.Attributes(ev)
	if err := ev.Msg(ctx, group, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)
	return &types.MsgRepaySlashResponse{}, nil
}

// SetCorporationExclusion is [MOD-TD-MSG-8].
func (ms msgServer) SetCorporationExclusion(goCtx context.Context, msg *types.MsgSetCorporationExclusion) (*types.MsgSetCorporationExclusionResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	if err := council.CheckSigner(ms.GetAuthority(), msg.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}
	exists, err := ms.coKeeper.HasCorporation(ctx, msg.CorporationId)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, errorsmod.Wrapf(types.ErrCorporationNotFound, "corporation %d", msg.CorporationId)
	}
	td, found, err := ms.getTrustDeposit(ctx, msg.CorporationId)
	if err != nil {
		return nil, err
	}
	if !found {
		td = newTrustDeposit(msg.CorporationId)
	}
	if td.Excluded == msg.Excluded {
		return nil, errorsmod.Wrapf(types.ErrNoChange, "corporation %d already has excluded %t", msg.CorporationId, msg.Excluded)
	}
	td.Excluded = msg.Excluded
	if err := ms.TrustDeposit.Set(ctx, msg.CorporationId, td); err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeSetCorporationExclusion).
		Uint(events.AttrCorporationID, msg.CorporationId).
		Bool(types.AttributeKeyExcluded, msg.Excluded).
		Time(events.AttrNow, ctx.BlockTime())
	if err := ev.Msg(ctx, false, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)
	return &types.MsgSetCorporationExclusionResponse{}, nil
}
