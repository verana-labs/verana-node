package app_test

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"cosmossdk.io/collections"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/stretchr/testify/require"

	ackeeper "github.com/verana-labs/verana-node/x/ac/keeper"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// The expiry sweep and List Accreditations through the wired x/td keeper: a
// deletion that x/td refuses is skipped, and the chain goes on.
func TestAccreditationExpiry_SkipsARefusedDeletion(t *testing.T) {
	c, _ := seatedChain(t)
	a := c.app
	ctx := a.NewNextBlockContext(cmtproto.Header{ChainID: "council-test", Height: c.height + 1, Time: c.now.Add(time.Second)})
	now, until := ctx.BlockTime().Unix(), c.now.Add(2*time.Second).Unix()
	entry := func(role tdtypes.AccreditationRole) actypes.AccreditationRecord {
		return actypes.AccreditationRecord{
			SchemaId: 5, Role: role, VsId: 2, ValidatorAccreditationId: 1,
			Created: now, OnboardingLastStateChange: now, EffectiveFrom: now, EffectiveUntil: until,
			OnboardingState: actypes.OnboardingState_VALIDATED,
		}
	}
	issuer, verifier := entry(tdtypes.AccreditationRole_ISSUER), entry(tdtypes.AccreditationRole_VERIFIER)
	issuerID, err := a.AcKeeper.AddAccreditation(ctx, issuer)
	require.NoError(t, err)
	verifierID, err := a.AcKeeper.AddAccreditation(ctx, verifier)
	require.NoError(t, err)
	// x/td forgets the verifier entry and lists an id x/ac does not hold
	require.NoError(t, a.TrustdepositKeeper.RemoveParticipationAccreditation(ctx, verifier.Participation(), verifierID))
	require.NoError(t, a.TrustdepositKeeper.AddParticipationAccreditation(ctx, issuer.Participation(), 99))
	c.block(t)

	qs := ackeeper.NewQueryServerImpl(a.AcKeeper)
	list, err := qs.ListAccreditations(a.NewContext(true), &actypes.QueryListAccreditationsRequest{VsId: 2})
	require.NoError(t, err)
	require.Len(t, list.Accreditations, 1)
	require.Equal(t, issuerID, list.Accreditations[0].Id)

	res := c.block(t)
	expired, skipped := eventsOfType(res, actypes.EventTypeExpireAccreditation), eventsOfType(res, actypes.EventTypeExpireAccreditationSkipped)
	require.Len(t, expired, 1)
	require.Equal(t, strconv.FormatUint(issuerID, 10), attr(expired[0], "accreditation_id"))
	require.Len(t, skipped, 1)
	require.Equal(t, strconv.FormatUint(verifierID, 10), attr(skipped[0], "accreditation_id"))
	require.NotEmpty(t, attr(skipped[0], actypes.AttributeKeyError))

	ctx = a.NewContext(true)
	_, err = a.AcKeeper.GetStoredAccreditation(ctx, issuerID)
	require.ErrorIs(t, err, actypes.ErrAccreditationNotFound)
	_, err = a.AcKeeper.GetStoredAccreditation(ctx, verifierID)
	require.NoError(t, err, "a refused deletion keeps the entry")
	d, err := a.TrustdepositKeeper.GetParticipation(ctx, issuer.Participation())
	require.NoError(t, err)
	require.Equal(t, []uint64{99}, d.AccreditationIds)
	has, err := a.AcKeeper.ExpiryQueue.Has(ctx, collections.Join(uint64(until), verifierID))
	require.NoError(t, err)
	require.False(t, has, "the refused key leaves the queue")

	require.Empty(t, eventsOfType(c.block(t), actypes.EventTypeExpireAccreditationSkipped), "a skipped entry is not retried")

	exported, err := a.ExportAppStateAndValidators(false, nil, nil)
	require.NoError(t, err)
	var appState map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(exported.AppState, &appState))
	var gs actypes.GenesisState
	require.NoError(t, a.AppCodec().UnmarshalJSON(appState[actypes.ModuleName], &gs))
	require.Len(t, gs.Accreditations, 1)
	require.Equal(t, verifierID, gs.Accreditations[0].Id)
	require.NoError(t, gs.Validate(), "the export passes the checks of InitGenesis")
}

func eventsOfType(res *abci.ResponseFinalizeBlock, typ string) []abci.Event {
	var out []abci.Event
	for _, ev := range res.Events {
		if ev.Type == typ {
			out = append(out, ev)
		}
	}
	return out
}
