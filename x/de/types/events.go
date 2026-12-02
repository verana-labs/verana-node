package types

const (
	EventTypeGrantDelegateAuthorization    = "grant_delegate_authorization"
	EventTypeRevokeDelegateAuthorization   = "revoke_delegate_authorization"
	EventTypeGrantFeeAllowance             = "grant_fee_allowance"
	EventTypeRevokeFeeAllowance            = "revoke_fee_allowance"
	EventTypeGrantVSOperatorAuthorization  = "grant_vs_operator_authorization"
	EventTypeRevokeVSOperatorAuthorization = "revoke_vs_operator_authorization"
	EventTypeUpdateVSOperatorAuthorization = "update_vs_operator_authorization"

	// Emitted when AUTHZ-CHECK-3 debits or resets a VS operator authorization record.
	EventTypeVSOperatorAuthorizationUpdated = "vs_operator_authorization_updated"

	EventTypeSetVSAccountAuthorization    = "set_vs_account_authorization"
	EventTypeRevokeVSAccountAuthorization = "revoke_vs_account_authorization"

	EventTypeGrantSponsorship  = "grant_sponsorship"
	EventTypeRevokeSponsorship = "revoke_sponsorship"
	// FUND-CHECK-1 step 1 failed for a corporation with an active sponsor.
	EventTypeSponsorCouldNotPay = "sponsor_could_not_pay"

	AttributeKeyCorporation   = "corporation"
	AttributeKeyCorporationID = "corporation_id"
	AttributeKeyDelegate      = "delegate"
	AttributeKeyGrantee       = "grantee"
	AttributeKeyTimestamp     = "timestamp"
	AttributeKeyVsOperator    = "vs_operator"
	AttributeKeyPermissionID  = "permission_id"
	AttributeKeyVsoaID        = "vsoa_id"
	AttributeKeyParticipantID = "participant_id"

	AttributeKeyGrantorCorporationID = "grantor_corporation_id"
	AttributeKeyMsgTypes             = "msg_types"
	AttributeKeyExpiration           = "expiration"
	AttributeKeySpendLimit           = "spend_limit"
	AttributeKeyPeriod               = "period"

	// The VS account of an entry, its VsAccountBudget (with spend_limit and
	// expiration above) or the deletion of it, and the total and period of the
	// VS account's fee allowance.
	AttributeKeyVsAccount          = "vs_account"
	AttributeKeyRemainingSpend     = "remaining_spend"
	AttributeKeyBudgetDeleted      = "budget_deleted"
	AttributeKeyFeeAllowanceTotal  = "fee_allowance_total"
	AttributeKeyFeeAllowancePeriod = "fee_allowance_period"
	// The former VS account of an entry that moved, and its fee allowance total.
	AttributeKeyFormerVsAccount         = "former_vs_account"
	AttributeKeyFormerFeeAllowanceTotal = "former_fee_allowance_total"

	AttributeKeySponsorCorporationID   = "sponsor_corporation_id"
	AttributeKeySponsoredCorporationID = "sponsored_corporation_id"
	AttributeKeySponsorCleared         = "sponsor_cleared"
	AttributeKeyMsgType                = "msg_type"
	AttributeKeyTotals                 = "totals"
)
