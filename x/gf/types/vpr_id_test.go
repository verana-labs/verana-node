package types_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/gf/types"
)

func TestVprIDFromChainID(t *testing.T) {
	tests := []struct {
		chainID string
		want    string
		ok      bool
	}{
		{"vna-mainnet-1", "vna-mainnet", true},
		{"vna-mainnet-12", "vna-mainnet", true},
		{"vna-mainnet", "vna-mainnet", true},
		{"vna-01", "vna-01", true},
		{"x-0", "x-0", true},
		{"vna-1-2", "vna-1", true},
		{"v1", "v1", true},
		{"a-1", "a", true},
		{strings.Repeat("a", 32), strings.Repeat("a", 32), true},
		{strings.Repeat("a", 32) + "-3", strings.Repeat("a", 32), true},
		{strings.Repeat("a", 33), "", false},
		{"Verana-1", "", false},
		{"vna_test-1", "", false},
		{"1vna-1", "", false},
		{"-1", "", false},
		{"", "", false},
		{"vna.test-1", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.chainID, func(t *testing.T) {
			got, err := types.VprIDFromChainID(tc.chainID)
			if !tc.ok {
				require.ErrorIs(t, err, types.ErrInvalidVprID)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestValidateVprID(t *testing.T) {
	for _, id := range []string{"a", "vna-mainnet", "vna-01", "a-", strings.Repeat("a", 32), "a0-9"} {
		require.NoError(t, types.ValidateVprID(id), id)
	}
	for _, id := range []string{"", "A", "1a", "-a", "a b", "a_b", "a:b", strings.Repeat("a", 33), "é"} {
		require.ErrorIs(t, types.ValidateVprID(id), types.ErrInvalidVprID, id)
	}
}
