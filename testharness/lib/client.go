package lib

import (
	"context"
	"os"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

const addressPrefix = "verana"

// ClientConfig holds the configuration for the Cosmos client
type ClientConfig struct {
	AddressPrefix string
	HomeDir       string
	NodeAddress   string
	Gas           string
}

// DefaultConfig returns the default client configuration
func DefaultConfig() ClientConfig {
	// Get values from environment variables or use defaults
	return ClientConfig{
		AddressPrefix: getEnvOrDefault("ADDRESS_PREFIX", "verana"),
		HomeDir:       getEnvOrDefault("HOME_DIR", "~/.verana"),
		NodeAddress:   getEnvOrDefault("NODE_RPC", ""),
		Gas:           getEnvOrDefault("GAS", "auto"),
	}
}

// NewClient creates a Cosmos client that pays the network gas price, the exact required fee.
func NewClient(ctx context.Context, config ClientConfig) (cosmosclient.Client, error) {
	clientOpts := []cosmosclient.Option{
		cosmosclient.WithAddressPrefix(config.AddressPrefix),
		cosmosclient.WithHome(config.HomeDir),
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
	gp, err := NetworkGasPrice(client, ctx)
	if err != nil {
		return client, err
	}
	return cosmosclient.New(ctx, append(clientOpts, cosmosclient.WithGasPrices(gp.NetworkGasPriceNative.String()+tdtypes.BondDenom))...)
}

// getEnvOrDefault gets an environment variable or returns the default
func getEnvOrDefault(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}
