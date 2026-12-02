package types

const (
	EventTypeExpireAccreditation            = "expire_accreditation"
	EventTypeExpireAccreditationSkipped     = "expire_accreditation_skipped"
	EventTypeUpdateModuleParameters         = "update_accreditation_module_parameters"
	EventTypeRevokeAccreditation            = "revoke_accreditation"
	EventTypeSlashParticipationTrustDeposit = "slash_participation_trust_deposit"
	EventTypeSetParticipationExclusion      = "set_participation_exclusion"
	EventTypeTriggerResolver                = "trigger_resolver"

	EventTypeCreateRootAccreditation        = "create_root_accreditation"
	EventTypeSetAccreditationEffectiveUntil = "set_accreditation_effective_until"
	EventTypeSelfCreateAccreditation        = "self_create_accreditation"

	AttributeKeyEffectiveUntil           = "effective_until"
	AttributeKeyEffectiveFrom            = "effective_from"
	AttributeKeyValidatorAccreditationID = "validator_accreditation_id"
	AttributeKeyError                    = "error"
	AttributeKeyTuAmount                 = "tu_amount"
	AttributeKeySlashedFiat              = "slashed_fiat"
	AttributeKeyExclude                  = "exclude"
	AttributeKeyExcluded                 = "excluded"
	AttributeKeyVid                      = "vid"
	AttributeKeyOnboardingFees           = "onboarding_fees"
	AttributeKeyOnboardingDeposit        = "onboarding_deposit"
)
