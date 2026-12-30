package lib

import (
	"context"
	"fmt"

	"cosmossdk.io/math"
	"github.com/cosmos/cosmos-sdk/client/tx"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// NetworkGasPrice returns the current network gas price and gas caps.
func NetworkGasPrice(client cosmosclient.Client, ctx context.Context) (*tdtypes.QueryGetNetworkGasPriceResponse, error) {
	return tdtypes.NewQueryClient(client.Context()).GetNetworkGasPrice(ctx, &tdtypes.QueryGetNetworkGasPriceRequest{})
}

// RequiredFee is gas × network_gas_price_native, rounded up to a whole uvna.
func RequiredFee(price math.LegacyDec, gas uint64) math.Int {
	return price.MulInt(math.NewIntFromUint64(gas)).Ceil().TruncateInt()
}

// GasCap is the gas limit a fee-granted transaction carrying msgs may declare.
func GasCap(gp *tdtypes.QueryGetNetworkGasPriceResponse, msgs ...sdk.Msg) uint64 {
	var limit uint64
	for _, m := range msgs {
		for _, e := range gp.MaxGasPerMsgType {
			if e.MsgTypeUrl == sdk.MsgTypeURL(m) {
				limit += e.MaxGas
			}
		}
	}
	return limit
}

// TxFee is the gas limit, declared fee and fee granter of a transaction; Amino signs it in amino-json.
type TxFee struct {
	Gas     uint64
	Fee     sdk.Coins
	Granter string
	Amino   bool
}

// BroadcastWithFee signs msgs with an explicit fee; a transaction refused at admission returns its check response.
func BroadcastWithFee(client cosmosclient.Client, ctx context.Context, account cosmosaccount.Account, fee TxFee, msgs ...sdk.Msg) (*sdk.TxResponse, error) {
	res, err := broadcastWithFee(client, ctx, account, fee, msgs...)
	if err != nil || res.Code != 0 {
		return res, err
	}
	result, err := client.WaitForTx(ctx, res.TxHash)
	if err != nil {
		return nil, fmt.Errorf("wait for %s: %w", res.TxHash, err)
	}
	return sdk.NewResponseResultTx(result, nil, ""), nil
}

// broadcastWithFee signs msgs with an explicit fee and returns the check response, without waiting for the block.
func broadcastWithFee(client cosmosclient.Client, ctx context.Context, account cosmosaccount.Account, fee TxFee, msgs ...sdk.Msg) (*sdk.TxResponse, error) {
	sdk.GetConfig().SetBech32PrefixForAccount(addressPrefix, addressPrefix+"pub")
	from, err := account.Record.GetAddress()
	if err != nil {
		return nil, err
	}
	cctx := client.Context().WithFromName(account.Name).WithFromAddress(from)
	num, seq, err := authtypes.AccountRetriever{}.GetAccountNumberSequence(cctx, from)
	if err != nil {
		return nil, err
	}
	txf := client.TxFactory.WithAccountNumber(num).WithSequence(seq).WithGas(fee.Gas).WithFees(fee.Fee.String())
	if fee.Amino {
		txf = txf.WithSignMode(signing.SignMode_SIGN_MODE_LEGACY_AMINO_JSON)
	}
	builder, err := txf.BuildUnsignedTx(msgs...)
	if err != nil {
		return nil, err
	}
	if fee.Granter != "" {
		granter, err := sdk.GetFromBech32(fee.Granter, addressPrefix)
		if err != nil {
			return nil, err
		}
		builder.SetFeeGranter(granter)
	}
	if err := tx.Sign(ctx, txf, account.Name, builder, true); err != nil {
		return nil, err
	}
	bz, err := cctx.TxConfig.TxEncoder()(builder.GetTx())
	if err != nil {
		return nil, err
	}
	return cctx.BroadcastTx(bz)
}

// MainFiatCurrency returns main_fiat_currency.
func MainFiatCurrency(client cosmosclient.Client, ctx context.Context) (string, error) {
	p, err := GetTrustDepositParams(client, ctx)
	if err != nil {
		return "", err
	}
	return p.MainFiatCurrency, nil
}

// NativePrice converts amount of asset into the native denom through Get Price.
func NativePrice(client cosmosclient.Client, ctx context.Context, assetType cstypes.PricingAssetType, asset string, amount math.Int) (math.Int, error) {
	r, err := xrtypes.NewQueryClient(client.Context()).GetPrice(ctx, &xrtypes.QueryGetPriceRequest{
		BaseAssetType: assetType, BaseAsset: asset, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: tdtypes.BondDenom, Amount: amount.String(),
	})
	if err != nil {
		return math.Int{}, err
	}
	price, ok := math.NewIntFromString(r.Price)
	if !ok {
		return math.Int{}, fmt.Errorf("price %q", r.Price)
	}
	return price, nil
}
