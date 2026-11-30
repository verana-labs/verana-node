package types

const (
	EventTypeExpireAccreditation       = "expire_accreditation"
	EventTypeUpdateModuleParameters    = "update_module_parameters"
	EventTypeStartOnboarding           = "start_onboarding"
	EventTypeRenewOnboarding           = "renew_onboarding"
	EventTypeValidateOnboarding        = "validate_onboarding"
	EventTypeWithdrawOnboardingRequest = "withdraw_onboarding_request"

	AttributeKeyEffectiveFrom            = "effective_from"
	AttributeKeyEffectiveUntil           = "effective_until"
	AttributeKeyOnboardingExp            = "onboarding_exp"
	AttributeKeyValidatorAccreditationID = "validator_accreditation_id"
	AttributeKeyOnboardingFees           = "onboarding_fees"
	AttributeKeyOnboardingDeposit        = "onboarding_deposit"
	AttributeKeyOnboardingFundingAccount = "onboarding_funding_account"
	AttributeKeyValidatorFees            = "validator_fees"
	AttributeKeyValidatorFundingAccount  = "validator_funding_account"
	AttributeKeyValidatorDeposit         = "validator_deposit"
	AttributeKeyApplicantDeposit         = "applicant_deposit"
	AttributeKeyRefundedFees             = "refunded_fees"
	AttributeKeyRefundedDeposit          = "refunded_deposit"
	AttributeKeyOutcome                  = "outcome"

	// OutcomeDeleted and OutcomeValidated are the outcomes of a withdrawal.
	OutcomeDeleted   = "deleted"
	OutcomeValidated = "validated"
)
