package types

const (
	EventTypeUpdateParams = "update_params"
	EventTypeCloseEpoch   = "close_epoch"
	EventTypePayValidator = "pay_validator"

	AttributeKeySigner                = "signer"
	AttributeKeyEpoch                 = "epoch"
	AttributeKeyEpochBlocks           = "epoch_blocks"
	AttributeKeySkipped               = "skipped"
	AttributeKeyValidator             = "validator"
	AttributeKeySignedBlocks          = "signed_blocks"
	AttributeKeyMemberBlocks          = "member_blocks"
	AttributeKeyValidatorPayout       = "validator_payout"
	AttributeKeyPayoutError           = "payout_error"
	AttributeKeyCouncilPayout         = "council_payout"
	AttributeKeyCouncilPayoutError    = "council_payout_error"
	AttributeKeyFoundationPayout      = "foundation_payout"
	AttributeKeyFoundationPayoutError = "foundation_payout_error"
	AttributeKeyBurned                = "burned"
	AttributeKeyBurnError             = "burn_error"
)
