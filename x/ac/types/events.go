package types

const (
	EventTypeExpireAccreditation    = "expire_accreditation"
	EventTypeUpdateModuleParameters = "update_module_parameters"

	EventTypeCreateRootAccreditation        = "create_root_accreditation"
	EventTypeSetAccreditationEffectiveUntil = "set_accreditation_effective_until"
	EventTypeRevokeAccreditation            = "revoke_accreditation"
	EventTypeSelfCreateAccreditation        = "self_create_accreditation"

	AttributeKeyEffectiveUntil           = "effective_until"
	AttributeKeyEffectiveFrom            = "effective_from"
	AttributeKeyValidatorAccreditationID = "validator_accreditation_id"
	AttributeKeyOnboardingFees           = "onboarding_fees"
	AttributeKeyOnboardingDeposit        = "onboarding_deposit"
	AttributeKeyOnboardingFundingAccount = "onboarding_funding_account"
)
