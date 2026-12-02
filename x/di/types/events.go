package types

const (
	EventTypeStoreDigest         = "store_digest"
	EventTypeRevokeDigest        = "revoke_digest"
	EventTypeExpireDigest        = "expire_digest"
	EventTypeExpireDigestSkipped = "expire_digest_skipped"

	AttributeKeyDigest  = "digest"
	AttributeKeyExpires = "expires"
	AttributeKeyError   = "error"
)
