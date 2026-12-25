package types

import "cosmossdk.io/errors"

var (
	ErrInvalidSigner             = errors.Register(ModuleName, 1100, "expected council account as only signer")
	ErrCorporationNotRegistered  = errors.Register(ModuleName, 1101, "corporation account is not the policy_address of a registered Corporation")
	ErrPolicyAddressAlreadyBound = errors.Register(ModuleName, 1103, "policy_address is already bound to an existing Corporation")
	ErrInvalidLanguage           = errors.Register(ModuleName, 1104, "invalid BCP 47 language tag")
	ErrInvalidURL                = errors.Register(ModuleName, 1105, "invalid URL")
	ErrInvalidDigestSRI          = errors.Register(ModuleName, 1106, "invalid digest_sri")
	ErrInvalidDecisionPolicy     = errors.Register(ModuleName, 1107, "invalid decision_policy")
	ErrInvalidMembers            = errors.Register(ModuleName, 1108, "invalid members list")
	ErrCorporationNotFound       = errors.Register(ModuleName, 1110, "corporation not found")
	ErrInvalidTimestamp          = errors.Register(ModuleName, 1111, "invalid corporation timestamp")
	ErrInvalidActiveVersion      = errors.Register(ModuleName, 1112, "invalid active_version")
	ErrInvalidCounter            = errors.Register(ModuleName, 1113, "invalid corporation_counter")
	ErrNoParams                  = errors.Register(ModuleName, 1115, "the module owns no parameter")
	ErrInvalidAcceptedNgfVersion = errors.Register(ModuleName, 1116, "invalid accepted_ngf_version")
	ErrNgfVersionNotInForce      = errors.Register(ModuleName, 1117, "ngf_version is not the network governance framework version in force")
	ErrVerifiableServiceNotOwned = errors.Register(ModuleName, 1119, "verifiable service entry is not owned by the corporation")
	ErrInvalidSponsor            = errors.Register(ModuleName, 1120, "invalid sponsor")
	ErrInvalidVsID               = errors.Register(ModuleName, 1121, "invalid vs_id")
	ErrInvalidCorporationID      = errors.Register(ModuleName, 1122, "invalid corporation id")
	ErrIDCounterExhausted        = errors.Register(ModuleName, 1123, "id counter is exhausted")
)
