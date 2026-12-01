package iso4217_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/iso4217"
)

func TestMinorUnits(t *testing.T) {
	for code, want := range map[string]uint32{"USD": 2, "EUR": 2, "JPY": 0, "KRW": 0, "KWD": 3, "TND": 3} {
		e, ok := iso4217.MinorUnits(code)
		require.True(t, ok, code)
		require.Equal(t, want, e, code)
	}
	for _, code := range []string{"XYZ", "usd", "", "US"} {
		_, ok := iso4217.MinorUnits(code)
		require.False(t, ok, code)
	}
}
