package iso4217_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/iso4217"
)

func TestMinorUnits(t *testing.T) {
	for code, want := range map[string]uint32{"USD": 2, "EUR": 2, "JPY": 0, "KRW": 0, "KWD": 3, "TND": 3, "VED": 2, "XCG": 2, "ZWG": 2} {
		e, ok := iso4217.MinorUnits(code)
		require.True(t, ok, code)
		require.Equal(t, want, e, code)
	}
	// replaced or withdrawn, and codes without a minor unit or funds codes
	for _, code := range []string{"ANG", "BGN", "ZWL", "XAU", "XDR", "CLF", "UYW", "BOV", "XYZ", "usd", "", "US"} {
		_, ok := iso4217.MinorUnits(code)
		require.False(t, ok, code)
	}
}
