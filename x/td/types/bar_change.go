package types

import (
	"math/big"
	"slices"

	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"

	"github.com/verana-labs/verana-node/util/events"
)

// BarChange is the [BAR-CHECK-2] change a method made, for its event.
type BarChange struct {
	EcosystemID   uint64
	CorporationID uint64
	Added         bool
}

// Attributes adds the bar change to the event of the calling method, with the
// corporation unless the event already carries it.
func (c *BarChange) Attributes(e *events.Event) *events.Event {
	if c == nil {
		return e
	}
	if !slices.ContainsFunc(e.Event().Attributes, func(a abci.EventAttribute) bool { return a.Key == events.AttrCorporationID }) {
		e.Uint(events.AttrCorporationID, c.CorporationID)
	}
	change := BarChangeRemoved
	if c.Added {
		change = BarChangeAdded
	}
	return e.Uint(events.AttrEcosystemID, c.EcosystemID).Str(AttributeKeyBarChange, change)
}

// SlashedFiat is fiat_cost × tu_amount / tu, rounded down to the ledger precision.
func SlashedFiat(fiatCost, tuAmount, tu math.LegacyDec) math.LegacyDec {
	n := new(big.Int).Mul(fiatCost.BigInt(), tuAmount.BigInt())
	return math.LegacyNewDecFromBigIntWithPrec(n.Quo(n, tu.BigInt()), math.LegacyPrecision)
}
