package cmd

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRootCmd_HasNoGentx(t *testing.T) {
	root := NewRootCmd()
	for _, path := range [][]string{{"gentx"}, {"collect-gentxs"}, {"genesis", "gentx"}, {"genesis", "collect-gentxs"}} {
		c, _, _ := root.Find(path)
		require.NotEqual(t, path[len(path)-1], c.Name(), path)
	}
	for _, name := range []string{"add-genesis-account", "add-council", "validate"} {
		c, _, err := root.Find([]string{"genesis", name})
		require.NoError(t, err)
		require.Equal(t, name, c.Name())
	}
}
