package cmd

import (
	"testing"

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
