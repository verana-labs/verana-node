package types

const (
	EventTypeGrantDelegateAuthorization  = "grant_delegate_authorization"
	EventTypeRevokeDelegateAuthorization = "revoke_delegate_authorization"
	EventTypeGrantFeeAllowance           = "grant_fee_allowance"
	EventTypeRevokeFeeAllowance          = "revoke_fee_allowance"

	EventTypeGrantSponsorship  = "grant_sponsorship"
	EventTypeRevokeSponsorship = "revoke_sponsorship"
	// FUND-CHECK-1 step 1 failed for a corporation with an active sponsor.
	EventTypeSponsorCouldNotPay = "sponsor_could_not_pay"

	AttributeKeyCorporation   = "corporation"
	AttributeKeyCorporationID = "corporation_id"
	AttributeKeyDelegate      = "delegate"
	AttributeKeyGrantee       = "grantee"
	AttributeKeyTimestamp     = "timestamp"

	AttributeKeyGrantorCorporationID = "grantor_corporation_id"
	AttributeKeyMsgTypes             = "msg_types"
	AttributeKeyExpiration           = "expiration"
	AttributeKeySpendLimit           = "spend_limit"
	AttributeKeyPeriod               = "period"

	AttributeKeySponsorCorporationID   = "sponsor_corporation_id"
	AttributeKeySponsoredCorporationID = "sponsored_corporation_id"
	AttributeKeySponsorCleared         = "sponsor_cleared"
	AttributeKeyMsgType                = "msg_type"
	AttributeKeyTotals                 = "totals"
)
