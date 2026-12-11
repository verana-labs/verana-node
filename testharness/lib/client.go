package lib

import (
	"context"
	"fmt"
	"os"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

const addressPrefix = "verana"

// GasPriceMargin multiplies the gas price at start in the fee the client signs.
const GasPriceMargin = 2

// ClientConfig holds the configuration for the Cosmos client
type ClientConfig struct {
	AddressPrefix  string
	HomeDir        string
	NodeAddress    string
	Gas            string
	Network        string // local, devnet or testnet
	NodeREST       string // REST endpoint of the node
	ChainID        string // expected chain id; empty accepts the node's
	KeyringBackend string
}

// DefaultConfig returns the client configuration from the environment and the NETWORK presets.
func DefaultConfig() ClientConfig {
	network := os.Getenv("NETWORK")
	if network == "" && (os.Getenv("NODE_RPC") == "" || platformLoopback(os.Getenv("NODE_RPC"))) {
		network = PlatformLocal
	}
	rpc := getEnvOrDefault("NODE_RPC", platformPresetRPC(network))
	return ClientConfig{
		AddressPrefix:  getEnvOrDefault("ADDRESS_PREFIX", "verana"),
		HomeDir:        platformExpandHome(getEnvOrDefault("HOME_DIR", platformPresetHome(network))),
		NodeAddress:    rpc,
		Gas:            getEnvOrDefault("GAS", "auto"),
		Network:        network,
		NodeREST:       getEnvOrDefault("NODE_REST", platformRESTOf(rpc)),
		ChainID:        os.Getenv("CHAIN_ID"),
		KeyringBackend: getEnvOrDefault("KEYRING_BACKEND", string(cosmosaccount.KeyringTest)),
	}
}

// NewClient creates a Cosmos client that pays the network gas price, the exact required fee,
// and imports the faucet and council keys of the environment into its keyring.
func NewClient(ctx context.Context, config ClientConfig) (cosmosclient.Client, error) {
	if config.Network == "" {
		return cosmosclient.Client{}, fmt.Errorf("NODE_RPC %s is not a local node: set NETWORK (local, devnet, testnet or another name), since local-only journeys change a chain as a disposable one", config.NodeAddress)
	}
	if config.NodeAddress == "" && platformPresetRPC(config.Network) == "" {
		return cosmosclient.Client{}, fmt.Errorf("NETWORK %q is not local, devnet or testnet: set NODE_RPC", config.Network)
	}
	clientOpts := []cosmosclient.Option{
		cosmosclient.WithAddressPrefix(config.AddressPrefix),
		cosmosclient.WithHome(config.HomeDir),
	}
	if config.KeyringBackend != "" {
		clientOpts = append(clientOpts, cosmosclient.WithKeyringBackend(cosmosaccount.KeyringBackend(config.KeyringBackend)))
	}

	// Use gas auto estimation with adjustment for reliable gas handling
	if config.Gas == "auto" {
		clientOpts = append(clientOpts,
			cosmosclient.WithGas("auto"),
			cosmosclient.WithGasAdjustment(1.5),
		)
	} else {
		clientOpts = append(clientOpts, cosmosclient.WithGas(config.Gas))
	}

	if config.NodeAddress != "" {
		clientOpts = append(clientOpts, cosmosclient.WithNodeAddress(config.NodeAddress))
	}

	client, err := cosmosclient.New(ctx, clientOpts...)
	if err != nil {
		return client, err
	}
	if config.ChainID != "" && client.Context().ChainID != config.ChainID {
		return client, fmt.Errorf("CHAIN_ID is %s but the node at %s runs %s", config.ChainID, config.NodeAddress, client.Context().ChainID)
	}
	gp, err := NetworkGasPrice(client, ctx)
	if err != nil {
		return client, fmt.Errorf("network gas price of %s, which a v5 node serves: %w", client.Context().ChainID, err)
	}
	// signed with a margin: one epoch boundary can at most double the price (NET-FEE-1), and only the required
	// fee is deducted (NET-FEE-2)
	signed := gp.NetworkGasPriceNative.MulInt64(GasPriceMargin)
	client, err = cosmosclient.New(ctx, append(clientOpts, cosmosclient.WithGasPrices(signed.String()+tdtypes.BondDenom))...)
	if err != nil {
		return client, err
	}
	return client, platformSetup(client, config)
}

// getEnvOrDefault gets an environment variable or returns the default
func getEnvOrDefault(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}
