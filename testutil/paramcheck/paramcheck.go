// Package paramcheck ties each field of a module's Params to the key Update Module Parameters names it by.
package paramcheck

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Keys returns the proto field names of the fields of the Params struct p, in order.
func Keys(p any) []string {
	t := reflect.TypeOf(p)
	keys := make([]string, 0, t.NumField())
	for i := range t.NumField() {
		for _, part := range strings.Split(t.Field(i).Tag.Get("protobuf"), ",") {
			if name, ok := strings.CutPrefix(part, "name="); ok {
				keys = append(keys, name)
			}
		}
	}
	return keys
}

// RequireSetters checks that update, the module's Update on current, accepts the key of each field and sets
// that field from changed, which differs from current in every field, and no other. The keys of except are
// left to the caller.
func RequireSetters[P any](t *testing.T, current, changed P, update func(P, []string) (P, error), except ...string) {
	t.Helper()
	keys := Keys(current)
	require.Len(t, keys, reflect.TypeOf(current).NumField(), "every field has a proto name")
	require.Subset(t, keys, except)
	cur, chg := reflect.ValueOf(current), reflect.ValueOf(changed)
	for i, key := range keys {
		if slices.Contains(except, key) {
			continue
		}
		require.NotEqual(t, cur.Field(i).Interface(), chg.Field(i).Interface(), "changed must differ in %s", key)
		got, err := update(changed, []string{key})
		require.NoError(t, err, key)
		want := current
		reflect.ValueOf(&want).Elem().Field(i).Set(chg.Field(i))
		require.Equal(t, want, got, key)
	}
}
