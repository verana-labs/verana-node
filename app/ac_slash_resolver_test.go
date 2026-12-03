package app

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/cosmos-group"

	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// slashResolverEnv seeds ecosystem 3 of genesis corporation 1, whose group has
// op as its only member, with schema 11 and a root entry on its service entry
// 101; corporation 4's service entry 102, whose VS account is exec, holds an
// ISSUER entry under the root and a participation of 10 trust units.
type slashResolverEnv struct {
	*feeGranterEnv
	controller   sdk.AccAddress
	root, entry  uint64
	ctrlVS, vsID uint64
	p            tdtypes.Participation
}

func newSlashResolverEnv(t *testing.T) *slashResolverEnv {
	t.Helper()
	e := &slashResolverEnv{feeGranterEnv: newFeeGranterEnv(t), controller: poatypes.GroupPolicyAddress(2), ctrlVS: 101, vsID: 102}
	a := e.app
	ctx := e.nextBlockCtx()
	from := e.now.Add(-time.Hour).Unix()
	require.NoError(t, a.VsKeeper.VerifiableServices.Set(ctx, e.ctrlVS, vstypes.VerifiableServiceRecord{CorporationId: 1, Vid: "did:web:controller.example", Created: from}))
	require.NoError(t, a.VsKeeper.VerifiableServices.Set(ctx, e.vsID, vstypes.VerifiableServiceRecord{
		CorporationId: 4, Vid: "did:web:issuer.example", VsAccount: e.execAddr(), Created: from,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER}, FeeSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 10_000)),
	}))
	require.NoError(t, a.EcosystemKeeper.Ecosystem.Set(ctx, 3, ectypes.EcosystemRecord{VsId: e.ctrlVS, ActiveVersion: 1}))
	require.NoError(t, a.CredentialschemaKeeper.CredentialSchema.Set(ctx, 11, cstypes.CredentialSchemaRecord{EcosystemId: 3}))
	var err error
	e.root, err = a.AcKeeper.AddAccreditation(ctx, actypes.AccreditationRecord{
		SchemaId: 11, Role: tdtypes.AccreditationRole_ECOSYSTEM, VsId: e.ctrlVS, Created: from, EffectiveFrom: from,
		OnboardingState: actypes.OnboardingState_VALIDATED, OnboardingLastStateChange: from,
	})
	require.NoError(t, err)
	e.entry, err = a.AcKeeper.AddAccreditation(ctx, actypes.AccreditationRecord{
		SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER, VsId: e.vsID, Created: from, EffectiveFrom: from,
		ValidatorAccreditationId: e.root, OnboardingState: actypes.OnboardingState_VALIDATED, OnboardingLastStateChange: from,
	})
	require.NoError(t, err)
	zero := math.LegacyZeroDec()
	require.NoError(t, a.TrustdepositKeeper.TrustDeposit.Set(ctx, 4, tdtypes.TrustDeposit{
		CorporationId: 4, Tu: math.LegacyNewDec(10), FiatCost: math.LegacyNewDec(4), UnrepaidSlash: zero, UnrepaidFiat: zero,
	}))
	e.p = tdtypes.Participation{VsId: e.vsID, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER}
	d, err := a.TrustdepositKeeper.GetParticipation(ctx, e.p)
	require.NoError(t, err)
	d.Tu, d.FiatCost, d.UnrepaidSlash, d.UnrepaidFiat = math.LegacyNewDec(10), math.LegacyNewDec(4), zero, zero
	require.NoError(t, a.TrustdepositKeeper.ParticipationTrustDeposit.Set(ctx, e.p.Key(), d))
	e.finalize(t)
	return e
}

// execProposal has corporation 1 execute msg through a proposal, a vote and MsgExec.
func (e *slashResolverEnv) execProposal(t *testing.T, msg sdk.Msg) *abci.ExecTxResult {
	t.Helper()
	member := e.opAddr().String()
	submit := &group.MsgSubmitProposal{GroupPolicyAddress: e.controller.String(), Proposers: []string{member}, Title: "t", Summary: "s"}
	require.NoError(t, submit.SetMsgs([]sdk.Msg{msg}))
	res := e.finalize(t, e.signedTx(t, e.op, nil, submit))[0]
	require.Zero(t, res.Code, res.Log)
	id, err := strconv.ParseUint(strings.Trim(eventAttrs(res, "cosmos.group.v1.EventSubmitProposal")["proposal_id"], `"`), 10, 64)
	require.NoError(t, err)
	res = e.finalize(t, e.signedTx(t, e.op, nil, &group.MsgVote{ProposalId: id, Voter: member, Option: group.VOTE_OPTION_YES}))[0]
	require.Zero(t, res.Code, res.Log)
	res = e.finalize(t, e.signedTx(t, e.op, nil, &group.MsgExec{ProposalId: id, Executor: member}))[0]
	require.Zero(t, res.Code, res.Log)
	exec := eventAttrs(res, "cosmos.group.v1.EventExec")
	require.Equal(t, group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String(), strings.Trim(exec["result"], `"`), exec["logs"])
	return res
}

// requireProposalMsg checks that the event of type typ carries msg as its parameters.
func (e *slashResolverEnv) requireProposalMsg(t *testing.T, res *abci.ExecTxResult, typ string, msg sdk.Msg) map[string]string {
	t.Helper()
	attrs := eventAttrs(res, typ)
	want, err := e.app.AppCodec().MarshalJSON(msg)
	require.NoError(t, err)
	require.Equal(t, string(want), attrs["msg"], typ)
	return attrs
}

// eventAttrs returns the attributes of the first event of type typ.
func eventAttrs(res *abci.ExecTxResult, typ string) map[string]string {
	for _, ev := range res.Events {
		if ev.Type == typ {
			m := map[string]string{}
			for _, a := range ev.Attributes {
				m[a.Key] = a.Value
			}
			return m
		}
	}
	return nil
}

func TestSlashResolverThroughCorporationProposal_App(t *testing.T) {
	e := newSlashResolverEnv(t)
	a := e.app
	policy := e.controller.String()

	trigger := &actypes.MsgTriggerResolver{Corporation: policy, Signer: policy, Id: e.entry}
	attrs := e.requireProposalMsg(t, e.execProposal(t, trigger), actypes.EventTypeTriggerResolver, trigger)
	require.Equal(t, strconv.FormatUint(e.entry, 10), attrs["accreditation_id"])

	slash := &actypes.MsgSlashParticipationTrustDeposit{
		Corporation: policy, Signer: policy, VsId: e.p.VsId, SchemaId: e.p.SchemaId, Role: e.p.Role,
		Percent: math.LegacyMustNewDecFromStr("0.5"), Exclude: true,
	}
	res := e.execProposal(t, slash)
	attrs = e.requireProposalMsg(t, res, actypes.EventTypeSlashParticipationTrustDeposit, slash)
	require.Equal(t, "5.000000000000000000", attrs[actypes.AttributeKeyTuAmount])
	require.Equal(t, "2.000000000000000000", attrs[actypes.AttributeKeySlashedFiat])
	require.Equal(t, strconv.FormatUint(e.entry, 10), eventAttrs(res, actypes.EventTypeRevokeAccreditation)["accreditation_id"])

	ctx := e.nextBlockCtx()
	_, err := a.AcKeeper.GetStoredAccreditation(ctx, e.entry)
	require.ErrorIs(t, err, actypes.ErrAccreditationNotFound)
	d, err := a.TrustdepositKeeper.GetParticipation(ctx, e.p)
	require.NoError(t, err)
	require.Equal(t, math.LegacyNewDec(5), d.Tu)
	require.Equal(t, math.LegacyNewDec(5), d.UnrepaidSlash)
	require.Equal(t, uint32(1), d.SlashCount)
	require.True(t, d.Excluded)
	require.ErrorIs(t, a.TrustdepositKeeper.CheckEcosystemBar(ctx, 3, 4), tdtypes.ErrEcosystemBarred)

	lift := &actypes.MsgSetParticipationExclusion{Corporation: policy, Signer: policy, VsId: e.p.VsId, SchemaId: e.p.SchemaId, Role: e.p.Role}
	e.requireProposalMsg(t, e.execProposal(t, lift), actypes.EventTypeSetParticipationExclusion, lift)
	ctx = e.nextBlockCtx()
	d, err = a.TrustdepositKeeper.GetParticipation(ctx, e.p)
	require.NoError(t, err)
	require.False(t, d.Excluded)
	require.ErrorIs(t, a.TrustdepositKeeper.CheckEcosystemBar(ctx, 3, 4), tdtypes.ErrEcosystemBarred, "the debt still bars it")
}

// The VS account of the entry triggers with its corporation paying the fee,
// which needs the entry's fee_spend_limit (AUTHZ-CHECK-4).
func TestTriggerResolverByVSAccount_App(t *testing.T) {
	e := newSlashResolverEnv(t)
	trigger := &actypes.MsgTriggerResolver{Corporation: e.corp.String(), Signer: e.execAddr().String(), Id: e.entry}
	res := e.finalize(t, e.signedTx(t, e.exec, e.corp, trigger))[0]
	require.Zero(t, res.Code, res.Log)
	attrs := eventAttrs(res, actypes.EventTypeTriggerResolver)
	require.Equal(t, strconv.FormatUint(e.vsID, 10), attrs["vs_id"])
	require.NotContains(t, attrs, "msg")

	ctx := e.nextBlockCtx()
	vs, err := e.app.VsKeeper.VerifiableServices.Get(ctx, e.vsID)
	require.NoError(t, err)
	vs.FeeSpendLimit = nil
	require.NoError(t, e.app.VsKeeper.VerifiableServices.Set(ctx, e.vsID, vs))
	e.finalize(t)
	res = e.finalize(t, e.signedTx(t, e.exec, e.corp, trigger))[0]
	require.Equal(t, detypes.ModuleName, res.Codespace, res.Log)
	require.Equal(t, detypes.ErrVSAccountFeeGrantNotEnabled.ABCICode(), res.Code, res.Log)
}

// A delegate without an authorization, then with one that lacks the message
// type, gets the delegation module's code from all three messages.
func TestSlashResolverDelegateRefusalCodes_App(t *testing.T) {
	e := newSlashResolverEnv(t)
	policy, delegate := e.controller.String(), e.opAddr().String()
	msgs := []sdk.Msg{
		&actypes.MsgSlashParticipationTrustDeposit{
			Corporation: policy, Signer: delegate, VsId: e.p.VsId, SchemaId: e.p.SchemaId, Role: e.p.Role, Percent: math.LegacyOneDec(),
		},
		&actypes.MsgSetParticipationExclusion{Corporation: policy, Signer: delegate, VsId: e.p.VsId, SchemaId: e.p.SchemaId, Role: e.p.Role, Excluded: true},
		&actypes.MsgTriggerResolver{Corporation: policy, Signer: delegate, VsId: e.ctrlVS},
	}
	refused := func(want *errorsmod.Error) {
		for _, msg := range msgs {
			res := e.finalize(t, e.signedTx(t, e.op, nil, msg))[0]
			require.Equal(t, detypes.ModuleName, res.Codespace, res.Log)
			require.Equal(t, want.ABCICode(), res.Code, res.Log)
		}
	}
	refused(detypes.ErrAuthzNotFound)

	ctx := e.nextBlockCtx()
	require.NoError(t, e.app.DeKeeper.DelegateAuthorizations.Set(ctx, collections.Join(uint64(1), e.opAddr()), detypes.DelegateAuthorization{
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST},
	}))
	e.finalize(t)
	refused(detypes.ErrAuthzMsgTypeNotFound)
}
