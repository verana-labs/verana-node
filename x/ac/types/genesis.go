package types

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"cosmossdk.io/core/address"
	errorsmod "cosmossdk.io/errors"
	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	sdk "github.com/cosmos/cosmos-sdk/types"

	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// DefaultGenesis returns the default genesis state.
func DefaultGenesis() *GenesisState {
	return &GenesisState{
		Params:              DefaultParams(),
		NextAccreditationId: 1,
	}
}

// Validate performs basic genesis state validation. Whether each entry's service
// entry, schema, deposit and root list agree is checked across modules.
func (gs GenesisState) Validate() error {
	ac := addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix())
	if err := gs.Params.Validate(); err != nil {
		return err
	}
	ids := make(map[uint64]bool, len(gs.Accreditations))
	for i := range gs.Accreditations {
		a := &gs.Accreditations[i]
		if err := a.validate(ac); err != nil {
			return fmt.Errorf("accreditation %d: %w", a.Id, err)
		}
		if ids[a.Id] {
			return fmt.Errorf("duplicate accreditation id %d", a.Id)
		}
		ids[a.Id] = true
		if a.Id >= gs.NextAccreditationId {
			return fmt.Errorf("accreditation id %d is not below next_accreditation_id %d", a.Id, gs.NextAccreditationId)
		}
	}
	return nil
}

func (a *Accreditation) validate(ac address.Codec) error {
	if a.Id == 0 || a.SchemaId == 0 || a.VsId == 0 {
		return errors.New("id, schema_id and vs_id must be set")
	}
	if err := (tdtypes.Participation{VsId: a.VsId, SchemaId: a.SchemaId, Role: a.Role}).Validate(); err != nil {
		return err
	}
	if a.OnboardingState != OnboardingState_PENDING && a.OnboardingState != OnboardingState_VALIDATED {
		return fmt.Errorf("invalid onboarding_state %d", a.OnboardingState)
	}
	if a.EffectiveFrom == nil && a.OnboardingState != OnboardingState_PENDING {
		return errors.New("effective_from is null only while the initial onboarding is pending")
	}
	if a.EffectiveFrom == nil && a.EffectiveUntil != nil {
		return errors.New("effective_until is set only with effective_from")
	}
	if a.EffectiveFrom != nil && a.EffectiveUntil != nil && !a.EffectiveUntil.After(*a.EffectiveFrom) {
		return errors.New("effective_until must be after effective_from")
	}
	root := a.Role == tdtypes.AccreditationRole_ECOSYSTEM
	if root != (a.ValidatorAccreditationId == 0) {
		return errors.New("a root entry has no validator and every other entry has one")
	}
	if !root && a.ValidatorAccreditationId >= a.Id {
		return errors.New("the validator of an entry must precede it")
	}
	if root && a.OnboardingState == OnboardingState_PENDING {
		return errors.New("a root entry is never pending")
	}
	if a.OnboardingState == OnboardingState_VALIDATED && (a.OnboardingFees != 0 || a.OnboardingDeposit != 0 || a.OnboardingFundingAccount != "") {
		return errors.New("a validated entry holds no onboarding fees, deposit or funding account")
	}
	if (a.OnboardingFees != 0 || a.OnboardingDeposit != 0) && a.OnboardingFundingAccount == "" {
		return errorsmod.Wrap(ErrInvalidAccreditation, "an entry holding escrowed fees or deposit names its onboarding_funding_account")
	}
	for name, t := range map[string]*time.Time{
		"created": &a.Created, "effective_from": a.EffectiveFrom, "effective_until": a.EffectiveUntil,
		"onboarding_exp": a.OnboardingExp, "onboarding_last_state_change": &a.OnboardingLastStateChange,
	} {
		if t != nil && (t.Unix() <= 0 || t.Nanosecond() != 0) {
			return fmt.Errorf("%s must be a whole second after the Unix epoch", name)
		}
	}
	alg, _, _ := strings.Cut(a.OnboardingSummaryDigest, "-")
	_, err := a.Record(ac, alg)
	return err
}
