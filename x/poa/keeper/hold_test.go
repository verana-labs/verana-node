package keeper_test

import (
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/x/poa/types"
)

// removedRecord stores the member's validator as a removal leaves it: unbonding, jailed, no shares.
func (f *fixture) removedRecord(t *testing.T) sdk.ValAddress {
	t.Helper()
	valAddr := sdk.ValAddress(f.member)
	f.staking.validators[valAddr.String()] = stakingtypes.Validator{
		OperatorAddress: valAddr.String(), ConsensusPubkey: f.pubkey, Status: stakingtypes.Unbonding, Jailed: true,
		Tokens: math.ZeroInt(), DelegatorShares: math.LegacyZeroDec(), MinSelfDelegation: math.OneInt(),
	}
	return valAddr
}

func (f *fixture) at(height int64, t time.Time) sdk.Context {
	return f.ctx.WithBlockHeader(cmtproto.Header{Height: height, Time: t})
}

func (f *fixture) record(t *testing.T, valAddr sdk.ValAddress) stakingtypes.Validator {
	t.Helper()
	v, ok := f.staking.validators[valAddr.String()]
	require.True(t, ok)
	return v
}

func TestHooks_HoldsValidatorUnbondingWithoutShares(t *testing.T) {
	f := newFixture(t)
	valAddr := f.removedRecord(t)
	f.staking.unbondings[7] = mockUnbonding{kind: stakingtypes.UnbondingType_ValidatorUnbonding, validator: valAddr.String()}

	require.NoError(t, f.k.Hooks().AfterUnbondingInitiated(f.at(10, time.Unix(100, 0)), 7))
	require.EqualValues(t, 1, f.record(t, valAddr).UnbondingOnHoldRefCount)
	h, err := f.k.Holds.Get(f.ctx, valAddr)
	require.NoError(t, err)
	require.Equal(t, types.ValidatorHold{LastHeight: 11}, h)
}

func TestHooks_IgnoresValidatorWithShares(t *testing.T) {
	f := newFixture(t)
	f.seat(t, stakingtypes.Unbonding)
	valAddr := sdk.ValAddress(f.member)
	f.staking.unbondings[7] = mockUnbonding{kind: stakingtypes.UnbondingType_ValidatorUnbonding, validator: valAddr.String()}

	require.NoError(t, f.k.Hooks().AfterUnbondingInitiated(f.at(10, time.Unix(100, 0)), 7))
	require.Zero(t, f.record(t, valAddr).UnbondingOnHoldRefCount)
	held, err := f.k.Holds.Has(f.ctx, valAddr)
	require.NoError(t, err)
	require.False(t, held)
}

func TestHooks_IgnoresUnbondingDelegation(t *testing.T) {
	f := newFixture(t)
	valAddr := f.removedRecord(t)
	f.staking.unbondings[7] = mockUnbonding{kind: stakingtypes.UnbondingType_UnbondingDelegation, validator: valAddr.String()}

	require.NoError(t, f.k.Hooks().AfterUnbondingInitiated(f.at(10, time.Unix(100, 0)), 7))
	require.Zero(t, f.record(t, valAddr).UnbondingOnHoldRefCount)
}

func TestRemoveValidator_HoldsUnbondingRecord(t *testing.T) {
	f := newFixture(t)
	f.seat(t, stakingtypes.Unbonding)
	_, err := f.msg.RemoveValidator(f.at(20, time.Unix(100, 0)), &types.MsgRemoveValidator{Authority: authority, ValidatorAddress: f.member.String()})
	require.NoError(t, err)

	valAddr := sdk.ValAddress(f.member)
	require.EqualValues(t, 1, f.record(t, valAddr).UnbondingOnHoldRefCount)
	h, err := f.k.Holds.Get(f.ctx, valAddr)
	require.NoError(t, err)
	require.EqualValues(t, 21, h.LastHeight)
}

func TestRemoveValidator_LeavesBondedRecordToTheHook(t *testing.T) {
	f := newFixture(t)
	f.seat(t, stakingtypes.Bonded)
	_, err := f.msg.RemoveValidator(f.at(20, time.Unix(100, 0)), &types.MsgRemoveValidator{Authority: authority, ValidatorAddress: f.member.String()})
	require.NoError(t, err)
	held, err := f.k.Holds.Has(f.ctx, sdk.ValAddress(f.member))
	require.NoError(t, err)
	require.False(t, held)
}

// holdAt holds the removed record with lastHeight 11 and the block time of 11 at t0.
func holdAt(t *testing.T, f *fixture, t0 time.Time) sdk.ValAddress {
	t.Helper()
	valAddr := f.removedRecord(t)
	f.staking.unbondings[1] = mockUnbonding{kind: stakingtypes.UnbondingType_ValidatorUnbonding, validator: valAddr.String()}
	require.NoError(t, f.k.Hooks().AfterUnbondingInitiated(f.at(10, t0.Add(-time.Second)), 1))
	require.NoError(t, f.k.EndBlocker(f.at(11, t0)))
	return valAddr
}

func TestEndBlocker_StampsTheLastHeightTime(t *testing.T) {
	f := newFixture(t)
	t0 := time.Unix(1000, 0).UTC()
	valAddr := f.removedRecord(t)
	f.staking.unbondings[1] = mockUnbonding{kind: stakingtypes.UnbondingType_ValidatorUnbonding, validator: valAddr.String()}
	require.NoError(t, f.k.Hooks().AfterUnbondingInitiated(f.at(10, t0), 1))

	require.NoError(t, f.k.EndBlocker(f.at(10, t0)))
	h, err := f.k.Holds.Get(f.ctx, valAddr)
	require.NoError(t, err)
	require.Nil(t, h.LastTime)

	require.NoError(t, f.k.EndBlocker(f.at(11, t0.Add(65*time.Second))))
	h, err = f.k.Holds.Get(f.ctx, valAddr)
	require.NoError(t, err)
	require.Equal(t, t0.Add(65*time.Second), *h.LastTime)
}

func TestEndBlocker_ReleasesOnlyOnceBothEvidenceBoundsPass(t *testing.T) {
	t0 := time.Unix(1000, 0).UTC()
	for _, tc := range []struct {
		name     string
		height   int64
		at       time.Time
		released bool
	}{
		{"neither", 12, t0.Add(time.Second), false},
		{"blocks only", 17, t0.Add(time.Minute), false},
		{"duration only", 13, t0.Add(time.Hour), false},
		{"both at the bound", 16, t0.Add(30 * time.Minute), false},
		{"blocks at the bound", 16, t0.Add(time.Hour), false},
		{"duration at the bound", 17, t0.Add(30 * time.Minute), false},
		{"both", 17, t0.Add(30*time.Minute + 1), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.consensus.params.Evidence = &cmtproto.EvidenceParams{MaxAgeNumBlocks: 5, MaxAgeDuration: 30 * time.Minute, MaxBytes: 1000}
			valAddr := holdAt(t, f, t0)

			require.NoError(t, f.k.EndBlocker(f.at(tc.height, tc.at)))
			held, err := f.k.Holds.Has(f.ctx, valAddr)
			require.NoError(t, err)
			require.Equal(t, !tc.released, held)
			if tc.released {
				require.Zero(t, f.record(t, valAddr).UnbondingOnHoldRefCount)
			} else {
				require.EqualValues(t, 1, f.record(t, valAddr).UnbondingOnHoldRefCount)
			}
		})
	}
}

func TestEndBlocker_KeepsHoldWithoutEvidenceParams(t *testing.T) {
	f := newFixture(t)
	t0 := time.Unix(1000, 0).UTC()
	valAddr := holdAt(t, f, t0)
	f.consensus.params.Evidence = nil

	require.NoError(t, f.k.EndBlocker(f.at(1_000_000, t0.Add(1000*time.Hour))))
	held, err := f.k.Holds.Has(f.ctx, valAddr)
	require.NoError(t, err)
	require.True(t, held)
}

func TestEndBlocker_JudgesByStoredParams(t *testing.T) {
	f := newFixture(t)
	f.consensus.params.Evidence = &cmtproto.EvidenceParams{MaxAgeNumBlocks: 100, MaxAgeDuration: 30 * time.Minute, MaxBytes: 1000}
	t0 := time.Unix(1000, 0).UTC()
	valAddr := holdAt(t, f, t0)

	// the params of the block context are those from before this block's transactions
	old := cmtproto.ConsensusParams{Evidence: &cmtproto.EvidenceParams{MaxAgeNumBlocks: 5, MaxAgeDuration: time.Minute}}
	require.NoError(t, f.k.EndBlocker(f.at(17, t0.Add(time.Hour)).WithConsensusParams(old)))
	held, err := f.k.Holds.Has(f.ctx, valAddr)
	require.NoError(t, err)
	require.True(t, held)
}

func TestEndBlocker_FailsWhenParamsCannotBeRead(t *testing.T) {
	f := newFixture(t)
	f.consensus.err = status.Error(codes.Internal, collections.ErrNotFound.Error())

	require.ErrorIs(t, f.k.EndBlocker(f.at(11, time.Unix(1000, 0))), f.consensus.err)
}

func holdEvents(f *fixture, eventType string) []map[string]string {
	var out []map[string]string
	for _, e := range f.ctx.EventManager().Events() {
		if e.Type != eventType {
			continue
		}
		attrs := map[string]string{}
		for _, a := range e.Attributes {
			attrs[a.Key] = a.Value
		}
		out = append(out, attrs)
	}
	return out
}

func TestEndBlocker_EmitsHoldAndReleaseEvents(t *testing.T) {
	f := newFixture(t)
	f.consensus.params.Evidence = &cmtproto.EvidenceParams{MaxAgeNumBlocks: 5, MaxAgeDuration: 30 * time.Minute, MaxBytes: 1000}
	t0 := time.Unix(1000, 0).UTC()
	holdAt(t, f, t0)
	require.Equal(t, []map[string]string{{"module": types.ModuleName, "validator": f.member.String(), "last_height": "11"}},
		holdEvents(f, types.EventTypeHoldValidatorRecord))
	require.Empty(t, holdEvents(f, types.EventTypeReleaseValidatorRecord))

	require.NoError(t, f.k.EndBlocker(f.at(17, t0.Add(30*time.Minute+1))))
	require.Equal(t, []map[string]string{{"module": types.ModuleName, "validator": f.member.String(), "last_height": "11", "last_time": t0.Format(time.RFC3339)}},
		holdEvents(f, types.EventTypeReleaseValidatorRecord))
}
