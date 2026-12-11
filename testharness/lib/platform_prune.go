package lib

import (
	"context"
	"fmt"
	"os"
	"sync"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
)

// platformSweepGas is the gas limit of the transaction returning a key's coins to the faucet.
const platformSweepGas = 200_000

// platformKeys are the keyring keys this run created.
var platformKeys struct {
	sync.Mutex
	names []string
}

// NewKey creates the keyring key name, unfunded; PlatformPruneKeys removes it at the end of the run.
func NewKey(client cosmosclient.Client, name string) (cosmosaccount.Account, string, error) {
	acc, _, err := client.AccountRegistry.Create(name)
	if err != nil {
		return acc, "", err
	}
	platformKeys.Lock()
	platformKeys.names = append(platformKeys.names, name)
	platformKeys.Unlock()
	addr, err := acc.Address(addressPrefix)
	return acc, addr, err
}

// PlatformKeepKeys reports whether KEEP_KEYS asks to keep the keys the run created.
func PlatformKeepKeys() bool {
	v := os.Getenv("KEEP_KEYS")
	return v != "" && v != "0" && v != "false"
}

// PlatformPruneKeys deletes the keys this run created, so that the keyring does not grow with every run. Off a
// local chain it first returns their coins to the faucet, and keeps a key whose coins it could not return. It
// returns how many keys it deleted and kept, and the uvna returned.
func PlatformPruneKeys(ctx context.Context, client cosmosclient.Client) (int, int, math.Int, error) {
	platformKeys.Lock()
	names := platformKeys.names
	platformKeys.names = nil
	platformKeys.Unlock()
	returned := math.ZeroInt()
	keep := map[string]bool{}
	if !PlatformIsLocal() && len(names) > 0 {
		var err error
		if returned, keep, err = platformSweep(ctx, client, names); err != nil {
			return 0, len(names), returned, err
		}
	}
	deleted := 0
	for _, n := range names {
		if keep[n] {
			continue
		}
		if err := client.AccountRegistry.DeleteByName(n); err != nil {
			return deleted, len(keep), returned, fmt.Errorf("delete key %s: %w", n, err)
		}
		deleted++
	}
	return deleted, len(keep), returned, nil
}

// platformSweep sends the coins of each key, less the fee, to the faucet: one transaction per key, all broadcast
// before any is waited for, since each key signs only its own. It returns the uvna returned and the keys still
// holding coins: a refused or failed transaction, or other coins and no uvna for the fee.
func platformSweep(ctx context.Context, client cosmosclient.Client, names []string) (math.Int, map[string]bool, error) {
	returned, keep := math.ZeroInt(), map[string]bool{}
	_, faucet, err := PlatformFaucet(client)
	if err != nil {
		return returned, keep, err
	}
	gp, err := NetworkGasPrice(client, ctx)
	if err != nil {
		return returned, keep, err
	}
	// the price may double at the next boundary (NET-FEE-1)
	fee := RequiredFee(gp.NetworkGasPriceNative.MulInt64(GasPriceMargin), platformSweepGas)
	bank := banktypes.NewQueryClient(client.Context())
	sent := map[string]string{} // tx hash → key
	pending := map[string]math.Int{}
	for _, n := range names {
		acc, err := client.Account(n)
		if err != nil {
			continue
		}
		addr, err := acc.Address(addressPrefix)
		if err != nil {
			return returned, keep, err
		}
		all, err := bank.AllBalances(ctx, &banktypes.QueryAllBalancesRequest{Address: addr})
		if err != nil {
			return returned, keep, err
		}
		uvna := all.Balances.AmountOf("uvna")
		if !uvna.GT(fee) {
			if !all.Balances.Sub(sdk.NewCoins(sdk.NewCoin("uvna", uvna))...).IsZero() {
				keep[n] = true
			}
			continue
		}
		amount := all.Balances.Sub(sdk.NewCoin("uvna", fee))
		res, err := broadcastWithFee(client, ctx, acc, TxFee{Gas: platformSweepGas, Fee: Uvna(fee)},
			&banktypes.MsgSend{FromAddress: addr, ToAddress: faucet, Amount: amount})
		if err != nil || res.Code != 0 {
			keep[n] = true
			continue
		}
		sent[res.TxHash], pending[res.TxHash] = n, uvna.Sub(fee)
	}
	for h, n := range sent {
		r, err := client.WaitForTx(ctx, h)
		if err != nil || r.TxResult.Code != 0 {
			keep[n] = true
			continue
		}
		returned = returned.Add(pending[h])
	}
	return returned, keep, nil
}
