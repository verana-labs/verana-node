package app

import (
	"errors"
	"fmt"

	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/codec"
	circuittypes "github.com/cosmos/cosmos-sdk/contrib/x/circuit/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/query"
	"github.com/cosmos/cosmos-sdk/x/authz"
	"github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/util/events"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	poaante "github.com/verana-labs/verana-node/x/poa/ante"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
)

// CouncilAuthority is GlobalVariables.council_account: the council group's policy, fixed at genesis.
var CouncilAuthority = poatypes.CouncilAuthorityBech32(AccountAddressPrefix)

func (app *App) setAnteHandler() error {
	base := app.AnteHandler()
	if base == nil {
		return fmt.Errorf("no ante handler installed")
	}
	poa := poaante.NewDecorator(app.PoaKeeper)
	app.SetAnteHandler(func(ctx sdk.Context, tx sdk.Tx, simulate bool) (sdk.Context, error) {
		return poa.AnteHandle(ctx, tx, simulate, base)
	})
	return nil
}

func (app *App) assertGenesisCouncil(ctx sdk.Context, exported bool) error {
	policy, err := app.GroupKeeper.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: CouncilAuthority})
	if err != nil {
		return fmt.Errorf("genesis has no council group policy at %s: %w", CouncilAuthority, err)
	}
	if policy.Info.Admin != CouncilAuthority {
		return fmt.Errorf("council policy admin must be the policy itself, got %s", policy.Info.Admin)
	}
	info, err := app.GroupKeeper.GroupInfo(ctx, &group.QueryGroupInfoRequest{GroupId: policy.Info.GroupId})
	if err != nil {
		return err
	}
	if info.Info.Admin != CouncilAuthority {
		return fmt.Errorf("council group admin must be the policy, got %s", info.Info.Admin)
	}
	decision, err := policy.Info.GetDecisionPolicy()
	if err != nil {
		return err
	}
	if err := poatypes.CheckCouncilDecisionPolicy(decision); err != nil {
		return err
	}
	if !exported {
		if err := poatypes.CheckCouncilWindows(decision.(*group.PercentageDecisionPolicy).Windows); err != nil {
			return err
		}
	}
	if err := app.assertCouncilNotDelegated(ctx); err != nil {
		return err
	}
	if err := app.assertCorporationsNotDelegated(ctx); err != nil {
		return err
	}
	members, err := app.GroupKeeper.GroupMembers(ctx, &group.QueryGroupMembersRequest{GroupId: policy.Info.GroupId, Pagination: &query.PageRequest{Limit: 1000}})
	if err != nil {
		return err
	}
	floor := poatypes.MinCouncilCorporations
	if exported {
		floor = 1 // as in a running chain, where only the last seat stays
	}
	if len(members.Members) < floor {
		return fmt.Errorf("council needs at least %d member corporations, got %d", floor, len(members.Members))
	}
	for _, m := range members.Members {
		if m.Member.Weight != "1" {
			return fmt.Errorf("council member %s has weight %s, want 1", m.Member.Address, m.Member.Weight)
		}
		if _, err := app.CoKeeper.GetCorporationByPolicyAddress(ctx, m.Member.Address); err != nil {
			return fmt.Errorf("council member %s is not a corporation: %w", m.Member.Address, err)
		}
		if _, err := app.GroupKeeper.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: m.Member.Address}); err != nil {
			return fmt.Errorf("corporation %s has no group policy: %w", m.Member.Address, err)
		}
	}

	staking, err := app.StakingKeeper.GetParams(ctx)
	if err != nil {
		return err
	}
	if err := poatypes.CheckEvidenceWindow(staking.UnbondingTime, app.GetConsensusParams(ctx).Evidence); err != nil {
		return err
	}
	slashing, err := app.SlashingKeeper.GetParams(ctx)
	if err != nil {
		return err
	}
	if err := poatypes.CheckSlashFractions(slashing); err != nil {
		return err
	}

	bond, err := app.PoaKeeper.ValidatorBond(ctx)
	if err != nil {
		return err
	}
	validators, err := app.StakingKeeper.GetAllValidators(ctx)
	if err != nil {
		return err
	}
	for _, v := range validators {
		if v.Tokens.IsZero() {
			continue
		}
		if !v.Tokens.Equal(bond.Amount) {
			return fmt.Errorf("validator %s has %s tokens, want %s", v.OperatorAddress, v.Tokens, bond.Amount)
		}
		valBz, err := app.StakingKeeper.ValidatorAddressCodec().StringToBytes(v.OperatorAddress)
		if err != nil {
			return err
		}
		member, err := app.PoaKeeper.IsCouncilMember(ctx, sdk.AccAddress(valBz).String())
		if err != nil {
			return err
		}
		if !member {
			return fmt.Errorf("validator %s is not a council member", v.OperatorAddress)
		}
	}
	return poatypes.CheckICAHostParams(app.ICAHostKeeper.GetParams(ctx))
}

// assertCouncilNotDelegated refuses a genesis that hands the council account's authority to another account.
func (app *App) assertCouncilNotDelegated(ctx sdk.Context) error {
	if cp := app.GetConsensusParams(ctx); cp.Authority != nil && cp.Authority.Authority != "" && cp.Authority.Authority != CouncilAuthority {
		return fmt.Errorf("consensus authority must be empty or the council account, got %s", cp.Authority.Authority)
	}
	grants, err := app.AuthzKeeper.GranterGrants(ctx, &authz.QueryGranterGrantsRequest{Granter: CouncilAuthority})
	if err != nil {
		return err
	}
	if len(grants.Grants) > 0 {
		return fmt.Errorf("the council account grants %d authorizations", len(grants.Grants))
	}
	if err := app.CircuitBreakerKeeper.Permissions.Walk(ctx, nil, func(addr []byte, p circuittypes.Permissions) (bool, error) {
		if p.Level != circuittypes.Permissions_LEVEL_NONE_UNSPECIFIED {
			return true, fmt.Errorf("circuit breaker permission for %s: only the council account trips breakers", sdk.AccAddress(addr))
		}
		return false, nil
	}); err != nil {
		return err
	}
	return app.CircuitBreakerKeeper.DisableList.Walk(ctx, nil, func(url string) (bool, error) {
		if err := poatypes.CheckCircuitDisable([]string{url}); err != nil {
			return true, fmt.Errorf("the genesis circuit breaker disables %s: %w", url, err)
		}
		return false, nil
	})
}

// assertCorporationsNotDelegated refuses a genesis in which a corporation's policy account grants an x/authz authorization.
func (app *App) assertCorporationsNotDelegated(ctx sdk.Context) error {
	var err error
	app.AuthzKeeper.IterateGrants(ctx, func(granter, _ sdk.AccAddress, _ authz.Grant) bool {
		_, err = app.CoKeeper.GetCorporationByPolicyAddress(ctx, granter.String())
		if errors.Is(err, cotypes.ErrCorporationNotRegistered) {
			err = nil
			return false
		}
		if err == nil {
			err = fmt.Errorf("corporation %s grants an authz authorization", granter)
		}
		return true
	})
	return err
}

const (
	messageRouterType  = "github.com/cosmos/cosmos-sdk/baseapp/baseapp.MessageRouter"
	groupRouterType    = "github.com/verana-labs/verana-node/app/*app.groupRouter"
	proposalRouterType = "github.com/verana-labs/verana-node/app/*app.proposalRouter"
)

// groupRouter is the router x/authz dispatches through, and x/group through proposalRouter: the council fence runs on each message at execution.
type groupRouter struct {
	inner baseapp.MessageRouter
	fence poaante.Fence
}

func (r *groupRouter) Handler(msg sdk.Msg) baseapp.MsgServiceHandler {
	if r.inner == nil {
		return nil
	}
	return r.fenced(r.inner.Handler(msg))
}

func (r *groupRouter) HandlerByTypeURL(typeURL string) baseapp.MsgServiceHandler {
	if r.inner == nil {
		return nil
	}
	return r.fenced(r.inner.HandlerByTypeURL(typeURL))
}

// proposalRouter is the router x/group dispatches through: the fenced router,
// with each message's context marked with the group policy executing it.
type proposalRouter struct {
	*groupRouter
	cdc codec.Codec
}

func (r *proposalRouter) Handler(msg sdk.Msg) baseapp.MsgServiceHandler {
	return r.inProposal(r.groupRouter.Handler(msg))
}

func (r *proposalRouter) HandlerByTypeURL(typeURL string) baseapp.MsgServiceHandler {
	return r.inProposal(r.groupRouter.HandlerByTypeURL(typeURL))
}

// inProposal marks the message with its signer, which x/group verified to be the executing policy.
func (r *proposalRouter) inProposal(handler baseapp.MsgServiceHandler) baseapp.MsgServiceHandler {
	if handler == nil {
		return nil
	}
	return func(ctx sdk.Context, msg sdk.Msg) (*sdk.Result, error) {
		signers, _, err := r.cdc.GetMsgV1Signers(msg)
		if err != nil {
			return nil, err
		}
		var policy sdk.AccAddress
		if len(signers) > 0 {
			policy = signers[0]
		}
		return handler(events.WithProposalPolicy(ctx, policy), msg)
	}
}

func (r *groupRouter) fenced(handler baseapp.MsgServiceHandler) baseapp.MsgServiceHandler {
	if handler == nil || r.fence == nil {
		return nil
	}
	return func(ctx sdk.Context, msg sdk.Msg) (*sdk.Result, error) {
		if err := r.fence.CheckMessages(ctx, []sdk.Msg{msg}); err != nil {
			return nil, err
		}
		return handler(ctx, msg)
	}
}
