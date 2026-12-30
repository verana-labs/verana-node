package types

import (
	"time"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/google/uuid"

	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func validateCorporationSigner(corporation, signer string) error {
	if _, err := sdk.AccAddressFromBech32(corporation); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "invalid corporation address (%s)", err)
	}
	if _, err := sdk.AccAddressFromBech32(signer); err != nil {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidAddress, "invalid signer address (%s)", err)
	}
	return nil
}

func validateParticipation(p tdtypes.Participation) error {
	if err := p.Validate(); err != nil {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, err.Error())
	}
	return nil
}

// Participation returns the participation the message names.
func (msg *MsgSlashParticipationTrustDeposit) Participation() tdtypes.Participation {
	return tdtypes.Participation{VsId: msg.VsId, SchemaId: msg.SchemaId, Role: msg.Role}
}

// ValidateBasic implements sdk.Msg [MOD-AC-MSG-12-2-1].
func (msg *MsgSlashParticipationTrustDeposit) ValidateBasic() error {
	if err := validateCorporationSigner(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	if err := validateParticipation(msg.Participation()); err != nil {
		return err
	}
	if msg.Percent.IsNil() || !msg.Percent.IsPositive() || msg.Percent.GT(math.LegacyOneDec()) {
		return errorsmod.Wrapf(ErrInvalidSlash, "percent %s must be greater than 0 and at most 1", msg.Percent)
	}
	return nil
}

// Participation returns the participation the message names.
func (msg *MsgSetParticipationExclusion) Participation() tdtypes.Participation {
	return tdtypes.Participation{VsId: msg.VsId, SchemaId: msg.SchemaId, Role: msg.Role}
}

// ValidateBasic implements sdk.Msg [MOD-AC-MSG-13-2-1].
func (msg *MsgSetParticipationExclusion) ValidateBasic() error {
	if err := validateCorporationSigner(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	return validateParticipation(msg.Participation())
}

// ValidateBasic implements sdk.Msg [MOD-AC-MSG-15-2-1].
func (msg *MsgTriggerResolver) ValidateBasic() error {
	if err := validateCorporationSigner(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	if (msg.VsId == 0) == (msg.Id == 0) {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "exactly one of vs_id and id must be set")
	}
	return nil
}

// validateTime refuses a timestamp the stored seconds cannot hold exactly.
func validateTime(name string, t *time.Time) error {
	if t != nil && t.Nanosecond() != 0 {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidRequest, "%s must be a whole number of seconds", name)
	}
	return nil
}

// ValidateBasic implements sdk.Msg [MOD-AC-MSG-7-2-1].
func (m *MsgCreateRootAccreditation) ValidateBasic() error {
	if err := validateCorporationSigner(m.Corporation, m.Signer); err != nil {
		return err
	}
	if m.SchemaId == 0 || m.VsId == 0 {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "schema_id and vs_id are mandatory")
	}
	if err := validateTime("effective_from", m.EffectiveFrom); err != nil {
		return err
	}
	return validateTime("effective_until", m.EffectiveUntil)
}

// ValidateBasic implements sdk.Msg [MOD-AC-MSG-8-2-1].
func (m *MsgSetAccreditationEffectiveUntil) ValidateBasic() error {
	if err := validateCorporationSigner(m.Corporation, m.Signer); err != nil {
		return err
	}
	if m.Id == 0 || m.EffectiveUntil == nil {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "id and effective_until are mandatory")
	}
	return validateTime("effective_until", m.EffectiveUntil)
}

// ValidateBasic implements sdk.Msg [MOD-AC-MSG-9-2-1].
func (m *MsgRevokeAccreditation) ValidateBasic() error {
	if err := validateCorporationSigner(m.Corporation, m.Signer); err != nil {
		return err
	}
	if m.Id == 0 {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "id is mandatory")
	}
	return nil
}

// ValidateBasic implements sdk.Msg [MOD-AC-MSG-14-2-1].
func (m *MsgSelfCreateAccreditation) ValidateBasic() error {
	if err := validateCorporationSigner(m.Corporation, m.Signer); err != nil {
		return err
	}
	if m.Role != tdtypes.AccreditationRole_ISSUER && m.Role != tdtypes.AccreditationRole_VERIFIER {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidRequest, "role must be ISSUER or VERIFIER, got %s", m.Role)
	}
	if m.ValidatorAccreditationId == 0 || m.VsId == 0 {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "validator_accreditation_id and vs_id are mandatory")
	}
	if m.Role == tdtypes.AccreditationRole_VERIFIER && (m.VerificationFees != 0 || m.ValidationFees != 0) {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "a VERIFIER entry charges no verification or validation fees")
	}
	if err := validateTime("effective_from", m.EffectiveFrom); err != nil {
		return err
	}
	return validateTime("effective_until", m.EffectiveUntil)
}

func validateID(field string, id uint64) error {
	if id == 0 {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidRequest, "%s is mandatory", field)
	}
	return nil
}

// ValidateBasic runs the stateless checks of [MOD-AC-MSG-1-2-1].
func (msg *MsgStartOnboarding) ValidateBasic() error {
	if err := validateCorporationSigner(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	switch msg.Role {
	case tdtypes.AccreditationRole_ISSUER_GRANTOR, tdtypes.AccreditationRole_VERIFIER_GRANTOR,
		tdtypes.AccreditationRole_ISSUER, tdtypes.AccreditationRole_VERIFIER, tdtypes.AccreditationRole_HOLDER:
	default:
		return errorsmod.Wrapf(ErrInvalidOnboarding, "role %s cannot be onboarded", msg.Role)
	}
	if err := validateID("validator_accreditation_id", msg.ValidatorAccreditationId); err != nil {
		return err
	}
	if err := validateID("vs_id", msg.VsId); err != nil {
		return err
	}
	if msg.VuaRewardRate != nil {
		if msg.Role != tdtypes.AccreditationRole_ISSUER {
			return errorsmod.Wrap(ErrInvalidOnboarding, "vua_reward_rate is for ISSUER entries only")
		}
		if msg.VuaRewardRate.IsNil() || msg.VuaRewardRate.IsNegative() {
			return errorsmod.Wrap(ErrInvalidOnboarding, "vua_reward_rate must not be negative")
		}
	}
	return nil
}

// ValidateBasic runs the stateless checks of [MOD-AC-MSG-2-2-1].
func (msg *MsgRenewOnboarding) ValidateBasic() error {
	if err := validateCorporationSigner(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	return validateID("id", msg.Id)
}

// ValidateBasic runs the stateless checks of [MOD-AC-MSG-3-2-1].
func (msg *MsgValidateOnboarding) ValidateBasic() error {
	if err := validateCorporationSigner(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	if err := validateID("id", msg.Id); err != nil {
		return err
	}
	if err := validateTime("effective_until", msg.EffectiveUntil); err != nil {
		return err
	}
	for _, d := range []struct {
		name  string
		value math.LegacyDec
	}{
		{"issuance_fee_discount", msg.IssuanceFeeDiscount},
		{"verification_fee_discount", msg.VerificationFeeDiscount},
	} {
		if d.value.IsNil() || d.value.IsNegative() || d.value.GT(math.LegacyOneDec()) {
			return errorsmod.Wrapf(ErrInvalidOnboarding, "%s must be between 0 and 1", d.name)
		}
	}
	return nil
}

// ValidateBasic runs the stateless checks of [MOD-AC-MSG-6-2-1].
func (msg *MsgWithdrawOnboardingRequest) ValidateBasic() error {
	if err := validateCorporationSigner(msg.Corporation, msg.Signer); err != nil {
		return err
	}
	return validateID("id", msg.Id)
}

// validateExchange checks the fields both exchange records share.
func validateExchange(corporation, signer, exchangeID string, schemaID, issuerAccreditationID, issuerVsID uint64) error {
	if err := validateCorporationSigner(corporation, signer); err != nil {
		return err
	}
	if u, err := uuid.Parse(exchangeID); err != nil || u.String() != exchangeID {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidRequest, "exchange_id %q is not a UUID in canonical form", exchangeID)
	}
	if schemaID == 0 {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "schema_id is mandatory")
	}
	if (issuerAccreditationID == 0) == (issuerVsID == 0) {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "exactly one of issuer_accreditation_id and issuer_vs_id must be set")
	}
	return nil
}

// ValidateBasic implements sdk.Msg [MOD-AC-MSG-10-2].
func (m *MsgRecordCredentialIssuance) ValidateBasic() error {
	if err := validateExchange(m.Corporation, m.Signer, m.ExchangeId, m.SchemaId, m.IssuerAccreditationId, m.IssuerVsId); err != nil {
		return err
	}
	if err := validateMaxTrustFees(m.MaxTrustFeesSet, m.MaxTrustFees); err != nil {
		return err
	}
	return validateTime("credential_valid_until", m.CredentialValidUntil)
}

// ValidateBasic implements sdk.Msg [MOD-AC-MSG-16-2].
func (m *MsgRecordCredentialPresentation) ValidateBasic() error {
	if err := validateExchange(m.Corporation, m.Signer, m.ExchangeId, m.SchemaId, m.IssuerAccreditationId, m.IssuerVsId); err != nil {
		return err
	}
	if (m.VerifierAccreditationId == 0) == (m.VerifierVsId == 0) {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "exactly one of verifier_accreditation_id and verifier_vs_id must be set")
	}
	return validateMaxTrustFees(m.MaxTrustFeesSet, m.MaxTrustFees)
}

// validateMaxTrustFees requires the value to be 0 when it is not given.
func validateMaxTrustFees(set bool, value uint64) error {
	if !set && value != 0 {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "max_trust_fees must be 0 unless max_trust_fees_set is true")
	}
	return nil
}
