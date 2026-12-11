package lib

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	poatypes "github.com/verana-labs/verana-node/x/poa/types"
)

// PlatformCouncilStatus tells how many council seats the keyring can vote for.
type PlatformCouncilStatus struct {
	Seats      int  `json:"seats"`      // seated corporations
	Controlled int  `json:"controlled"` // seats a keyring member can act for alone, as CouncilVoters picks them
	Passes     bool `json:"passes"`     // the controlled seats pass a council proposal
}

func (s PlatformCouncilStatus) String() string {
	verdict := "not enough to pass a proposal"
	if s.Passes {
		verdict = "enough to pass a proposal"
	}
	return fmt.Sprintf("the keyring votes for %d of %d council seats, %s", s.Controlled, s.Seats, verdict)
}

// HasCouncil reports whether the keyring of the client NewClient created votes for enough council
// seats to pass a council proposal.
func HasCouncil() bool {
	platformState.Lock()
	client := platformState.client
	platformState.Unlock()
	if client == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := PlatformCouncil(ctx, *client)
	return err == nil && s.Passes
}

// PlatformCouncil counts the council seats the keyring votes for and whether they pass a proposal.
func PlatformCouncil(ctx context.Context, client cosmosclient.Client) (PlatformCouncilStatus, error) {
	var s PlatformCouncilStatus
	council, err := poatypes.NewQueryClient(client.Context()).Council(ctx, &poatypes.QueryCouncilRequest{})
	if err != nil {
		return s, fmt.Errorf("council: %w", err)
	}
	gq := group.NewQueryClient(client.Context())
	info, err := gq.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: council.Authority})
	if err != nil {
		return s, fmt.Errorf("council policy: %w", err)
	}
	policy, err := platformDecisionPolicy(info.Info)
	if err != nil {
		return s, err
	}
	members, err := gq.GroupMembers(ctx, &group.QueryGroupMembersRequest{GroupId: council.GroupId})
	if err != nil {
		return s, fmt.Errorf("council members: %w", err)
	}
	weight := map[string]math.LegacyDec{}
	total := math.LegacyZeroDec()
	for _, m := range members.Members {
		w, err := math.LegacyNewDecFromStr(m.Member.Weight)
		if err != nil {
			return s, err
		}
		weight[m.Member.Address] = w
		total = total.Add(w)
	}
	yes := math.LegacyZeroDec()
	s.Seats = len(council.Members)
	for _, seat := range council.Members {
		ok, err := platformVotesFor(ctx, client, gq, seat)
		if err != nil {
			return s, err
		}
		if ok {
			s.Controlled++
			if w, found := weight[seat]; found {
				yes = yes.Add(w)
			}
		}
	}
	res, err := policy.Allow(platformTally(yes), total.String())
	s.Passes = err == nil && res.Allow
	return s, nil
}

// platformVotesFor reports whether the first member of the seat's group held in the keyring, the
// one CouncilVoters picks, passes a proposal of the seat corporation alone.
func platformVotesFor(ctx context.Context, client cosmosclient.Client, gq group.QueryClient, seat string) (bool, error) {
	info, err := gq.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: seat})
	if err != nil {
		return false, fmt.Errorf("council seat %s: %w", seat, err)
	}
	policy, err := platformDecisionPolicy(info.Info)
	if err != nil {
		return false, err
	}
	members, err := gq.GroupMembers(ctx, &group.QueryGroupMembersRequest{GroupId: info.Info.GroupId})
	if err != nil {
		return false, err
	}
	total := math.LegacyZeroDec()
	var held *math.LegacyDec
	for _, m := range members.Members {
		w, err := math.LegacyNewDecFromStr(m.Member.Weight)
		if err != nil {
			return false, err
		}
		total = total.Add(w)
		if _, err := client.AccountRegistry.GetByAddress(m.Member.Address); err == nil && held == nil {
			held = &w
		}
	}
	if held == nil {
		return false, nil
	}
	res, err := policy.Allow(platformTally(*held), total.String())
	return err == nil && res.Allow, nil
}

func platformTally(yes math.LegacyDec) group.TallyResult {
	return group.TallyResult{YesCount: yes.String(), NoCount: "0", AbstainCount: "0", NoWithVetoCount: "0"}
}

// platformDecisionPolicy decodes the decision policy of info, unpacked or not.
func platformDecisionPolicy(info *group.GroupPolicyInfo) (group.DecisionPolicy, error) {
	if info == nil || info.DecisionPolicy == nil {
		return nil, fmt.Errorf("group policy without a decision policy")
	}
	if p, err := info.GetDecisionPolicy(); err == nil {
		return p, nil
	}
	var p group.DecisionPolicy
	switch info.DecisionPolicy.TypeUrl {
	case sdk.MsgTypeURL(&group.PercentageDecisionPolicy{}):
		p = &group.PercentageDecisionPolicy{}
	case sdk.MsgTypeURL(&group.ThresholdDecisionPolicy{}):
		p = &group.ThresholdDecisionPolicy{}
	default:
		return nil, fmt.Errorf("decision policy %s of %s", info.DecisionPolicy.TypeUrl, info.Address)
	}
	return p, proto.Unmarshal(info.DecisionPolicy.Value, p)
}
