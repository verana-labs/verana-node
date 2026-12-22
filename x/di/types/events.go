package types

const (
	EventTypeStoreDigest         = "store_digest"
	EventTypeRevokeDigest        = "revoke_digest"
	EventTypeExpireDigest        = "expire_digest"
	EventTypeExpireDigestSkipped = "expire_digest_skipped"

	EventTypeUpdateModuleParameters = "update_module_parameters"

	AttributeKeyDigest  = "digest"
	AttributeKeyExpires = "expires"
	AttributeKeyError   = "error"

	AttributeKeyCreationFee    = "creation_fee"
	AttributeKeyFundingAccount = "funding_account"
)
