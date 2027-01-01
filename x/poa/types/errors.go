package types

import errorsmod "cosmossdk.io/errors"

var (
	ErrInvalidSigner          = errorsmod.Register(ModuleName, 2, "expected council authority as signer")
	ErrNotCouncilMember       = errorsmod.Register(ModuleName, 3, "address is not a council member")
	ErrMaxValidatorsReached   = errorsmod.Register(ModuleName, 4, "max validators reached")
	ErrAddressHasBondedTokens = errorsmod.Register(ModuleName, 5, "address already has a validator with bonded tokens")
	ErrAddressHasDelegations  = errorsmod.Register(ModuleName, 6, "address has delegations")
	ErrNotAValidator          = errorsmod.Register(ModuleName, 7, "address is not a validator")
	ErrMsgNotAllowed          = errorsmod.Register(ModuleName, 9, "staking message not allowed under proof of authority")
	ErrLastValidator          = errorsmod.Register(ModuleName, 11, "cannot remove the last bonded validator")
	ErrCouncilIntegrity       = errorsmod.Register(ModuleName, 12, "message would break the council's self-administration")
	ErrNotACorporation        = errorsmod.Register(ModuleName, 13, "council members must be corporation policy addresses")
	ErrICAHostAllowList       = errorsmod.Register(ModuleName, 14, "ica host allow_messages would let interchain accounts bypass the fence")
	ErrValidatorParams        = errorsmod.Register(ModuleName, 15, "parameters would break the validator set")
	ErrCorporationIntegrity   = errorsmod.Register(ModuleName, 16, "message would break a corporation's self-administration")
	ErrValidatorRecordKept    = errorsmod.Register(ModuleName, 17, "the removed validator's record is still kept")
	ErrVPRMsgThroughAuthz     = errorsmod.Register(ModuleName, 18, "a VPR message cannot be carried by an x/authz exec")
)
