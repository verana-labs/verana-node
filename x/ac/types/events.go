package types

const (
	EventTypeExpireAccreditation            = "expire_accreditation"
	EventTypeUpdateModuleParameters         = "update_module_parameters"
	EventTypeStartOnboarding                = "start_onboarding"
	EventTypeRenewOnboarding                = "renew_onboarding"
	EventTypeValidateOnboarding             = "validate_onboarding"
	EventTypeWithdrawOnboardingRequest      = "withdraw_onboarding_request"
	EventTypeRevokeAccreditation            = "revoke_accreditation"
	EventTypeSlashParticipationTrustDeposit = "slash_participation_trust_deposit"
	EventTypeSetParticipationExclusion      = "set_participation_exclusion"
	EventTypeTriggerResolver                = "trigger_resolver"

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
	AttributeKeyTuAmount                 = "tu_amount"
	AttributeKeySlashedFiat              = "slashed_fiat"
	AttributeKeyExclude                  = "exclude"
	AttributeKeyExcluded                 = "excluded"
	AttributeKeyVid                      = "vid"

	// OutcomeDeleted and OutcomeValidated are the outcomes of a withdrawal.
	OutcomeDeleted   = "deleted"
	OutcomeValidated = "validated"
)
