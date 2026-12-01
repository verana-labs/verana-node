package upgrades_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/app/upgrades"
)

func TestUpgradesRegistered(t *testing.T) {
	require.Empty(t, upgrades.Upgrades)
}
