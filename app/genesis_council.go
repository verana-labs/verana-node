package app

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	slashingtypes "github.com/cosmos/cosmos-sdk/x/slashing/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	"github.com/cosmos/gogoproto/proto"
	icagenesistypes "github.com/cosmos/ibc-go/v11/modules/apps/27-interchain-accounts/genesis/types"
	icatypes "github.com/cosmos/ibc-go/v11/modules/apps/27-interchain-accounts/types"
	"github.com/verana-labs/cosmos-group"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// GenesisCouncil is the council of corporations seated at genesis (GCO).
type GenesisCouncil struct {
	Corporations       []GenesisCorporation
	Percentage         string
	VotingPeriod       time.Duration
	MinExecutionPeriod time.Duration
	Metadata           string
	MaxValidators      uint32
	UnbondingTime      time.Duration
	// NetworkFramework, when set, replaces the documents of version 1 of the network governance framework.
	NetworkFramework *GenesisDocument
}

// GenesisDocument is a governance framework document.
type GenesisDocument struct {
	Language  string
	URL       string
	DigestSRI string
}

// GenesisCorporation gets its own group and policy; the policy account is its policy_address.
// A zero VotingPeriod takes the council's. DocURL and DocDigestSRI are the document of its framework version 1.
type GenesisCorporation struct {
	Vid                string
	Language           string
	DocURL             string
	DocDigestSRI       string
	Members            []string
	Threshold          string
	VotingPeriod       time.Duration
	MinExecutionPeriod time.Duration
	Funds              sdk.Coins
	Validator          *GenesisValidator
}

// GenesisValidator is operated by the corporation's policy address and bonded from the genesis supply.
type GenesisValidator struct {
	Moniker string
	PubKey  cryptotypes.PubKey
}

// ICA packets bypass the ante, so the host allow-list must not reach staking.
var icaHostAllowMessages = []string{"/cosmos.bank.v1beta1.MsgSend"}

func readState(cdc codec.JSONCodec, appState map[string]json.RawMessage, module string, out proto.Message) error {
	if len(appState[module]) == 0 {
		return nil
	}
	return cdc.UnmarshalJSON(appState[module], out)
}

// SetGenesisCouncil writes the council group, the corporations with their groups, policies and
// Corporation entries, and their genesis validators into appState.
func SetGenesisCouncil(cdc codec.Codec, appState map[string]json.RawMessage, c GenesisCouncil, now time.Time) error {
	n := len(c.Corporations)
	if n < poatypes.MinCouncilCorporations {
		return fmt.Errorf("the council needs at least %d corporations, got %d", poatypes.MinCouncilCorporations, n)
	}

	gg := group.NewGenesisState()
	if err := readState(cdc, appState, group.ModuleName, gg); err != nil {
		return err
	}
	if len(gg.Groups) > 0 || len(gg.GroupPolicies) > 0 {
		return fmt.Errorf("genesis already contains groups; the council must be seated on a fresh genesis")
	}

	policies := make([]string, n)
	for i := range c.Corporations {
		policies[i] = poatypes.GroupPolicyAddress(uint64(i + 2)).String()
	}
	council := &group.PercentageDecisionPolicy{
		Percentage: c.Percentage,
		Windows:    &group.DecisionPolicyWindows{VotingPeriod: c.VotingPeriod, MinExecutionPeriod: c.MinExecutionPeriod},
	}
	if err := poatypes.CheckCouncilDecisionPolicy(council); err != nil {
		return err
	}
	if err := poatypes.CheckCouncilWindows(council.Windows); err != nil {
		return err
	}
	if err := addGroup(gg, 1, CouncilAuthority, c.Metadata, policies, council, now); err != nil {
		return err
	}
	for i, co := range c.Corporations {
		threshold := co.Threshold
		if threshold == "" {
			threshold = "1"
		}
		voting := co.VotingPeriod
		if voting == 0 {
			voting = c.VotingPeriod
		}
		policy := &group.ThresholdDecisionPolicy{
			Threshold: threshold,
			Windows:   &group.DecisionPolicyWindows{VotingPeriod: voting, MinExecutionPeriod: co.MinExecutionPeriod},
		}
		if err := checkCorporationWindows(policy); err != nil {
			return fmt.Errorf("corporation %s: %w", co.Vid, err)
		}
		if err := addGroup(gg, uint64(i+2), policies[i], co.Vid, co.Members, policy, now); err != nil {
			return fmt.Errorf("corporation %s: %w", co.Vid, err)
		}
	}
	gg.GroupSeq = uint64(n + 1)
	gg.GroupPolicySeq = uint64(n + 1)
	if err := gg.Validate(); err != nil {
		return err
	}

	if err := addPolicyAccounts(cdc, appState, n+1); err != nil {
		return err
	}

	coGen := cotypes.DefaultGenesis()
	if err := readState(cdc, appState, cotypes.ModuleName, coGen); err != nil {
		return err
	}
	vsGen := vstypes.DefaultGenesis()
	if err := readState(cdc, appState, vstypes.ModuleName, vsGen); err != nil {
		return err
	}
	gfGen := gftypes.DefaultGenesis()
	if err := readState(cdc, appState, gftypes.ModuleName, gfGen); err != nil {
		return err
	}
	if doc := c.NetworkFramework; doc != nil {
		ngf := gfGen.NetworkGovernance.NetworkGovernanceFrameworkVersions
		if len(ngf) == 0 {
			return fmt.Errorf("the genesis lists no network governance framework version")
		}
		kept, replaced := gfGen.Documents[:0], false
		for _, d := range gfGen.Documents {
			if d.GfvId == ngf[0] {
				if replaced {
					continue
				}
				d.Language, d.Url, d.DigestSri, replaced = doc.Language, doc.URL, doc.DigestSRI, true
			}
			kept = append(kept, d)
		}
		gfGen.Documents = kept
		if !replaced {
			gfGen.GfdCounter++
			gfGen.Documents = append(gfGen.Documents, gftypes.GovernanceFrameworkDocument{
				Id: gfGen.GfdCounter, GfvId: ngf[0], Language: doc.Language, Url: doc.URL, DigestSri: doc.DigestSRI,
			})
		}
	}
	created := now.Truncate(time.Second)
	id := coGen.CorporationCounter
	for i, co := range c.Corporations {
		id++
		vsID := vsGen.NextVerifiableServiceId
		vsGen.NextVerifiableServiceId++
		vsGen.VerifiableServices = append(vsGen.VerifiableServices, vstypes.VerifiableService{
			Id: vsID, CorporationId: id, Vid: co.Vid, Created: created,
		})
		coGen.Corporations = append(coGen.Corporations, cotypes.Corporation{
			Id: id, PolicyAddress: policies[i], VsId: vsID, Language: co.Language,
			Created: created, ActiveVersion: 1, AcceptedNgfVersion: 1,
		})
		gfGen.GfvCounter++
		gfGen.GfdCounter++
		gfGen.Versions = append(gfGen.Versions, gftypes.GovernanceFrameworkVersion{
			Id: gfGen.GfvCounter, CorporationId: id, Version: 1,
		})
		gfGen.Documents = append(gfGen.Documents, gftypes.GovernanceFrameworkDocument{
			Id: gfGen.GfdCounter, GfvId: gfGen.GfvCounter, Language: co.Language, Url: co.DocURL, DigestSri: co.DocDigestSRI,
		})
	}
	coGen.CorporationCounter = id
	if err := coGen.Validate(); err != nil {
		return err
	}
	if err := vsGen.Validate(); err != nil {
		return err
	}
	if err := gfGen.Validate(); err != nil {
		return err
	}

	staking := stakingtypes.DefaultGenesisState()
	if err := readState(cdc, appState, stakingtypes.ModuleName, staking); err != nil {
		return err
	}
	if c.MaxValidators > 0 {
		staking.Params.MaxValidators = c.MaxValidators
	}
	if c.UnbondingTime > 0 {
		staking.Params.UnbondingTime = c.UnbondingTime
	}
	bond := poatypes.ValidatorBond(staking.Params.BondDenom)
	bonded := sdk.NewCoins()
	keys := map[string]string{}
	for i, co := range c.Corporations {
		if co.Validator == nil {
			continue
		}
		v, d, err := genesisValidator(policies[i], co.Validator, bond, now)
		if err != nil {
			return fmt.Errorf("corporation %s: %w", co.Vid, err)
		}
		if other, ok := keys[string(co.Validator.PubKey.Bytes())]; ok {
			return fmt.Errorf("corporations %s and %s share a consensus key", other, co.Vid)
		}
		keys[string(co.Validator.PubKey.Bytes())] = co.Vid
		staking.Validators = append(staking.Validators, v)
		staking.Delegations = append(staking.Delegations, d)
		bonded = bonded.Add(bond)
	}
	if len(staking.Validators) == 0 {
		return fmt.Errorf("the genesis needs at least one validator")
	}
	if uint32(len(staking.Validators)) > staking.Params.MaxValidators {
		return fmt.Errorf("%d validators exceed max_validators %d", len(staking.Validators), staking.Params.MaxValidators)
	}

	bank := banktypes.DefaultGenesisState()
	if err := readState(cdc, appState, banktypes.ModuleName, bank); err != nil {
		return err
	}
	credit(bank, authtypes.NewModuleAddress(stakingtypes.NotBondedPoolName).String(), bonded)
	for i, co := range c.Corporations {
		credit(bank, policies[i], co.Funds)
	}

	slashing := slashingtypes.DefaultGenesisState()
	if err := readState(cdc, appState, slashingtypes.ModuleName, slashing); err != nil {
		return err
	}
	slashing.Params.SlashFractionDowntime = math.LegacyZeroDec()
	slashing.Params.SlashFractionDoubleSign = math.LegacyZeroDec()

	ica := icagenesistypes.DefaultGenesis()
	if err := readState(cdc, appState, icatypes.ModuleName, ica); err != nil {
		return err
	}
	ica.HostGenesisState.Params.AllowMessages = icaHostAllowMessages

	for module, state := range map[string]proto.Message{
		group.ModuleName: gg, cotypes.ModuleName: coGen, vstypes.ModuleName: vsGen, gftypes.ModuleName: gfGen, stakingtypes.ModuleName: staking,
		banktypes.ModuleName: bank, slashingtypes.ModuleName: slashing, icatypes.ModuleName: ica,
	} {
		bz, err := cdc.MarshalJSON(state)
		if err != nil {
			return err
		}
		appState[module] = bz
	}
	return nil
}

// CheckGenesisEvidence checks the consensus evidence params against the staking unbonding_time of appState.
func CheckGenesisEvidence(cdc codec.JSONCodec, appState map[string]json.RawMessage, evidence *cmtproto.EvidenceParams) error {
	staking := stakingtypes.DefaultGenesisState()
	if err := readState(cdc, appState, stakingtypes.ModuleName, staking); err != nil {
		return err
	}
	return poatypes.CheckEvidenceWindow(staking.Params.UnbondingTime, evidence)
}

// credit adds coins to a genesis balance and, when the supply is set, to the supply.
func credit(bank *banktypes.GenesisState, addr string, coins sdk.Coins) {
	if coins.IsZero() {
		return
	}
	found := false
	for i := range bank.Balances {
		if bank.Balances[i].Address == addr {
			bank.Balances[i].Coins = bank.Balances[i].Coins.Add(coins...)
			found = true
		}
	}
	if !found {
		bank.Balances = append(bank.Balances, banktypes.Balance{Address: addr, Coins: coins})
	}
	if !bank.Supply.Empty() {
		bank.Supply = bank.Supply.Add(coins...)
	}
}

// checkCorporationWindows refuses windows that x/group refuses in messages but imports from a genesis, such as a
// negative voting period: with them a corporation can pass no proposal, not even one that corrects them.
func checkCorporationWindows(policy group.DecisionPolicy) error {
	voting, minExec := policy.GetVotingPeriod(), policy.GetMinExecutionPeriod()
	if voting <= 0 {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidRequest, "voting period %s is not positive", voting)
	}
	if minExec > voting+poatypes.GroupMaxExecutionPeriod {
		return errorsmod.Wrapf(sdkerrors.ErrInvalidRequest, "min execution period %s leaves no time to execute", minExec)
	}
	return nil
}

func addGroup(gg *group.GenesisState, id uint64, policy, metadata string, members []string, decision group.DecisionPolicy, now time.Time) error {
	if len(members) == 0 {
		return fmt.Errorf("group %d has no members", id)
	}
	seen := map[string]bool{}
	for _, m := range members {
		if _, err := sdk.AccAddressFromBech32(m); err != nil {
			return fmt.Errorf("member %q: %w", m, err)
		}
		if seen[m] {
			return fmt.Errorf("duplicate member %s", m)
		}
		seen[m] = true
		gg.GroupMembers = append(gg.GroupMembers, &group.GroupMember{GroupId: id, Member: &group.Member{Address: m, Weight: "1", AddedAt: now}})
	}
	gg.Groups = append(gg.Groups, &group.GroupInfo{
		Id: id, Admin: policy, Metadata: metadata, Version: 1, TotalWeight: strconv.Itoa(len(members)), CreatedAt: now,
	})
	info := &group.GroupPolicyInfo{Address: policy, GroupId: id, Admin: policy, Metadata: metadata, Version: 1, CreatedAt: now}
	if err := info.SetDecisionPolicy(decision); err != nil {
		return err
	}
	gg.GroupPolicies = append(gg.GroupPolicies, info)
	return nil
}

// addPolicyAccounts mirrors x/group, which gives every policy account its module credential.
func addPolicyAccounts(cdc codec.Codec, appState map[string]json.RawMessage, count int) error {
	auth := authtypes.GetGenesisStateFromAppState(cdc, appState)
	accs, err := authtypes.UnpackAccounts(auth.Accounts)
	if err != nil {
		return err
	}
	for seq := 1; seq <= count; seq++ {
		acc, err := authtypes.NewBaseAccountWithPubKey(poatypes.GroupPolicyCredential(uint64(seq)))
		if err != nil {
			return err
		}
		if accs.Contains(acc.GetAddress()) {
			return fmt.Errorf("genesis already has an account at policy address %s", acc.GetAddress())
		}
		accs = append(accs, acc)
	}
	packed, err := authtypes.PackAccounts(authtypes.SanitizeGenesisAccounts(accs))
	if err != nil {
		return err
	}
	auth.Accounts = packed
	bz, err := cdc.MarshalJSON(&auth)
	if err != nil {
		return err
	}
	appState[authtypes.ModuleName] = bz
	return nil
}

func genesisValidator(operator string, gv *GenesisValidator, bond sdk.Coin, now time.Time) (stakingtypes.Validator, stakingtypes.Delegation, error) {
	if gv.PubKey == nil {
		return stakingtypes.Validator{}, stakingtypes.Delegation{}, fmt.Errorf("validator pubkey is required")
	}
	pk, err := codectypes.NewAnyWithValue(gv.PubKey)
	if err != nil {
		return stakingtypes.Validator{}, stakingtypes.Delegation{}, err
	}
	acc, err := sdk.AccAddressFromBech32(operator)
	if err != nil {
		return stakingtypes.Validator{}, stakingtypes.Delegation{}, err
	}
	valoper := sdk.ValAddress(acc).String()
	shares := math.LegacyNewDecFromInt(bond.Amount)
	// unbonded so InitGenesis bonds it and the slashing hook records its signing info
	v := stakingtypes.Validator{
		OperatorAddress:   valoper,
		ConsensusPubkey:   pk,
		Status:            stakingtypes.Unbonded,
		Tokens:            bond.Amount,
		DelegatorShares:   shares,
		Description:       stakingtypes.NewDescription(gv.Moniker, "", "", "", ""),
		UnbondingTime:     time.Unix(0, 0).UTC(),
		Commission:        stakingtypes.NewCommission(math.LegacyZeroDec(), math.LegacyZeroDec(), math.LegacyZeroDec()),
		MinSelfDelegation: math.OneInt(),
	}
	v.Commission.UpdateTime = now
	return v, stakingtypes.NewDelegation(operator, valoper, shares), nil
}
