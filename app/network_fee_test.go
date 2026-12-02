package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/collections"

	abci "github.com/cometbft/cometbft/abci/types"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/stretchr/testify/require"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func uvnaCoins(n int64) sdk.Coins { return sdk.NewCoins(sdk.NewInt64Coin("uvna", n)) }

// NET-FEE-2 through the real ante chain: the required fee is deducted, never the declared excess, and goes to the pool.
func TestNetworkFee_RequiredFeeToPool(t *testing.T) {
	e := newFeeGranterEnv(t)
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	send := &banktypes.MsgSend{FromAddress: e.opAddr().String(), ToAddress: e.other.String(), Amount: uvnaCoins(1)}
	payer0, pool0 := e.uvna(e.opAddr()), e.uvna(pool)

	res := e.finalize(t, e.signedTxWith(t, e.op, nil, envGas, uvnaCoins(10*envFee), send))[0]
	require.Zero(t, res.Code, res.Log)
	require.Equal(t, payer0-envFee-1, e.uvna(e.opAddr()))
	require.Equal(t, pool0+envFee, e.uvna(pool))
	require.Zero(t, e.uvna(authtypes.NewModuleAddress(authtypes.FeeCollectorName)))
}

// A fee below the required fee, or in another denom, is rejected at admission and at execution, with no deduction.
func TestNetworkFee_RejectsShortOrForeignFee(t *testing.T) {
	e := newFeeGranterEnv(t)
	send := &banktypes.MsgSend{FromAddress: e.opAddr().String(), ToAddress: e.other.String(), Amount: uvnaCoins(1)}
	for _, tc := range []struct {
		name string
		fee  sdk.Coins
		code uint32
	}{
		{"one below", uvnaCoins(envFee - 1), sdkerrors.ErrInsufficientFee.ABCICode()},
		{"foreign denom", sdk.NewCoins(sdk.NewInt64Coin(sdk.DefaultBondDenom, 10*envFee)), sdkerrors.ErrInvalidCoins.ABCICode()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bz := e.signedTxWith(t, e.op, nil, envGas, tc.fee, send)
			check, err := e.app.CheckTx(&abci.RequestCheckTx{Tx: bz, Type: abci.CheckTxType_New})
			require.NoError(t, err)
			require.Equal(t, tc.code, check.Code, check.Log)
			payer0 := e.uvna(e.opAddr())
			res := e.finalize(t, bz)[0]
			require.Equal(t, tc.code, res.Code, res.Log)
			require.Equal(t, payer0, e.uvna(e.opAddr()))
		})
	}
}

// NET-FEE-3: a fee-granted tx over the gas cap of its messages is refused before any deduction or allowance use.
func TestNetworkFee_GasCapOfGrantedTx(t *testing.T) {
	e := newFeeGranterEnv(t)
	send := &banktypes.MsgSend{FromAddress: e.opAddr().String(), ToAddress: e.corp.String(), Amount: uvnaCoins(1)}
	multi := &banktypes.MsgMultiSend{
		Inputs:  []banktypes.Input{{Address: e.opAddr().String(), Coins: uvnaCoins(1)}},
		Outputs: []banktypes.Output{{Address: e.corp.String(), Coins: uvnaCoins(1)}},
	}
	ctx := e.nextBlockCtx()
	require.NoError(t, e.app.FeeGrantKeeper.UpdateAllowance(ctx, e.other, e.opAddr(), &feegrant.BasicAllowance{SpendLimit: uvnaCoins(10 * envFee)}))
	e.finalize(t)
	allowance := func() feegrant.FeeAllowanceI {
		a, err := e.app.FeeGrantKeeper.GetAllowance(e.app.NewContext(true), e.other, e.opAddr())
		require.NoError(t, err)
		return a
	}
	granter0, payer0, allowance0 := e.uvna(e.other), e.uvna(e.opAddr()), allowance()

	over := e.signedTxWith(t, e.op, e.other, envGas+1, uvnaCoins(envGas), send)
	res := e.finalize(t, over)[0]
	require.Equal(t, sdkerrors.ErrInvalidGasLimit.ABCICode(), res.Code, res.Log)
	require.Contains(t, res.Log, "gas cap of a fee-granted transaction")
	require.Equal(t, granter0, e.uvna(e.other))
	require.Equal(t, allowance0, allowance(), "the allowance is not drawn")

	unlisted := e.signedTxWith(t, e.op, e.other, envGas, uvnaCoins(envFee), multi)
	res = e.finalize(t, unlisted)[0]
	require.Equal(t, sdkerrors.ErrInvalidGasLimit.ABCICode(), res.Code, res.Log)

	// the same gas paid by the signer itself has no cap
	self := e.signedTxWith(t, e.op, nil, envGas+1, uvnaCoins(envGas), send)
	res = e.finalize(t, self)[0]
	require.Zero(t, res.Code, res.Log)
	require.Equal(t, payer0-int64(envGas+1+3)/4-1, e.uvna(e.opAddr()))

	// the allowance is drawn at the required fee, never at the declared one
	within := e.signedTxWith(t, e.op, e.other, envGas, uvnaCoins(2*envFee), send)
	res = e.finalize(t, within)[0]
	require.Zero(t, res.Code, res.Log)
	require.Equal(t, granter0-envFee, e.uvna(e.other))
	require.Equal(t, uvnaCoins(9*envFee), allowance().(*feegrant.BasicAllowance).SpendLimit)
}

// The default max_gas_per_msg_type lists every VPR message and the group messages a corporation runs.
func TestDefaultMaxGasPerMsgTypeListsEveryVPRMessage(t *testing.T) {
	e := newFeeGranterEnv(t)
	listed := make(map[string]bool)
	for _, m := range tdtypes.DefaultMaxGasPerMsgType() {
		listed[m.MsgTypeUrl] = true
	}
	registered := make(map[string]bool)
	for _, url := range e.app.InterfaceRegistry().ListImplementations(sdk.MsgInterfaceProtoName) {
		registered[url] = true
		if strings.HasPrefix(url, "/verana.") {
			require.True(t, listed[url], url)
		}
	}
	for url := range listed {
		require.True(t, registered[url], "%s is not a registered message", url)
	}
	for _, url := range []string{"MsgSubmitProposal", "MsgVote", "MsgExec", "MsgWithdrawProposal", "MsgUpdateGroupMembers"} {
		require.True(t, listed["/cosmos.group.v1."+url], url)
	}
	require.NoError(t, tdtypes.DefaultParams().Validate())
}

// [XRG] the genesis feeder of the genesis pair needs max_deviation_bps, and without the genesis entry no gas price
// exists: InitChain refuses both.
func TestInitChain_GenesisExchangeRate(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(e *feeGranterEnv, xg *xrtypes.GenesisState)
		err    string
	}{
		{"feeder without max_deviation_bps", func(e *feeGranterEnv, xg *xrtypes.GenesisState) {
			xg.ExchangeRateAuthorizations = []xrtypes.ExchangeRateAuthorization{{XrId: 1, Feeder: e.opAddr().String(), Expiration: e.now.AddDate(1, 0, 0)}}
		}, "needs max_deviation_bps"},
		{"no genesis exchange rate", func(_ *feeGranterEnv, xg *xrtypes.GenesisState) {
			*xg = *xrtypes.DefaultGenesis()
		}, "the genesis exchange rate entry is required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, gen := newFeeGranterGenesis(t)
			var xg xrtypes.GenesisState
			e.app.AppCodec().MustUnmarshalJSON(gen[xrtypes.ModuleName], &xg)
			tc.mutate(e, &xg)
			require.NoError(t, xg.Validate())
			gen[xrtypes.ModuleName] = e.app.AppCodec().MustMarshalJSON(&xg)
			// module InitGenesis panics, the app's own genesis steps return errors
			err := func() (err error) {
				defer func() {
					if r := recover(); r != nil {
						err = fmt.Errorf("%v", r)
					}
				}()
				return e.initChain(gen)
			}()
			require.ErrorContains(t, err, tc.err)
		})
	}
}

// Simulating the signed bytes of a funded payer's transaction charges what its delivery charges, the fee checker's
// reads and the fee debit included, on the own and the fee-granted paths alike.
func TestNetworkFee_SimulationMatchesDelivery(t *testing.T) {
	e := newFeeGranterEnv(t)
	send := &banktypes.MsgSend{FromAddress: e.execAddr().String(), ToAddress: e.other.String(), Amount: uvnaCoins(1)}
	for _, granter := range []sdk.AccAddress{nil, e.corp} {
		bz := e.signedTxWith(t, e.exec, granter, envGas, uvnaCoins(envFee), send)
		gi, _, err := e.app.Simulate(bz)
		require.NoError(t, err)
		res := e.finalize(t, bz)[0]
		require.Zero(t, res.Code, res.Log)
		require.Equal(t, int64(gi.GasUsed), res.GasUsed, "granter %v", granter)
	}
}

// NET-FEE-2 "simulation is unaffected": a signer holding no uvna, whose fees a corporation pays, still simulates
// the way cosmjs does (gas 0, no fee, no granter).
func TestNetworkFee_ZeroBalanceSignerSimulates(t *testing.T) {
	e := newFeeGranterEnv(t)
	key := secp256k1.GenPrivKey()
	addr := sdk.AccAddress(key.PubKey().Address())
	ctx := e.nextBlockCtx()
	require.NoError(t, e.app.FeeGrantKeeper.GrantAllowance(ctx, e.corp, addr, &feegrant.BasicAllowance{}))
	e.finalize(t)
	require.Zero(t, e.uvna(addr))

	grant, err := feegrant.NewMsgGrantAllowance(&feegrant.BasicAllowance{}, addr, e.other)
	require.NoError(t, err)
	for _, granter := range []sdk.AccAddress{nil, e.corp} {
		gi, _, err := e.app.Simulate(e.signedTxWith(t, key, granter, 0, nil, grant))
		require.NoError(t, err, "granter %v", granter)
		require.NotZero(t, gi.GasUsed)
	}
}

// The default caps cover the costliest fee path: a sponsored Update Exchange Rate, whose sponsor allowance has the
// MOD-DE-MSG-10 shape (a filter of every max_gas_per_msg_type key), runs at its default cap.
func TestNetworkFee_SponsoredTxFitsDefaultCap(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	p := a.TrustdepositKeeper.GetParams(ctx)
	p.MaxGasPerMsgType = tdtypes.DefaultMaxGasPerMsgType()
	require.NoError(t, a.TrustdepositKeeper.SetParams(ctx, p))
	sponsor := sdk.AccAddress([]byte("sponsor_policy______"))
	require.NoError(t, a.BankKeeper.SendCoins(ctx, e.other, sponsor, uvnaCoins(1e9)))
	sp := cotypes.Corporation{Id: 9, PolicyAddress: sponsor.String(), Did: "did:example:sponsor"}
	require.NoError(t, a.CoKeeper.Corporation.Set(ctx, sp.Id, sp))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, sp.PolicyAddress, sp.Id))
	corp, err := a.CoKeeper.GetCorporationByPolicyAddress(ctx, e.corp.String())
	require.NoError(t, err)
	corp.SponsorCorporationId = sp.Id
	require.NoError(t, a.CoKeeper.Corporation.Set(ctx, corp.Id, corp))
	require.NoError(t, a.DeKeeper.Sponsorships.Set(ctx, collections.Join(sp.Id, corp.Id), detypes.Sponsorship{
		SponsorCorporationId: sp.Id, SponsoredCorporationId: corp.Id, CoversFees: true,
	}))
	urls, err := a.TrustdepositKeeper.MaxGasMsgTypeURLs(ctx)
	require.NoError(t, err)
	allowance, err := feegrant.NewAllowedMsgAllowance(&feegrant.BasicAllowance{SpendLimit: uvnaCoins(1e9)}, urls)
	require.NoError(t, err)
	require.NoError(t, a.FeeGrantKeeper.GrantAllowance(ctx, sponsor, e.corp, allowance))
	e.finalize(t)

	ctx = e.nextBlockCtx()
	require.NoError(t, a.XrKeeper.ExchangeRateAuthorizations.Set(ctx, collections.Join(uint64(1), e.execAddr()),
		xrtypes.ExchangeRateAuthorizationRecord{Expiration: e.now.Add(time.Hour).Unix(), MaxDeviationBps: 500}))
	e.finalize(t)
	update := &xrtypes.MsgUpdateExchangeRate{Signer: e.execAddr().String(), Id: 1, Rate: 1_000_000}
	limit := a.TrustdepositKeeper.GasCap(e.app.NewContext(true), []sdk.Msg{update})
	sponsor0, corp0 := e.uvna(sponsor), e.uvna(e.corp)
	over := e.finalize(t, e.signedTxWith(t, e.exec, e.corp, limit+1, uvnaCoins(int64(limit/4+1)), update))[0]
	require.Equal(t, sdkerrors.ErrInvalidGasLimit.ABCICode(), over.Code, over.Log)
	require.Equal(t, sponsor0, e.uvna(sponsor))
	require.Equal(t, corp0, e.uvna(e.corp))
	got, err := a.FeeGrantKeeper.GetAllowance(e.app.NewContext(true), sponsor, e.corp)
	require.NoError(t, err)
	require.Equal(t, allowance.Allowance, got.(*feegrant.AllowedMsgAllowance).Allowance, "neither allowance is drawn over the cap")

	res := e.finalize(t, e.signedTxWith(t, e.exec, e.corp, limit, uvnaCoins(int64(limit/4)), update))[0]
	require.Zero(t, res.Code, res.Log)
	require.Equal(t, sponsor0-int64(limit/4), e.uvna(sponsor), "the sponsor paid")
	t.Logf("sponsored Update Exchange Rate: %d gas used of its %d cap", res.GasUsed, limit)
}
