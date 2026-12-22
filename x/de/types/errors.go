package types

// DONTCOVER

import (
	"cosmossdk.io/errors"
)

// x/de module sentinel errors
var (
	ErrInvalidSigner               = errors.Register(ModuleName, 1100, "expected council account as only signer for proposal message")
	ErrInvalidMsgType              = errors.Register(ModuleName, 1101, "invalid or non-delegable message type")
	ErrExpirationInPast            = errors.Register(ModuleName, 1102, "expiration must be in the future")
	ErrVSOperatorAuthzExists       = errors.Register(ModuleName, 1103, "grantee is a VS account of the corporation")
	ErrInvalidSpendLimit           = errors.Register(ModuleName, 1104, "invalid spend limit")
	ErrAuthzNotFound               = errors.Register(ModuleName, 1105, "delegate authorization not found for this corporation/delegate pair")
	ErrAuthzExpired                = errors.Register(ModuleName, 1106, "delegate authorization has expired")
	ErrAuthzMsgTypeNotFound        = errors.Register(ModuleName, 1107, "delegate authorization does not include requested message type")
	ErrAuthzSpendLimitExceeded     = errors.Register(ModuleName, 1108, "spend limit exceeded")
	ErrDelegateAuthzNotFound       = errors.Register(ModuleName, 1109, "delegate authorization not found for this corporation/grantee pair")
	ErrInvalidResponseMaxSize      = errors.Register(ModuleName, 1111, "response_max_size must be between 1 and 1024")
	ErrOwnPolicyAddress            = errors.Register(ModuleName, 1118, "grantee or VS account must not be the corporation's own policy_address")
	ErrAccreditationNotActive      = errors.Register(ModuleName, 1119, "primary entry is not an active accreditation")
	ErrVSAccountNotAuthorized      = errors.Register(ModuleName, 1120, "signer is not an authorized VS account of the corporation's service entry")
	ErrVSAccountFeeGrantNotEnabled = errors.Register(ModuleName, 1121, "service entry has an empty fee_spend_limit: the corporation does not pay this VS account's fees")
	ErrFeeAllowanceNotOwned        = errors.Register(ModuleName, 1122, "the corporation's fee allowance to this grantee was not created by this module")
	ErrInvalidSponsorship          = errors.Register(ModuleName, 1123, "invalid sponsorship")
	ErrSponsorshipSlotTaken        = errors.Register(ModuleName, 1124, "the sponsored corporation's policy_address already holds an allowance slot of the sponsor")
	ErrSponsorshipNotRaised        = errors.Register(ModuleName, 1125, "sponsorship terms can only be raised; revoke the sponsorship first")
	ErrSponsorshipNotFound         = errors.Register(ModuleName, 1126, "sponsorship not found")
	ErrNoFundingAccount            = errors.Register(ModuleName, 1127, "neither the active sponsor nor the corporation can pay")
	ErrInvalidVSAccountConfig      = errors.Register(ModuleName, 1128, "invalid VS account configuration")
	ErrGranteeIsSigner             = errors.Register(ModuleName, 1129, "grantee must not be the signer")
	ErrInvalidParams               = errors.Register(ModuleName, 1130, "invalid parameters")
	ErrFeeMsgNotForCorporation     = errors.Register(ModuleName, 1131, "a corporation pays transaction fees only for messages that act for it")
)
