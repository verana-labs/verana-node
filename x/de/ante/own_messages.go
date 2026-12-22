package ante

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/verana-labs/cosmos-group"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

// GroupKeeper is the part of x/group the own-messages rule reads.
type GroupKeeper interface {
	GroupPolicyInfo(ctx context.Context, req *group.QueryGroupPolicyInfoRequest) (*group.QueryGroupPolicyInfoResponse, error)
	Proposal(ctx context.Context, req *group.QueryProposalRequest) (*group.QueryProposalResponse, error)
}

// checkOwnMessages refuses the draw unless every message acts for the corporation co
// whose policy_address pays the fee.
func (d DeductFeeDecorator) checkOwnMessages(ctx sdk.Context, granter sdk.AccAddress, co detypes.CorporationView, msgs []sdk.Msg) error {
	for _, msg := range msgs {
		ok, err := d.actsFor(ctx, granter, co, msg)
		if err != nil {
			return errorsmod.Wrapf(detypes.ErrFeeMsgNotForCorporation, "%s: %s", sdk.MsgTypeURL(msg), err)
		}
		if !ok {
			return errorsmod.Wrapf(detypes.ErrFeeMsgNotForCorporation, "%s does not act for corporation %d", sdk.MsgTypeURL(msg), co.Id)
		}
	}
	return nil
}

// actsFor reports whether msg is a message of corporation co: one of its own, or of its group.
// The messages a proposal carries are not examined.
func (d DeductFeeDecorator) actsFor(ctx sdk.Context, granter sdk.AccAddress, co detypes.CorporationView, msg sdk.Msg) (bool, error) {
	switch m := msg.(type) {
	case *gftypes.MsgAcceptCorporationGovernanceFramework:
		return m.CorporationId == co.Id, nil
	case *group.MsgSubmitProposal:
		return isAddress(m.GroupPolicyAddress, granter), nil
	case *group.MsgVote:
		return d.proposalOf(ctx, m.ProposalId, granter)
	case *group.MsgExec:
		return d.proposalOf(ctx, m.ProposalId, granter)
	case *group.MsgWithdrawProposal:
		return d.proposalOf(ctx, m.ProposalId, granter)
	case *group.MsgLeaveGroup:
		res, err := d.groups.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: granter.String()})
		if err != nil {
			return false, err
		}
		return res.Info.GroupId == m.GroupId, nil
	case interface{ GetCorporation() string }:
		return isAddress(m.GetCorporation(), granter), nil
	}
	return false, nil
}

func (d DeductFeeDecorator) proposalOf(ctx sdk.Context, id uint64, granter sdk.AccAddress) (bool, error) {
	res, err := d.groups.Proposal(ctx, &group.QueryProposalRequest{ProposalId: id})
	if err != nil {
		return false, err
	}
	return isAddress(res.Proposal.GroupPolicyAddress, granter), nil
}

// isAddress compares as bytes: bech32 has one lower and one upper form.
func isAddress(s string, addr sdk.AccAddress) bool {
	a, err := sdk.AccAddressFromBech32(s)
	return err == nil && a.Equals(addr)
}
