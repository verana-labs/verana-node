package types

import "cosmossdk.io/collections"

const (
	// ModuleName defines the module name
	ModuleName = "de"

	// StoreKey defines the primary module store key
	StoreKey = ModuleName
)

var (
	// DelegateAuthorizationKey is the prefix for DelegateAuthorization storage,
	// keyed by (corporation_id, delegate).
	DelegateAuthorizationKey = collections.NewPrefix("da_de")

	// FeeGrantKey is the prefix for FeeGrant storage, keyed by the composite
	// (grantor_corporation_id, grantee).
	FeeGrantKey = collections.NewPrefix("fg_de")

	// SponsorshipKey is the prefix for Sponsorship storage, keyed by the
	// composite (sponsor_corporation_id, sponsored_corporation_id).
	SponsorshipKey = collections.NewPrefix("sp_de")

	// VSOperatorAuthorizationKey is the prefix for VSOperatorAuthorization
	// storage, keyed by its own uint64 id.
	VSOperatorAuthorizationKey = collections.NewPrefix("vsoa_de")
	// VSOAByCorpOpKey is the secondary index
	// (corporation_id, vs_operator) -> VSOperatorAuthorization.id.
	VSOAByCorpOpKey = collections.NewPrefix("vsoa_corpop_de")
	// VSOAByParticipantKey is the tertiary index participant_id -> vsoa.id, used
	// for global participant_id uniqueness and MSG-6 / MSG-9 lookups.
	VSOAByParticipantKey = collections.NewPrefix("vsoa_part_de")
	// VSOACorpByOperatorKey indexes vs_operator -> corporation_id for the
	// single-corporation rule of v4 MOD-DE-MSG-5-2.
	VSOACorpByOperatorKey = collections.NewPrefix("vsoa_op_de")
	// VSOASeqKey backs the VSOperatorAuthorization id counter.
	VSOASeqKey = collections.NewPrefix("vsoa_seq_de")
	// WindowEndQueueKey is the window-end queue of v4 MOD-DE-MSG-5-5, keyed
	// (effective_until, participant_id).
	WindowEndQueueKey = collections.NewPrefix("vsoa_wend_de")
)
