package cmd

import (
	"bytes"
	"encoding/json"
	"testing"

	svrcmd "github.com/cosmos/cosmos-sdk/server/cmd"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestDecimalValue(t *testing.T) {
	for in, wire := range map[string]string{
		"0.5":                  "500000000000000000",
		"1":                    "1000000000000000000",
		"0.000000000000000001": "1",
	} {
		var v decimalValue
		require.NoError(t, v.Set(in))
		got, err := v.Get(protoreflect.Value{})
		require.NoError(t, err)
		require.Equal(t, wire, got.String(), in)
	}
	var v decimalValue
	require.Error(t, v.Set("half"))
	require.Error(t, v.Set("0.0000000000000000001"))
}

// The onboarding decimals read as decimals, and an unset --vua-reward-rate
// leaves the field absent.
func TestOnboardingDecimalFlags(t *testing.T) {
	addr := sdk.AccAddress("applicant_corp______").String()
	generate := func(args ...string) map[string]any {
		root := NewRootCmd()
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetArgs(append(args, "--from", addr, "--generate-only", "--home", t.TempDir(), "--chain-id", "x"))
		require.NoError(t, svrcmd.Execute(root, "", t.TempDir()))
		var tx struct {
			Body struct {
				Messages []map[string]any `json:"messages"`
			} `json:"body"`
		}
		require.NoError(t, json.Unmarshal(out.Bytes(), &tx))
		return tx.Body.Messages[0]
	}

	msg := generate("tx", "ac", "start-onboarding", addr, "issuer", "1", "2", "--vua-reward-rate", "0.05")
	require.Equal(t, "0.050000000000000000", msg["vua_reward_rate"])
	msg = generate("tx", "ac", "start-onboarding", addr, "issuer", "1", "2")
	require.Nil(t, msg["vua_reward_rate"])
	msg = generate("tx", "ac", "validate-onboarding", addr, "7", "0.5", "1")
	require.Equal(t, "0.500000000000000000", msg["issuance_fee_discount"])
	require.Equal(t, "1.000000000000000000", msg["verification_fee_discount"])
}
