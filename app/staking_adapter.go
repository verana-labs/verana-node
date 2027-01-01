package app

import (
	"context"
	"errors"

	sdk "github.com/cosmos/cosmos-sdk/types"
	evidencetypes "github.com/cosmos/cosmos-sdk/x/evidence/types"
	slashingtypes "github.com/cosmos/cosmos-sdk/x/slashing/types"
	stakingkeeper "github.com/cosmos/cosmos-sdk/x/staking/keeper"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
)

// A vote or evidence of a validator whose staking record is gone must not fail the block. The adapters are
// interfaces the staking keeper does not implement, so depinject hands them only to the modules bound below.
const (
	slashingStakingKeeperType = "github.com/cosmos/cosmos-sdk/x/slashing/types/types.StakingKeeper"
	evidenceStakingKeeperType = "github.com/cosmos/cosmos-sdk/x/evidence/types/types.StakingKeeper"
	slashingStakingType       = "github.com/verana-labs/verana-node/app/app.SlashingStakingKeeper"
	evidenceStakingType       = "github.com/verana-labs/verana-node/app/app.EvidenceStakingKeeper"
)

// SlashingStakingKeeper is the staking keeper x/slashing reads.
type SlashingStakingKeeper interface {
	slashingtypes.StakingKeeper
	skipsMissingValidators()
}

// EvidenceStakingKeeper is the staking keeper x/evidence reads.
type EvidenceStakingKeeper interface {
	evidencetypes.StakingKeeper
	skipsMissingValidators()
}

func ProvideSlashingStakingKeeper(sk *stakingkeeper.Keeper) SlashingStakingKeeper {
	return slashingStaking{sk}
}

func ProvideEvidenceStakingKeeper(sk *stakingkeeper.Keeper) EvidenceStakingKeeper {
	return evidenceStaking{sk}
}

type slashingStaking struct{ slashingtypes.StakingKeeper }

func (slashingStaking) skipsMissingValidators() {}

// IsValidatorJailed reports a missing validator as jailed, whose vote x/slashing skips.
func (s slashingStaking) IsValidatorJailed(ctx context.Context, addr sdk.ConsAddress) (bool, error) {
	jailed, err := s.StakingKeeper.IsValidatorJailed(ctx, addr)
	if errors.Is(err, stakingtypes.ErrNoValidatorFound) {
		return true, nil
	}
	return jailed, err
}

type evidenceStaking struct{ evidencetypes.StakingKeeper }

func (evidenceStaking) skipsMissingValidators() {}

// ValidatorByConsAddr returns no validator for a missing one, whose evidence x/evidence ignores.
func (s evidenceStaking) ValidatorByConsAddr(ctx context.Context, addr sdk.ConsAddress) (stakingtypes.ValidatorI, error) {
	v, err := s.StakingKeeper.ValidatorByConsAddr(ctx, addr)
	if errors.Is(err, stakingtypes.ErrNoValidatorFound) {
		return nil, nil
	}
	return v, err
}
