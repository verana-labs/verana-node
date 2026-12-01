package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	circuittypes "github.com/cosmos/cosmos-sdk/contrib/x/circuit/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/query"
	"github.com/cosmos/cosmos-sdk/x/authz"
	consensustypes "github.com/cosmos/cosmos-sdk/x/consensus/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	icahosttypes "github.com/cosmos/ibc-go/v11/modules/apps/27-interchain-accounts/host/types"
	"github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/x/poa/types"
)

// CheckMessages runs at submission; x/group executes proposals without the ante.
func (k Keeper) CheckMessages(ctx context.Context, msgs []sdk.Msg) error {
	unseated := k.unseated(msgs)
	for _, msg := range msgs {
		switch m := msg.(type) {
		case *stakingtypes.MsgDelegate, *stakingtypes.MsgUndelegate, *stakingtypes.MsgBeginRedelegate, *stakingtypes.MsgCancelUnbondingDelegation:
			return errorsmod.Wrap(types.ErrMsgNotAllowed, sdk.MsgTypeURL(msg))
		case *stakingtypes.MsgCreateValidator:
			return errorsmod.Wrap(types.ErrMsgNotAllowed, "validators are seated by council proposal")
		case *group.MsgUpdateGroupAdmin:
			if err := k.checkCouncilAdmin(ctx, m.GroupId, "", m.NewAdmin); err != nil {
				return err
			}
		case *group.MsgUpdateGroupPolicyAdmin:
			if err := k.checkCouncilAdmin(ctx, 0, m.GroupPolicyAddress, m.NewAdmin); err != nil {
				return err
			}
		case *group.MsgUpdateGroupPolicyDecisionPolicy:
			if err := k.checkCouncilDecisionPolicy(ctx, m); err != nil {
				return err
			}
		case *group.MsgUpdateGroupMembers:
			if err := k.checkCouncilMembers(ctx, m, unseated); err != nil {
				return err
			}
		case *group.MsgLeaveGroup:
			if err := k.checkCouncilLeave(ctx, m); err != nil {
				return err
			}
		case *authz.MsgGrant:
			if err := k.checkCouncilGrant(ctx, m.Granter); err != nil {
				return err
			}
		case *circuittypes.MsgAuthorizeCircuitBreaker:
			if m.Permissions != nil && m.Permissions.Level != circuittypes.Permissions_LEVEL_NONE_UNSPECIFIED {
				if err := k.checkCouncilGrant(ctx, m.Granter); err != nil {
					return err
				}
			}
		case *icahosttypes.MsgUpdateParams:
			if err := types.CheckICAHostParams(m.Params); err != nil {
				return err
			}
		case *consensustypes.MsgUpdateParams:
			if err := k.checkConsensusAuthority(ctx, m); err != nil {
				return err
			}
		case *authz.MsgExec:
			inner, err := m.GetMessages()
			if err != nil {
				return err
			}
			if err := k.CheckMessages(ctx, inner); err != nil {
				return err
			}
		case *group.MsgSubmitProposal:
			inner, err := m.GetMsgs()
			if err != nil {
				return err
			}
			if err := k.CheckMessages(ctx, inner); err != nil {
				return err
			}
		}
	}
	return nil
}

// unseated lists the validators that msgs remove.
func (k Keeper) unseated(msgs []sdk.Msg) map[string]bool {
	out := map[string]bool{}
	for _, msg := range msgs {
		var addr string
		switch m := msg.(type) {
		case *types.MsgRemoveValidator:
			addr = m.ValidatorAddress
		case *types.MsgSelfRemoveValidator:
			addr = m.ValidatorAddress
		default:
			continue
		}
		if canonical, err := k.canonical(addr); err == nil {
			out[canonical] = true
		}
	}
	return out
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

func (k Keeper) checkCouncilAdmin(ctx context.Context, groupID uint64, policy, newAdmin string) error {
	council, err := k.isCouncil(ctx, groupID, policy)
	if err != nil || !council {
		return err
	}
	admin, err := k.canonical(newAdmin)
	if err != nil {
		return err
	}
	if admin != k.authority {
		return errorsmod.Wrap(types.ErrCouncilIntegrity, "council admin must stay the council policy")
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
	pct := policy.(*group.PercentageDecisionPolicy)
	if pct.Windows == nil {
		return errorsmod.Wrap(types.ErrCouncilIntegrity, "council windows are required")
	}
	current, err := k.councilPolicy(ctx)
	if err != nil {
		return err
	}
	if pct.Windows.VotingPeriod < current.GetVotingPeriod() {
		return errorsmod.Wrapf(types.ErrCouncilIntegrity, "council voting period %s below %s", pct.Windows.VotingPeriod, current.GetVotingPeriod())
	}
	if pct.Windows.MinExecutionPeriod < current.GetMinExecutionPeriod() {
		return errorsmod.Wrapf(types.ErrCouncilIntegrity, "council min execution period %s below %s", pct.Windows.MinExecutionPeriod, current.GetMinExecutionPeriod())
	}
	return nil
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
func (k Keeper) checkConsensusAuthority(ctx context.Context, m *consensustypes.MsgUpdateParams) error {
	if m.Auth == nil || m.Auth.Authority == "" {
		return nil
	}
	council, err := k.isCouncil(ctx, 0, m.Auth.Authority)
	if err != nil || council {
		return err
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
		return errorsmod.Wrapf(types.ErrCouncilIntegrity, "seat %s still runs a validator; remove it in the same tx or proposal", addr)
	}
	return nil
}

// checkPendingSeatDrop refuses a validator for a seat that an open council proposal drops without that validator.
func (k Keeper) checkPendingSeatDrop(ctx context.Context, addr string) error {
	addr, err := k.canonical(addr)
	if err != nil {
		return err
	}
	councilID, err := k.CouncilGroupID(ctx)
	if err != nil {
		return err
	}
	req := &group.QueryProposalsByGroupPolicyRequest{Address: k.authority, Pagination: &query.PageRequest{Limit: 1000}}
	for {
		res, err := k.groups.ProposalsByGroupPolicy(ctx, req)
		if err != nil {
			return err
		}
		for _, p := range res.Proposals {
			if p.Status != group.PROPOSAL_STATUS_SUBMITTED && p.Status != group.PROPOSAL_STATUS_ACCEPTED {
				continue
			}
			msgs, err := p.GetMsgs()
			if err != nil {
				return err
			}
			if k.dropsSeat(msgs, councilID, addr) {
				return errorsmod.Wrapf(types.ErrCouncilIntegrity, "council proposal %d drops seat %s", p.Id, addr)
			}
		}
		if res.Pagination == nil || len(res.Pagination.NextKey) == 0 {
			return nil
		}
		req.Pagination.Key = res.Pagination.NextKey
	}
}

func (k Keeper) dropsSeat(msgs []sdk.Msg, councilID uint64, addr string) bool {
	if k.unseated(msgs)[addr] {
		return false
	}
	for _, msg := range msgs {
		switch m := msg.(type) {
		case *group.MsgUpdateGroupMembers:
			if m.GroupId != councilID {
				continue
			}
			for _, u := range m.MemberUpdates {
				if member, err := k.canonical(u.Address); err == nil && member == addr && u.Weight == "0" {
					return true
				}
			}
		case *authz.MsgExec:
			if inner, err := m.GetMessages(); err == nil && k.dropsSeat(inner, councilID, addr) {
				return true
			}
		}
	}
	return false
}
