package cmd

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseCouncilFile(t *testing.T) {
	file, err := parseCouncilFile([]byte(`{"network_framework":{"language":"en","doc_url":"https://n.example/ngf.pdf","doc_digest_sri":"sha384-y"},` +
		`"corporations":[{"vid":"did:example:a","language":"en","doc_url":"https://a.example/gf.pdf","doc_digest_sri":"sha384-x","members":["alice"]}]}`))
	require.NoError(t, err)
	require.Equal(t, "https://n.example/ngf.pdf", file.NetworkFramework.DocURL)
	require.Equal(t, "sha384-y", file.NetworkFramework.DocDigestSRI)
	require.Equal(t, "did:example:a", file.Corporations[0].Vid)
	require.Equal(t, "https://a.example/gf.pdf", file.Corporations[0].DocURL)
	require.Equal(t, "sha384-x", file.Corporations[0].DocDigestSRI)

	_, err = parseCouncilFile([]byte(`{"corporations":[{"did":"did:example:a","language":"en","members":["alice"]}]}`))
	require.ErrorContains(t, err, `unknown field "did"`)
}
