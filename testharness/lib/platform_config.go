package lib

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
)

// Networks the harness knows; any other NETWORK needs NODE_RPC.
const (
	PlatformLocal   = "local"
	PlatformDevnet  = "devnet"
	PlatformTestnet = "testnet"
)

// PlatformDefaultShortEpochMax is the longest epoch_length on which "short-epoch" journeys run.
const PlatformDefaultShortEpochMax = 5 * time.Minute

var platformRPC = map[string]string{
	PlatformLocal:   "http://localhost:26657",
	PlatformDevnet:  "http://node1.devnet.verana.network:26657",
	PlatformTestnet: "http://node1.testnet.verana.network:26657",
}

// platformState is what NewClient set up for the run.
var platformState struct {
	sync.Mutex
	client *cosmosclient.Client
	config ClientConfig
	faucet string // keyring name of the faucet
}

func platformPresetRPC(network string) string { return platformRPC[network] }

// platformPresetHome is the default keyring directory: the local chain's on a local network, a
// harness keyring of its own on any other.
func platformPresetHome(network string) string {
	if network == "" || network == PlatformLocal {
		return "~/.verana"
	}
	return filepath.Join("~", ".verana-harness", network)
}

// platformExpandHome expands a leading ~ to the user's home directory.
func platformExpandHome(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return filepath.Join(home, strings.TrimPrefix(path, "~"))
}

// platformLoopback reports whether the endpoint rpc is on this host.
func platformLoopback(rpc string) bool {
	u, err := url.Parse(rpc)
	if err != nil {
		return false
	}
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// platformRESTOf is port 1317 of the host of the RPC endpoint rpc.
func platformRESTOf(rpc string) string {
	u, err := url.Parse(rpc)
	if err != nil || u.Hostname() == "" {
		return "http://localhost:1317"
	}
	return fmt.Sprintf("%s://%s:1317", u.Scheme, u.Hostname())
}

// PlatformConfig returns the configuration of the client NewClient created last.
func PlatformConfig() ClientConfig {
	platformState.Lock()
	defer platformState.Unlock()
	return platformState.config
}

// PlatformIsLocal reports whether the harness runs against a local chain (NETWORK=local).
func PlatformIsLocal() bool {
	n := PlatformConfig().Network
	return n == "" || n == PlatformLocal
}

// PlatformShortEpochMax is SHORT_EPOCH_MAX, the longest epoch_length on which "short-epoch" journeys run.
func PlatformShortEpochMax() (time.Duration, error) {
	v := os.Getenv("SHORT_EPOCH_MAX")
	if v == "" {
		return PlatformDefaultShortEpochMax, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("SHORT_EPOCH_MAX: %w", err)
	}
	return d, nil
}

// PlatformRESTGet decodes the JSON the node's REST endpoint serves at path into out.
func PlatformRESTGet(ctx context.Context, path string, out any) error {
	base := strings.TrimRight(PlatformConfig().NodeREST, "/")
	if base == "" {
		base = "http://localhost:1317"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/"+strings.TrimLeft(path, "/"), nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s: %s", req.URL, resp.Status, strings.TrimSpace(string(body)))
	}
	return json.Unmarshal(body, out)
}
