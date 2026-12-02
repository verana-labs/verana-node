package types

const (
	EventTypeExpireAccreditation            = "expire_accreditation"
	EventTypeExpireAccreditationSkipped     = "expire_accreditation_skipped"
	EventTypeUpdateModuleParameters         = "update_accreditation_module_parameters"
	EventTypeRevokeAccreditation            = "revoke_accreditation"
	EventTypeSlashParticipationTrustDeposit = "slash_participation_trust_deposit"
	EventTypeSetParticipationExclusion      = "set_participation_exclusion"
	EventTypeTriggerResolver                = "trigger_resolver"

	AttributeKeyEffectiveUntil    = "effective_until"
	AttributeKeyError             = "error"
	AttributeKeyTuAmount          = "tu_amount"
	AttributeKeySlashedFiat       = "slashed_fiat"
	AttributeKeyExclude           = "exclude"
	AttributeKeyExcluded          = "excluded"
	AttributeKeyVid               = "vid"
	AttributeKeyOnboardingFees    = "onboarding_fees"
	AttributeKeyOnboardingDeposit = "onboarding_deposit"
)
