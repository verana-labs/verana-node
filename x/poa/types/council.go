package types

import (
	"encoding/binary"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/verana-labs/cosmos-group"
)

// groupPolicyTablePrefix mirrors x/group's keeper.GroupPolicyTablePrefix (pinned by test).
const groupPolicyTablePrefix byte = 0x20

// GroupPolicyCredential is the module credential x/group derives for policy sequence seq.
func GroupPolicyCredential(seq uint64) *authtypes.ModuleCredential {
	dk := make([]byte, 8)
	binary.BigEndian.PutUint64(dk, seq)
	cred, err := authtypes.NewModuleCredential(group.ModuleName, []byte{groupPolicyTablePrefix}, dk)
	if err != nil {
		panic(err)
	}
	return cred
}

func GroupPolicyAddress(seq uint64) sdk.AccAddress {
	return sdk.AccAddress(GroupPolicyCredential(seq).Address())
}

func CouncilAuthorityBech32(prefix string) string {
	s, err := sdk.Bech32ifyAddressBytes(prefix, GroupPolicyAddress(1))
	if err != nil {
		panic(err)
	}
	return s
}

func ValidatorBond(denom string) sdk.Coin {
	return sdk.NewCoin(denom, sdk.DefaultPowerReduction)
}

// CheckCouncilDecisionPolicy requires a percentage policy at CouncilPercentage or more.
func CheckCouncilDecisionPolicy(policy group.DecisionPolicy) error {
	pct, ok := policy.(*group.PercentageDecisionPolicy)
	if !ok {
		return errorsmod.Wrap(ErrCouncilIntegrity, "council policy must be a percentage policy")
	}
	got, err := math.LegacyNewDecFromStr(pct.Percentage)
	if err != nil {
		return err
	}
	if got.LT(math.LegacyMustNewDecFromStr(CouncilPercentage)) {
		return errorsmod.Wrapf(ErrCouncilIntegrity, "council percentage %s below %s", pct.Percentage, CouncilPercentage)
	}
	return nil
}
