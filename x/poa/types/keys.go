package types

import (
	"time"

	"cosmossdk.io/collections"
)

const (
	ModuleName = "poa"
	// CouncilPercentage equals ceil(2n/3) for every seat count below 5000.
	CouncilPercentage = "0.6666"
	// MinCouncilCorporations is the council size floor of a first genesis.
	MinCouncilCorporations = 3
)

// Bounds of the council windows at a first genesis and on a decision policy update.
const (
	MinCouncilVotingPeriod       = 30 * time.Second
	MaxCouncilVotingPeriod       = 30 * 24 * time.Hour
	MinCouncilMinExecutionPeriod = 10 * time.Second
	// MinCouncilExecutionWindow is the least time a council proposal stays executable.
	MinCouncilExecutionWindow = 7 * 24 * time.Hour
	// GroupMaxExecutionPeriod is the x/group max_execution_period of the app.
	GroupMaxExecutionPeriod = 14 * 24 * time.Hour
)

// MinEvidenceMaxAgeNumBlocks outlasts the two blocks in which CometBFT still counts a removed validator.
const MinEvidenceMaxAgeNumBlocks int64 = 10

// HoldsKey holds the removed validators whose staking record is kept, by operator address.
var HoldsKey = collections.NewPrefix(1)
