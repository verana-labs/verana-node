package lib

import (
	"context"
	"strings"
	"testing"
)

func TestPlatformConfigNetwork(t *testing.T) {
	for _, tc := range []struct {
		network, rpc, want string
	}{
		{"", "", PlatformLocal},
		{"", "http://localhost:26657", PlatformLocal},
		{"", "http://127.0.0.1:26657", PlatformLocal},
		{"", "http://[::1]:26657", PlatformLocal},
		{"", "http://node1.devnet.verana.network:26657", ""},
		{"", "http://172.17.0.2:26657", ""},
		{"devnet", "", PlatformDevnet},
		{"hvnet", "http://localhost:26657", "hvnet"},
	} {
		t.Setenv("NETWORK", tc.network)
		t.Setenv("NODE_RPC", tc.rpc)
		if got := DefaultConfig().Network; got != tc.want {
			t.Errorf("NETWORK=%q NODE_RPC=%q: network %q, want %q", tc.network, tc.rpc, got, tc.want)
		}
	}
}

func TestPlatformRemoteRPCNeedsNetwork(t *testing.T) {
	t.Setenv("NETWORK", "")
	t.Setenv("NODE_RPC", "http://node1.testnet.verana.network:26657")
	_, err := NewClient(context.Background(), DefaultConfig())
	if err == nil || !strings.Contains(err.Error(), "set NETWORK") {
		t.Fatalf("got %v, want a configuration error asking for NETWORK", err)
	}
}
