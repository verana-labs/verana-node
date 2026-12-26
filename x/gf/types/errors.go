package types

import "cosmossdk.io/errors"

var (
	ErrInvalidSigner = errors.Register(ModuleName, 1100, "expected council account as only signer")

	ErrInvalidSubject          = errors.Register(ModuleName, 1101, "invalid governance framework subject")
	ErrSubjectNotFound         = errors.Register(ModuleName, 1102, "GF subject not found")
	ErrSubjectNotControlled    = errors.Register(ModuleName, 1103, "message's corporation is not the controller of the target subject")
	ErrInvalidVersion          = errors.Register(ModuleName, 1104, "invalid governance framework version")
	ErrInvalidLanguage         = errors.Register(ModuleName, 1105, "invalid BCP 47 language tag")
	ErrInvalidURL              = errors.Register(ModuleName, 1106, "invalid URL")
	ErrInvalidDigestSRI        = errors.Register(ModuleName, 1107, "invalid digest_sri")
	ErrNoActivatableVersion    = errors.Register(ModuleName, 1108, "no governance framework version available to activate")
	ErrMissingDefaultLang      = errors.Register(ModuleName, 1109, "no document found for the default language of this version")
	ErrInvalidParams           = errors.Register(ModuleName, 1111, "invalid parameters")
	ErrGFNotAccepted           = errors.Register(ModuleName, 1112, "governance framework version not accepted")
	ErrAcceptanceGraceTooShort = errors.Register(ModuleName, 1113, "acceptance_grace is shorter than gf_acceptance_grace_min")
	ErrControllerAcceptance    = errors.Register(ModuleName, 1114, "the controller of an ecosystem accepts nothing")
	ErrMissingDocument         = errors.Register(ModuleName, 1115, "governance framework version has no document")
	ErrIDCounterExhausted      = errors.Register(ModuleName, 1116, "id counter is exhausted")
	ErrInvalidAcceptanceGrace  = errors.Register(ModuleName, 1117, "invalid acceptance_grace")
	ErrInvalidVprID            = errors.Register(ModuleName, 1118, "invalid vpr_id")
)
