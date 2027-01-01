// Package paramkeys writes the parameters an Update Module Parameters message
// names onto the stored set.
package paramkeys

import errorsmod "cosmossdk.io/errors"

// Setter writes one parameter of src onto dst.
type Setter[P any] func(dst *P, src P)

// Apply returns current with the parameters of update named in keys. keys
// must name at least one parameter of setters, each once, else invalid.
func Apply[P any](current, update P, keys []string, setters map[string]Setter[P], invalid *errorsmod.Error) (P, error) {
	var zero P
	if len(keys) == 0 {
		return zero, errorsmod.Wrap(invalid, "keys must name at least one parameter")
	}
	seen := make(map[string]bool, len(keys))
	for _, key := range keys {
		set, ok := setters[key]
		if !ok {
			return zero, errorsmod.Wrapf(invalid, "unknown parameter %q", key)
		}
		if seen[key] {
			return zero, errorsmod.Wrapf(invalid, "%s named twice", key)
		}
		seen[key] = true
		set(&current, update)
	}
	return current, nil
}
