package app

import (
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/log/v2"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/server"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	feegrantkeeper "github.com/cosmos/cosmos-sdk/x/feegrant/keeper"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/cosmos-group"

	"cosmossdk.io/math"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	dekeeper "github.com/verana-labs/verana-node/x/de/keeper"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	tdkeeper "github.com/verana-labs/verana-node/x/td/keeper"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vskeeper "github.com/verana-labs/verana-node/x/vs/keeper"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// Register Verifiable Service through the wired keepers: AUTHZ-CHECK-5 in x/co,
// AUTHZ-CHECK-1 and FUND-CHECK-1 in x/de, the genesis rate in x/xr and the
// deposit paid into the distribution pool.
func TestRegisterVerifiableService_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 1, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	params, err := a.VsKeeper.Params.Get(ctx)
	require.NoError(t, err)
	params.VsRegistrationDeposit = 10
	require.NoError(t, a.VsKeeper.Params.Set(ctx, params))
	ms := vskeeper.NewMsgServerImpl(a.VsKeeper)
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	balance := func(addr sdk.AccAddress) int64 { return a.BankKeeper.GetBalance(ctx, addr, "uvna").Amount.Int64() }
	corpBefore, poolBefore := balance(e.corp), balance(pool)

	// Group-proposal path.
	resp, err := ms.RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{
		Corporation: e.corp.String(), Signer: e.corp.String(), Vid: "did:web:corp.example", VsAccount: sdk.AccAddress([]byte("vs_account__________")).String(),
	})
	require.NoError(t, err)
	vs, err := a.VsKeeper.GetVerifiableService(ctx, resp.Id)
	require.NoError(t, err)
	require.Equal(t, uint64(4), vs.CorporationId)
	require.Equal(t, corpBefore-30, balance(e.corp))
	require.Equal(t, poolBefore+30, balance(pool))

	// Delegate path: refused without an authorization, then debited from the corporation.
	delegate := e.execAddr()
	msg := &vstypes.MsgRegisterVerifiableService{Corporation: e.corp.String(), Signer: delegate.String(), Vid: "did:web:second.example"}
	_, err = ms.RegisterVerifiableService(ctx, msg)
	require.ErrorIs(t, err, detypes.ErrAuthzNotFound)
	require.NoError(t, a.DeKeeper.DelegateAuthorizations.Set(ctx, collections.Join(uint64(4), delegate), detypes.DelegateAuthorization{
		MsgTypes:       []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE},
		SpendLimit:     sdk.NewCoins(sdk.NewInt64Coin("uvna", 40)),
		RemainingSpend: sdk.NewCoins(sdk.NewInt64Coin("uvna", 40)),
	}))
	_, err = ms.RegisterVerifiableService(ctx, msg)
	require.NoError(t, err)
	require.Equal(t, corpBefore-60, balance(e.corp))
	require.Equal(t, poolBefore+60, balance(pool))
	da, err := a.DeKeeper.DelegateAuthorizations.Get(ctx, collections.Join(uint64(4), delegate))
	require.NoError(t, err)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 10)), da.RemainingSpend)

	// The delegate's remaining spend no longer covers a third deposit.
	_, err = ms.RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{
		Corporation: e.corp.String(), Signer: delegate.String(), Vid: "did:web:third.example",
	})
	require.ErrorIs(t, err, detypes.ErrAuthzSpendLimitExceeded)

	// A delegate cannot become a VS account of the corporation.
	_, err = ms.UpdateVerifiableService(ctx, &vstypes.MsgUpdateVerifiableService{
		Corporation: e.corp.String(), Signer: e.corp.String(), VsId: resp.Id, VsAccount: delegate.String(),
	})
	require.ErrorIs(t, err, vstypes.ErrInvalidVsAccount)
}

// x/td finds the corporation of a participation through its x/vs entry, and
// x/vs refuses to register a service entry for a barred corporation.
func TestTrustDepositThroughVerifiableService_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 1, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	ms := vskeeper.NewMsgServerImpl(a.VsKeeper)
	corp := e.corp.String()
	resp, err := ms.RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: "did:web:td.example"})
	require.NoError(t, err)
	require.NoError(t, a.CredentialschemaKeeper.CredentialSchema.Set(ctx, 11, cstypes.CredentialSchemaRecord{EcosystemId: 5}))
	zero := math.LegacyZeroDec()

	// Exclusion resolves the corporation through the service entry.
	issuer := tdtypes.Participation{VsId: resp.Id, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER}
	change, err := a.TrustdepositKeeper.SetParticipationExclusion(ctx, issuer, true)
	require.NoError(t, err)
	require.Equal(t, &tdtypes.BarChange{EcosystemID: 5, CorporationID: 4, Added: true}, change)
	require.ErrorIs(t, a.TrustdepositKeeper.CheckEcosystemBar(ctx, 5, 4), tdtypes.ErrEcosystemBarred)
	_, err = a.TrustdepositKeeper.SetParticipationExclusion(ctx, tdtypes.Participation{VsId: resp.Id + 1, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER}, true)
	require.ErrorIs(t, err, vstypes.ErrVerifiableServiceNotFound)

	// A participation debt is repaid by the corporation that owns the entry.
	verifier := tdtypes.Participation{VsId: resp.Id, SchemaId: 11, Role: tdtypes.AccreditationRole_VERIFIER}
	require.NoError(t, a.TrustdepositKeeper.TrustDeposit.Set(ctx, 4, tdtypes.TrustDeposit{
		CorporationId: 4, Tu: math.LegacyNewDec(10), FiatCost: math.LegacyNewDec(10), UnrepaidSlash: zero, UnrepaidFiat: zero,
	}))
	require.NoError(t, a.TrustdepositKeeper.ParticipationTrustDeposit.Set(ctx, verifier.Key(), tdtypes.ParticipationTrustDeposit{
		VsId: verifier.VsId, SchemaId: verifier.SchemaId, Role: verifier.Role,
		Tu: zero, FiatCost: zero, UnrepaidSlash: math.LegacyNewDec(2), UnrepaidFiat: math.LegacyNewDec(2), SlashCount: 1,
	}))
	repay := &tdtypes.MsgRepaySlash{Corporation: corp, Signer: corp, VsId: verifier.VsId, SchemaId: verifier.SchemaId, Role: verifier.Role}
	_, err = tdkeeper.NewMsgServerImpl(a.TrustdepositKeeper).RepaySlash(ctx, repay)
	require.NoError(t, err)
	barred, err := a.TrustdepositKeeper.ParticipationBarred(ctx, verifier)
	require.NoError(t, err)
	require.False(t, barred)

	// An entry of another corporation is not repaid for it.
	require.NoError(t, a.VsKeeper.CheckCorporationRegistration(ctx, "did:web:other.example", ""))
	deposit, err := a.VsKeeper.CheckCorporationRegistrationDeposit(ctx, e.other)
	require.NoError(t, err)
	other, err := a.VsKeeper.RegisterForCorporation(ctx, vstypes.CorporationView{Id: 9, PolicyAddress: e.other.String()}, e.other, "did:web:other.example", "", deposit)
	require.NoError(t, err)
	holder := tdtypes.Participation{VsId: other, SchemaId: 11, Role: tdtypes.AccreditationRole_HOLDER}
	require.NoError(t, a.TrustdepositKeeper.ParticipationTrustDeposit.Set(ctx, holder.Key(), tdtypes.ParticipationTrustDeposit{
		VsId: holder.VsId, SchemaId: holder.SchemaId, Role: holder.Role,
		Tu: zero, FiatCost: zero, UnrepaidSlash: math.LegacyNewDec(1), UnrepaidFiat: math.LegacyNewDec(1), SlashCount: 1,
	}))
	repay.VsId, repay.Role = holder.VsId, holder.Role
	_, err = tdkeeper.NewMsgServerImpl(a.TrustdepositKeeper).RepaySlash(ctx, repay)
	require.ErrorIs(t, err, tdtypes.ErrParticipationOfAnotherCorporation)

	// A barred corporation registers no service entry.
	require.NoError(t, a.TrustdepositKeeper.TrustDeposit.Set(ctx, 4, tdtypes.TrustDeposit{
		CorporationId: 4, Tu: zero, FiatCost: zero, UnrepaidSlash: zero, UnrepaidFiat: zero, Excluded: true,
	}))
	_, err = ms.RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: "did:web:barred.example"})
	require.ErrorIs(t, err, vstypes.ErrCorporationBarred)
}

// The VS account configuration of an entry through the wired keepers: the fee
// allowance in x/de and x/feegrant, the budget in x/vs, AUTHZ-CHECK-3 on it,
// and the exclusivity with delegate authorizations.
func TestVSAccountAuthorization_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 1, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	ms := vskeeper.NewMsgServerImpl(a.VsKeeper)
	corp := e.corp.String()
	first, second := sdk.AccAddress([]byte("vs_account_first____")), sdk.AccAddress([]byte("vs_account_second___"))
	digest := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	fee, limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 5)), sdk.NewCoins(sdk.NewInt64Coin("uvna", 10))
	period := time.Hour
	allowance := func(grantee sdk.AccAddress) sdk.Coins {
		fg, err := a.DeKeeper.FeeGrants.Get(ctx, collections.Join(uint64(4), grantee.String()))
		if err != nil {
			require.ErrorIs(t, err, collections.ErrNotFound)
			_, err := a.FeeGrantKeeper.GetAllowance(ctx, e.corp, grantee)
			require.Error(t, err)
			return nil
		}
		_, err = a.FeeGrantKeeper.GetAllowance(ctx, e.corp, grantee)
		require.NoError(t, err)
		return fg.SpendLimit
	}

	resp, err := ms.RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{
		Corporation: corp, Signer: corp, Vid: "did:web:svc.example", VsAccount: first.String(),
		VsAccountMsgTypes: digest, VsAccountSpendLimit: limit, VsAccountPeriod: &period, VsAccountFeeSpendLimit: fee,
	})
	require.NoError(t, err)
	require.Equal(t, fee, allowance(first))
	budget, found, err := a.VsKeeper.GetVsAccountBudget(ctx, resp.Id)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, limit, budget.RemainingSpend)
	require.Equal(t, ctx.BlockTime().Add(period).Unix(), budget.Expiration.Unix())

	// AUTHZ-CHECK-3 on the entry, then step 6 debits the budget kept in x/vs.
	vs, err := a.VsKeeper.GetVerifiableService(ctx, resp.Id)
	require.NoError(t, err)
	view := detypes.VerifiableServiceView{Id: vs.Id, CorporationId: vs.CorporationId, VsAccount: vs.VsAccount, MsgTypes: vs.MsgTypes, Period: vs.Period, FeeSpendLimit: vs.FeeSpendLimit}
	require.NoError(t, a.DeKeeper.CheckVSAccountAuthorization(ctx, 4, first.String(), nil, &view, detypes.MsgType_MSG_TYPE_STORE_DIGEST))
	require.NoError(t, a.DeKeeper.ConsumeVSAccountSpend(ctx, resp.Id, sdk.NewCoins(sdk.NewInt64Coin("uvna", 4))))
	got, err := vskeeper.NewQueryServerImpl(a.VsKeeper).GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: resp.Id})
	require.NoError(t, err)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 6)), got.Budget.RemainingSpend)

	// The VS account cannot also be a delegate of the corporation.
	_, err = dekeeper.NewMsgServerImpl(a.DeKeeper).GrantDelegateAuthorization(ctx, &detypes.MsgGrantDelegateAuthorization{
		Corporation: corp, Signer: corp, Grantee: first.String(), MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM},
	})
	require.ErrorIs(t, err, detypes.ErrVSOperatorAuthzExists)

	// Moving the entry to another account moves the contribution and keeps the budget.
	update := &vstypes.MsgUpdateVerifiableService{
		Corporation: corp, Signer: corp, VsId: resp.Id, VsAccount: second.String(),
		VsAccountMsgTypes: digest, VsAccountSpendLimit: limit, VsAccountPeriod: &period, VsAccountFeeSpendLimit: fee,
	}
	_, err = ms.UpdateVerifiableService(ctx, update)
	require.NoError(t, err)
	require.Nil(t, allowance(first))
	require.Equal(t, fee, allowance(second))
	budget, _, err = a.VsKeeper.GetVsAccountBudget(ctx, resp.Id)
	require.NoError(t, err)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 6)), budget.RemainingSpend)

	// Clearing the configuration revokes the allowance and deletes the budget.
	_, err = ms.UpdateVerifiableService(ctx, &vstypes.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: resp.Id, VsAccount: second.String()})
	require.NoError(t, err)
	require.Nil(t, allowance(second))
	_, found, err = a.VsKeeper.GetVsAccountBudget(ctx, resp.Id)
	require.NoError(t, err)
	require.False(t, found)
}

// The app state exported from reachable VS account states imports into a fresh
// chain unchanged: a configured account with a spent budget, and one whose
// x/feegrant allowance the corporation revoked itself.
func TestVSAccountGenesisRoundTrip_App(t *testing.T) {
	e, gen := newFeeGranterGenesis(t)
	a := e.app
	// the group and policy of corporation 4, which the export must carry
	gg := group.NewGenesisState()
	a.AppCodec().MustUnmarshalJSON(gen[group.ModuleName], gg)
	require.NoError(t, addGroup(gg, gg.GroupSeq+1, e.corp.String(), "", []string{e.opAddr().String()},
		&group.ThresholdDecisionPolicy{Threshold: "1", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Hour}}, e.now))
	gg.GroupSeq++
	gg.GroupPolicySeq++
	gen[group.ModuleName] = a.AppCodec().MustMarshalJSON(gg)
	require.NoError(t, e.initChain(gen))
	e.finalize(t)
	e.seed(t)
	ctx := e.nextBlockCtx()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 1, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	e.completeCorporation(t, ctx)
	ms := vskeeper.NewMsgServerImpl(a.VsKeeper)
	corp := e.corp.String()
	budgeted, revoked := sdk.AccAddress([]byte("budgeted_account____")), sdk.AccAddress([]byte("configured_account__"))
	digest := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	fee := sdk.NewCoins(sdk.NewInt64Coin("uvna", 5))
	period := time.Hour

	resp, err := ms.RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{
		Corporation: corp, Signer: corp, Vid: "did:web:budgeted.example", VsAccount: budgeted.String(), VsAccountMsgTypes: digest,
		VsAccountSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 10)), VsAccountPeriod: &period, VsAccountFeeSpendLimit: fee,
	})
	require.NoError(t, err)
	require.NoError(t, a.DeKeeper.ConsumeVSAccountSpend(ctx, resp.Id, sdk.NewCoins(sdk.NewInt64Coin("uvna", 4))))
	_, err = ms.RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{
		Corporation: corp, Signer: corp, Vid: "did:web:configured.example", VsAccount: revoked.String(), VsAccountMsgTypes: digest, VsAccountFeeSpendLimit: fee,
	})
	require.NoError(t, err)
	_, err = feegrantkeeper.NewMsgServerImpl(a.FeeGrantKeeper).RevokeAllowance(ctx, &feegrant.MsgRevokeAllowance{Granter: corp, Grantee: revoked.String()})
	require.NoError(t, err)
	e.finalize(t)

	exported, err := a.ExportAppStateAndValidators(false, nil, nil)
	require.NoError(t, err)
	b, err := New(log.NewNopLogger(), dbm.NewMemDB(), true, simtestutil.AppOptionsMap{flags.FlagHome: t.TempDir(), server.FlagInvCheckPeriod: uint(0)}, baseapp.SetChainID(feeGranterChainID))
	require.NoError(t, err)
	params := *simtestutil.DefaultConsensusParams
	params.Block = &cmtproto.BlockParams{MaxBytes: 22020096, MaxGas: -1}
	params.Authority = nil
	_, err = b.InitChain(&abci.RequestInitChain{
		ChainId: feeGranterChainID, Time: e.now, ConsensusParams: &params, AppStateBytes: exported.AppState, InitialHeight: exported.Height,
	})
	require.NoError(t, err)
	_, err = b.FinalizeBlock(&abci.RequestFinalizeBlock{Height: exported.Height, Time: e.now})
	require.NoError(t, err)
	_, err = b.Commit()
	require.NoError(t, err)

	want, err := a.VsKeeper.ExportGenesis(a.NewContext(true))
	require.NoError(t, err)
	got, err := b.VsKeeper.ExportGenesis(b.NewContext(true))
	require.NoError(t, err)
	require.Equal(t, want, got)
	require.Len(t, got.VsAccountBudgets, 1)
	for _, account := range []sdk.AccAddress{budgeted, revoked} {
		total, err := b.DeKeeper.VSAccountFeeAllowance(b.NewContext(true), 4, account.String())
		require.NoError(t, err)
		require.Equal(t, fee, total)
	}
}
