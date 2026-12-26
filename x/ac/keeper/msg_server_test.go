package keeper_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/keeper"
	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

var (
	vstypesErrNotFound = vstypes.ErrVerifiableServiceNotFound
	errStore           = errors.New("store failure")
)

// tree seeds schema 5 of ecosystem 7, controlled by corporation 30: a root
// entry of corporation 10 on service 1, an issuer grantor of corporation 20 on
// service 2 validated by the root, and the issuer participation (3, 5, ISSUER)
// of corporation 30's service 3 with a validated entry, a pending renewal and
// an initial onboarding, all validated by the grantor.
type tree struct {
	root, grantor, validated, renewal, initial uint64
	issuer                                     tdtypes.Participation
}

func seedTree(t *testing.T, f *fixture) tree {
	t.Helper()
	f.cs.algorithms[5], f.cs.ecosystems[5] = "sha256", 7
	f.ec[7] = 30
	f.vs.owners[4] = 40
	tr := tree{issuer: tdtypes.Participation{VsId: 4, SchemaId: 5, Role: tdtypes.AccreditationRole_ISSUER}}
	tr.root = f.add(t, validated(1, 5, tdtypes.AccreditationRole_ECOSYSTEM, 0))
	grantor := validated(2, 5, tdtypes.AccreditationRole_ISSUER_GRANTOR, 0)
	grantor.ValidatorAccreditationId = tr.root
	tr.grantor = f.add(t, grantor)
	entry := validated(4, 5, tdtypes.AccreditationRole_ISSUER, 0)
	entry.ValidatorAccreditationId = tr.grantor
	tr.validated = f.add(t, entry)
	renewal := entry
	renewal.OnboardingState = types.OnboardingState_PENDING
	renewal.OnboardingFees, renewal.OnboardingDeposit = 70, 30
	renewal.OnboardingFundingAccount = sdk.AccAddress("funding_account_____")
	tr.renewal = f.add(t, renewal)
	initial := entry
	initial.EffectiveFrom, initial.OnboardingState = 0, types.OnboardingState_PENDING
	tr.initial = f.add(t, initial)
	f.td.deposits[tr.issuer] = tdtypes.ParticipationTrustDeposit{
		Tu: math.LegacyNewDec(9), FiatCost: math.LegacyNewDec(3),
		UnrepaidSlash: math.LegacyZeroDec(), UnrepaidFiat: math.LegacyZeroDec(),
	}
	return tr
}

func slashMsg(corporation uint64, signer string, p tdtypes.Participation, percent string, exclude bool) *types.MsgSlashParticipationTrustDeposit {
	return &types.MsgSlashParticipationTrustDeposit{
		Corporation: corpAddr(corporation), Signer: signer,
		VsId: p.VsId, SchemaId: p.SchemaId, Role: p.Role, Percent: math.LegacyMustNewDecFromStr(percent), Exclude: exclude,
	}
}

func TestSlashParticipationTrustDeposit_Controller(t *testing.T) {
	f := initFixture(t)
	tr := seedTree(t, f)
	f.cs.coinDenoms[5] = "uusdc"
	ms := keeper.NewMsgServerImpl(f.keeper)

	_, err := ms.SlashParticipationTrustDeposit(f.ctx, slashMsg(30, corpAddr(30), tr.issuer, "0.5", true))
	require.NoError(t, err)

	require.Len(t, f.td.slashes, 1)
	s := f.td.slashes[0]
	require.Equal(t, tr.issuer, s.p)
	require.Equal(t, math.LegacyMustNewDecFromStr("4.5"), s.tuAmount)
	require.Equal(t, math.LegacyMustNewDecFromStr("1.5"), s.fiatAmount)
	require.True(t, s.exclude)

	for _, id := range []uint64{tr.validated, tr.renewal} {
		_, err := f.keeper.GetStoredAccreditation(f.ctx, id)
		require.ErrorIs(t, err, types.ErrAccreditationNotFound)
	}
	_, err = f.keeper.GetStoredAccreditation(f.ctx, tr.initial)
	require.NoError(t, err, "an entry under its initial onboarding stays")
	require.Equal(t, []uint64{tr.initial}, f.td.ids[tr.issuer])
	require.Len(t, f.bank.sent, 1)
	require.Equal(t, sdk.AccAddress("funding_account_____"), f.bank.sent[0].to)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uusdc", 70), sdk.NewInt64Coin(tdtypes.BondDenom, 30)), f.bank.sent[0].amt)

	slash := eventsOf(f.ctx, types.EventTypeSlashParticipationTrustDeposit)
	require.Len(t, slash, 1)
	require.Equal(t, "4", slash[0]["vs_id"])
	require.Equal(t, "5", slash[0]["schema_id"])
	require.Equal(t, "ISSUER", slash[0]["role"])
	require.Equal(t, "40", slash[0]["corporation_id"])
	require.Equal(t, "4.500000000000000000", slash[0][types.AttributeKeyTuAmount])
	require.Equal(t, "1.500000000000000000", slash[0][types.AttributeKeySlashedFiat])
	require.Equal(t, "true", slash[0][types.AttributeKeyExclude])
	require.Equal(t, "added", slash[0][tdtypes.AttributeKeyBarChange])
	require.Equal(t, "7", slash[0]["ecosystem_id"])
	require.Contains(t, slash[0], "msg", "the group path carries the message")

	revoked := eventsOf(f.ctx, types.EventTypeRevokeAccreditation)
	require.Len(t, revoked, 2)
	require.Equal(t, "70uusdc", revoked[1][types.AttributeKeyOnboardingFees])
	require.Equal(t, "30uvna", revoked[1][types.AttributeKeyOnboardingDeposit])
	require.NotContains(t, revoked[0], types.AttributeKeyOnboardingFees)
}

func TestSlashParticipationTrustDeposit_ValidatorAncestor(t *testing.T) {
	delegate := sdk.AccAddress("delegate____________").String()
	cases := []struct {
		name    string
		setup   func(f *fixture, tr tree)
		corp    uint64
		exclude bool
		wantErr error
	}{
		{name: "active grantor", corp: 20},
		{name: "active root above the grantor", corp: 10},
		{name: "exclusion is the controller's", corp: 20, exclude: true, wantErr: types.ErrNotEcosystemController},
		{name: "not an ancestor", corp: 1, wantErr: types.ErrNotAuthorized},
		{name: "ancestor barred in the ecosystem", corp: 20, wantErr: tdtypes.ErrEcosystemBarred,
			setup: func(f *fixture, _ tree) { f.td.ecosystemBars[[2]uint64{7, 20}] = true }},
		{name: "a barred corporation that is no ancestor", corp: 1, wantErr: types.ErrNotAuthorized,
			setup: func(f *fixture, _ tree) { f.td.ecosystemBars[[2]uint64{7, 1}] = true }},
		{name: "expired ancestor", corp: 20, wantErr: types.ErrNotAuthorized,
			setup: func(f *fixture, tr tree) { expire(f, tr.grantor) }},
		{name: "walk stops at a grantor awaiting the expiry sweep", corp: 10, wantErr: types.ErrNotAuthorized,
			setup: func(f *fixture, tr tree) { expire(f, tr.grantor) }},
		{name: "barred grantor participation", corp: 20, wantErr: types.ErrNotAuthorized,
			setup: func(f *fixture, _ tree) {
				f.td.barredP[tdtypes.Participation{VsId: 2, SchemaId: 5, Role: tdtypes.AccreditationRole_ISSUER_GRANTOR}] = true
			}},
		{name: "active root above a barred grantor", corp: 10,
			setup: func(f *fixture, _ tree) {
				f.td.barredP[tdtypes.Participation{VsId: 2, SchemaId: 5, Role: tdtypes.AccreditationRole_ISSUER_GRANTOR}] = true
			}},
		{name: "an entry awaiting the expiry sweep gives its validator no authority", corp: 20, wantErr: types.ErrNotAuthorized,
			setup: func(f *fixture, tr tree) {
				for _, id := range []uint64{tr.renewal, tr.initial} {
					_, err := f.keeper.DeleteAccreditation(f.ctx, id)
					require.NoError(t, err)
				}
				expire(f, tr.validated)
			}},
		{name: "a failing bar check is returned", corp: 20, wantErr: errStore,
			setup: func(f *fixture, _ tree) { f.td.barErr = errStore }},
		{name: "walk stops at a deleted entry", corp: 10, wantErr: types.ErrNotAuthorized,
			setup: func(f *fixture, tr tree) {
				_, err := f.keeper.DeleteAccreditation(f.ctx, tr.grantor)
				require.NoError(t, err)
			}},
		{name: "a pending entry gives its validator no authority", corp: 20, wantErr: types.ErrNotAuthorized,
			setup: func(f *fixture, tr tree) {
				for _, id := range []uint64{tr.validated, tr.renewal} {
					_, err := f.keeper.DeleteAccreditation(f.ctx, id)
					require.NoError(t, err)
				}
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			tr := seedTree(t, f)
			if tc.setup != nil {
				tc.setup(f, tr)
			}
			f.de.grant(tc.corp, delegate)
			_, err := keeper.NewMsgServerImpl(f.keeper).SlashParticipationTrustDeposit(f.ctx, slashMsg(tc.corp, delegate, tr.issuer, "1", tc.exclude))
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Empty(t, f.td.slashes)
				return
			}
			require.NoError(t, err)
			require.Equal(t, math.LegacyNewDec(9), f.td.slashes[0].tuAmount, "percent 1 slashes every unit")
			require.Equal(t, math.LegacyNewDec(3), f.td.slashes[0].fiatAmount)
			require.NotContains(t, eventsOf(f.ctx, types.EventTypeSlashParticipationTrustDeposit)[0], "msg")
		})
	}
}

// expire moves the end of entry id before now.
func expire(f *fixture, id uint64) {
	r, err := f.keeper.GetStoredAccreditation(f.ctx, id)
	if err != nil {
		panic(err)
	}
	r.EffectiveUntil = unixAt(-time.Minute)
	if err := f.keeper.SetAccreditation(f.ctx, id, r); err != nil {
		panic(err)
	}
}

func TestSlashParticipationTrustDeposit_Refused(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(f *fixture, tr tree)
		msg     func(tr tree) *types.MsgSlashParticipationTrustDeposit
		wantErr error
	}{
		{name: "unknown service entry", wantErr: vstypesErrNotFound,
			msg: func(tr tree) *types.MsgSlashParticipationTrustDeposit {
				p := tr.issuer
				p.VsId = 99
				return slashMsg(30, corpAddr(30), p, "1", false)
			}},
		{name: "no deposit", wantErr: tdtypes.ErrParticipationTrustDepositNotFound,
			msg: func(tr tree) *types.MsgSlashParticipationTrustDeposit {
				p := tr.issuer
				p.Role = tdtypes.AccreditationRole_VERIFIER
				return slashMsg(30, corpAddr(30), p, "1", false)
			}},
		{name: "no trust units", wantErr: types.ErrInvalidSlash,
			setup: func(f *fixture, tr tree) {
				d := f.td.deposits[tr.issuer]
				d.Tu = math.LegacyZeroDec()
				f.td.deposits[tr.issuer] = d
			}},
		{name: "slash rounding to 0", wantErr: types.ErrInvalidSlash,
			setup: func(f *fixture, tr tree) {
				d := f.td.deposits[tr.issuer]
				d.Tu = math.LegacyNewDecWithPrec(1, 18)
				f.td.deposits[tr.issuer] = d
			},
			msg: func(tr tree) *types.MsgSlashParticipationTrustDeposit {
				return slashMsg(30, corpAddr(30), tr.issuer, "0.5", false)
			}},
		{name: "open network debt", wantErr: tdtypes.ErrOpenNetworkDebt,
			setup: func(f *fixture, _ tree) { f.td.networkDebt[40] = true }},
		{name: "unauthorized delegate", wantErr: detypes.ErrAuthzNotFound,
			msg: func(tr tree) *types.MsgSlashParticipationTrustDeposit {
				return slashMsg(30, sdk.AccAddress("stranger____________").String(), tr.issuer, "1", false)
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			tr := seedTree(t, f)
			if tc.setup != nil {
				tc.setup(f, tr)
			}
			msg := slashMsg(30, corpAddr(30), tr.issuer, "1", false)
			if tc.msg != nil {
				msg = tc.msg(tr)
			}
			_, err := keeper.NewMsgServerImpl(f.keeper).SlashParticipationTrustDeposit(f.ctx, msg)
			require.ErrorIs(t, err, tc.wantErr)
			require.Empty(t, f.td.slashes)
		})
	}
}

func TestSlashParticipationTrustDeposit_DelegateMsgType(t *testing.T) {
	f := initFixture(t)
	tr := seedTree(t, f)
	delegate := sdk.AccAddress("delegate____________").String()
	f.de.grant(30, delegate)
	_, err := keeper.NewMsgServerImpl(f.keeper).SlashParticipationTrustDeposit(f.ctx, slashMsg(30, delegate, tr.issuer, "1", true))
	require.NoError(t, err)
	require.Equal(t, "MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT", f.de.checked[0].String())
}

// An entry awaiting the expiry sweep is left to it, with its expiry event.
func TestSlashParticipationTrustDeposit_LeavesADueEntryToTheSweep(t *testing.T) {
	f := initFixture(t)
	tr := seedTree(t, f)
	expire(f, tr.validated)
	_, err := keeper.NewMsgServerImpl(f.keeper).SlashParticipationTrustDeposit(f.ctx, slashMsg(30, corpAddr(30), tr.issuer, "1", false))
	require.NoError(t, err)

	revoked := eventsOf(f.ctx, types.EventTypeRevokeAccreditation)
	require.Len(t, revoked, 1)
	require.Equal(t, fmtUint(tr.renewal), revoked[0]["accreditation_id"])
	require.Equal(t, []uint64{tr.validated, tr.initial}, f.td.ids[tr.issuer])
	require.NoError(t, f.keeper.SweepExpired(f.ctx))
	expired := eventsOf(f.ctx, types.EventTypeExpireAccreditation)
	require.Len(t, expired, 1)
	require.Equal(t, fmtUint(tr.validated), expired[0]["accreditation_id"])
}

// A validator ancestor revokes the entries of its own branch only; the entries
// validated under another validator stay, suspended while the participation is
// barred. The controller revokes every validated entry.
func TestSlashParticipationTrustDeposit_ValidatorAncestorKeepsTheOtherBranches(t *testing.T) {
	tests := []struct {
		name string
		corp uint64
		gone func(tr tree, sibling uint64) []uint64
		kept func(tr tree, sibling uint64) []uint64
	}{
		{"grantor of the first branch", 20,
			func(tr tree, _ uint64) []uint64 { return []uint64{tr.validated, tr.renewal} },
			func(tr tree, sibling uint64) []uint64 { return []uint64{tr.initial, sibling} }},
		{"grantor of the second branch", 25,
			func(_ tree, sibling uint64) []uint64 { return []uint64{sibling} },
			func(tr tree, _ uint64) []uint64 { return []uint64{tr.validated, tr.renewal, tr.initial} }},
		{"root above both branches", 10,
			func(tr tree, sibling uint64) []uint64 { return []uint64{tr.validated, tr.renewal, sibling} },
			func(tr tree, _ uint64) []uint64 { return []uint64{tr.initial} }},
		{"controller", 30,
			func(tr tree, sibling uint64) []uint64 { return []uint64{tr.validated, tr.renewal, sibling} },
			func(tr tree, _ uint64) []uint64 { return []uint64{tr.initial} }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			tr := seedTree(t, f)
			f.vs.owners[6] = 25
			other := validated(6, 5, tdtypes.AccreditationRole_ISSUER_GRANTOR, 0)
			other.ValidatorAccreditationId = tr.root
			otherGrantor := f.add(t, other)
			entry := validated(4, 5, tdtypes.AccreditationRole_ISSUER, 0)
			entry.ValidatorAccreditationId = otherGrantor
			sibling := f.add(t, entry)

			_, err := keeper.NewMsgServerImpl(f.keeper).SlashParticipationTrustDeposit(f.ctx, slashMsg(tc.corp, corpAddr(tc.corp), tr.issuer, "0.5", false))
			require.NoError(t, err)

			for _, id := range tc.gone(tr, sibling) {
				_, err := f.keeper.GetStoredAccreditation(f.ctx, id)
				require.ErrorIs(t, err, types.ErrAccreditationNotFound, "entry %d", id)
			}
			require.ElementsMatch(t, tc.kept(tr, sibling), f.td.ids[tr.issuer])
			require.Len(t, eventsOf(f.ctx, types.EventTypeRevokeAccreditation), len(tc.gone(tr, sibling)))
			if tc.corp == 20 {
				kept, err := f.keeper.GetStoredAccreditation(f.ctx, sibling)
				require.NoError(t, err)
				f.td.barredP[tr.issuer] = true
				active, err := f.keeper.IsActive(f.ctx, &kept, f.ctx.BlockTime())
				require.NoError(t, err)
				require.False(t, active, "suspended while the participation is barred")
				delete(f.td.barredP, tr.issuer)
				active, err = f.keeper.IsActive(f.ctx, &kept, f.ctx.BlockTime())
				require.NoError(t, err)
				require.True(t, active, "resumes once the debt is repaid")
			}
		})
	}
}

func TestSlashParticipationTrustDeposit_RefundNeedsAFundingAccount(t *testing.T) {
	f := initFixture(t)
	tr := seedTree(t, f)
	r, err := f.keeper.GetStoredAccreditation(f.ctx, tr.renewal)
	require.NoError(t, err)
	r.OnboardingFundingAccount = nil
	require.NoError(t, f.keeper.SetAccreditation(f.ctx, tr.renewal, r))

	_, err = keeper.NewMsgServerImpl(f.keeper).SlashParticipationTrustDeposit(f.ctx, slashMsg(30, corpAddr(30), tr.issuer, "1", false))
	require.ErrorIs(t, err, types.ErrInvalidAccreditation)
	require.Empty(t, f.bank.sent)
}

func exclusionMsg(corporation uint64, signer string, p tdtypes.Participation, excluded bool) *types.MsgSetParticipationExclusion {
	return &types.MsgSetParticipationExclusion{
		Corporation: corpAddr(corporation), Signer: signer,
		VsId: p.VsId, SchemaId: p.SchemaId, Role: p.Role, Excluded: excluded,
	}
}

func TestSetParticipationExclusion(t *testing.T) {
	verifier := tdtypes.Participation{VsId: 4, SchemaId: 5, Role: tdtypes.AccreditationRole_VERIFIER}
	cases := []struct {
		name     string
		p        func(tr tree) tdtypes.Participation
		corp     uint64
		excluded bool
		setup    func(f *fixture, tr tree)
		wantErr  error
	}{
		{name: "exclude a participation with a deposit", corp: 30, excluded: true},
		{name: "exclude a participation without a deposit", corp: 30, excluded: true,
			p: func(tree) tdtypes.Participation { return verifier }},
		{name: "lift an exclusion", corp: 30,
			setup: func(f *fixture, tr tree) {
				d := f.td.deposits[tr.issuer]
				d.Excluded = true
				f.td.deposits[tr.issuer] = d
			}},
		{name: "lift without a deposit", corp: 30, wantErr: tdtypes.ErrNoChange,
			p: func(tree) tdtypes.Participation { return verifier }},
		{name: "no change", corp: 30, wantErr: tdtypes.ErrNoChange},
		{name: "no change before the controller check", corp: 20, wantErr: tdtypes.ErrNoChange},
		{name: "not the controller", corp: 20, excluded: true, wantErr: types.ErrNotEcosystemController},
		{name: "unknown schema", corp: 30, excluded: true, wantErr: cstypes.ErrCredentialSchemaNotFound,
			p: func(tr tree) tdtypes.Participation { p := tr.issuer; p.SchemaId = 99; return p }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			tr := seedTree(t, f)
			if tc.setup != nil {
				tc.setup(f, tr)
			}
			p := tr.issuer
			if tc.p != nil {
				p = tc.p(tr)
			}
			_, err := keeper.NewMsgServerImpl(f.keeper).SetParticipationExclusion(f.ctx, exclusionMsg(tc.corp, corpAddr(tc.corp), p, tc.excluded))
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Empty(t, f.td.exclusions)
				require.Empty(t, eventsOf(f.ctx, types.EventTypeSetParticipationExclusion))
				return
			}
			require.NoError(t, err)
			require.Equal(t, []tdtypes.ParticipationTrustDeposit{{VsId: p.VsId, SchemaId: p.SchemaId, Role: p.Role, Excluded: tc.excluded}}, f.td.exclusions)
			ev := eventsOf(f.ctx, types.EventTypeSetParticipationExclusion)
			require.Len(t, ev, 1)
			require.Equal(t, map[string]string{
				"module": types.ModuleName, "vs_id": "4", "schema_id": "5", "role": p.Role.String(),
				types.AttributeKeyExcluded: map[bool]string{true: "true", false: "false"}[tc.excluded],
				"now":                      "2026-11-29T10:00:00Z", "corporation_id": "10", "ecosystem_id": "7",
				tdtypes.AttributeKeyBarChange: map[bool]string{true: "added", false: "removed"}[tc.excluded],
				"msg":                         ev[0]["msg"],
			}, ev[0])
			require.NotEmpty(t, ev[0]["msg"])
		})
	}
}

func TestSetParticipationExclusion_DelegatePath(t *testing.T) {
	f := initFixture(t)
	tr := seedTree(t, f)
	delegate := sdk.AccAddress("delegate____________").String()
	ms := keeper.NewMsgServerImpl(f.keeper)
	_, err := ms.SetParticipationExclusion(f.ctx, exclusionMsg(30, delegate, tr.issuer, true))
	require.ErrorIs(t, err, detypes.ErrAuthzNotFound)
	f.de.grant(30, delegate)
	_, err = ms.SetParticipationExclusion(f.ctx, exclusionMsg(30, delegate, tr.issuer, true))
	require.NoError(t, err)
	require.Equal(t, "MSG_TYPE_SET_PARTICIPATION_EXCLUSION", f.de.checked[len(f.de.checked)-1].String())
	require.NotContains(t, eventsOf(f.ctx, types.EventTypeSetParticipationExclusion)[0], "msg")
}

func triggerMsg(corporation uint64, signer string, vsID, id uint64) *types.MsgTriggerResolver {
	return &types.MsgTriggerResolver{Corporation: corpAddr(corporation), Signer: signer, VsId: vsID, Id: id}
}

func TestTriggerResolver(t *testing.T) {
	delegate := sdk.AccAddress("delegate____________").String()
	vsAccount := sdk.AccAddress("vs_account__________").String()
	cases := []struct {
		name    string
		setup   func(f *fixture, tr tree)
		msg     func(tr tree) *types.MsgTriggerResolver
		wantErr error
		wantLog string
		wantAcc bool
		wantMsg bool
	}{
		{name: "owner's group, vs_id form", wantMsg: true,
			msg: func(tree) *types.MsgTriggerResolver { return triggerMsg(40, corpAddr(40), 4, 0) }},
		{name: "owner's delegate, vs_id form",
			setup: func(f *fixture, _ tree) { f.de.grant(40, delegate) },
			msg:   func(tree) *types.MsgTriggerResolver { return triggerMsg(40, delegate, 4, 0) }},
		{name: "owner's VS account, vs_id form",
			setup: func(f *fixture, _ tree) { f.vs.accounts[4] = vsAccount },
			msg:   func(tree) *types.MsgTriggerResolver { return triggerMsg(40, vsAccount, 4, 0) }},
		{name: "a barred owner can still trigger",
			setup: func(f *fixture, _ tree) { f.td.barredCo[40] = true },
			msg:   func(tree) *types.MsgTriggerResolver { return triggerMsg(40, corpAddr(40), 4, 0) }, wantMsg: true},
		{name: "another corporation, vs_id form", wantErr: types.ErrNotAuthorized,
			msg: func(tree) *types.MsgTriggerResolver { return triggerMsg(20, corpAddr(20), 4, 0) }},
		{name: "VS account without a fee allowance when the corporation pays", wantErr: detypes.ErrVSAccountFeeGrantNotEnabled, wantLog: "fee_spend_limit",
			setup: func(f *fixture, _ tree) {
				f.vs.accounts[4], f.de.feeGrantErr = vsAccount, detypes.ErrVSAccountFeeGrantNotEnabled
			},
			msg: func(tree) *types.MsgTriggerResolver { return triggerMsg(40, vsAccount, 4, 0) }},
		{name: "a failing fee grant check is returned", wantErr: errStore,
			setup: func(f *fixture, _ tree) { f.vs.accounts[4], f.de.feeGrantErr = vsAccount, errStore },
			msg:   func(tree) *types.MsgTriggerResolver { return triggerMsg(40, vsAccount, 4, 0) }},
		{name: "delegate behind on the corporation's framework, vs_id form", wantErr: gftypes.ErrGFNotAccepted, wantLog: "accept version 2",
			setup: func(f *fixture, _ tree) {
				f.de.delegateErr = errorsmod.Wrap(gftypes.ErrGFNotAccepted, "must accept version 2")
			},
			msg: func(tree) *types.MsgTriggerResolver { return triggerMsg(40, delegate, 4, 0) }},
		{name: "delegate behind on the corporation's framework, id form", wantErr: gftypes.ErrGFNotAccepted, wantLog: "accept version 2",
			setup: func(f *fixture, _ tree) {
				f.de.delegateErr = errorsmod.Wrap(gftypes.ErrGFNotAccepted, "must accept version 2")
			},
			msg: func(tr tree) *types.MsgTriggerResolver { return triggerMsg(20, delegate, 0, tr.validated) }},
		{name: "a refused delegate keeps the delegation module's code", wantErr: detypes.ErrAuthzNotFound, wantLog: "no authorization path",
			msg: func(tree) *types.MsgTriggerResolver { return triggerMsg(40, delegate, 4, 0) }},
		{name: "a failing delegate check is returned", wantErr: errStore,
			setup: func(f *fixture, _ tree) { f.de.delegateErr = errStore },
			msg:   func(tree) *types.MsgTriggerResolver { return triggerMsg(40, delegate, 4, 0) }},
		{name: "unknown service entry", wantErr: vstypesErrNotFound,
			msg: func(tree) *types.MsgTriggerResolver { return triggerMsg(40, corpAddr(40), 99, 0) }},
		{name: "target's VS account, id form", wantAcc: true,
			setup: func(f *fixture, _ tree) { f.vs.accounts[4] = vsAccount },
			msg:   func(tr tree) *types.MsgTriggerResolver { return triggerMsg(40, vsAccount, 0, tr.validated) }},
		{name: "owner's group has no path in the id form", wantErr: types.ErrNotAuthorized,
			msg: func(tr tree) *types.MsgTriggerResolver { return triggerMsg(40, corpAddr(40), 0, tr.validated) }},
		{name: "ancestor's group, id form", wantAcc: true, wantMsg: true,
			msg: func(tr tree) *types.MsgTriggerResolver { return triggerMsg(10, corpAddr(10), 0, tr.validated) }},
		{name: "ancestor's delegate, id form", wantAcc: true,
			setup: func(f *fixture, _ tree) { f.de.grant(20, delegate) },
			msg:   func(tr tree) *types.MsgTriggerResolver { return triggerMsg(20, delegate, 0, tr.validated) }},
		{name: "ancestor's VS account, id form", wantAcc: true,
			setup: func(f *fixture, _ tree) { f.vs.accounts[2] = vsAccount },
			msg:   func(tr tree) *types.MsgTriggerResolver { return triggerMsg(20, vsAccount, 0, tr.validated) }},
		{name: "a failing fee grant check of the ancestor's VS account is returned", wantErr: errStore,
			setup: func(f *fixture, _ tree) { f.vs.accounts[2], f.de.feeGrantErr = vsAccount, errStore },
			msg:   func(tr tree) *types.MsgTriggerResolver { return triggerMsg(20, vsAccount, 0, tr.validated) }},
		{name: "inactive ancestor", wantErr: types.ErrNotAuthorized,
			setup: func(f *fixture, tr tree) { expire(f, tr.grantor) },
			msg:   func(tr tree) *types.MsgTriggerResolver { return triggerMsg(20, corpAddr(20), 0, tr.validated) }},
		{name: "walk stops at a grantor awaiting the expiry sweep", wantErr: types.ErrNotAuthorized,
			setup: func(f *fixture, tr tree) { expire(f, tr.grantor) },
			msg:   func(tr tree) *types.MsgTriggerResolver { return triggerMsg(10, corpAddr(10), 0, tr.validated) }},
		{name: "active root above a barred grantor", wantAcc: true, wantMsg: true,
			setup: func(f *fixture, _ tree) {
				f.td.barredP[tdtypes.Participation{VsId: 2, SchemaId: 5, Role: tdtypes.AccreditationRole_ISSUER_GRANTOR}] = true
			},
			msg: func(tr tree) *types.MsgTriggerResolver { return triggerMsg(10, corpAddr(10), 0, tr.validated) }},
		{name: "barred target, id form", wantErr: types.ErrAccreditationNotActive,
			setup: func(f *fixture, tr tree) { f.td.barredP[tr.issuer] = true },
			msg:   func(tr tree) *types.MsgTriggerResolver { return triggerMsg(10, corpAddr(10), 0, tr.validated) }},
		{name: "walk stops at a deleted ancestor", wantErr: types.ErrNotAuthorized,
			setup: func(f *fixture, tr tree) {
				_, err := f.keeper.DeleteAccreditation(f.ctx, tr.grantor)
				require.NoError(t, err)
			},
			msg: func(tr tree) *types.MsgTriggerResolver { return triggerMsg(10, corpAddr(10), 0, tr.validated) }},
		{name: "target not active", wantErr: types.ErrAccreditationNotActive,
			msg: func(tr tree) *types.MsgTriggerResolver { return triggerMsg(10, corpAddr(10), 0, tr.initial) }},
		{name: "a target awaiting the expiry sweep is absent", wantErr: types.ErrAccreditationNotFound,
			setup: func(f *fixture, tr tree) { expire(f, tr.validated) },
			msg:   func(tr tree) *types.MsgTriggerResolver { return triggerMsg(10, corpAddr(10), 0, tr.validated) }},
		{name: "unknown entry", wantErr: types.ErrAccreditationNotFound,
			msg: func(tree) *types.MsgTriggerResolver { return triggerMsg(10, corpAddr(10), 0, 99) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			tr := seedTree(t, f)
			if tc.setup != nil {
				tc.setup(f, tr)
			}
			msg := tc.msg(tr)
			_, err := keeper.NewMsgServerImpl(f.keeper).TriggerResolver(f.ctx, msg)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.ErrorContains(t, err, tc.wantLog)
				require.Empty(t, eventsOf(f.ctx, types.EventTypeTriggerResolver))
				return
			}
			require.NoError(t, err)
			ev := eventsOf(f.ctx, types.EventTypeTriggerResolver)
			require.Len(t, ev, 1)
			require.Equal(t, "4", ev[0]["vs_id"])
			require.Equal(t, "did:example:service4", ev[0][types.AttributeKeyVid])
			if tc.wantAcc {
				require.Equal(t, fmtUint(msg.Id), ev[0]["accreditation_id"])
			} else {
				require.NotContains(t, ev[0], "accreditation_id")
			}
			if tc.wantMsg {
				require.NotEmpty(t, ev[0]["msg"])
			} else {
				require.NotContains(t, ev[0], "msg")
			}
		})
	}
}

// The VS account checks get the entry's terms: its message types, period and fee spend limit.
func TestTriggerResolver_VSAccountTerms(t *testing.T) {
	f := initFixture(t)
	seedTree(t, f)
	vsAccount := sdk.AccAddress("vs_account__________").String()
	f.vs.accounts[4] = vsAccount
	_, err := keeper.NewMsgServerImpl(f.keeper).TriggerResolver(f.ctx, triggerMsg(40, vsAccount, 4, 0))
	require.NoError(t, err)
	period := time.Hour
	require.Equal(t, []detypes.VerifiableServiceView{{
		Id: 4, CorporationId: 40, VsAccount: vsAccount, MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER},
		Period: &period, FeeSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 5)),
	}}, f.de.vsChecked)
}

// A delegate executing a message of a proposal carries the message in the event.
func TestDelegateInAProposalCarriesTheMsg(t *testing.T) {
	delegate := sdk.AccAddress("delegate____________").String()
	cases := []struct {
		typ string
		run func(ms types.MsgServer, ctx sdk.Context, tr tree) error
	}{
		{types.EventTypeSlashParticipationTrustDeposit, func(ms types.MsgServer, ctx sdk.Context, tr tree) error {
			_, err := ms.SlashParticipationTrustDeposit(ctx, slashMsg(30, delegate, tr.issuer, "1", false))
			return err
		}},
		{types.EventTypeSetParticipationExclusion, func(ms types.MsgServer, ctx sdk.Context, tr tree) error {
			_, err := ms.SetParticipationExclusion(ctx, exclusionMsg(30, delegate, tr.issuer, true))
			return err
		}},
		{types.EventTypeTriggerResolver, func(ms types.MsgServer, ctx sdk.Context, _ tree) error {
			_, err := ms.TriggerResolver(ctx, triggerMsg(30, delegate, 3, 0))
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.typ, func(t *testing.T) {
			f := initFixture(t)
			tr := seedTree(t, f)
			f.de.grant(30, delegate)
			ctx := events.WithProposal(f.ctx)
			require.NoError(t, tc.run(keeper.NewMsgServerImpl(f.keeper), ctx, tr))
			ev := eventsOf(ctx, tc.typ)
			require.Len(t, ev, 1)
			require.Contains(t, ev[0]["msg"], `"signer":"`+delegate+`"`)
		})
	}
}

// A VS account signer is matched by its address, whatever the bech32 case.
func TestTriggerResolver_UpperCaseVSAccount(t *testing.T) {
	vsAccount := sdk.AccAddress("vs_account__________").String()
	for name, msg := range map[string]func(tr tree) *types.MsgTriggerResolver{
		"target's VS account, vs_id form": func(tree) *types.MsgTriggerResolver { return triggerMsg(40, strings.ToUpper(vsAccount), 4, 0) },
		"ancestor's VS account, id form": func(tr tree) *types.MsgTriggerResolver {
			return triggerMsg(20, strings.ToUpper(vsAccount), 0, tr.validated)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := initFixture(t)
			tr := seedTree(t, f)
			f.vs.accounts[4], f.vs.accounts[2] = vsAccount, vsAccount
			_, err := keeper.NewMsgServerImpl(f.keeper).TriggerResolver(f.ctx, msg(tr))
			require.NoError(t, err)
			require.Len(t, eventsOf(f.ctx, types.EventTypeTriggerResolver), 1)
		})
	}
}

func fmtUint(v uint64) string { return math.NewIntFromUint64(v).String() }

// A store failure in the walk is returned, not read as the end of the tree.
func TestActiveAncestorReturnsStoreErrors(t *testing.T) {
	f := initFixture(t)
	tr := seedTree(t, f)
	key, err := collections.EncodeKeyWithPrefix(types.AccreditationKey, collections.Uint64Key, tr.grantor)
	require.NoError(t, err)
	f.ctx.KVStore(f.storeKey).Set(key, []byte{0xff})
	ms := keeper.NewMsgServerImpl(f.keeper)

	_, err = ms.SlashParticipationTrustDeposit(f.ctx, slashMsg(10, corpAddr(10), tr.issuer, "1", false))
	require.Error(t, err)
	require.NotErrorIs(t, err, types.ErrNotAuthorized)
	_, err = ms.TriggerResolver(f.ctx, triggerMsg(10, corpAddr(10), 0, tr.validated))
	require.Error(t, err)
	require.NotErrorIs(t, err, types.ErrNotAuthorized)
}
