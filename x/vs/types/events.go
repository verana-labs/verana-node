package types

const (
	EventTypeRegisterVerifiableService  = "register_verifiable_service"
	EventTypeUpdateVerifiableService    = "update_verifiable_service"
	EventTypeRotateVerifiableIdentifier = "rotate_verifiable_identifier"
	EventTypeUpdateModuleParameters     = "update_module_parameters"

	AttributeKeyVsID              = "vs_id"
	AttributeKeyVid               = "vid"
	AttributeKeyCorporationID     = "corporation_id"
	AttributeKeyVsAccount         = "vs_account"
	AttributeKeyCreationFee       = "creation_fee"
	AttributeKeyFundingAccount    = "funding_account"
	AttributeKeyFormer            = "former"
	AttributeKeyReservedVid       = "reserved_vid"
	AttributeKeyFormerReservedVid = "former_reserved_vid"
	AttributeKeyTransitionUntil   = "transition_until"
	AttributeKeyNow               = "now"
)
