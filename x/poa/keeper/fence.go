package keeper

import (
	"bytes"
	"context"
	"errors"
	"time"

	errorsmod "cosmossdk.io/errors"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	circuittypes "github.com/cosmos/cosmos-sdk/contrib/x/circuit/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/authz"
	consensustypes "github.com/cosmos/cosmos-sdk/x/consensus/types"
	slashingtypes "github.com/cosmos/cosmos-sdk/x/slashing/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	icahosttypes "github.com/cosmos/ibc-go/v11/modules/apps/27-interchain-accounts/host/types"
	"github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/util/events"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	"github.com/verana-labs/verana-node/x/poa/types"
)

// pending holds what earlier messages of the same list change; x/group runs them in order.
type pending struct {
	unseated  map[string]bool
	unbonding *time.Duration
	evidence  *cmtproto.EvidenceParams
}

// CheckMessages runs in the ante and again on each message x/group executes, through the app's group router.
// The messages of a submitted proposal are checked as executed by its policy.
func (k Keeper) CheckMessages(ctx context.Context, msgs []sdk.Msg) error {
	p := &pending{unseated: map[string]bool{}}
	for _, msg := range msgs {
		if admin, ok := groupAdmin(msg); ok {
			if err := k.checkCorporationAdminAct(ctx, admin); err != nil {
				return err
			}
		}
		switch m := msg.(type) {
		case *types.MsgRemoveValidator:
			k.markUnseated(p.unseated, m.ValidatorAddress)
		case *types.MsgSelfRemoveValidator:
			k.markUnseated(p.unseated, m.ValidatorAddress)
		case *stakingtypes.MsgDelegate, *stakingtypes.MsgUndelegate, *stakingtypes.MsgBeginRedelegate, *stakingtypes.MsgCancelUnbondingDelegation:
			return errorsmod.Wrap(types.ErrMsgNotAllowed, sdk.MsgTypeURL(msg))
		case *stakingtypes.MsgCreateValidator:
			return errorsmod.Wrap(types.ErrMsgNotAllowed, "validators are seated by council proposal")
		case *stakingtypes.MsgUpdateParams:
			if err := k.checkUnbondingTime(ctx, m.Params.UnbondingTime, p); err != nil {
				return err
			}
		case *slashingtypes.MsgUpdateParams:
			if err := types.CheckSlashFractions(m.Params); err != nil {
				return err
			}
		case *group.MsgUpdateGroupAdmin:
			if err := k.checkGroupAdmin(ctx, m); err != nil {
				return err
			}
		case *group.MsgUpdateGroupPolicyAdmin:
			if err := k.checkPolicyAdmin(ctx, m); err != nil {
				return err
			}
		case *group.MsgUpdateGroupPolicyDecisionPolicy:
			if err := k.checkCouncilDecisionPolicy(ctx, m); err != nil {
				return err
			}
		case *group.MsgUpdateGroupMembers:
			if err := k.checkCouncilMembers(ctx, m, p.unseated); err != nil {
				return err
			}
		case *group.MsgLeaveGroup:
			if err := k.checkCouncilLeave(ctx, m); err != nil {
				return err
			}
		case *group.MsgVote:
			if err := k.checkCouncilProposalAct(ctx, m.ProposalId, m.Voter); err != nil {
				return err
			}
		case *group.MsgWithdrawProposal:
			if err := k.checkCouncilProposalAct(ctx, m.ProposalId, m.Address); err != nil {
				return err
			}
		case *authz.MsgGrant:
			if err := k.checkCouncilGrant(ctx, m.Granter); err != nil {
				return err
			}
			if err := k.checkCorporationGrant(ctx, m); err != nil {
				return err
			}
		case *circuittypes.MsgAuthorizeCircuitBreaker:
			if m.Permissions != nil && m.Permissions.Level != circuittypes.Permissions_LEVEL_NONE_UNSPECIFIED {
				if err := k.checkCouncilGrant(ctx, m.Granter); err != nil {
					return err
				}
			}
		case *circuittypes.MsgTripCircuitBreaker:
			if err := types.CheckCircuitDisable(m.MsgTypeUrls); err != nil {
				return err
			}
		case *icahosttypes.MsgUpdateParams:
			if err := types.CheckICAHostParams(m.Params); err != nil {
				return err
			}
		case *consensustypes.MsgUpdateParams:
			if err := k.checkConsensusAuthority(m); err != nil {
				return err
			}
			if err := k.checkEvidence(ctx, m.Evidence, p); err != nil {
				return err
			}
		case *authz.MsgExec:
			inner, err := m.GetMessages()
			if err != nil {
				return err
			}
			for _, msg := range inner {
				if types.IsVPRMsg(sdk.MsgTypeURL(msg)) {
					return errorsmod.Wrap(types.ErrVPRMsgThroughAuthz, sdk.MsgTypeURL(msg))
				}
			}
			if err := k.CheckMessages(ctx, inner); err != nil {
				return err
			}
		case *group.MsgSubmitProposal:
			if err := k.checkCouncilProposers(ctx, m); err != nil {
				return err
			}
			inner, err := m.GetMsgs()
			if err != nil {
				return err
			}
			// x/group refuses an invalid policy address; here it matches no signer
			policy, _ := k.addressCodec.StringToBytes(m.GroupPolicyAddress)
			if err := k.CheckMessages(events.WithProposalPolicy(sdk.UnwrapSDKContext(ctx), policy), inner); err != nil {
				return err
			}
		}
	}
	return nil
}

// markUnseated records a validator removed earlier in the same messages; x/group runs them in order.
func (k Keeper) markUnseated(unseated map[string]bool, addr string) {
	if canonical, err := k.canonical(addr); err == nil {
		unseated[canonical] = true
	}
}

// canonical rewrites a bech32 address the way the keeper compares it; bech32 is case-insensitive.
func (k Keeper) canonical(addr string) (string, error) {
	bz, err := k.addressCodec.StringToBytes(addr)
	if err != nil {
		return "", err
	}
	return k.addressCodec.BytesToString(bz)
}

func (k Keeper) isCouncil(ctx context.Context, groupID uint64, policy string) (bool, error) {
	if policy != "" {
		addr, err := k.canonical(policy)
		if err != nil {
			return false, err
		}
		return addr == k.authority, nil
	}
	councilID, err := k.CouncilGroupID(ctx)
	if err != nil {
		return false, err
	}
	return groupID == councilID, nil
}

// The council's group and a corporation's own group stay administered by their policy.
func (k Keeper) checkGroupAdmin(ctx context.Context, m *group.MsgUpdateGroupAdmin) error {
	isCouncil, err := k.isCouncil(ctx, m.GroupId, "")
	if err != nil {
		return err
	}
	if isCouncil {
		return k.keepCouncilAdmin(m.NewAdmin)
	}
	// x/group requires the signer to be the current admin
	corp, err := k.corporation(ctx, m.Admin)
	if err != nil || corp == "" {
		return err
	}
	info, err := k.groups.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: corp})
	if err != nil {
		return err
	}
	if info.Info.GroupId != m.GroupId {
		return nil
	}
	return k.keepCorporationAdmin(corp, m.NewAdmin)
}

func (k Keeper) checkPolicyAdmin(ctx context.Context, m *group.MsgUpdateGroupPolicyAdmin) error {
	isCouncil, err := k.isCouncil(ctx, 0, m.GroupPolicyAddress)
	if err != nil {
		return err
	}
	if isCouncil {
		return k.keepCouncilAdmin(m.NewAdmin)
	}
	corp, err := k.corporation(ctx, m.GroupPolicyAddress)
	if err != nil || corp == "" {
		return err
	}
	return k.keepCorporationAdmin(corp, m.NewAdmin)
}

func (k Keeper) keepCouncilAdmin(newAdmin string) error {
	admin, err := k.canonical(newAdmin)
	if err != nil {
		return err
	}
	if admin != k.authority {
		return errorsmod.Wrap(types.ErrCouncilIntegrity, "council admin must stay the council policy")
	}
	return nil
}

func (k Keeper) keepCorporationAdmin(policy, newAdmin string) error {
	admin, err := k.canonical(newAdmin)
	if err != nil {
		return err
	}
	if admin != policy {
		return errorsmod.Wrapf(types.ErrCorporationIntegrity, "the admin of corporation %s must stay its policy", policy)
	}
	return nil
}

func (k Keeper) checkCouncilDecisionPolicy(ctx context.Context, m *group.MsgUpdateGroupPolicyDecisionPolicy) error {
	council, err := k.isCouncil(ctx, 0, m.GroupPolicyAddress)
	if err != nil || !council {
		return err
	}
	policy, err := m.GetDecisionPolicy()
	if err != nil {
		return err
	}
	if err := types.CheckCouncilDecisionPolicy(policy); err != nil {
		return err
	}
	return types.CheckCouncilWindows(policy.(*group.PercentageDecisionPolicy).Windows)
}

func (k Keeper) checkCouncilMembers(ctx context.Context, m *group.MsgUpdateGroupMembers, unseated map[string]bool) error {
	council, err := k.isCouncil(ctx, m.GroupId, "")
	if err != nil || !council {
		return err
	}
	members, err := k.CouncilMembers(ctx)
	if err != nil {
		return err
	}
	seats := map[string]bool{}
	for _, a := range members {
		seats[a] = true
	}
	for _, u := range m.MemberUpdates {
		addr, err := k.canonical(u.Address)
		if err != nil {
			return err
		}
		// x/group stores the address as sent
		if addr != u.Address {
			return errorsmod.Wrapf(types.ErrCouncilIntegrity, "council member %s must be written %s", u.Address, addr)
		}
		switch u.Weight {
		case "0":
			if err := k.checkSeatRelease(ctx, addr, unseated); err != nil {
				return err
			}
			delete(seats, addr)
		case "1":
			if _, err := k.corporations.GetCorporationByPolicyAddress(ctx, addr); err != nil {
				return errorsmod.Wrap(types.ErrNotACorporation, addr)
			}
			seats[addr] = true
		default:
			return errorsmod.Wrapf(types.ErrCouncilIntegrity, "seat weight must be 1, got %s", u.Weight)
		}
	}
	if len(seats) == 0 {
		return errorsmod.Wrap(types.ErrCouncilIntegrity, "council cannot be emptied")
	}
	return nil
}

// The council account's authority is not delegable.
func (k Keeper) checkCouncilGrant(ctx context.Context, granter string) error {
	council, err := k.isCouncil(ctx, 0, granter)
	if err != nil || !council {
		return err
	}
	return errorsmod.Wrap(types.ErrCouncilIntegrity, "the council account grants no authorization")
}

// A consensus-level authority would replace the council account in the SDK modules.
// The SDK compares it as a string, so only the council account's exact form keeps the council in charge.
func (k Keeper) checkConsensusAuthority(m *consensustypes.MsgUpdateParams) error {
	if m.Auth == nil || m.Auth.Authority == "" || m.Auth.Authority == k.authority {
		return nil
	}
	return errorsmod.Wrap(types.ErrCouncilIntegrity, "the consensus authority must stay the council account")
}

// A member leaves only by council decision.
func (k Keeper) checkCouncilLeave(ctx context.Context, m *group.MsgLeaveGroup) error {
	council, err := k.isCouncil(ctx, m.GroupId, "")
	if err != nil || !council {
		return err
	}
	return errorsmod.Wrap(types.ErrCouncilIntegrity, "a council member leaves only by council decision")
}

// A seat whose validator still holds tokens leaves only together with that validator.
func (k Keeper) checkSeatRelease(ctx context.Context, addr string, unseated map[string]bool) error {
	if unseated[addr] {
		return nil
	}
	active, err := k.hasActiveValidator(ctx, addr)
	if err != nil {
		return err
	}
	if active {
		return errorsmod.Wrapf(types.ErrCouncilIntegrity, "seat %s still runs a validator; remove the validator before the seat", addr)
	}
	return nil
}

// corporation returns addr in canonical form when it is a corporation's policy_address, else "".
// x/group refuses an invalid address itself.
func (k Keeper) corporation(ctx context.Context, addr string) (string, error) {
	policy, err := k.canonical(addr)
	if err != nil {
		return "", nil
	}
	_, err = k.corporations.GetCorporationByPolicyAddress(ctx, policy)
	if errors.Is(err, cotypes.ErrCorporationNotRegistered) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return policy, nil
}

// A corporation grants no authorization: its policy acts through its own proposals only.
func (k Keeper) checkCorporationGrant(ctx context.Context, m *authz.MsgGrant) error {
	corp, err := k.corporation(ctx, m.Granter)
	if err != nil || corp == "" {
		return err
	}
	return errorsmod.Wrapf(types.ErrCorporationIntegrity, "corporation %s grants no authorization", corp)
}

// A seat proposes to the council through its own proposal only.
func (k Keeper) checkCouncilProposers(ctx context.Context, m *group.MsgSubmitProposal) error {
	isCouncil, err := k.isCouncil(ctx, 0, m.GroupPolicyAddress)
	if err != nil || !isCouncil {
		return err
	}
	for _, proposer := range m.Proposers {
		if err := k.checkOwnProposal(ctx, proposer); err != nil {
			return err
		}
	}
	return nil
}

// A seat votes on or withdraws a council proposal through its own proposal only.
func (k Keeper) checkCouncilProposalAct(ctx context.Context, proposalID uint64, signer string) error {
	res, err := k.groups.Proposal(ctx, &group.QueryProposalRequest{ProposalId: proposalID})
	if err != nil {
		// x/group refuses an unknown proposal
		return nil
	}
	isCouncil, err := k.isCouncil(ctx, 0, res.Proposal.GroupPolicyAddress)
	if err != nil || !isCouncil {
		return err
	}
	return k.checkOwnProposal(ctx, signer)
}

// A corporation signs group admin messages only from its own proposals.
func (k Keeper) checkCorporationAdminAct(ctx context.Context, admin string) error {
	corp, err := k.corporation(ctx, admin)
	if err != nil || corp == "" {
		return err
	}
	return k.checkOwnProposal(ctx, corp)
}

// checkOwnProposal refuses unless ctx executes a proposal of the group policy account policy.
func (k Keeper) checkOwnProposal(ctx context.Context, policy string) error {
	want, err := k.addressCodec.StringToBytes(policy)
	if err == nil && bytes.Equal(want, events.ProposalPolicy(sdk.UnwrapSDKContext(ctx))) {
		return nil
	}
	return errorsmod.Wrapf(types.ErrCorporationIntegrity, "must be executed through a proposal of %s", policy)
}

// groupAdmin returns the admin that signs a group admin message.
func groupAdmin(msg sdk.Msg) (string, bool) {
	switch m := msg.(type) {
	case *group.MsgUpdateGroupMembers:
		return m.Admin, true
	case *group.MsgUpdateGroupAdmin:
		return m.Admin, true
	case *group.MsgUpdateGroupMetadata:
		return m.Admin, true
	case *group.MsgCreateGroupPolicy:
		return m.Admin, true
	case *group.MsgUpdateGroupPolicyAdmin:
		return m.Admin, true
	case *group.MsgUpdateGroupPolicyDecisionPolicy:
		return m.Admin, true
	case *group.MsgUpdateGroupPolicyMetadata:
		return m.Admin, true
	}
	return "", false
}

func (k Keeper) checkUnbondingTime(ctx context.Context, unbonding time.Duration, p *pending) error {
	evidence := p.evidence
	if evidence == nil {
		res, err := k.consensus.Params(ctx, &consensustypes.QueryParamsRequest{})
		if err != nil {
			return err
		}
		evidence = res.Params.Evidence
	}
	if err := types.CheckEvidenceWindow(unbonding, evidence); err != nil {
		return err
	}
	p.unbonding = &unbonding
	return nil
}

func (k Keeper) checkEvidence(ctx context.Context, evidence *cmtproto.EvidenceParams, p *pending) error {
	if evidence == nil {
		return nil
	}
	unbonding := p.unbonding
	if unbonding == nil {
		params, err := k.staking.GetParams(ctx)
		if err != nil {
			return err
		}
		unbonding = &params.UnbondingTime
	}
	if err := types.CheckEvidenceWindow(*unbonding, evidence); err != nil {
		return err
	}
	p.evidence = evidence
	return nil
}
