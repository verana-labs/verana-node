package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	gftypes "github.com/verana-labs/verana-node/x/gf/types"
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

func TestAddCouncil_ShortUnbondingNamesEvidenceFlags(t *testing.T) {
	home := t.TempDir()
	_, err := execute(t, "init", "node", "--chain-id", "council-test", "--default-denom", "uvna", "--home", home)
	require.NoError(t, err)
	pubkey, err := execute(t, "comet", "show-validator", "--home", home)
	require.NoError(t, err)
	var corps []string
	for i := 0; i < 3; i++ {
		member := sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address()).String()
		_, err = execute(t, "genesis", "add-genesis-account", member, "1000000000000uvna", "--home", home)
		require.NoError(t, err)
		corp := fmt.Sprintf(`{"vid":"did:example:%d","language":"en","doc_url":%q,"doc_digest_sri":%q,"members":[%q]`,
			i, gftypes.DefaultNGFDocURL, gftypes.DefaultNGFDocDigestSRI, member)
		if i == 0 {
			corp += fmt.Sprintf(`,"validator":{"moniker":"node","pubkey":%s}`, strings.TrimSpace(pubkey))
		}
		corps = append(corps, corp+"}")
	}
	council := filepath.Join(home, "council.json")
	ngf := `{"language":"en","doc_url":"https://example.org/ngf.pdf","doc_digest_sri":"sha384-C0cSNAEpjLIwSGDvgzOPYZe5sHk8xzdYYOt8qFiZnw7GITb5Pr3hclfqq4YVTkLm"}`
	require.NoError(t, os.WriteFile(council, []byte(`{"network_framework":`+ngf+`,"corporations":[`+strings.Join(corps, ",")+`]}`), 0o600))

	_, err = execute(t, "genesis", "add-council", council, "--unbonding-time", "60s", "--home", home)
	require.ErrorContains(t, err, "unbonding_time 1m0s below the evidence max_age_duration")
	require.ErrorContains(t, err, "set --evidence-max-age-duration to at most the unbonding_time and --evidence-max-age-num-blocks to at least 10")
	_, err = execute(t, "genesis", "add-council", council, "--unbonding-time", "60s", "--evidence-max-age-duration", "60s", "--evidence-max-age-num-blocks", "10", "--home", home)
	require.NoError(t, err)
}
