package types

import (
	"encoding/binary"
	"time"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	circuittypes "github.com/cosmos/cosmos-sdk/contrib/x/circuit/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/cosmos-sdk/x/authz"
	slashingtypes "github.com/cosmos/cosmos-sdk/x/slashing/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	icahosttypes "github.com/cosmos/ibc-go/v11/modules/apps/27-interchain-accounts/host/types"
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

// CheckCouncilWindows keeps the council able to vote and to execute.
func CheckCouncilWindows(w *group.DecisionPolicyWindows) error {
	if w == nil {
		return errorsmod.Wrap(ErrCouncilIntegrity, "council windows are required")
	}
	if w.VotingPeriod < MinCouncilVotingPeriod || w.VotingPeriod > MaxCouncilVotingPeriod {
		return errorsmod.Wrapf(ErrCouncilIntegrity, "council voting period %s outside [%s, %s]", w.VotingPeriod, MinCouncilVotingPeriod, MaxCouncilVotingPeriod)
	}
	if w.MinExecutionPeriod < MinCouncilMinExecutionPeriod {
		return errorsmod.Wrapf(ErrCouncilIntegrity, "council min execution period %s below %s", w.MinExecutionPeriod, MinCouncilMinExecutionPeriod)
	}
	// min_execution_period has no upper bound: kept alone, it cannot overflow
	if w.MinExecutionPeriod > w.VotingPeriod+GroupMaxExecutionPeriod-MinCouncilExecutionWindow {
		return errorsmod.Wrapf(ErrCouncilIntegrity, "council min execution period %s leaves less than %s to execute", w.MinExecutionPeriod, MinCouncilExecutionWindow)
	}
	return nil
}

// CheckEvidenceWindow keeps evidence against a removed validator admissible only while its record exists.
func CheckEvidenceWindow(unbonding time.Duration, evidence *cmtproto.EvidenceParams) error {
	if evidence == nil {
		return errorsmod.Wrap(ErrValidatorParams, "evidence params are required")
	}
	if unbonding < evidence.MaxAgeDuration {
		return errorsmod.Wrapf(ErrValidatorParams, "unbonding_time %s below the evidence max_age_duration %s", unbonding, evidence.MaxAgeDuration)
	}
	if evidence.MaxAgeNumBlocks < MinEvidenceMaxAgeNumBlocks {
		return errorsmod.Wrapf(ErrValidatorParams, "evidence max_age_num_blocks %d below %d", evidence.MaxAgeNumBlocks, MinEvidenceMaxAgeNumBlocks)
	}
	return nil
}

// CheckSlashFractions keeps both fractions 0: a validator bonds exactly one power unit.
func CheckSlashFractions(params slashingtypes.Params) error {
	if f := params.SlashFractionDowntime; !f.IsNil() && !f.IsZero() {
		return errorsmod.Wrapf(ErrValidatorParams, "slash_fraction_downtime must be 0, got %s", f)
	}
	if f := params.SlashFractionDoubleSign; !f.IsNil() && !f.IsZero() {
		return errorsmod.Wrapf(ErrValidatorParams, "slash_fraction_double_sign must be 0, got %s", f)
	}
	return nil
}

// groupAdminMsgs are the x/group messages signed by a group or group policy admin.
var groupAdminMsgs = map[string]bool{
	sdk.MsgTypeURL(&group.MsgUpdateGroupMembers{}):              true,
	sdk.MsgTypeURL(&group.MsgUpdateGroupAdmin{}):                true,
	sdk.MsgTypeURL(&group.MsgUpdateGroupMetadata{}):             true,
	sdk.MsgTypeURL(&group.MsgCreateGroupPolicy{}):               true,
	sdk.MsgTypeURL(&group.MsgUpdateGroupPolicyAdmin{}):          true,
	sdk.MsgTypeURL(&group.MsgUpdateGroupPolicyDecisionPolicy{}): true,
	sdk.MsgTypeURL(&group.MsgUpdateGroupPolicyMetadata{}):       true,
}

func IsGroupAdminMsg(typeURL string) bool { return groupAdminMsgs[typeURL] }

// icaHostFenced lists what an interchain account must not run: ICA packets bypass the ante.
var icaHostFenced = map[string]bool{
	sdk.MsgTypeURL(&authz.MsgExec{}):                             true,
	sdk.MsgTypeURL(&group.MsgSubmitProposal{}):                   true,
	sdk.MsgTypeURL(&stakingtypes.MsgCreateValidator{}):           true,
	sdk.MsgTypeURL(&stakingtypes.MsgDelegate{}):                  true,
	sdk.MsgTypeURL(&stakingtypes.MsgUndelegate{}):                true,
	sdk.MsgTypeURL(&stakingtypes.MsgBeginRedelegate{}):           true,
	sdk.MsgTypeURL(&stakingtypes.MsgCancelUnbondingDelegation{}): true,
}

// CheckICAHostParams refuses an enabled ICA host whose allow-list reaches a fenced message.
func CheckICAHostParams(params icahosttypes.Params) error {
	if !params.HostEnabled {
		return nil
	}
	for _, m := range params.AllowMessages {
		if m == icahosttypes.AllowAllHostMsgs || icaHostFenced[m] {
			return errorsmod.Wrapf(ErrICAHostAllowList, "allow_messages must not include %q", m)
		}
	}
	return nil
}

// councilPath lists what the council needs to act, and so to reset a circuit breaker.
var councilPath = map[string]bool{
	sdk.MsgTypeURL(&group.MsgSubmitProposal{}):             true,
	sdk.MsgTypeURL(&group.MsgVote{}):                       true,
	sdk.MsgTypeURL(&group.MsgExec{}):                       true,
	sdk.MsgTypeURL(&circuittypes.MsgResetCircuitBreaker{}): true,
}

// CheckCircuitDisable refuses disabling a message on the council's path; nothing could re-enable it.
func CheckCircuitDisable(typeURLs []string) error {
	for _, u := range typeURLs {
		if councilPath[u] {
			return errorsmod.Wrapf(ErrCouncilIntegrity, "the council needs %s", u)
		}
	}
	return nil
}
