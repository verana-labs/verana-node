package lib

import (
	"context"
	"fmt"
	"os"
	"strings"

	"cosmossdk.io/math"
	"github.com/cosmos/cosmos-sdk/crypto/hd"
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
)

// PlatformFaucetName is the keyring name of a FAUCET_MNEMONIC key when the keyring already holds a cooluser.
const PlatformFaucetName = "faucet"

// PlatformSignerFloor is the uvna PlatformPrepare keeps on cooluser when it is not the faucet: journeys
// sign with cooluser as a funded account holding no authorization.
const PlatformSignerFloor = 20_000_000

// platformSetup records the client and imports the faucet and council keys of the environment.
func platformSetup(client cosmosclient.Client, config ClientConfig) error {
	sdk.GetConfig().SetBech32PrefixForAccount(addressPrefix, addressPrefix+"pub")
	_, coolErr := client.AccountRegistry.GetByName(COOLUSER_NAME)
	faucet := COOLUSER_NAME
	if m := strings.TrimSpace(os.Getenv("FAUCET_MNEMONIC")); m != "" {
		// on a keyring without cooluser the faucet takes its name
		name := PlatformFaucetName
		if coolErr != nil {
			name = COOLUSER_NAME
		}
		acc, err := platformImport(client, name, m)
		if err != nil {
			return fmt.Errorf("FAUCET_MNEMONIC: %w", err)
		}
		faucet = acc.Name
	} else if k := os.Getenv("FAUCET_KEY"); k != "" {
		acc, err := client.Account(k)
		if err != nil {
			return fmt.Errorf("FAUCET_KEY %s is not in the keyring at %s: %w", k, config.HomeDir, err)
		}
		faucet = acc.Name
	}
	if faucet != COOLUSER_NAME {
		if _, err := client.AccountRegistry.GetByName(COOLUSER_NAME); err != nil {
			if _, _, err := client.AccountRegistry.Create(COOLUSER_NAME); err != nil {
				return fmt.Errorf("create the %s signer: %w", COOLUSER_NAME, err)
			}
		}
	}
	for i, m := range strings.Split(os.Getenv("COUNCIL_MNEMONICS"), ",") {
		if m = strings.TrimSpace(m); m == "" {
			continue
		}
		if _, err := platformImport(client, fmt.Sprintf("council_key%d", i+1), m); err != nil {
			return fmt.Errorf("COUNCIL_MNEMONICS #%d: %w", i+1, err)
		}
	}
	platformState.Lock()
	defer platformState.Unlock()
	c := client
	platformState.client, platformState.config, platformState.faucet = &c, config, faucet
	return nil
}

// PlatformMnemonicAddress is the address of the first account of mnemonic.
func PlatformMnemonicAddress(mnemonic string) (string, error) {
	bz, err := hd.Secp256k1.Derive()(mnemonic, "", hd.CreateHDPath(sdk.GetConfig().GetCoinType(), 0, 0).String())
	if err != nil {
		return "", err
	}
	return sdk.Bech32ifyAddressBytes(addressPrefix, hd.Secp256k1.Generate()(bz).PubKey().Address())
}

// platformImport returns the keyring account of mnemonic, imported under name, or a free variant of it, when absent.
func platformImport(client cosmosclient.Client, name, mnemonic string) (cosmosaccount.Account, error) {
	addr, err := PlatformMnemonicAddress(mnemonic)
	if err != nil {
		return cosmosaccount.Account{}, err
	}
	if acc, err := client.AccountRegistry.GetByAddress(addr); err == nil {
		return acc, nil
	}
	for i := 1; i < 100; i++ {
		n := name
		if i > 1 {
			n = fmt.Sprintf("%s_%d", name, i)
		}
		if _, err := client.AccountRegistry.GetByName(n); err == nil {
			continue
		}
		return client.AccountRegistry.Import(n, mnemonic, "")
	}
	return cosmosaccount.Account{}, fmt.Errorf("no free keyring name for %s", name)
}

// PlatformFaucet returns the keyring account that funds the harness: the key of FAUCET_MNEMONIC or
// FAUCET_KEY, else cooluser.
func PlatformFaucet(client cosmosclient.Client) (cosmosaccount.Account, string, error) {
	platformState.Lock()
	name := platformState.faucet
	platformState.Unlock()
	if name == "" {
		name = COOLUSER_NAME
	}
	acc, err := client.AccountRegistry.GetByName(name)
	if err != nil {
		return acc, "", fmt.Errorf("no faucet: the keyring has no %s key, set FAUCET_MNEMONIC or FAUCET_KEY", name)
	}
	addr, err := acc.Address(addressPrefix)
	return acc, addr, err
}

// PlatformFaucetAddress is the faucet's address: the harness returns the coins it no longer needs there.
func PlatformFaucetAddress(client cosmosclient.Client) string {
	if _, addr, err := PlatformFaucet(client); err == nil {
		return addr
	}
	return COOLUSER_ADDRESS
}

// PlatformFund sends amount to to from the faucet. A coin the faucet does not hold enough of comes from
// the local genesis account cooluser when the keyring holds it.
func PlatformFund(client cosmosclient.Client, ctx context.Context, to string, amount sdk.Coins) error {
	from, fromAddr, err := PlatformFaucet(client)
	if err != nil {
		return err
	}
	if fromAddr != COOLUSER_ADDRESS && !platformHolds(client, ctx, fromAddr, amount) {
		if cool, err := client.AccountRegistry.GetByAddress(COOLUSER_ADDRESS); err == nil {
			from, fromAddr = cool, COOLUSER_ADDRESS
		}
	}
	if _, err := Send(client, ctx, from, &banktypes.MsgSend{FromAddress: fromAddr, ToAddress: to, Amount: amount}); err != nil {
		return fmt.Errorf("fund %s with %s from %s: %w", to, amount, from.Name, err)
	}
	return nil
}

func platformHolds(client cosmosclient.Client, ctx context.Context, addr string, amount sdk.Coins) bool {
	for _, coin := range amount {
		if b, err := BalanceOf(client, ctx, addr, coin.Denom); err != nil || b.LT(coin.Amount) {
			return false
		}
	}
	return true
}

// PlatformTopUp funds the keyring account name from the faucet up to floor uvna.
func PlatformTopUp(client cosmosclient.Client, ctx context.Context, name string, floor math.Int) error {
	acc, err := client.AccountRegistry.GetByName(name)
	if err != nil {
		return err
	}
	addr, err := acc.Address(addressPrefix)
	if err != nil {
		return err
	}
	b, err := BalanceOf(client, ctx, addr, "uvna")
	if err != nil || !b.LT(floor) {
		return err
	}
	return PlatformFund(client, ctx, addr, Uvna(floor.Sub(b)))
}
