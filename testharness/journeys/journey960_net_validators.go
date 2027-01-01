package journeys

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cosmossdk.io/math"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	sdk "github.com/cosmos/cosmos-sdk/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
)

func init() {
	Register(Journey{ID: 960, Area: "net", Name: "Validators: add, remove and self-remove by council decision", Run: RunNetValidatorsJourney, Needs: []string{"council", "local"}})
}

// seatMember returns a keyring account in the group of the council seat.
func seatMember(ctx context.Context, client cosmosclient.Client, seat string) (cosmosaccount.Account, bool) {
	gq := group.NewQueryClient(client.Context())
	info, err := gq.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: seat})
	if err != nil {
		return cosmosaccount.Account{}, false
	}
	members, err := gq.GroupMembers(ctx, &group.QueryGroupMembersRequest{GroupId: info.Info.GroupId})
	if err != nil {
		return cosmosaccount.Account{}, false
	}
	for _, m := range members.Members {
		if acc, err := client.AccountRegistry.GetByAddress(m.Member.Address); err == nil {
			return acc, true
		}
	}
	return cosmosaccount.Account{}, false
}

// RunNetValidatorsJourney covers Add Validator, Remove Validator and Self Remove Validator and the Council query.
// A validator no node runs would halt a chain whose only validator has the same power, so each seated validator
// is removed in the block that seats it: by the same council proposal, or by the seat's own proposal that the
// council's proposal executes. The chain keeps producing blocks and the bond returns after unbonding_time.
func RunNetValidatorsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	council := lib.CouncilAuthority()
	poaQ := poatypes.NewQueryClient(client.Context())
	stakingQ := stakingtypes.NewQueryClient(client.Context())
	cq, err := poaQ.Council(ctx, &poatypes.QueryCouncilRequest{})
	if err != nil {
		return err
	}
	c.Check("Council query returns the council account and at least three seats", cq.Authority == council && len(cq.Members) >= poatypes.MinCouncilCorporations, cq)
	seated := map[string]bool{}
	for _, m := range cq.Members {
		seated[m] = true
	}
	without := map[string]bool{}
	for _, m := range cq.MembersWithoutValidator {
		without[m] = true
		c.Check("a seat without validator is a council seat", seated[m], m)
	}
	c.Check("every validator holds a seat", len(cq.ValidatorsWithoutSeat) == 0, cq.ValidatorsWithoutSeat)
	var running, free string
	var freeMember, runningMember cosmosaccount.Account
	for _, m := range cq.Members {
		acc, ok := seatMember(ctx, client, m)
		switch {
		case !ok:
		case without[m] && free == "":
			free, freeMember = m, acc
		case !without[m] && running == "":
			running, runningMember = m, acc
		}
	}
	if free == "" || running == "" {
		return fmt.Errorf("the keyring needs a member of a seat with a validator and of a seat without one: %v", cq)
	}
	sp, err := stakingQ.Params(ctx, &stakingtypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	bond := poatypes.ValidatorBond(sp.Params.BondDenom).Amount
	if c.Balance(client, ctx, free).LT(bond.MulRaw(2)) {
		if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, free, lib.Uvna(bond.MulRaw(2))); err != nil {
			return err
		}
	}
	valoper := func(acc string) string {
		bz, err := sdk.GetFromBech32(acc, lib.GetAddressPrefix())
		if err != nil {
			return ""
		}
		return sdk.MustBech32ifyAddressBytes(lib.GetAddressPrefix()+"valoper", bz)
	}
	bonded := 0
	vals, err := stakingQ.Validators(ctx, &stakingtypes.QueryValidatorsRequest{Status: stakingtypes.BondStatusBonded})
	if err == nil {
		bonded = len(vals.Validators)
	}
	add := func(seat string) *poatypes.MsgAddValidator {
		pk, err := codectypes.NewAnyWithValue(ed25519.GenPrivKey().PubKey())
		if err != nil {
			panic(err)
		}
		return &poatypes.MsgAddValidator{Authority: council, ValidatorAddress: seat, Description: poatypes.Description{Moniker: lib.Unique("harness")}, Pubkey: pk}
	}

	// Refusals.
	outsider, outsiderAddr, err := lib.Account(client, ctx, lib.Unique("poa_outsider"))
	if err != nil {
		return err
	}
	direct := add(free)
	direct.Authority = outsiderAddr
	_, err = lib.Send(client, ctx, outsider, direct)
	c.Check("add refused to a signer other than the council", lib.ErrIs(err, poatypes.ErrInvalidSigner), err)
	_, err = lib.Send(client, ctx, outsider, &poatypes.MsgRemoveValidator{Authority: outsiderAddr, ValidatorAddress: running})
	c.Check("remove refused to a signer other than the council", lib.ErrIs(err, poatypes.ErrInvalidSigner), err)
	_, err = lib.Send(client, ctx, outsider, &poatypes.MsgSelfRemoveValidator{ValidatorAddress: outsiderAddr})
	c.Check("self remove refused to an account that runs no validator", lib.ErrIs(err, poatypes.ErrNotAValidator), err)
	noKey := add(free)
	noKey.Pubkey = nil
	refusals := []struct {
		name string
		msg  sdk.Msg
		want []string
	}{
		{"add refused for an account without a council seat", add(outsiderAddr), []string{poatypes.ErrNotCouncilMember.Error()}},
		{"add refused for a seat whose validator holds tokens", add(running), []string{poatypes.ErrAddressHasBondedTokens.Error()}},
		{"add refused without a consensus key", noKey, []string{"pubkey is required"}},
		{"remove refused for a seat without validator", &poatypes.MsgRemoveValidator{Authority: council, ValidatorAddress: free}, []string{poatypes.ErrNotAValidator.Error()}},
	}
	if bonded == 1 {
		refusals = append(refusals, struct {
			name string
			msg  sdk.Msg
			want []string
		}{"remove refused for the last bonded validator", &poatypes.MsgRemoveValidator{Authority: council, ValidatorAddress: running}, []string{poatypes.ErrLastValidator.Error()}})
	}
	proposals := make([][]sdk.Msg, len(refusals))
	for i, r := range refusals {
		proposals[i] = []sdk.Msg{r.msg}
	}
	results, err := lib.NetCouncilBatch(client, ctx, "refused validator changes", proposals...)
	if err != nil {
		return err
	}
	for i, r := range refusals {
		c.Check(r.name, results[i].Refused(r.want...), results[i].Logs)
	}
	if bonded == 1 {
		_, logs, err := lib.NetSeatPropose(client, ctx, runningMember.Name, &poatypes.MsgSelfRemoveValidator{ValidatorAddress: running})
		c.Check("the last bonded validator cannot remove itself", err == nil && lib.ErrHas(fmt.Errorf("%s", logs), poatypes.ErrLastValidator.Error()), err, logs)
	}
	// The seat's own proposal to leave fails while it runs no validator; the council executes it again below.
	selfRemoval, logs, err := lib.NetSeatPropose(client, ctx, freeMember.Name, &poatypes.MsgSelfRemoveValidator{ValidatorAddress: free})
	c.Check("self remove refused to a seat without validator", err == nil && lib.ErrHas(fmt.Errorf("%s", logs), poatypes.ErrNotAValidator.Error()), err, logs)

	alive := func(name string, from int64) {
		if err := lib.WaitForBlockTime(client, ctx, lib.ChainNow(client, ctx).Add(6*time.Second)); err != nil {
			c.Check(name, false, err)
			return
		}
		h, err := client.LatestBlockHeight(ctx)
		c.Check(name, err == nil && h >= from+3, err, " height ", h, " after ", from)
	}
	setSize := func(height int64) int {
		v, err := client.RPC.Validators(ctx, &height, nil, nil)
		if err != nil {
			return -1
		}
		return v.Total
	}
	unbonding := func() (math.Int, int) {
		r, err := stakingQ.UnbondingDelegation(ctx, &stakingtypes.QueryUnbondingDelegationRequest{DelegatorAddr: free, ValidatorAddr: valoper(free)})
		if err != nil {
			return math.ZeroInt(), 0
		}
		sum := math.ZeroInt()
		for _, e := range r.Unbond.Entries {
			sum = sum.Add(e.Balance)
		}
		return sum, len(r.Unbond.Entries)
	}

	// Seated and removed by one council proposal.
	balance0 := c.Balance(client, ctx, free)
	h0, err := client.LatestBlockHeight(ctx)
	if err != nil {
		return err
	}
	vals0 := setSize(h0)
	res, err := lib.NetCouncil(client, ctx, "seat and remove a validator", add(free), &poatypes.MsgRemoveValidator{Authority: council, ValidatorAddress: free})
	if err != nil {
		return err
	}
	added, removed := res.Events.First(poatypes.EventTypeAddValidator), res.Events.First(poatypes.EventTypeRemoveValidator)
	c.Check("the council seats and removes a validator in one proposal", res.OK(), res.Logs)
	c.Check("add and remove events carry the validator, the bond and the message", added[poatypes.AttributeKeyValidator] == free && added[poatypes.AttributeKeyTokens] == bond.String() &&
		removed[poatypes.AttributeKeyValidator] == free && removed[poatypes.AttributeKeyTokens] == bond.String() && added["msg"] != "" && removed["msg"] != "", added, removed)
	c.Check("the seat's own account paid the bond", balance0.Sub(c.Balance(client, ctx, free)).Equal(bond), balance0, " -> ", c.Balance(client, ctx, free))
	amount, entries := unbonding()
	c.Check("the bond unbonds back to the seat", entries >= 1 && amount.GTE(bond), amount, entries)
	_, err = stakingQ.Validator(ctx, &stakingtypes.QueryValidatorRequest{ValidatorAddr: valoper(free)})
	c.Check("the removed validator record is gone", status.Code(err) == codes.NotFound, err)
	h, _ := client.LatestBlockHeight(ctx)
	alive("the chain keeps producing blocks", h)
	c.Check("the validator set never included it", setSize(h+1) == vals0, setSize(h+1), " vs ", vals0)

	// Seated by the council and removed by the seat's own proposal in the same block.
	balance1 := c.Balance(client, ctx, free)
	self := &group.MsgExec{ProposalId: selfRemoval, Executor: council}
	res, err = lib.NetCouncil(client, ctx, "seat a validator and run its own removal", add(free), self)
	if err != nil {
		return err
	}
	var execOK bool
	for _, e := range res.Events.Of("cosmos.group.v1.EventExec") {
		if e["proposal_id"] == fmt.Sprint(selfRemoval) && e["result"] == group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String() {
			execOK = true
		}
	}
	removed = res.Events.First(poatypes.EventTypeRemoveValidator)
	c.Check("the seat removes its own validator through its proposal", res.OK() && execOK && removed[poatypes.AttributeKeyValidator] == free && removed[poatypes.AttributeKeyTokens] == bond.String(), res.Logs, removed)
	c.Check("the self removal event carries its message", strings.Contains(removed["msg"], free) && !strings.Contains(removed["msg"], "authority"), removed["msg"])
	c.Check("the seat paid a second bond", balance1.Sub(c.Balance(client, ctx, free)).Equal(bond), balance1, " -> ", c.Balance(client, ctx, free))
	amount, entries = unbonding()
	c.Check("both bonds unbond back to the seat", entries >= 2 && amount.GTE(bond.MulRaw(2)), amount, entries)
	h, _ = client.LatestBlockHeight(ctx)
	alive("the chain keeps producing blocks", h)
	cq, err = poaQ.Council(ctx, &poatypes.QueryCouncilRequest{})
	still := false
	for _, m := range cq.GetMembersWithoutValidator() {
		still = still || m == free
	}
	c.Check("the seat is again without validator", err == nil && still && len(cq.ValidatorsWithoutSeat) == 0, err, cq)

	// The bonds return at the end of the unbonding period, when it is short.
	if ub := sp.Params.UnbondingTime; ub <= 3*time.Minute {
		r, err := stakingQ.UnbondingDelegation(ctx, &stakingtypes.QueryUnbondingDelegationRequest{DelegatorAddr: free, ValidatorAddr: valoper(free)})
		if err != nil {
			return err
		}
		last := r.Unbond.Entries[len(r.Unbond.Entries)-1].CompletionTime
		fmt.Printf("waiting for the end of the unbonding period at %s\n", last)
		if err := lib.WaitForBlockTime(client, ctx, last.Add(2*time.Second)); err != nil {
			return err
		}
		amount, entries = unbonding()
		c.Check("after unbonding_time both bonds are back on the seat's account", entries == 0 && c.Balance(client, ctx, free).Equal(balance0),
			amount, entries, " balance ", c.Balance(client, ctx, free), " before ", balance0)
	}
	return c.Err()
}
