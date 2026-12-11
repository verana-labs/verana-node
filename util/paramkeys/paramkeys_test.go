package paramkeys_test

import (
	"testing"

	errorsmod "cosmossdk.io/errors"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/paramkeys"
)

var errInvalidParams = errorsmod.Register("paramkeyst", 2, "invalid parameters")

type params struct{ A, B int }

var setters = map[string]paramkeys.Setter[params]{
	"a": func(d *params, s params) { d.A = s.A },
	"b": func(d *params, s params) { d.B = s.B },
}

func TestApply(t *testing.T) {
	current := params{A: 1, B: 2}
	update := params{A: 10, B: 20}

	got, err := paramkeys.Apply(current, update, []string{"a"}, setters, errInvalidParams)
	require.NoError(t, err)
	require.Equal(t, params{A: 10, B: 2}, got)

	got, err = paramkeys.Apply(current, update, []string{"b", "a"}, setters, errInvalidParams)
	require.NoError(t, err)
	require.Equal(t, update, got)

	for name, keys := range map[string][]string{
		"empty":   nil,
		"unknown": {"a", "c"},
		"twice":   {"a", "a"},
	} {
		_, err := paramkeys.Apply(current, update, keys, setters, errInvalidParams)
		require.ErrorIs(t, err, errInvalidParams, name)
	}
}
