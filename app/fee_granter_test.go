package app

import (
	"fmt"
	"testing"
	"time"

	"cosmossdk.io/log/v2"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtjson "github.com/cometbft/cometbft/libs/json"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	"github.com/cosmos/cosmos-sdk/server"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsign "github.com/cosmos/cosmos-sdk/x/auth/signing"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/stretchr/testify/require"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	demodulekeeper "github.com/verana-labs/verana-node/x/de/keeper"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
)

const feeGranterChainID = "verana-test-1"

type feeGranterEnv struct {
	app    *App
	now    time.Time
	height int64

	op, exec    cryptotypes.PrivKey
	corp, other sdk.AccAddress
}

// newFeeGranterEnv starts a one-validator app and seeds corporation 4, with a
// plain allowance from it to exec and from other to op.
func newFeeGranterEnv(t *testing.T) *feeGranterEnv {
	t.Helper()
	opts := simtestutil.AppOptionsMap{flags.FlagHome: t.TempDir(), server.FlagInvCheckPeriod: uint(0)}
	a, err := New(log.NewNopLogger(), dbm.NewMemDB(), true, opts, baseapp.SetChainID(feeGranterChainID))
	require.NoError(t, err)

	e := &feeGranterEnv{
		app: a, now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		op: secp256k1.GenPrivKey(), exec: secp256k1.GenPrivKey(),
		corp:  sdk.AccAddress([]byte("corp_policy_address_")),
		other: sdk.AccAddress([]byte("other_fee_granter___")),
	}
	coins := sdk.NewCoins(sdk.NewInt64Coin(sdk.DefaultBondDenom, 1e12), sdk.NewInt64Coin("uvna", 1e12))
	var accs []authtypes.GenesisAccount
	var bals []banktypes.Balance
	for i, addr := range []sdk.AccAddress{e.opAddr(), e.execAddr(), e.corp, e.other} {
		accs = append(accs, authtypes.NewBaseAccount(addr, nil, uint64(i), 0))
		bals = append(bals, banktypes.Balance{Address: addr.String(), Coins: coins})
	}
	gen := a.DefaultGenesis()
	gen[authtypes.ModuleName] = a.AppCodec().MustMarshalJSON(authtypes.NewGenesisState(authtypes.DefaultParams(), accs))
	bankGen := banktypes.DefaultGenesisState()
	bankGen.Balances = bals
	gen[banktypes.ModuleName] = a.AppCodec().MustMarshalJSON(bankGen)
	spec := GenesisCouncil{Percentage: poatypes.CouncilPercentage, VotingPeriod: time.Hour}
	for i := 0; i < poatypes.MinCouncilCorporations; i++ {
		gc := GenesisCorporation{Did: fmt.Sprintf("did:example:council%d", i), Language: "en", Members: []string{e.opAddr().String()}}
		if i == 0 {
			gc.Validator = &GenesisValidator{Moniker: "v", PubKey: ed25519.GenPrivKey().PubKey()}
		}
		spec.Corporations = append(spec.Corporations, gc)
	}
	require.NoError(t, SetGenesisCouncil(a.AppCodec(), gen, spec, e.now))
	state, err := cmtjson.MarshalIndent(gen, "", " ")
	require.NoError(t, err)

	params := *simtestutil.DefaultConsensusParams
	params.Block = &cmtproto.BlockParams{MaxBytes: 22020096, MaxGas: -1}
	params.Authority = nil
	_, err = a.InitChain(&abci.RequestInitChain{
		ChainId: feeGranterChainID, Time: e.now, ConsensusParams: &params, AppStateBytes: state,
	})
	require.NoError(t, err)
	e.finalize(t)

	ctx := e.nextBlockCtx()
	corp := cotypes.Corporation{Id: 4, PolicyAddress: e.corp.String(), Did: "did:example:corp", AcceptedNgfVersion: 1}
	require.NoError(t, a.CoKeeper.Corporation.Set(ctx, corp.Id, corp))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, corp.PolicyAddress, corp.Id))
	// A plain allowance from corp to exec and from other to op.
	require.NoError(t, a.FeeGrantKeeper.GrantAllowance(ctx, e.corp, e.execAddr(), &feegrant.BasicAllowance{}))
	require.NoError(t, a.FeeGrantKeeper.GrantAllowance(ctx, e.other, e.opAddr(), &feegrant.BasicAllowance{}))
	e.finalize(t)
	return e
}

func (e *feeGranterEnv) opAddr() sdk.AccAddress   { return sdk.AccAddress(e.op.PubKey().Address()) }
func (e *feeGranterEnv) execAddr() sdk.AccAddress { return sdk.AccAddress(e.exec.PubKey().Address()) }

func (e *feeGranterEnv) nextBlockCtx() sdk.Context {
	return e.app.NewNextBlockContext(cmtproto.Header{
		ChainID: feeGranterChainID, Height: e.height + 1, Time: e.now,
	})
}

// finalize commits one block with txs and returns their results.
func (e *feeGranterEnv) finalize(t *testing.T, txs ...[]byte) []*abci.ExecTxResult {
	t.Helper()
	e.height++
	res, err := e.app.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: e.height, Time: e.now, Txs: txs,
	})
	require.NoError(t, err)
	_, err = e.app.Commit()
	require.NoError(t, err)
	return res.TxResults
}

// signedTx signs msgs with signer, paying 1000uvna through granter when set.
func (e *feeGranterEnv) signedTx(t *testing.T, signer cryptotypes.PrivKey, granter sdk.AccAddress, msgs ...sdk.Msg) []byte {
	t.Helper()
	txCfg := e.app.TxConfig()
	acc := e.app.AccountKeeper.GetAccount(e.app.NewContext(true), sdk.AccAddress(signer.PubKey().Address()))
	signMode, err := authsign.APISignModeToInternal(txCfg.SignModeHandler().DefaultMode())
	require.NoError(t, err)

	b := txCfg.NewTxBuilder()
	require.NoError(t, b.SetMsgs(msgs...))
	b.SetGasLimit(1 << 40)
	b.SetFeeAmount(sdk.NewCoins(sdk.NewInt64Coin("uvna", 1000)))
	if granter != nil {
		b.SetFeeGranter(granter)
	}
	sig := signing.SignatureV2{
		PubKey:   signer.PubKey(),
		Data:     &signing.SingleSignatureData{SignMode: signMode},
		Sequence: acc.GetSequence(),
	}
	require.NoError(t, b.SetSignatures(sig))
	signBytes, err := authsign.GetSignBytesAdapter(t.Context(), txCfg.SignModeHandler(), signMode, authsign.SignerData{
		Address: acc.GetAddress().String(), ChainID: feeGranterChainID,
		AccountNumber: acc.GetAccountNumber(), Sequence: acc.GetSequence(), PubKey: signer.PubKey(),
	}, b.GetTx())
	require.NoError(t, err)
	sig.Data.(*signing.SingleSignatureData).Signature, err = signer.Sign(signBytes)
	require.NoError(t, err)
	require.NoError(t, b.SetSignatures(sig))

	bz, err := txCfg.TxEncoder()(b.GetTx())
	require.NoError(t, err)
	return bz
}

func (e *feeGranterEnv) uvna(addr sdk.AccAddress) int64 {
	return e.app.BankKeeper.GetBalance(e.app.NewContext(true), addr, "uvna").Amount.Int64()
}

// [MOD-DE-MSG-3-4] a delegate with no funds accepts its corporation's framework
// through the fee allowance of its grant.
func TestDelegateFeeAllowancePaysCGFAcceptance(t *testing.T) {
	e := newFeeGranterEnv(t)
	delegate := secp256k1.GenPrivKey()
	addr := sdk.AccAddress(delegate.PubKey().Address())

	ctx := e.nextBlockCtx()
	co, err := e.app.CoKeeper.Corporation.Get(ctx, 4)
	require.NoError(t, err)
	co.ActiveVersion = 1
	require.NoError(t, e.app.CoKeeper.Corporation.Set(ctx, co.Id, co))
	_, err = demodulekeeper.NewMsgServerImpl(e.app.DeKeeper).GrantDelegateAuthorization(ctx, &detypes.MsgGrantDelegateAuthorization{
		Corporation: e.corp.String(), Signer: e.corp.String(), Grantee: addr.String(),
		MsgTypes:           []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST},
		FeegrantSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 1e6)),
	})
	require.NoError(t, err)
	e.finalize(t)

	before := e.uvna(e.corp)
	res := e.finalize(t, e.signedTx(t, delegate, e.corp, &gftypes.MsgAcceptCorporationGovernanceFramework{Signer: addr.String(), CorporationId: 4, Version: 1}))[0]
	require.Zero(t, res.Code, res.Log)
	require.Equal(t, before-1000, e.uvna(e.corp))
	require.Zero(t, e.uvna(addr))
}
