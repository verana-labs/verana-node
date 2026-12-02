package cmd

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseCouncilFile(t *testing.T) {
	file, err := parseCouncilFile([]byte(`{"corporations":[{"vid":"did:example:a","language":"en","members":["alice"]}]}`))
	require.NoError(t, err)
	require.Equal(t, "did:example:a", file.Corporations[0].Vid)

	_, err = parseCouncilFile([]byte(`{"corporations":[{"did":"did:example:a","language":"en","members":["alice"]}]}`))
	require.ErrorContains(t, err, `unknown field "did"`)
}
