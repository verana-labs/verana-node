package journeys

import (
	"context"
	"fmt"
	"sort"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
)

// Journey is a journey registered by its file's init function.
type Journey struct {
	ID    int
	Area  string
	Name  string
	Run   func(context.Context, cosmosclient.Client) error
	Needs []string // "council", "short-epoch" or "local" when the journey cannot run everywhere
}

var registry = map[int]Journey{}

// Register adds j; ids are unique.
func Register(j Journey) {
	if _, dup := registry[j.ID]; dup {
		panic(fmt.Sprintf("journey %d registered twice", j.ID))
	}
	registry[j.ID] = j
}

// Lookup returns the registered journey id.
func Lookup(id int) (Journey, bool) {
	j, ok := registry[id]
	return j, ok
}

// All returns the registered journeys by id.
func All() []Journey {
	out := make([]Journey, 0, len(registry))
	for _, j := range registry {
		out = append(out, j)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}
