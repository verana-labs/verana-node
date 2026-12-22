package keeper_test

import (
	"strings"
	"testing"
	"time"

	"cosmossdk.io/math"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	circuittypes "github.com/cosmos/cosmos-sdk/contrib/x/circuit/types"
	"github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/authz"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	consensustypes "github.com/cosmos/cosmos-sdk/x/consensus/types"
	slashingtypes "github.com/cosmos/cosmos-sdk/x/slashing/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	icahosttypes "github.com/cosmos/ibc-go/v11/modules/apps/27-interchain-accounts/host/types"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/util/events"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	"github.com/verana-labs/verana-node/x/poa/keeper"
	"github.com/verana-labs/verana-node/x/poa/types"
)

func anyOf(t *testing.T, m sdk.Msg) *codectypes.Any {
	t.Helper()
	a, err := codectypes.NewAnyWithValue(m)
	require.NoError(t, err)
	return a
}

func check(f *fixture, msgs ...sdk.Msg) error {
	return f.k.CheckMessages(f.ctx, msgs)
}

func TestCheckMessages_BlocksDelegationEverywhere(t *testing.T) {
	f := newFixture(t)
	for _, msg := range []sdk.Msg{&stakingtypes.MsgDelegate{}, &stakingtypes.MsgUndelegate{}, &stakingtypes.MsgBeginRedelegate{}, &stakingtypes.MsgCancelUnbondingDelegation{}} {
		require.ErrorIs(t, check(f, msg), types.ErrMsgNotAllowed, sdk.MsgTypeURL(msg))
	}
	exec := &authz.MsgExec{Msgs: []*codectypes.Any{anyOf(t, &stakingtypes.MsgDelegate{})}}
	require.ErrorIs(t, check(f, exec), types.ErrMsgNotAllowed)
	prop := &group.MsgSubmitProposal{Messages: []*codectypes.Any{anyOf(t, exec)}}
	require.ErrorIs(t, check(f, prop), types.ErrMsgNotAllowed)
	require.NoError(t, check(f, &banktypes.MsgSend{}, &stakingtypes.MsgEditValidator{}))
}

func TestCheckMessages_RefusesCreateValidator(t *testing.T) {
	f := newFixture(t)
	create := &stakingtypes.MsgCreateValidator{ValidatorAddress: sdk.ValAddress(f.member).String(), Value: types.ValidatorBond(denom)}
	require.ErrorIs(t, check(f, create), types.ErrMsgNotAllowed)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{Messages: []*codectypes.Any{anyOf(t, create)}}), types.ErrMsgNotAllowed)
}

func TestCheckMessages_CouncilAdminMustStayThePolicy(t *testing.T) {
	f := newFixture(t)
	other := f.member.String()
	require.ErrorIs(t, check(f, &group.MsgUpdateGroupAdmin{GroupId: 1, NewAdmin: other}), types.ErrCouncilIntegrity)
	require.NoError(t, check(f, &group.MsgUpdateGroupAdmin{GroupId: 1, NewAdmin: authority}))
	require.NoError(t, check(f, &group.MsgUpdateGroupAdmin{GroupId: 2, NewAdmin: other}))
	require.ErrorIs(t, check(f, &group.MsgUpdateGroupPolicyAdmin{GroupPolicyAddress: authority, NewAdmin: other}), types.ErrCouncilIntegrity)
	require.NoError(t, check(f, &group.MsgUpdateGroupPolicyAdmin{GroupPolicyAddress: other, NewAdmin: other}))
}

func TestCheckMessages_CouncilRuleCannotDropBelowTwoThirds(t *testing.T) {
	f := newFixture(t)
	policy := func(p group.DecisionPolicy) *group.MsgUpdateGroupPolicyDecisionPolicy {
		m := &group.MsgUpdateGroupPolicyDecisionPolicy{Admin: authority, GroupPolicyAddress: authority}
		require.NoError(t, m.SetDecisionPolicy(p))
		return m
	}
	windows := &group.DecisionPolicyWindows{VotingPeriod: 30 * time.Second, MinExecutionPeriod: 10 * time.Second}
	require.ErrorIs(t, check(f, policy(&group.PercentageDecisionPolicy{Percentage: "0.2", Windows: windows})), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, policy(&group.ThresholdDecisionPolicy{Threshold: "1", Windows: windows})), types.ErrCouncilIntegrity)
	require.NoError(t, check(f, policy(&group.PercentageDecisionPolicy{Percentage: "0.75", Windows: windows})))
	require.NoError(t, check(f, policy(&group.PercentageDecisionPolicy{Percentage: types.CouncilPercentage, Windows: windows})))
	other := policy(&group.PercentageDecisionPolicy{Percentage: "0.1", Windows: windows})
	other.GroupPolicyAddress = f.member.String()
	require.NoError(t, check(f, other))
}

func TestCheckMessages_CouncilWindowsStayWithinBounds(t *testing.T) {
	f := newFixture(t)
	policy := func(voting, minExec time.Duration) *group.MsgUpdateGroupPolicyDecisionPolicy {
		m := &group.MsgUpdateGroupPolicyDecisionPolicy{Admin: authority, GroupPolicyAddress: authority}
		require.NoError(t, m.SetDecisionPolicy(&group.PercentageDecisionPolicy{Percentage: types.CouncilPercentage, Windows: &group.DecisionPolicyWindows{VotingPeriod: voting, MinExecutionPeriod: minExec}}))
		return m
	}
	day := 24 * time.Hour
	require.ErrorIs(t, check(f, policy(time.Second, 10*time.Second)), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, policy(29*time.Second, 10*time.Second)), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, policy(30*time.Second, 0)), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, policy(30*time.Second, 9*time.Second)), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, policy(30*day+time.Nanosecond, time.Minute)), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, policy(10*365*day, time.Minute)), types.ErrCouncilIntegrity)
	// x/group accepts min_execution_period up to voting_period + max_execution_period, leaving no time to execute
	require.ErrorIs(t, check(f, policy(14*day, 28*day)), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, policy(14*day, 21*day+time.Nanosecond)), types.ErrCouncilIntegrity)
	require.NoError(t, check(f, policy(14*day, 21*day)))
	require.NoError(t, check(f, policy(30*time.Second, 10*time.Second)))
	require.NoError(t, check(f, policy(time.Hour, time.Minute)))
	require.NoError(t, check(f, policy(30*day, 48*time.Hour)))

	// a raised council lowers its windows again
	f.groups.windows = group.DecisionPolicyWindows{VotingPeriod: 40 * time.Second, MinExecutionPeriod: 15 * time.Second}
	require.NoError(t, check(f, policy(30*time.Second, 10*time.Second)))
	require.NoError(t, check(f, policy(40*time.Second-time.Nanosecond, 15*time.Second-time.Nanosecond)))

	noWindows := &group.MsgUpdateGroupPolicyDecisionPolicy{Admin: authority, GroupPolicyAddress: authority}
	require.NoError(t, noWindows.SetDecisionPolicy(&group.PercentageDecisionPolicy{Percentage: types.CouncilPercentage}))
	require.ErrorIs(t, check(f, noWindows), types.ErrCouncilIntegrity)
}

func TestCheckMessages_SeatDropsOnlyWithItsValidator(t *testing.T) {
	f := newFixture(t)
	f.seat(t, stakingtypes.Bonded)
	member := f.member.String()
	f.groups.members = append(f.groups.members, types.GroupPolicyAddress(3).String())

	drop := &group.MsgUpdateGroupMembers{GroupId: 1, MemberUpdates: []group.MemberRequest{{Address: member, Weight: "0"}}}
	remove := &types.MsgRemoveValidator{Authority: authority, ValidatorAddress: member}
	require.ErrorIs(t, check(f, drop), types.ErrCouncilIntegrity)
	require.NoError(t, check(f, remove, drop))
	require.NoError(t, check(f, &group.MsgSubmitProposal{Messages: []*codectypes.Any{anyOf(t, remove), anyOf(t, drop)}}))
	// x/group runs the messages in order, so the validator leaves first
	require.ErrorIs(t, check(f, drop, remove), types.ErrCouncilIntegrity)

	f.staking.validators[sdk.ValAddress(f.member).String()] = stakingtypes.Validator{OperatorAddress: sdk.ValAddress(f.member).String(), Status: stakingtypes.Unbonding, Tokens: math.ZeroInt()}
	require.NoError(t, check(f, drop))
}

func TestCheckMessages_RefusesCouncilLeave(t *testing.T) {
	f := newFixture(t)
	member := f.member.String()
	f.groups.members = append(f.groups.members, types.GroupPolicyAddress(3).String())
	leave := &group.MsgLeaveGroup{GroupId: 1, Address: member}
	require.ErrorIs(t, check(f, leave), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, &types.MsgSelfRemoveValidator{ValidatorAddress: member}, leave), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{Messages: []*codectypes.Any{anyOf(t, leave)}}), types.ErrCouncilIntegrity)
	require.NoError(t, check(f, &group.MsgLeaveGroup{GroupId: 2, Address: member}))
}

func TestCheckMessages_CouncilMembersMustBeCorporations(t *testing.T) {
	f := newFixture(t)
	corp := types.GroupPolicyAddress(3).String()
	key := sdk.AccAddress(ed25519.GenPrivKey().PubKey().Address()).String()
	f.corps.policies[corp] = true

	add := func(addr string) *group.MsgUpdateGroupMembers {
		return &group.MsgUpdateGroupMembers{GroupId: 1, MemberUpdates: []group.MemberRequest{{Address: addr, Weight: "1"}}}
	}
	require.NoError(t, check(f, add(corp)))
	require.ErrorIs(t, check(f, add(key)), types.ErrNotACorporation)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{Messages: []*codectypes.Any{anyOf(t, add(key))}}), types.ErrNotACorporation)
	require.NoError(t, check(f, &group.MsgUpdateGroupMembers{GroupId: 2, MemberUpdates: []group.MemberRequest{{Address: key, Weight: "1"}}}))
	require.NoError(t, check(f, &group.MsgUpdateGroupMembers{GroupId: 1, MemberUpdates: []group.MemberRequest{{Address: key, Weight: "0"}}}))
}

func TestCheckMessages_UppercaseAddressesAreStillTheCouncil(t *testing.T) {
	f := newFixture(t)
	upper := strings.ToUpper(authority)
	other := f.member.String()

	policy := &group.MsgUpdateGroupPolicyDecisionPolicy{Admin: authority, GroupPolicyAddress: upper}
	require.NoError(t, policy.SetDecisionPolicy(&group.ThresholdDecisionPolicy{Threshold: "1", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Minute, MinExecutionPeriod: time.Minute}}))
	require.ErrorIs(t, check(f, policy), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, &group.MsgUpdateGroupPolicyAdmin{Admin: authority, GroupPolicyAddress: upper, NewAdmin: other}), types.ErrCouncilIntegrity)
	require.NoError(t, check(f, &group.MsgUpdateGroupAdmin{GroupId: 1, NewAdmin: upper}))

	f.seat(t, stakingtypes.Bonded)
	f.groups.members = append(f.groups.members, types.GroupPolicyAddress(3).String())
	drop := &group.MsgUpdateGroupMembers{GroupId: 1, MemberUpdates: []group.MemberRequest{{Address: strings.ToUpper(other), Weight: "0"}}}
	require.ErrorIs(t, check(f, drop), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, &types.MsgRemoveValidator{Authority: authority, ValidatorAddress: other}, drop), types.ErrCouncilIntegrity)
}

func TestCheckMessages_CouncilMembersMustBeCanonical(t *testing.T) {
	f := newFixture(t)
	corp := types.GroupPolicyAddress(3).String()
	f.corps.policies[corp] = true
	f.groups.members = append(f.groups.members, corp)
	update := func(addr, weight string) *group.MsgUpdateGroupMembers {
		return &group.MsgUpdateGroupMembers{GroupId: 1, MemberUpdates: []group.MemberRequest{{Address: addr, Weight: weight}}}
	}
	require.ErrorIs(t, check(f, update(strings.ToUpper(corp), "1")), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, update(strings.ToUpper(corp), "0")), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{Messages: []*codectypes.Any{anyOf(t, update(strings.ToUpper(corp), "1"))}}), types.ErrCouncilIntegrity)
	require.NoError(t, check(f, update(corp, "1")))
	require.NoError(t, check(f, update(corp, "0")))
	require.NoError(t, check(f, &group.MsgUpdateGroupMembers{GroupId: 2, MemberUpdates: []group.MemberRequest{{Address: strings.ToUpper(corp), Weight: "1"}}}))
}

func TestCheckMessages_CouncilSeatsStayWeightOneAndNonEmpty(t *testing.T) {
	f := newFixture(t)
	member := f.member.String()
	newcomer := types.GroupPolicyAddress(3).String()
	f.corps.policies[newcomer] = true
	weighted := &group.MsgUpdateGroupMembers{GroupId: 1, MemberUpdates: []group.MemberRequest{{Address: newcomer, Weight: "3"}}}
	require.ErrorIs(t, check(f, weighted), types.ErrCouncilIntegrity)
	emptied := &group.MsgUpdateGroupMembers{GroupId: 1, MemberUpdates: []group.MemberRequest{{Address: member, Weight: "0"}}}
	require.ErrorIs(t, check(f, emptied), types.ErrCouncilIntegrity)
	swap := &group.MsgUpdateGroupMembers{GroupId: 1, MemberUpdates: []group.MemberRequest{{Address: member, Weight: "0"}, {Address: newcomer, Weight: "1"}}}
	require.NoError(t, check(f, swap))
	otherGroup := &group.MsgUpdateGroupMembers{GroupId: 2, MemberUpdates: []group.MemberRequest{{Address: newcomer, Weight: "3"}}}
	require.NoError(t, check(f, otherGroup))
}

func TestCheckMessages_CouncilAuthorityIsNotDelegable(t *testing.T) {
	f := newFixture(t)
	other := f.member.String()
	grant := func(granter string) *authz.MsgGrant {
		return &authz.MsgGrant{Granter: granter, Grantee: other, Grant: authz.Grant{Authorization: anyOf(t, authz.NewGenericAuthorization(sdk.MsgTypeURL(&types.MsgAddValidator{})))}}
	}
	require.ErrorIs(t, check(f, grant(authority)), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, grant(strings.ToUpper(authority))), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{Messages: []*codectypes.Any{anyOf(t, grant(authority))}}), types.ErrCouncilIntegrity)
	require.NoError(t, check(f, grant(types.GroupPolicyAddress(9).String())))

	consensus := func(auth *cmtproto.AuthorityParams) *consensustypes.MsgUpdateParams {
		return &consensustypes.MsgUpdateParams{Authority: authority, Auth: auth}
	}
	require.ErrorIs(t, check(f, consensus(&cmtproto.AuthorityParams{Authority: other})), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{Messages: []*codectypes.Any{anyOf(t, consensus(&cmtproto.AuthorityParams{Authority: other}))}}), types.ErrCouncilIntegrity)
	require.NoError(t, check(f, consensus(nil)))
	require.NoError(t, check(f, consensus(&cmtproto.AuthorityParams{})))
	require.NoError(t, check(f, consensus(&cmtproto.AuthorityParams{Authority: authority})))
	require.ErrorIs(t, check(f, consensus(&cmtproto.AuthorityParams{Authority: strings.ToUpper(authority)})), types.ErrCouncilIntegrity)

	circuit := func(granter string, level circuittypes.Permissions_Level) *circuittypes.MsgAuthorizeCircuitBreaker {
		return &circuittypes.MsgAuthorizeCircuitBreaker{Granter: granter, Grantee: other, Permissions: &circuittypes.Permissions{Level: level}}
	}
	require.ErrorIs(t, check(f, circuit(authority, circuittypes.Permissions_LEVEL_SUPER_ADMIN)), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, circuit(authority, circuittypes.Permissions_LEVEL_SOME_MSGS)), types.ErrCouncilIntegrity)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{Messages: []*codectypes.Any{anyOf(t, circuit(authority, circuittypes.Permissions_LEVEL_ALL_MSGS))}}), types.ErrCouncilIntegrity)
	require.NoError(t, check(f, circuit(authority, circuittypes.Permissions_LEVEL_NONE_UNSPECIFIED)))
	require.NoError(t, check(f, circuit(other, circuittypes.Permissions_LEVEL_SUPER_ADMIN)))

	trip := func(urls ...string) *circuittypes.MsgTripCircuitBreaker {
		return &circuittypes.MsgTripCircuitBreaker{Authority: authority, MsgTypeUrls: urls}
	}
	for _, url := range []string{sdk.MsgTypeURL(&group.MsgSubmitProposal{}), sdk.MsgTypeURL(&group.MsgVote{}), sdk.MsgTypeURL(&group.MsgExec{}), sdk.MsgTypeURL(&circuittypes.MsgResetCircuitBreaker{})} {
		require.ErrorIs(t, check(f, trip(sdk.MsgTypeURL(&banktypes.MsgSend{}), url)), types.ErrCouncilIntegrity, url)
	}
	require.NoError(t, check(f, trip(sdk.MsgTypeURL(&banktypes.MsgSend{}))))
}

func TestCheckMessages_ICAHostStaysFenced(t *testing.T) {
	f := newFixture(t)
	host := func(enabled bool, allow ...string) *icahosttypes.MsgUpdateParams {
		return &icahosttypes.MsgUpdateParams{Signer: authority, Params: icahosttypes.Params{HostEnabled: enabled, AllowMessages: allow}}
	}
	send := sdk.MsgTypeURL(&banktypes.MsgSend{})
	vpr := []string{sdk.MsgTypeURL(&types.MsgAddValidator{}), sdk.MsgTypeURL(&cotypes.MsgCreateCorporation{}), "/verana.future.v1.MsgAnything"}
	for _, fenced := range append(vpr, "*", sdk.MsgTypeURL(&stakingtypes.MsgCreateValidator{}), sdk.MsgTypeURL(&stakingtypes.MsgDelegate{}), sdk.MsgTypeURL(&authz.MsgExec{}), sdk.MsgTypeURL(&group.MsgSubmitProposal{})) {
		require.ErrorIs(t, check(f, host(true, send, fenced)), types.ErrICAHostAllowList, fenced)
	}
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{Messages: []*codectypes.Any{anyOf(t, host(true, "*"))}}), types.ErrICAHostAllowList)
	require.NoError(t, check(f, host(true, send)))
	require.NoError(t, check(f, host(false, "*")))
}

func TestRemoveValidator_RefusesTheLastBondedValidator(t *testing.T) {
	f := newFixture(t)
	f.seat(t, stakingtypes.Bonded)
	mine := sdk.ValAddress(f.member).String()
	for op := range f.staking.validators {
		if op != mine {
			delete(f.staking.validators, op)
		}
	}
	_, err := f.msg.RemoveValidator(f.ctx, &types.MsgRemoveValidator{Authority: authority, ValidatorAddress: f.member.String()})
	require.ErrorIs(t, err, types.ErrLastValidator)
	_, err = f.msg.SelfRemoveValidator(f.ctx, &types.MsgSelfRemoveValidator{ValidatorAddress: f.member.String()})
	require.ErrorIs(t, err, types.ErrLastValidator)
	peer := sdk.ValAddress(ed25519.GenPrivKey().PubKey().Address()).String()
	f.staking.validators[peer] = stakingtypes.Validator{OperatorAddress: peer, Status: stakingtypes.Bonded, Tokens: sdk.DefaultPowerReduction}
	_, err = f.msg.RemoveValidator(f.ctx, &types.MsgRemoveValidator{Authority: authority, ValidatorAddress: f.member.String()})
	require.NoError(t, err)
}

func TestCouncilQuery_FlagsValidatorsWithoutSeat(t *testing.T) {
	f := newFixture(t)
	f.seat(t, stakingtypes.Bonded)
	f.groups.members = nil
	res, err := keeper.NewQueryServerImpl(f.k).Council(f.ctx, &types.QueryCouncilRequest{})
	require.NoError(t, err)
	require.Contains(t, res.ValidatorsWithoutSeat, f.member.String())
}

func TestCheckMessages_UnbondingTimeCoversEvidence(t *testing.T) {
	f := newFixture(t)
	day := 24 * time.Hour
	unbonding := func(d time.Duration) *stakingtypes.MsgUpdateParams {
		p := stakingtypes.DefaultParams()
		p.UnbondingTime = d
		return &stakingtypes.MsgUpdateParams{Authority: authority, Params: p}
	}
	evidence := func(age time.Duration, blocks int64) *consensustypes.MsgUpdateParams {
		return &consensustypes.MsgUpdateParams{Authority: authority, Block: &cmtproto.BlockParams{MaxBytes: 1, MaxGas: 1}, Validator: &cmtproto.ValidatorParams{},
			Evidence: &cmtproto.EvidenceParams{MaxAgeDuration: age, MaxAgeNumBlocks: blocks}}
	}
	require.ErrorIs(t, check(f, unbonding(time.Second)), types.ErrValidatorParams)
	require.ErrorIs(t, check(f, unbonding(48*time.Hour-time.Nanosecond)), types.ErrValidatorParams)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{Messages: []*codectypes.Any{anyOf(t, unbonding(time.Second))}}), types.ErrValidatorParams)
	require.NoError(t, check(f, unbonding(48*time.Hour)))

	// the staking default unbonding_time is 21 days
	require.ErrorIs(t, check(f, evidence(22*day, 100000)), types.ErrValidatorParams)
	require.ErrorIs(t, check(f, evidence(day, types.MinEvidenceMaxAgeNumBlocks-1)), types.ErrValidatorParams)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{Messages: []*codectypes.Any{anyOf(t, evidence(22*day, 100000))}}), types.ErrValidatorParams)
	require.NoError(t, check(f, evidence(21*day, types.MinEvidenceMaxAgeNumBlocks)))

	// messages run in order: each side is checked against the other's pending value
	require.NoError(t, check(f, unbonding(30*day), evidence(30*day, 100000)))
	require.ErrorIs(t, check(f, evidence(30*day, 100000), unbonding(30*day)), types.ErrValidatorParams)
	require.NoError(t, check(f, evidence(time.Minute, 10), unbonding(time.Minute)))
	require.ErrorIs(t, check(f, unbonding(time.Minute), evidence(time.Minute, 10)), types.ErrValidatorParams)
	require.NoError(t, check(f, &group.MsgSubmitProposal{Messages: []*codectypes.Any{anyOf(t, evidence(time.Minute, 10)), anyOf(t, unbonding(time.Minute))}}))
}

func TestCheckMessages_SlashFractionsStayZero(t *testing.T) {
	f := newFixture(t)
	params := func(downtime, doubleSign string) *slashingtypes.MsgUpdateParams {
		p := slashingtypes.DefaultParams()
		p.SlashFractionDowntime = math.LegacyMustNewDecFromStr(downtime)
		p.SlashFractionDoubleSign = math.LegacyMustNewDecFromStr(doubleSign)
		return &slashingtypes.MsgUpdateParams{Authority: authority, Params: p}
	}
	require.ErrorIs(t, check(f, params("0.0001", "0")), types.ErrValidatorParams)
	require.ErrorIs(t, check(f, params("0", "0.05")), types.ErrValidatorParams)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{Messages: []*codectypes.Any{anyOf(t, params("0.0001", "0"))}}), types.ErrValidatorParams)
	require.ErrorIs(t, check(f, &authz.MsgExec{Msgs: []*codectypes.Any{anyOf(t, params("0", "0.05"))}}), types.ErrValidatorParams)
	require.NoError(t, check(f, params("0", "0")))
}

func TestCheckMessages_CorporationAdminMustStayItsPolicy(t *testing.T) {
	f := newFixture(t)
	corp := f.member.String()
	key := sdk.AccAddress(ed25519.GenPrivKey().PubKey().Address()).String()
	groupAdmin := func(admin string, groupID uint64, newAdmin string) *group.MsgUpdateGroupAdmin {
		return &group.MsgUpdateGroupAdmin{Admin: admin, GroupId: groupID, NewAdmin: newAdmin}
	}
	policyAdmin := func(policy, newAdmin string) *group.MsgUpdateGroupPolicyAdmin {
		return &group.MsgUpdateGroupPolicyAdmin{Admin: policy, GroupPolicyAddress: policy, NewAdmin: newAdmin}
	}
	for _, msg := range []sdk.Msg{groupAdmin(corp, 2, key), groupAdmin(strings.ToUpper(corp), 2, key), policyAdmin(corp, key), policyAdmin(strings.ToUpper(corp), key)} {
		require.ErrorIs(t, check(f, msg), types.ErrCorporationIntegrity)
		require.ErrorIs(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: corp, Messages: []*codectypes.Any{anyOf(t, msg)}}), types.ErrCorporationIntegrity)
		require.ErrorIs(t, check(f, &authz.MsgExec{Grantee: key, Msgs: []*codectypes.Any{anyOf(t, msg)}}), types.ErrCorporationIntegrity)
	}
	inCorp := events.WithProposalPolicy(f.ctx, f.member)
	require.NoError(t, f.k.CheckMessages(inCorp, []sdk.Msg{groupAdmin(corp, 2, strings.ToUpper(corp))}))
	require.NoError(t, f.k.CheckMessages(inCorp, []sdk.Msg{policyAdmin(corp, corp)}))
	// another group the corporation administers
	require.NoError(t, f.k.CheckMessages(inCorp, []sdk.Msg{groupAdmin(corp, 5, key)}))
	// a group or policy of no corporation
	require.NoError(t, check(f, groupAdmin(key, 6, corp)))
	require.NoError(t, check(f, policyAdmin(types.GroupPolicyAddress(9).String(), key)))
}

func TestCheckMessages_CorporationGroupAdminOnlyThroughItsOwnProposal(t *testing.T) {
	f := newFixture(t)
	corp := f.member.String()
	other := types.GroupPolicyAddress(3).String()
	key := sdk.AccAddress(ed25519.GenPrivKey().PubKey().Address()).String()
	for _, msg := range []sdk.Msg{
		&group.MsgUpdateGroupMembers{Admin: corp, GroupId: 2, MemberUpdates: []group.MemberRequest{{Address: key, Weight: "1"}}},
		&group.MsgUpdateGroupAdmin{Admin: corp, GroupId: 2, NewAdmin: corp},
		&group.MsgUpdateGroupMetadata{Admin: corp, GroupId: 2},
		&group.MsgCreateGroupPolicy{Admin: corp, GroupId: 2},
		&group.MsgUpdateGroupPolicyAdmin{Admin: corp, GroupPolicyAddress: corp, NewAdmin: corp},
		&group.MsgUpdateGroupPolicyDecisionPolicy{Admin: strings.ToUpper(corp), GroupPolicyAddress: corp},
		&group.MsgUpdateGroupPolicyMetadata{Admin: corp, GroupPolicyAddress: corp},
	} {
		name := sdk.MsgTypeURL(msg)
		exec := &authz.MsgExec{Grantee: corp, Msgs: []*codectypes.Any{anyOf(t, msg)}}
		require.ErrorIs(t, check(f, msg), types.ErrCorporationIntegrity, name)
		require.ErrorIs(t, check(f, &authz.MsgExec{Grantee: key, Msgs: []*codectypes.Any{anyOf(t, exec)}}), types.ErrCorporationIntegrity, name)
		require.ErrorIs(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: other, Messages: []*codectypes.Any{anyOf(t, exec)}}), types.ErrCorporationIntegrity, name)
		require.ErrorIs(t, f.k.CheckMessages(events.WithProposalPolicy(f.ctx, types.GroupPolicyAddress(3)), []sdk.Msg{msg}), types.ErrCorporationIntegrity, name)

		require.NoError(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: corp, Messages: []*codectypes.Any{anyOf(t, msg)}}), name)
		require.NoError(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: corp, Messages: []*codectypes.Any{anyOf(t, exec)}}), name)
		require.NoError(t, f.k.CheckMessages(events.WithProposalPolicy(f.ctx, f.member), []sdk.Msg{msg}), name)
	}
	// groups of no corporation stay x/group's
	require.NoError(t, check(f, &group.MsgUpdateGroupMembers{Admin: key, GroupId: 6, MemberUpdates: []group.MemberRequest{{Address: corp, Weight: "1"}}}))
}

func TestCheckMessages_CorporationGrantsNothing(t *testing.T) {
	f := newFixture(t)
	corp := f.member.String()
	key := sdk.AccAddress(ed25519.GenPrivKey().PubKey().Address()).String()
	grantOf := func(granter string, a authz.Authorization) *authz.MsgGrant {
		return &authz.MsgGrant{Granter: granter, Grantee: key, Grant: authz.Grant{Authorization: anyOf(t, a)}}
	}
	generic := func(msg sdk.Msg) authz.Authorization { return authz.NewGenericAuthorization(sdk.MsgTypeURL(msg)) }
	coins := sdk.NewCoins(sdk.NewInt64Coin(denom, 1))
	for name, a := range map[string]authz.Authorization{
		"group admin": generic(&group.MsgUpdateGroupMembers{}),
		"group vote":  generic(&group.MsgVote{}),
		"bank send":   generic(&banktypes.MsgSend{}),
		"vpr message": generic(&types.MsgAddValidator{}),
		"send":        banktypes.NewSendAuthorization(coins, nil),
		"stake":       &stakingtypes.StakeAuthorization{AuthorizationType: stakingtypes.AuthorizationType_AUTHORIZATION_TYPE_DELEGATE},
	} {
		grant := grantOf(corp, a)
		require.ErrorIs(t, check(f, grant), types.ErrCorporationIntegrity, name)
		require.ErrorIs(t, check(f, grantOf(strings.ToUpper(corp), a)), types.ErrCorporationIntegrity, name)
		require.ErrorIs(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: corp, Messages: []*codectypes.Any{anyOf(t, grant)}}), types.ErrCorporationIntegrity, name)
		require.ErrorIs(t, f.k.CheckMessages(events.WithProposalPolicy(f.ctx, f.member), []sdk.Msg{grant}), types.ErrCorporationIntegrity, name)
		require.ErrorIs(t, check(f, &authz.MsgExec{Grantee: key, Msgs: []*codectypes.Any{anyOf(t, grant)}}), types.ErrCorporationIntegrity, name)
		require.NoError(t, check(f, grantOf(key, a)), name)
	}
}

func TestCheckMessages_AuthzExecCarriesNoVPRMessage(t *testing.T) {
	f := newFixture(t)
	key := sdk.AccAddress(ed25519.GenPrivKey().PubKey().Address()).String()
	execOf := func(msgs ...sdk.Msg) *authz.MsgExec {
		e := &authz.MsgExec{Grantee: key}
		for _, m := range msgs {
			e.Msgs = append(e.Msgs, anyOf(t, m))
		}
		return e
	}
	vpr := addMsg(f)
	send := &banktypes.MsgSend{}
	require.ErrorIs(t, check(f, execOf(vpr)), types.ErrVPRMsgThroughAuthz)
	require.ErrorIs(t, check(f, execOf(send, vpr)), types.ErrVPRMsgThroughAuthz)
	require.ErrorIs(t, check(f, execOf(execOf(vpr))), types.ErrVPRMsgThroughAuthz)
	require.ErrorIs(t, check(f, execOf(execOf(send), execOf(execOf(vpr)))), types.ErrVPRMsgThroughAuthz)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: f.member.String(), Messages: []*codectypes.Any{anyOf(t, execOf(vpr))}}), types.ErrVPRMsgThroughAuthz)
	require.ErrorIs(t, f.k.CheckMessages(events.WithProposalPolicy(f.ctx, f.member), []sdk.Msg{execOf(vpr)}), types.ErrVPRMsgThroughAuthz)
	require.NoError(t, check(f, execOf(send)))
	require.NoError(t, check(f, execOf(execOf(send))))
	require.NoError(t, check(f, vpr))
	require.NoError(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: f.member.String(), Messages: []*codectypes.Any{anyOf(t, vpr)}}))
}

func TestCheckMessages_CouncilSeatVotesOnlyThroughItsOwnProposal(t *testing.T) {
	f := newFixture(t)
	seat := f.member.String()
	other := types.GroupPolicyAddress(3).String()
	key := sdk.AccAddress(ed25519.GenPrivKey().PubKey().Address()).String()
	f.groups.propOf[7] = authority
	f.groups.propOf[8] = seat
	vote := &group.MsgVote{ProposalId: 7, Voter: seat, Option: group.VOTE_OPTION_YES}

	require.ErrorIs(t, check(f, vote), types.ErrCorporationIntegrity)
	require.ErrorIs(t, check(f, &authz.MsgExec{Grantee: key, Msgs: []*codectypes.Any{anyOf(t, vote)}}), types.ErrCorporationIntegrity)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: other, Messages: []*codectypes.Any{anyOf(t, vote)}}), types.ErrCorporationIntegrity)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: other, Messages: []*codectypes.Any{anyOf(t, &authz.MsgExec{Grantee: other, Msgs: []*codectypes.Any{anyOf(t, vote)}})}}), types.ErrCorporationIntegrity)
	require.NoError(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: seat, Messages: []*codectypes.Any{anyOf(t, vote)}}))
	require.NoError(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: strings.ToUpper(seat), Messages: []*codectypes.Any{anyOf(t, vote)}}))

	// the group router marks the execution of the seat's own proposal
	inSeat := events.WithProposalPolicy(f.ctx, f.member)
	require.NoError(t, f.k.CheckMessages(inSeat, []sdk.Msg{vote}))
	require.ErrorIs(t, f.k.CheckMessages(events.WithProposalPolicy(f.ctx, types.GroupPolicyAddress(3)), []sdk.Msg{vote}), types.ErrCorporationIntegrity)

	// votes outside the council, and on unknown proposals, are x/group's
	require.NoError(t, check(f, &group.MsgVote{ProposalId: 8, Voter: key, Option: group.VOTE_OPTION_YES}))
	require.NoError(t, check(f, &group.MsgVote{ProposalId: 9, Voter: key, Option: group.VOTE_OPTION_YES}))
}

func TestCheckMessages_CouncilSeatProposesOnlyThroughItsOwnProposal(t *testing.T) {
	f := newFixture(t)
	seat := f.member.String()
	other := types.GroupPolicyAddress(3).String()
	key := sdk.AccAddress(ed25519.GenPrivKey().PubKey().Address()).String()
	submit := &group.MsgSubmitProposal{GroupPolicyAddress: authority, Proposers: []string{seat}, Messages: []*codectypes.Any{anyOf(t, &banktypes.MsgSend{})}}

	require.ErrorIs(t, check(f, submit), types.ErrCorporationIntegrity)
	require.ErrorIs(t, check(f, &authz.MsgExec{Grantee: key, Msgs: []*codectypes.Any{anyOf(t, submit)}}), types.ErrCorporationIntegrity)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: other, Messages: []*codectypes.Any{anyOf(t, submit)}}), types.ErrCorporationIntegrity)
	require.NoError(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: seat, Messages: []*codectypes.Any{anyOf(t, submit)}}))
	require.NoError(t, f.k.CheckMessages(events.WithProposalPolicy(f.ctx, f.member), []sdk.Msg{submit}))

	both := &group.MsgSubmitProposal{GroupPolicyAddress: authority, Proposers: []string{seat, other}}
	require.ErrorIs(t, f.k.CheckMessages(events.WithProposalPolicy(f.ctx, f.member), []sdk.Msg{both}), types.ErrCorporationIntegrity)
	require.NoError(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: seat, Proposers: []string{key}}))
}

func TestCheckMessages_CouncilSeatWithdrawsOnlyThroughItsOwnProposal(t *testing.T) {
	f := newFixture(t)
	seat := f.member.String()
	other := types.GroupPolicyAddress(3).String()
	key := sdk.AccAddress(ed25519.GenPrivKey().PubKey().Address()).String()
	f.groups.propOf[7] = authority
	f.groups.propOf[8] = seat
	withdraw := &group.MsgWithdrawProposal{ProposalId: 7, Address: seat}

	require.ErrorIs(t, check(f, withdraw), types.ErrCorporationIntegrity)
	require.ErrorIs(t, check(f, &authz.MsgExec{Grantee: key, Msgs: []*codectypes.Any{anyOf(t, withdraw)}}), types.ErrCorporationIntegrity)
	require.ErrorIs(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: other, Messages: []*codectypes.Any{anyOf(t, withdraw)}}), types.ErrCorporationIntegrity)
	require.NoError(t, check(f, &group.MsgSubmitProposal{GroupPolicyAddress: seat, Messages: []*codectypes.Any{anyOf(t, withdraw)}}))
	require.NoError(t, f.k.CheckMessages(events.WithProposalPolicy(f.ctx, f.member), []sdk.Msg{withdraw}))

	// withdrawals outside the council, and of unknown proposals, are x/group's
	require.NoError(t, check(f, &group.MsgWithdrawProposal{ProposalId: 8, Address: key}))
	require.NoError(t, check(f, &group.MsgWithdrawProposal{ProposalId: 9, Address: key}))
}
