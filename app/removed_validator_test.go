package app_test

import (
	"fmt"
	"testing"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	slashingtypes "github.com/cosmos/cosmos-sdk/x/slashing/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/app"
	poakeeper "github.com/verana-labs/verana-node/x/poa/keeper"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
)

// evidenceMaxAgeBlocks and evidenceMaxAge are the chain's evidence window.
const (
	evidenceMaxAgeBlocks = 10
	evidenceMaxAge       = 48 * time.Hour
)

// finalize runs the next block dt after the previous one, with the last commit votes and evidence CometBFT hands it.
func (c *liveChain) finalize(t *testing.T, dt time.Duration, votes []abci.VoteInfo, evidence []abci.Misbehavior, txs ...[]byte) (*abci.ResponseFinalizeBlock, error) {
	t.Helper()
	c.height++
	c.now = c.now.Add(dt)
	res, err := c.app.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: c.height, Time: c.now, Txs: txs, DecidedLastCommit: abci.CommitInfo{Votes: votes}, Misbehavior: evidence,
	})
	if err != nil {
		return nil, err
	}
	_, err = c.app.Commit()
	require.NoError(t, err)
	return res, nil
}

func signed(cons cryptotypes.PrivKey) abci.VoteInfo {
	return abci.VoteInfo{Validator: abci.Validator{Address: cons.PubKey().Address(), Power: 1}, BlockIdFlag: cmtproto.BlockIDFlagCommit}
}

func doubleSign(cons cryptotypes.PrivKey, height int64, at time.Time) abci.Misbehavior {
	return abci.Misbehavior{
		Type: abci.MisbehaviorType_DUPLICATE_VOTE, Validator: abci.Validator{Address: cons.PubKey().Address(), Power: 1},
		Height: height, Time: at, TotalVotingPower: 2,
	}
}

// removalChain seats corporation 1 with the returned consensus key next to the genesis validator.
func removalChain(t *testing.T) (*liveChain, []corp, cryptotypes.PrivKey) {
	t.Helper()
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	app.SetGenesisExchangeRate(a.AppCodec(), gs, time.Unix(0, 0).UTC())
	params := *simtestutil.DefaultConsensusParams
	params.Authority = nil
	params.Evidence = &cmtproto.EvidenceParams{MaxAgeNumBlocks: evidenceMaxAgeBlocks, MaxAgeDuration: evidenceMaxAge, MaxBytes: 10000}
	require.NoError(t, initChainRequest(t, a, gs, abci.RequestInitChain{ConsensusParams: &params}))
	c := &liveChain{app: a, now: time.Unix(0, 0).UTC()}
	c.block(t)

	cons := ed25519.GenPrivKey()
	_, ok := lastProposal(t, c.councilVote(t, corps, []int{0, 1}, seatWithKey(t, corps[1], cons)))
	require.True(t, ok)
	return c, corps, cons
}

func seatWithKey(t *testing.T, seat corp, cons cryptotypes.PrivKey) *poatypes.MsgAddValidator {
	t.Helper()
	pk, err := codectypes.NewAnyWithValue(cons.PubKey())
	require.NoError(t, err)
	return &poatypes.MsgAddValidator{Authority: app.CouncilAuthority, ValidatorAddress: seat.policy.String(), Description: poatypes.Description{Moniker: "m1"}, Pubkey: pk}
}

func (c *liveChain) selfRemove(t *testing.T, seat corp) {
	t.Helper()
	res := c.block(t, c.asCorp(t, seat, &poatypes.MsgSelfRemoveValidator{ValidatorAddress: seat.policy.String()}))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
	_, ok := lastProposal(t, res.TxResults[0])
	require.True(t, ok)
}

func (c *liveChain) validator(t *testing.T, seat corp) (stakingtypes.Validator, error) {
	t.Helper()
	return c.app.StakingKeeper.GetValidator(c.app.NewContext(true), sdk.ValAddress(seat.policy))
}

func (c *liveChain) unbondingTime(t *testing.T) time.Duration {
	t.Helper()
	ut, err := c.app.StakingKeeper.UnbondingTime(c.app.NewContext(true))
	require.NoError(t, err)
	return ut
}

// The block after a removal is decided across a pause longer than unbonding_time; its commit, carried by the
// next block, still lists the removed validator.
func TestRemovedValidator_VoteAfterPauseLongerThanUnbonding(t *testing.T) {
	c, corps, cons := removalChain(t)
	c.selfRemove(t, corps[1])
	_, err := c.finalize(t, c.unbondingTime(t)+5*time.Second, nil, nil)
	require.NoError(t, err)

	_, err = c.finalize(t, time.Second, []abci.VoteInfo{signed(corps[0].cons), signed(cons)}, nil)
	require.NoError(t, err)
	v, err := c.validator(t, corps[1])
	require.NoError(t, err)
	require.True(t, v.IsUnbonding())
	require.True(t, v.DelegatorShares.IsZero())
}

func TestFinalizeBlock_SkipsVoteOfUnknownValidator(t *testing.T) {
	c, corps := seatedChain(t)
	_, err := c.finalize(t, time.Second, []abci.VoteInfo{signed(corps[0].cons), signed(ed25519.GenPrivKey())}, nil)
	require.NoError(t, err)
}

func TestFinalizeBlock_IgnoresEvidenceAgainstUnknownValidator(t *testing.T) {
	c, _ := seatedChain(t)
	_, err := c.finalize(t, time.Second, nil, []abci.Misbehavior{doubleSign(ed25519.GenPrivKey(), c.height, c.now)})
	require.NoError(t, err)
}

func TestStakingAdapters_PassKnownValidatorsAndSkipMissingOnes(t *testing.T) {
	c, corps := seatedChain(t)
	ctx := c.app.NewContext(true)
	slashing := app.ProvideSlashingStakingKeeper(c.app.StakingKeeper)
	evidence := app.ProvideEvidenceStakingKeeper(c.app.StakingKeeper)
	known := sdk.ConsAddress(corps[0].cons.PubKey().Address())
	missing := sdk.ConsAddress(ed25519.GenPrivKey().PubKey().Address())

	jailed, err := slashing.IsValidatorJailed(ctx, known)
	require.NoError(t, err)
	require.False(t, jailed)
	jailed, err = slashing.IsValidatorJailed(ctx, missing)
	require.NoError(t, err)
	require.True(t, jailed)

	v, err := evidence.ValidatorByConsAddr(ctx, known)
	require.NoError(t, err)
	require.Equal(t, sdk.ValAddress(corps[0].policy).String(), v.GetOperator())
	v, err = evidence.ValidatorByConsAddr(ctx, missing)
	require.NoError(t, err)
	require.Nil(t, v)
}

func TestAddValidator_RebondsRemovedValidatorAtOnce(t *testing.T) {
	c, corps, cons := removalChain(t)
	c.selfRemove(t, corps[1])
	// the first bond is still unbonding
	res := c.block(t, c.signed(t, corps[1].key, banktypes.NewMsgSend(corps[1].member(), corps[1].policy, sdk.NewCoins(sdk.NewCoin(sdk.DefaultBondDenom, sdk.DefaultPowerReduction)))))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)

	_, ok := lastProposal(t, c.councilVote(t, corps, []int{0, 1}, seatWithKey(t, corps[1], cons)))
	require.True(t, ok)
	v, err := c.validator(t, corps[1])
	require.NoError(t, err)
	require.True(t, v.IsBonded())
	require.False(t, v.Jailed)
	require.True(t, v.Tokens.Equal(sdk.DefaultPowerReduction))
	require.Zero(t, v.UnbondingOnHoldRefCount)
	requireExportImports(t, c)
}

func TestAddValidator_RefusesNewKeyWhileRecordKept(t *testing.T) {
	c, corps, _ := removalChain(t)
	c.selfRemove(t, corps[1])
	ctx := c.app.NewUncachedContext(false, cmtproto.Header{Height: c.height + 1, Time: c.now.Add(time.Second)})
	_, err := poakeeper.NewMsgServerImpl(c.app.PoaKeeper).AddValidator(ctx, seatWithKey(t, corps[1], ed25519.GenPrivKey()))
	require.ErrorContains(t, err, "record is still kept")
}

// refusedSeat runs AddValidator on a state that is thrown away and returns its error.
func (c *liveChain) refusedSeat(t *testing.T, seat corp, cons cryptotypes.PrivKey, setup ...func(sdk.Context)) error {
	t.Helper()
	ctx, _ := c.app.NewUncachedContext(false, cmtproto.Header{Height: c.height + 1, Time: c.now.Add(time.Second)}).CacheContext()
	for _, f := range setup {
		f(ctx)
	}
	_, err := poakeeper.NewMsgServerImpl(c.app.PoaKeeper).AddValidator(ctx, seatWithKey(t, seat, cons))
	return err
}

// secondBond funds the operator for a bond while the first one is still unbonding.
func (c *liveChain) secondBond(t *testing.T, seat corp) {
	t.Helper()
	res := c.block(t, c.signed(t, seat.key, banktypes.NewMsgSend(seat.member(), seat.policy, sdk.NewCoins(sdk.NewCoin(sdk.DefaultBondDenom, sdk.DefaultPowerReduction)))))
	require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
}

func TestAddValidator_RefusesTombstonedKeyWhileRecordKept(t *testing.T) {
	c, corps, cons := removalChain(t)
	c.selfRemove(t, corps[1])
	_, err := c.finalize(t, time.Second, nil, []abci.Misbehavior{doubleSign(cons, c.height, c.now)})
	require.NoError(t, err)
	c.secondBond(t, corps[1])

	err = c.refusedSeat(t, corps[1], cons)
	require.ErrorIs(t, err, sdkerrors.ErrInvalidPubKey)
	require.ErrorContains(t, err, "the consensus key is tombstoned, use a new key, accepted once the record is deleted")

	err = c.refusedSeat(t, corps[1], ed25519.GenPrivKey())
	require.ErrorIs(t, err, poatypes.ErrValidatorRecordKept)
	require.ErrorContains(t, err, "re-seat it with a new key once its record is deleted")
	require.NotContains(t, err.Error(), "its own consensus key")
}

func TestAddValidator_JailedRecordWaitsForTheJail(t *testing.T) {
	c, corps, cons := removalChain(t)
	c.selfRemove(t, corps[1])
	c.secondBond(t, corps[1])

	// a removed record is jailed; a downtime period makes that jail run on
	err := c.refusedSeat(t, corps[1], cons, func(ctx sdk.Context) {
		require.NoError(t, c.app.SlashingKeeper.JailUntil(ctx, sdk.ConsAddress(cons.PubKey().Address()), c.now.Add(time.Hour)))
	})
	require.ErrorIs(t, err, slashingtypes.ErrValidatorJailed)
	require.ErrorContains(t, err, "wait for the jail to end")
	require.NotContains(t, err.Error(), "tombstoned")

	err = c.refusedSeat(t, corps[1], ed25519.GenPrivKey())
	require.ErrorContains(t, err, "re-seat it with its own consensus key, or with a new key once its record is deleted")
}

func TestAddValidator_RefusesTombstonedKeyAfterRecordDeleted(t *testing.T) {
	c, corps, cons := removalChain(t)
	c.selfRemove(t, corps[1])
	_, err := c.finalize(t, time.Second, nil, []abci.Misbehavior{doubleSign(cons, c.height, c.now)})
	require.NoError(t, err)
	v, err := c.validator(t, corps[1])
	require.NoError(t, err)
	_, err = c.finalize(t, v.UnbondingTime.Sub(c.now)+evidenceMaxAge, nil, nil)
	require.NoError(t, err)
	for i := 0; i <= evidenceMaxAgeBlocks; i++ {
		_, err = c.finalize(t, time.Second, nil, nil)
		require.NoError(t, err)
	}
	_, err = c.validator(t, corps[1])
	require.ErrorIs(t, err, stakingtypes.ErrNoValidatorFound)

	res := c.councilVote(t, corps, []int{0, 1}, seatWithKey(t, corps[1], cons))
	_, ok := lastProposal(t, res)
	require.False(t, ok)
	require.Contains(t, res.Log+fmt.Sprint(res.Events), "the consensus key is tombstoned, use a new key")
	require.NotContains(t, res.Log+fmt.Sprint(res.Events), "once the record is deleted")
	_, err = c.validator(t, corps[1])
	require.ErrorIs(t, err, stakingtypes.ErrNoValidatorFound)

	_, ok = lastProposal(t, c.councilVote(t, corps, []int{0, 1}, seatWithKey(t, corps[1], ed25519.GenPrivKey())))
	require.True(t, ok)
}

// The hold ends with the evidence window; a new key still waits for the end of the record's unbonding.
func TestAddValidator_NewKeyWaitsUntilRecordDeleted(t *testing.T) {
	c, corps, _ := removalChain(t)
	c.selfRemove(t, corps[1])
	_, err := c.finalize(t, time.Second, nil, nil)
	require.NoError(t, err)
	_, err = c.finalize(t, evidenceMaxAge+time.Second, nil, nil)
	require.NoError(t, err)
	for i := 0; i <= evidenceMaxAgeBlocks; i++ {
		_, err = c.finalize(t, time.Second, nil, nil)
		require.NoError(t, err)
	}
	held, err := c.app.PoaKeeper.Holds.Has(c.app.NewContext(true), sdk.ValAddress(corps[1].policy))
	require.NoError(t, err)
	require.False(t, held)
	v, err := c.validator(t, corps[1])
	require.NoError(t, err)
	require.True(t, v.UnbondingTime.After(c.now))

	ctx := c.app.NewUncachedContext(false, cmtproto.Header{Height: c.height + 1, Time: c.now.Add(time.Second)})
	_, err = poakeeper.NewMsgServerImpl(c.app.PoaKeeper).AddValidator(ctx, seatWithKey(t, corps[1], ed25519.GenPrivKey()))
	require.ErrorIs(t, err, poatypes.ErrValidatorRecordKept)
	require.ErrorContains(t, err, "after both its unbonding completes at "+v.UnbondingTime.UTC().Format(time.RFC3339)+" and its evidence hold is released")

	_, err = c.finalize(t, v.UnbondingTime.Sub(c.now), nil, nil)
	require.NoError(t, err)
	_, err = c.validator(t, corps[1])
	require.ErrorIs(t, err, stakingtypes.ErrNoValidatorFound)
	_, ok := lastProposal(t, c.councilVote(t, corps, []int{0, 1}, seatWithKey(t, corps[1], ed25519.GenPrivKey())))
	require.True(t, ok)
}

// Evidence against a removed validator is handled while its record is kept, and the record goes only once
// CometBFT can no longer admit evidence from the validator's last height.
func TestRemovedValidator_RecordKeptWhileEvidenceIsAdmissible(t *testing.T) {
	c, corps, cons := removalChain(t)
	c.selfRemove(t, corps[1])
	_, err := c.finalize(t, time.Second, nil, nil)
	require.NoError(t, err)
	lastHeight, lastTime := c.height, c.now
	valAddr := sdk.ValAddress(corps[1].policy)
	hold, err := c.app.PoaKeeper.Holds.Get(c.app.NewContext(true), valAddr)
	require.NoError(t, err)
	require.Equal(t, lastHeight, hold.LastHeight)
	require.Equal(t, lastTime, *hold.LastTime)

	// mature, and past max_age_duration, but within max_age_num_blocks
	_, err = c.finalize(t, c.unbondingTime(t)+time.Second, nil, []abci.Misbehavior{doubleSign(cons, lastHeight, lastTime)})
	require.NoError(t, err)
	info, err := c.app.SlashingKeeper.GetValidatorSigningInfo(c.app.NewContext(true), sdk.ConsAddress(cons.PubKey().Address()))
	require.NoError(t, err)
	require.True(t, info.Tombstoned)
	requireExportImports(t, c)

	for c.height-lastHeight < evidenceMaxAgeBlocks {
		_, err = c.finalize(t, time.Second, nil, nil)
		require.NoError(t, err)
		v, err := c.validator(t, corps[1])
		require.NoError(t, err, "height %d", c.height)
		require.EqualValues(t, 1, v.UnbondingOnHoldRefCount)
	}
	_, err = c.finalize(t, time.Second, nil, nil)
	require.NoError(t, err)
	_, err = c.validator(t, corps[1])
	require.ErrorIs(t, err, stakingtypes.ErrNoValidatorFound)
	held, err := c.app.PoaKeeper.Holds.Has(c.app.NewContext(true), valAddr)
	require.NoError(t, err)
	require.False(t, held)

	// evidence CometBFT would refuse as too old must not fail the block either
	_, err = c.finalize(t, time.Second, nil, []abci.Misbehavior{doubleSign(cons, lastHeight, lastTime)})
	require.NoError(t, err)
}
