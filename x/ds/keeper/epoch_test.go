package keeper_test

import (
	"context"
	"errors"
	"testing"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ds/types"
)

func vote(cons sdk.ConsAddress, flag cmtproto.BlockIDFlag) abci.VoteInfo {
	return abci.VoteInfo{Validator: abci.Validator{Address: cons, Power: 1}, BlockIdFlag: flag}
}

func TestCountBlock(t *testing.T) {
	f := initFixture(t)
	signer, signerCons := f.addValidator(t, "signer", 10)
	absent, absentCons := f.addValidator(t, "absent", 10)
	nilVoter, nilCons := f.addValidator(t, "nil", 10)
	unknown, unknownCons := f.addValidator(t, "unknown", 10)
	jailed, _ := f.addValidator(t, "jailed", 10)
	f.staking.validators[4].Jailed, f.staking.validators[4].Status = true, stakingtypes.Unbonding
	unbonded, _ := f.addValidator(t, "unbonded", 10)
	f.staking.validators[5].Status = stakingtypes.Unbonded
	seated, seatedCons := f.addValidator(t, "seated", 10)
	removed, removedCons := f.addValidator(t, "removed", 0)

	height := int64(1)
	lastCommit := func(extra ...abci.VoteInfo) sdk.Context {
		height++
		return f.ctx.WithBlockHeight(height).WithVoteInfos(append([]abci.VoteInfo{
			vote(signerCons, cmtproto.BlockIDFlagCommit),
			vote(absentCons, cmtproto.BlockIDFlagAbsent),
			vote(nilCons, cmtproto.BlockIDFlagNil),
			vote(unknownCons, cmtproto.BlockIDFlagUnknown),
			vote(removedCons, cmtproto.BlockIDFlagCommit),
		}, extra...))
	}
	// the first block of a chain has no last commit
	require.NoError(t, f.keeper.CountBlock(f.ctx.WithBlockHeight(height)))
	// seated is bonded but reaches the last commit only in the fourth block
	require.NoError(t, f.keeper.CountBlock(lastCommit()))
	require.NoError(t, f.keeper.CountBlock(lastCommit()))
	require.NoError(t, f.keeper.CountBlock(lastCommit()))
	require.NoError(t, f.keeper.CountBlock(lastCommit(vote(seatedCons, cmtproto.BlockIDFlagCommit))))

	for _, tc := range []struct {
		val                   sdk.ValAddress
		signed, member, delay uint64
	}{
		{signer, 4, 4, 0},
		{absent, 0, 4, 0},
		{nilVoter, 4, 4, 0},
		{unknown, 0, 4, 0},
		{jailed, 0, 4, 0},
		{unbonded, 0, 4, 0},
		{seated, 1, 4, 3},
	} {
		got, err := f.keeper.ValidatorBlocks.Get(f.ctx, tc.val)
		require.NoError(t, err)
		require.Equal(t, types.ValidatorBlocks{SignedBlocks: tc.signed, MemberBlocks: tc.member, SeatDelayBlocks: tc.delay}, got)
	}
	has, err := f.keeper.ValidatorBlocks.Has(f.ctx, removed)
	require.NoError(t, err)
	require.False(t, has)
	n, err := f.keeper.EpochBlocks.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, uint64(4), n)
	unmeasured, err := f.keeper.UnmeasuredBlock.Get(f.ctx)
	require.NoError(t, err)
	require.True(t, unmeasured)
}

// A jailed validator stays a member: the blocks it is out of the active set
// and the blocks before it is back in the last commit count as unsigned.
func TestCountBlock_JailedAndUnjailed(t *testing.T) {
	f := initFixture(t)
	val, cons := f.addValidator(t, "val", 10)
	other, otherCons := f.addValidator(t, "other", 10)
	count := func(height int64, votes ...abci.VoteInfo) {
		votes = append(votes, vote(otherCons, cmtproto.BlockIDFlagCommit))
		require.NoError(t, f.keeper.CountBlock(f.ctx.WithBlockHeight(height).WithVoteInfos(votes)))
	}

	count(2, vote(cons, cmtproto.BlockIDFlagCommit))
	// jailed, then out of the active set
	f.staking.validators[0].Jailed, f.staking.validators[0].Status = true, stakingtypes.Unbonding
	count(3)
	count(4)
	// unjailed: bonded again, in the last commit three blocks later
	f.staking.validators[0].Jailed, f.staking.validators[0].Status = false, stakingtypes.Bonded
	count(5)
	count(6)
	count(7)
	count(8, vote(cons, cmtproto.BlockIDFlagAbsent))

	got, err := f.keeper.ValidatorBlocks.Get(f.ctx, val)
	require.NoError(t, err)
	require.Equal(t, types.ValidatorBlocks{SignedBlocks: 1, MemberBlocks: 7}, got)
	got, err = f.keeper.ValidatorBlocks.Get(f.ctx, other)
	require.NoError(t, err)
	require.Equal(t, types.ValidatorBlocks{SignedBlocks: 7, MemberBlocks: 7}, got)
}

// Only the first blocks of a seat are left out of the uptime; a seat that ends
// is forgotten, and a new seat of the same operator has its own delay.
func TestCountBlock_SeatDelay(t *testing.T) {
	f := initFixture(t)
	_, signerCons := f.addValidator(t, "signer", 10)
	seated, _ := f.addValidator(t, "seated", 10)
	count := func(height int64) {
		require.NoError(t, f.keeper.CountBlock(f.ctx.WithBlockHeight(height).WithVoteInfos([]abci.VoteInfo{vote(signerCons, cmtproto.BlockIDFlagCommit)})))
	}
	seatHeight := func() (uint64, bool) {
		h, err := f.keeper.SeatHeight.Get(f.ctx, seated)
		if errors.Is(err, collections.ErrNotFound) {
			return 0, false
		}
		require.NoError(t, err)
		return h, true
	}

	// seated at 10 and still out of the last commit at 13
	for h := int64(10); h <= 13; h++ {
		count(h)
	}
	h, ok := seatHeight()
	require.True(t, ok)
	require.Equal(t, uint64(10), h)
	// removed at 14, seated again at 15
	f.staking.validators[1].Tokens = math.ZeroInt()
	count(14)
	_, ok = seatHeight()
	require.False(t, ok)
	f.staking.validators[1].Tokens = math.NewInt(10)
	count(15)
	count(16)
	h, ok = seatHeight()
	require.True(t, ok)
	require.Equal(t, uint64(15), h)

	got, err := f.keeper.ValidatorBlocks.Get(f.ctx, seated)
	require.NoError(t, err)
	require.Equal(t, types.ValidatorBlocks{MemberBlocks: 6, SeatDelayBlocks: 5}, got)
}

// budgets in minor units; the mock rate converts 1 minor unit to 2 uvna.
func setBudgets(t *testing.T, f *fixture, edit func(p *types.Params)) types.Params {
	t.Helper()
	p := types.DefaultParams()
	p.ValidatorNodeBudget = math.LegacyNewDec(1000)
	p.CouncilBudget = math.LegacyNewDec(300)
	p.FoundationBudget = math.LegacyNewDec(200)
	p.FoundationAccount = foundationAddr.String()
	if edit != nil {
		edit(&p)
	}
	require.NoError(t, f.keeper.Params.Set(f.ctx, p))
	return p
}

func setBlocks(t *testing.T, f *fixture, epochBlocks uint64, counters map[string]types.ValidatorBlocks) {
	t.Helper()
	for val, b := range counters {
		addr, err := sdk.ValAddressFromBech32(val)
		require.NoError(t, err)
		require.NoError(t, f.keeper.ValidatorBlocks.Set(f.ctx, addr, b))
	}
	require.NoError(t, f.keeper.EpochBlocks.Set(f.ctx, epochBlocks))
}

func closeEpochAttrs(t *testing.T, ctx sdk.Context) []abci.EventAttribute {
	t.Helper()
	evs := eventsOf(ctx, types.EventTypeCloseEpoch)
	require.Len(t, evs, 1)
	return evs[0]
}

func eventsOf(ctx sdk.Context, eventType string) [][]abci.EventAttribute {
	var out [][]abci.EventAttribute
	for _, ev := range ctx.EventManager().ABCIEvents() {
		if ev.Type == eventType {
			out = append(out, ev.Attributes)
		}
	}
	return out
}

// payValidatorAttrs returns the pay_validator attributes by validator.
func payValidatorAttrs(t *testing.T, ctx sdk.Context) map[string]map[string]string {
	t.Helper()
	out := map[string]map[string]string{}
	for _, attrs := range eventsOf(ctx, types.EventTypePayValidator) {
		m := map[string]string{}
		for _, a := range attrs {
			m[a.Key] = a.Value
		}
		require.NotContains(t, out, m[types.AttributeKeyValidator])
		out[m[types.AttributeKeyValidator]] = m
	}
	return out
}

func attrValues(attrs []abci.EventAttribute, key string) []string {
	var out []string
	for _, a := range attrs {
		if a.Key == key {
			out = append(out, a.Value)
		}
	}
	return out
}

func requireAmount(t *testing.T, want int64, got math.Int) {
	t.Helper()
	require.Equal(t, math.NewInt(want).String(), got.String())
}

func requireCountersReset(t *testing.T, f *fixture) {
	t.Helper()
	empty, err := f.keeper.ValidatorBlocks.Iterate(f.ctx, nil)
	require.NoError(t, err)
	defer empty.Close()
	require.False(t, empty.Valid())
	has, err := f.keeper.EpochBlocks.Has(f.ctx)
	require.NoError(t, err)
	require.False(t, has)
	has, err = f.keeper.UnmeasuredBlock.Has(f.ctx)
	require.NoError(t, err)
	require.False(t, has)
}

func TestPayoutEpoch(t *testing.T) {
	f := initFixture(t)
	p := setBudgets(t, f, nil)
	full, _ := f.addValidator(t, "full", 10)
	partial, _ := f.addValidator(t, "partial", 10)
	low, _ := f.addValidator(t, "low", 10)
	joined, _ := f.addValidator(t, "joined", 10)
	setBlocks(t, f, 100, map[string]types.ValidatorBlocks{
		full.String():    {SignedBlocks: 100, MemberBlocks: 100},
		partial.String(): {SignedBlocks: 95, MemberBlocks: 100},
		low.String():     {SignedBlocks: 89, MemberBlocks: 100},
		joined.String():  {SignedBlocks: 50, MemberBlocks: 50},
	})
	f.fundPool(10_000)

	require.NoError(t, f.keeper.PayoutEpoch(f.ctx, 7))

	foundation := sdk.MustAccAddressFromBech32(p.FoundationAccount)
	requireAmount(t, 2000, f.balance(sdk.AccAddress(full)))
	requireAmount(t, 1111, f.balance(sdk.AccAddress(partial)))
	requireAmount(t, 0, f.balance(sdk.AccAddress(low)))
	requireAmount(t, 1000, f.balance(sdk.AccAddress(joined)))
	requireAmount(t, 600, f.balance(f.keeper.GetAuthority()))
	requireAmount(t, 400, f.balance(foundation))
	requireAmount(t, 4889, f.bank.burned)
	requireAmount(t, 0, f.balance(poolAddr))
	requireCountersReset(t, f)

	attrs := closeEpochAttrs(t, f.ctx)
	require.Equal(t, []string{types.ModuleName}, attrValues(attrs, sdk.AttributeKeyModule))
	require.Equal(t, []string{"7"}, attrValues(attrs, types.AttributeKeyEpoch))
	require.Equal(t, []string{"100"}, attrValues(attrs, types.AttributeKeyEpochBlocks))
	require.Equal(t, []string{"false"}, attrValues(attrs, types.AttributeKeySkipped))
	require.Empty(t, attrValues(attrs, types.AttributeKeyValidator))
	require.Equal(t, []string{"600"}, attrValues(attrs, types.AttributeKeyCouncilPayout))
	require.Equal(t, []string{"400"}, attrValues(attrs, types.AttributeKeyFoundationPayout))
	require.Equal(t, []string{"4889"}, attrValues(attrs, types.AttributeKeyBurned))

	pays := payValidatorAttrs(t, f.ctx)
	require.Len(t, pays, 4)
	for _, tc := range []struct {
		val                    sdk.ValAddress
		signed, member, payout string
	}{
		{full, "100", "100", "2000"},
		{partial, "95", "100", "1111"},
		{low, "89", "100", "0"},
		{joined, "50", "50", "1000"},
	} {
		require.Equal(t, map[string]string{
			sdk.AttributeKeyModule:            types.ModuleName,
			types.AttributeKeyEpoch:           "7",
			types.AttributeKeyValidator:       sdk.AccAddress(tc.val).String(),
			types.AttributeKeySignedBlocks:    tc.signed,
			types.AttributeKeyMemberBlocks:    tc.member,
			types.AttributeKeySeatDelayBlocks: "0",
			types.AttributeKeyValidatorPayout: tc.payout,
		}, pays[sdk.AccAddress(tc.val).String()])
	}
}

// The budget is pro-rated to the member blocks of a seat, and the uptime is
// measured over those the last commit could carry.
func TestPayoutEpoch_SeatDelay(t *testing.T) {
	f := initFixture(t)
	setBudgets(t, f, nil)
	seated, _ := f.addValidator(t, "seated", 10)
	unjailed, _ := f.addValidator(t, "unjailed", 10)
	late, _ := f.addValidator(t, "late", 10)
	setBlocks(t, f, 100, map[string]types.ValidatorBlocks{
		seated.String():   {SignedBlocks: 47, MemberBlocks: 50, SeatDelayBlocks: 3},
		unjailed.String(): {SignedBlocks: 95, MemberBlocks: 100},
		late.String():     {MemberBlocks: 2, SeatDelayBlocks: 2},
	})
	f.fundPool(10_000)

	require.NoError(t, f.keeper.PayoutEpoch(f.ctx, 1))
	requireAmount(t, 1000, f.balance(sdk.AccAddress(seated)))
	requireAmount(t, 1111, f.balance(sdk.AccAddress(unjailed)))
	requireAmount(t, 0, f.balance(sdk.AccAddress(late)))
	pays := payValidatorAttrs(t, f.ctx)
	require.Equal(t, "3", pays[sdk.AccAddress(seated).String()][types.AttributeKeySeatDelayBlocks])
	require.Equal(t, "50", pays[sdk.AccAddress(seated).String()][types.AttributeKeyMemberBlocks])
	require.Equal(t, "0", pays[sdk.AccAddress(late).String()][types.AttributeKeyValidatorPayout])
}

func TestPayoutEpoch_UptimeFactor(t *testing.T) {
	dec := math.LegacyMustNewDecFromStr
	tests := []struct {
		name              string
		signed, member    uint64
		minUptime, target string
		want              int64
	}{
		{"at target", 99, 100, "0.90", "0.99", 2000},
		{"between", 95, 100, "0.90", "0.99", 1111},
		{"at min", 90, 100, "0.90", "0.99", 0},
		{"below min", 89, 100, "0.90", "0.99", 0},
		{"half epoch, between", 48, 50, "0.90", "0.99", 666},
		{"equal thresholds, at", 95, 100, "0.95", "0.95", 2000},
		{"equal thresholds, below", 94, 100, "0.95", "0.95", 0},
		{"zero thresholds", 0, 100, "0", "0", 2000},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			setBudgets(t, f, func(p *types.Params) {
				p.ValidatorMinUptime, p.ValidatorTargetUptime = dec(tc.minUptime), dec(tc.target)
			})
			val, _ := f.addValidator(t, "val", 10)
			setBlocks(t, f, 100, map[string]types.ValidatorBlocks{val.String(): {SignedBlocks: tc.signed, MemberBlocks: tc.member}})
			f.fundPool(10_000)

			require.NoError(t, f.keeper.PayoutEpoch(f.ctx, 0))
			requireAmount(t, tc.want, f.balance(sdk.AccAddress(val)))
		})
	}
}

func TestPayoutEpoch_Skipped(t *testing.T) {
	tests := []struct {
		name        string
		epochBlocks uint64
		noRate      bool
		zeroBudgets bool
		noParams    bool
	}{
		{"no block", 0, false, false, false},
		{"no valid rate", 100, true, false, false},
		{"no valid rate, zero budgets", 100, true, true, false},
		{"no params", 100, false, false, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			if !tc.zeroBudgets {
				setBudgets(t, f, nil)
			}
			val, _ := f.addValidator(t, "val", 10)
			if tc.epochBlocks > 0 {
				setBlocks(t, f, tc.epochBlocks, map[string]types.ValidatorBlocks{val.String(): {SignedBlocks: 100, MemberBlocks: 100}})
			}
			if tc.noRate {
				f.xr.rate = nil
			}
			if tc.noParams {
				require.NoError(t, f.keeper.Params.Remove(f.ctx))
			}
			f.fundPool(10_000)

			require.NoError(t, f.keeper.PayoutEpoch(f.ctx, 3))
			requireAmount(t, 10_000, f.balance(poolAddr))
			requireAmount(t, 0, f.bank.burned)
			requireAmount(t, 0, f.balance(sdk.AccAddress(val)))
			requireCountersReset(t, f)

			attrs := closeEpochAttrs(t, f.ctx)
			require.Equal(t, []string{"3"}, attrValues(attrs, types.AttributeKeyEpoch))
			require.Equal(t, []string{"true"}, attrValues(attrs, types.AttributeKeySkipped))
			require.Empty(t, attrValues(attrs, types.AttributeKeyBurned))
			require.Empty(t, eventsOf(f.ctx, types.EventTypePayValidator))
		})
	}
}

func TestPayoutEpoch_BudgetBeyondLedgerRange(t *testing.T) {
	tests := []struct {
		name        string
		nodeBudget  math.LegacyDec
		epochBlocks uint64
		validators  []string
		pool, each  int64
	}{
		{"validator share", math.LegacyNewDecFromInt(math.NewIntWithDecimal(1, 76)), 100, []string{"val"}, 10_000, 10_000},
		{"pro rata", math.LegacyNewDecFromInt(math.NewIntWithDecimal(5, 69)), 100, []string{"val"}, 1_000_000_000_000_000_000, 1_000_000_000_000_000_000},
		{"validators total", math.LegacyNewDecFromInt(math.NewIntWithDecimal(5, 76)), 1, []string{"a", "b"}, 1000, 500},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			setBudgets(t, f, func(p *types.Params) { p.ValidatorNodeBudget = tc.nodeBudget })
			counters := map[string]types.ValidatorBlocks{}
			var vals []sdk.ValAddress
			for _, seed := range tc.validators {
				v, _ := f.addValidator(t, seed, 10)
				vals = append(vals, v)
				counters[v.String()] = types.ValidatorBlocks{SignedBlocks: tc.epochBlocks, MemberBlocks: tc.epochBlocks}
			}
			setBlocks(t, f, tc.epochBlocks, counters)
			f.fundPool(tc.pool)

			require.NoError(t, f.keeper.PayoutEpoch(f.ctx, 2))
			for _, v := range vals {
				requireAmount(t, tc.each, f.balance(sdk.AccAddress(v)))
			}
			requireAmount(t, 0, f.balance(poolAddr))
			requireAmount(t, 0, f.bank.burned)
			require.Equal(t, []string{"false"}, attrValues(closeEpochAttrs(t, f.ctx), types.AttributeKeySkipped))
		})
	}
}

func TestPayoutEpoch_Shortfall(t *testing.T) {
	tests := []struct {
		name                                      string
		pool                                      int64
		full, joined, council, foundation, burned int64
	}{
		{"validators pro-rated", 1500, 1000, 500, 0, 0, 0},
		{"council partly", 3300, 2000, 1000, 300, 0, 0},
		{"foundation partly", 3700, 2000, 1000, 600, 100, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			p := setBudgets(t, f, nil)
			full, _ := f.addValidator(t, "full", 10)
			joined, _ := f.addValidator(t, "joined", 10)
			setBlocks(t, f, 100, map[string]types.ValidatorBlocks{
				full.String():   {SignedBlocks: 100, MemberBlocks: 100},
				joined.String(): {SignedBlocks: 50, MemberBlocks: 50},
			})
			f.fundPool(tc.pool)

			require.NoError(t, f.keeper.PayoutEpoch(f.ctx, 1))
			requireAmount(t, tc.full, f.balance(sdk.AccAddress(full)))
			requireAmount(t, tc.joined, f.balance(sdk.AccAddress(joined)))
			requireAmount(t, tc.council, f.balance(f.keeper.GetAuthority()))
			requireAmount(t, tc.foundation, f.balance(sdk.MustAccAddressFromBech32(p.FoundationAccount)))
			requireAmount(t, tc.burned, f.bank.burned)
			requireAmount(t, 0, f.balance(poolAddr))
		})
	}
}

func TestPayoutEpoch_BondingEnabledBurnsRemainder(t *testing.T) {
	f := initFixture(t)
	setBudgets(t, f, func(p *types.Params) {
		p.BondingEnabled = true
		p.VnaHolderMaxYieldRate = math.LegacyMustNewDecFromStr("0.1")
	})
	setBlocks(t, f, 100, nil)
	f.fundPool(5000)

	require.NoError(t, f.keeper.PayoutEpoch(f.ctx, 1))
	requireAmount(t, 4000, f.bank.burned)
}

func TestPayoutEpoch_UnmeasuredBlockIsPaid(t *testing.T) {
	f := initFixture(t)
	p := setBudgets(t, f, nil)
	f.addValidator(t, "val", 10)
	// the epoch's only block has no last commit: it is produced, so the epoch is paid
	require.NoError(t, f.keeper.CountBlock(f.ctx))
	f.fundPool(10_000)

	require.NoError(t, f.keeper.PayoutEpoch(f.ctx, 0))
	requireAmount(t, 600, f.balance(f.keeper.GetAuthority()))
	requireAmount(t, 400, f.balance(sdk.MustAccAddressFromBech32(p.FoundationAccount)))
	requireAmount(t, 9000, f.bank.burned)
	requireCountersReset(t, f)
	attrs := closeEpochAttrs(t, f.ctx)
	require.Equal(t, []string{"0"}, attrValues(attrs, types.AttributeKeyEpochBlocks))
	require.Equal(t, []string{"false"}, attrValues(attrs, types.AttributeKeySkipped))
	require.Empty(t, eventsOf(f.ctx, types.EventTypePayValidator))
}

func TestPayoutEpoch_FailedPaymentStaysInPool(t *testing.T) {
	partial := []byte("partial")
	tests := []struct {
		name                      string
		fail                      func(f *fixture, full sdk.ValAddress, p types.Params)
		full, council, foundation string
		balance, pool, burned     int64
		errKey                    string
	}{
		{"validator", func(f *fixture, full sdk.ValAddress, _ types.Params) {
			f.bank.blocked[sdk.AccAddress(full).String()] = true
		}, "0", "600", "400", 0, 2000, 6000, types.AttributeKeyPayoutError},
		{"council", func(f *fixture, _ sdk.ValAddress, _ types.Params) {
			f.bank.blocked[sdk.AccAddress(f.keeper.GetAuthority()).String()] = true
		}, "2000", "0", "400", 2000, 600, 6000, types.AttributeKeyCouncilPayoutError},
		{"foundation", func(f *fixture, _ sdk.ValAddress, p types.Params) {
			f.bank.blocked[p.FoundationAccount] = true
		}, "2000", "600", "0", 2000, 400, 6000, types.AttributeKeyFoundationPayoutError},
		{"burn", func(f *fixture, _ sdk.ValAddress, _ types.Params) {
			f.bank.burnErr = errors.New("burn refused")
		}, "2000", "600", "400", 2000, 6000, 0, types.AttributeKeyBurnError},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			p := setBudgets(t, f, nil)
			full, _ := f.addValidator(t, "full", 10)
			joined, _ := f.addValidator(t, "joined", 10)
			setBlocks(t, f, 100, map[string]types.ValidatorBlocks{
				full.String():   {SignedBlocks: 100, MemberBlocks: 100},
				joined.String(): {SignedBlocks: 50, MemberBlocks: 50},
			})
			f.fundPool(10_000)
			tc.fail(f, full, p)
			f.bank.onFail = func(ctx context.Context) {
				sdk.UnwrapSDKContext(ctx).KVStore(f.storeKey).Set(partial, []byte{1})
			}

			require.NoError(t, f.keeper.PayoutEpoch(f.ctx, 4))
			requireAmount(t, tc.balance, f.balance(sdk.AccAddress(full)))
			requireAmount(t, 1000, f.balance(sdk.AccAddress(joined)))
			requireAmount(t, tc.pool, f.balance(poolAddr))
			requireAmount(t, tc.burned, f.bank.burned)
			requireCountersReset(t, f)
			require.False(t, f.ctx.KVStore(f.storeKey).Has(partial), "a failed payment writes nothing")

			attrs := closeEpochAttrs(t, f.ctx)
			pays := payValidatorAttrs(t, f.ctx)
			require.Equal(t, tc.full, pays[sdk.AccAddress(full).String()][types.AttributeKeyValidatorPayout])
			require.Equal(t, []string{tc.council}, attrValues(attrs, types.AttributeKeyCouncilPayout))
			require.Equal(t, []string{tc.foundation}, attrValues(attrs, types.AttributeKeyFoundationPayout))
			require.Equal(t, []string{math.NewInt(tc.burned).String()}, attrValues(attrs, types.AttributeKeyBurned))
			errs := attrValues(attrs, tc.errKey)
			if tc.errKey == types.AttributeKeyPayoutError {
				errs = []string{pays[sdk.AccAddress(full).String()][tc.errKey]}
			}
			require.Len(t, errs, 1)
			require.NotEmpty(t, errs[0])
		})
	}
}
