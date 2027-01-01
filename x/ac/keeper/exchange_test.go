package keeper_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strconv"
	"testing"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/x/ac/keeper"
	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

const exchangeID = "0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d"

var (
	issuerAccount   = sdk.AccAddress("issuer_vs_account___")
	verifierAccount = sdk.AccAddress("verifier_vs_account_")
	digest48        = bytes.Repeat([]byte{7}, 48)
)

type exchangeIDs struct{ root, issuer, grantor, verifier, vua uint64 }

// exchangeWorld extends onboardingWorld: the root (service 1, corporation 10)
// charges 100 per issuance and 50 per verification; the issuer entry (service
// 2, corporation 20) under it charges 40 per verification; the verifier grantor
// (service 1) charges 30 and onboarded the verifier entry (service 3,
// corporation 30). The vua entry is an ISSUER entry of service 1 under another
// schema claiming 0.05. Service 4 (corporation 20) and service 5 (corporation
// 30) hold no entry.
func exchangeWorld(t *testing.T) (*fixture, types.MsgServer, exchangeIDs) {
	t.Helper()
	f, ms, root := onboardingWorld(t)
	ids := exchangeIDs{root: root}
	r, err := f.keeper.GetStoredAccreditation(f.ctx, root)
	require.NoError(t, err)
	r.IssuanceFees, r.VerificationFees = 100, 50
	require.NoError(t, f.keeper.SetAccreditation(f.ctx, root, r))

	issuer := validated(2, obSchema, tdtypes.AccreditationRole_ISSUER, 0)
	issuer.ValidatorAccreditationId, issuer.VerificationFees = root, 40
	ids.issuer = f.add(t, issuer)
	grantor := validated(1, obSchema, tdtypes.AccreditationRole_VERIFIER_GRANTOR, 0)
	grantor.ValidatorAccreditationId, grantor.VerificationFees = root, 30
	ids.grantor = f.add(t, grantor)
	verifier := validated(3, obSchema, tdtypes.AccreditationRole_VERIFIER, 0)
	verifier.ValidatorAccreditationId = ids.grantor
	ids.verifier = f.add(t, verifier)
	vua := validated(1, obSchema+1, tdtypes.AccreditationRole_ISSUER, 0)
	vua.VuaRewardRate = &types.Rate{Value: rate(t, "0.05")}
	ids.vua = f.add(t, vua)

	cs := f.cs.schemas[obSchema]
	cs.RootAccreditationIds = []uint64{root}
	cs.CredentialAnchoring = cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_DIGEST
	f.cs.schemas[obSchema] = cs
	f.vs.owners[4], f.vs.owners[5] = 20, 30
	issuance := []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE}
	presentation := []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION}
	f.ob.vsAccounts[2] = vstypes.VerifiableService{VsAccount: issuerAccount.String(), MsgTypes: issuance}
	f.ob.vsAccounts[4] = vstypes.VerifiableService{VsAccount: issuerAccount.String(), MsgTypes: issuance}
	f.ob.vsAccounts[3] = vstypes.VerifiableService{VsAccount: verifierAccount.String(), MsgTypes: presentation}
	f.ob.vsAccounts[5] = vstypes.VerifiableService{VsAccount: verifierAccount.String(), MsgTypes: presentation}
	return f, ms, ids
}

func rate(t *testing.T, s string) uint64 {
	t.Helper()
	v, err := types.RateValue(math.LegacyMustNewDecFromStr(s))
	require.NoError(t, err)
	return v
}

func (f *fixture) schema(update func(*cstypes.CredentialSchema)) {
	cs := f.cs.schemas[obSchema]
	update(&cs)
	f.cs.schemas[obSchema] = cs
}

func (f *fixture) update(t *testing.T, id uint64, update func(*types.AccreditationRecord)) {
	t.Helper()
	r, err := f.keeper.GetStoredAccreditation(f.ctx, id)
	require.NoError(t, err)
	update(&r)
	require.NoError(t, f.keeper.SetAccreditation(f.ctx, id, r))
}

func issuanceMsg(issuerID uint64) *types.MsgRecordCredentialIssuance {
	return &types.MsgRecordCredentialIssuance{
		Corporation: applicantCorp.String(), Signer: issuerAccount.String(), ExchangeId: exchangeID,
		SchemaId: obSchema, IssuerAccreditationId: issuerID, CredentialDigest: digest48,
	}
}

func presentationMsg(ids exchangeIDs) *types.MsgRecordCredentialPresentation {
	return &types.MsgRecordCredentialPresentation{
		Corporation: thirdCorp.String(), Signer: verifierAccount.String(), ExchangeId: exchangeID,
		SchemaId: obSchema, VerifierAccreditationId: ids.verifier, IssuerAccreditationId: ids.issuer,
	}
}

func part(vsID, schemaID uint64, role tdtypes.AccreditationRole) tdtypes.Participation {
	return tdtypes.Participation{VsId: vsID, SchemaId: schemaID, Role: role}
}

func mintOf(p tdtypes.Participation, amount int64, source sdk.AccAddress) string {
	return fmt.Sprintf("%s %d %s", p.String(), amount, source)
}

func (f *fixture) minted() []string {
	var out []string
	for _, m := range f.td.mints {
		out = append(out, fmt.Sprintf("%s %s %s", m.p.String(), m.amount, m.source))
	}
	return out
}

func coins(s string) sdk.Coins {
	c, err := sdk.ParseCoinsNormalized(s)
	if err != nil {
		panic(err)
	}
	return c
}

func id(v uint64) string { return strconv.FormatUint(v, 10) }

func TestRecordCredentialIssuance(t *testing.T) {
	f, ms, ids := exchangeWorld(t)
	root, payer := f.ob.balance(validatorCorp), f.ob.balance(applicantCorp)
	_, err := ms.RecordCredentialIssuance(f.ctx, issuanceMsg(ids.issuer))
	require.NoError(t, err)

	// The root's 100: 20 deposit-bound, 80 to corporation 10; the issuer adds its own 20.
	require.Equal(t, []debit{{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE, coins("120uvna")}}, f.ob.debits)
	require.Equal(t, coins("80uvna"), f.ob.balance(validatorCorp).Sub(root...))
	require.Equal(t, coins("80uvna"), payer.Sub(f.ob.balance(applicantCorp)...))
	require.Equal(t, []string{
		mintOf(part(1, obSchema, tdtypes.AccreditationRole_ECOSYSTEM), 20, applicantCorp),
		mintOf(part(2, obSchema, tdtypes.AccreditationRole_ISSUER), 20, applicantCorp),
	}, f.minted())
	require.Equal(t, coins("120uvna"), f.ob.vsSpent[2])
	require.Equal(t, []detypes.AccreditationView{{Id: ids.issuer, Active: true}}, f.ob.vsChecks)
	require.Equal(t, map[string]string{
		"module": types.ModuleName, "exchange_id": exchangeID, "schema_id": id(obSchema),
		"issuer_accreditation_id": id(ids.issuer), "credential_digest": base64.StdEncoding.EncodeToString(digest48),
		"now": testNow.Format(time.RFC3339),
	}, lastEvent(f.ctx, types.EventTypeCredentialIssuance))
	require.Empty(t, f.di.anchors)
}

func TestRecordCredentialIssuance_Pricing(t *testing.T) {
	tests := []struct {
		name          string
		assetType     cstypes.PricingAssetType
		asset         string
		debit, toRoot string
		mints         []int64
	}{
		// 300uvna: 60 deposit-bound per side, 80uatom paid; 15 reward, 3 of it deposit-bound.
		{"another coin", cstypes.PricingAssetType_COIN, "uatom", "80uatom,135uvna", "80uatom,12uvna", []int64{60, 60, 3}},
		// 500uvna: 100 deposit-bound per side, the fee settled off-chain; 25 reward, 5 of it deposit-bound.
		{"fiat", cstypes.PricingAssetType_FIAT, "USD", "225uvna", "20uvna", []int64{100, 100, 5}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, ids := exchangeWorld(t)
			f.schema(func(cs *cstypes.CredentialSchema) { cs.PricingAssetType, cs.PricingAsset = tc.assetType, tc.asset })
			root := f.ob.balance(validatorCorp)
			msg := issuanceMsg(ids.issuer)
			msg.VuaIssuerAccreditationId = ids.vua
			_, err := ms.RecordCredentialIssuance(f.ctx, msg)
			require.NoError(t, err)
			require.Equal(t, coins(tc.debit), f.ob.debits[0].totals)
			require.Equal(t, coins(tc.debit), f.ob.vsSpent[2])
			require.Equal(t, coins(tc.toRoot), f.ob.balance(validatorCorp).Sub(root...))
			require.Equal(t, []string{
				mintOf(part(1, obSchema, tdtypes.AccreditationRole_ECOSYSTEM), tc.mints[0], applicantCorp),
				mintOf(part(1, obSchema+1, tdtypes.AccreditationRole_ISSUER), tc.mints[2], applicantCorp),
				mintOf(part(2, obSchema, tdtypes.AccreditationRole_ISSUER), tc.mints[1], applicantCorp),
			}, f.minted())
			require.Equal(t, id(ids.vua), lastEvent(f.ctx, types.EventTypeCredentialIssuance)["vua_issuer_accreditation_id"])
		})
	}
}

func TestRecordCredentialIssuance_DiscountRoundsPerShare(t *testing.T) {
	f, ms, ids := exchangeWorld(t)
	f.update(t, ids.issuer, func(r *types.AccreditationRecord) { r.IssuanceFeeDiscount = rate(t, "0.25") })
	f.update(t, ids.root, func(r *types.AccreditationRecord) { r.IssuanceFees = 99 })
	_, err := ms.RecordCredentialIssuance(f.ctx, issuanceMsg(ids.issuer))
	require.NoError(t, err)
	// 99 × 0.75 = 74.25 → 74: 14 deposit-bound, 60 to the root.
	require.Equal(t, coins("88uvna"), f.ob.debits[0].totals)
}

func TestRecordCredentialIssuance_VuaRewardRoundsItsDeposit(t *testing.T) {
	f, ms, ids := exchangeWorld(t)
	f.update(t, ids.vua, func(r *types.AccreditationRecord) { r.VuaRewardRate = &types.Rate{Value: rate(t, "0.07")} })
	root := f.ob.balance(validatorCorp)
	msg := issuanceMsg(ids.issuer)
	msg.VuaIssuerAccreditationId = ids.vua
	_, err := ms.RecordCredentialIssuance(f.ctx, msg)
	require.NoError(t, err)
	// A reward of 7: 1 deposit-bound, 6 to the vendor, beside the root's 80.
	require.Equal(t, coins("127uvna"), f.ob.debits[0].totals)
	require.Equal(t, coins("86uvna"), f.ob.balance(validatorCorp).Sub(root...))
	require.Equal(t, mintOf(part(1, obSchema+1, tdtypes.AccreditationRole_ISSUER), 1, applicantCorp), f.minted()[1])
}

func TestRecordCredentialIssuance_VuaRate(t *testing.T) {
	tests := []struct {
		name   string
		setup  func(*fixture, exchangeIDs)
		totals string
	}{
		// 100 × 0.03: the global rate caps the entry's 0.05.
		{"global rate below the entry's", func(f *fixture, _ exchangeIDs) {
			f.td.params.VuaRewardRate = math.LegacyMustNewDecFromStr("0.03")
		}, "123uvna"},
		// 100 × 0.1: an entry without a rate takes the global one.
		{"entry without a rate", func(f *fixture, ids exchangeIDs) {
			f.update(t, ids.vua, func(r *types.AccreditationRecord) { r.VuaRewardRate = nil })
		}, "130uvna"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, ids := exchangeWorld(t)
			tc.setup(f, ids)
			msg := issuanceMsg(ids.issuer)
			msg.VuaIssuerAccreditationId = ids.vua
			_, err := ms.RecordCredentialIssuance(f.ctx, msg)
			require.NoError(t, err)
			require.Equal(t, coins(tc.totals), f.ob.debits[0].totals)
		})
	}
}

// A root awaiting the expiry sweep is gone: the walk stops at it and its
// active successor is paid.
// An exchange with a VUA issuer reads the x/td Params once.
func TestRecordCredentialExchanges_ReadTheTdParamsOnce(t *testing.T) {
	f, ms, ids := exchangeWorld(t)
	issuance := issuanceMsg(ids.issuer)
	issuance.VuaIssuerAccreditationId = ids.vua
	f.td.paramReads = 0
	_, err := ms.RecordCredentialIssuance(f.ctx, issuance)
	require.NoError(t, err)
	require.Equal(t, 1, f.td.paramReads)

	presentation := presentationMsg(ids)
	presentation.VuaIssuerAccreditationId = ids.vua
	f.td.paramReads = 0
	_, err = ms.RecordCredentialPresentation(f.ctx, presentation)
	require.NoError(t, err)
	require.Equal(t, 1, f.td.paramReads)
}

func TestRecordCredentialIssuance_RootAwaitingTheSweep(t *testing.T) {
	f, ms, ids := exchangeWorld(t)
	f.update(t, ids.root, func(r *types.AccreditationRecord) { r.EffectiveUntil = testNow.Unix() })
	next := validated(1, obSchema, tdtypes.AccreditationRole_ECOSYSTEM, 0)
	next.EffectiveFrom, next.IssuanceFees = testNow.Unix(), 70
	successor := f.add(t, next)
	f.schema(func(cs *cstypes.CredentialSchema) { cs.RootAccreditationIds = []uint64{ids.root, successor} })
	root := f.ob.balance(validatorCorp)
	_, err := ms.RecordCredentialIssuance(f.ctx, issuanceMsg(ids.issuer))
	require.NoError(t, err)
	// The successor's 70: 14 deposit-bound per side, 56 to corporation 10.
	require.Equal(t, coins("84uvna"), f.ob.debits[0].totals)
	require.Equal(t, coins("56uvna"), f.ob.balance(validatorCorp).Sub(root...))
}

// An entry awaiting the expiry sweep is not active, so its participation acts
// through its service entry.
func TestRecordCredentialIssuance_ServiceEntryListingAnEntryAwaitingTheSweep(t *testing.T) {
	f, ms, ids := exchangeWorld(t)
	f.schema(func(cs *cstypes.CredentialSchema) {
		cs.IssuerOnboardingMode = cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN
	})
	due := validated(4, obSchema, tdtypes.AccreditationRole_ISSUER, testNow.Unix())
	due.ValidatorAccreditationId = ids.root
	f.add(t, due)
	msg := issuanceMsg(0)
	msg.IssuerVsId = 4
	_, err := ms.RecordCredentialIssuance(f.ctx, msg)
	require.NoError(t, err)
	require.Equal(t, coins("120uvna"), f.ob.debits[0].totals)
}

func TestRecordCredentialIssuance_BarredVuaGetsNothing(t *testing.T) {
	f, ms, ids := exchangeWorld(t)
	f.td.barredP[part(1, obSchema+1, tdtypes.AccreditationRole_ISSUER)] = true
	msg := issuanceMsg(ids.issuer)
	msg.VuaIssuerAccreditationId = ids.vua
	_, err := ms.RecordCredentialIssuance(f.ctx, msg)
	require.NoError(t, err)
	require.Equal(t, coins("120uvna"), f.ob.debits[0].totals)
	require.Len(t, f.td.mints, 2)
}

func TestRecordCredentialIssuance_RevocableDigest(t *testing.T) {
	f, ms, ids := exchangeWorld(t)
	f.schema(func(cs *cstypes.CredentialSchema) {
		cs.CredentialAnchoring = cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST
	})
	msg := issuanceMsg(ids.issuer)
	msg.CredentialValidUntil = at(24 * time.Hour)
	_, err := ms.RecordCredentialIssuance(f.ctx, msg)
	require.NoError(t, err)
	require.Equal(t, [2]uint64{2, obSchema}, f.di.anchors[string(digest48)])
	require.Equal(t, *msg.CredentialValidUntil, f.di.expires[string(digest48)])
	require.Equal(t, msg.CredentialValidUntil.Format(time.RFC3339), lastEvent(f.ctx, types.EventTypeCredentialIssuance)["credential_valid_until"])

	// A re-send under the same entry and schema passes; another anchor does not.
	_, err = ms.RecordCredentialIssuance(f.ctx, msg)
	require.NoError(t, err)
	for _, anchor := range [][2]uint64{{4, obSchema}, {2, 0}, {2, obSchema + 1}} {
		f.di.anchors[string(digest48)] = anchor
		_, err = ms.RecordCredentialIssuance(f.ctx, msg)
		require.ErrorIs(t, err, types.ErrDigestAnchored, anchor)
	}
}

func TestRecordCredentialIssuance_WithoutEntry(t *testing.T) {
	open := func(f *fixture) {
		f.schema(func(cs *cstypes.CredentialSchema) {
			cs.IssuerOnboardingMode = cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN
		})
	}
	tests := []struct {
		name  string
		setup func(*fixture)
		vsID  uint64
		err   error
	}{
		{"open", open, 4, nil},
		{"onboarding mode", func(*fixture) {}, 4, types.ErrInvalidExchange},
		{"participation holds an active entry", open, 2, types.ErrInvalidExchange},
		{"participation barred", func(f *fixture) {
			open(f)
			f.td.barredP[part(4, obSchema, tdtypes.AccreditationRole_ISSUER)] = true
		}, 4, types.ErrBarred},
		{"corporation barred", func(f *fixture) { open(f); f.td.barredCo[20] = true }, 4, types.ErrBarred},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, _ := exchangeWorld(t)
			tc.setup(f)
			msg := issuanceMsg(0)
			msg.IssuerVsId = tc.vsID
			_, err := ms.RecordCredentialIssuance(f.ctx, msg)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
				return
			}
			require.NoError(t, err)
			// The issuer branch is the root.
			require.Equal(t, coins("120uvna"), f.ob.debits[0].totals)
			require.Equal(t, mintOf(part(4, obSchema, tdtypes.AccreditationRole_ISSUER), 20, applicantCorp), f.minted()[1])
			require.Empty(t, f.ob.vsChecks)
			ev := lastEvent(f.ctx, types.EventTypeCredentialIssuance)
			require.Equal(t, "4", ev["issuer_vs_id"])
			require.NotContains(t, ev, "issuer_accreditation_id")
		})
	}
}

func TestRecordCredentialIssuance_Refused(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*fixture, exchangeIDs, *types.MsgRecordCredentialIssuance)
		err   error
	}{
		{"unknown schema", func(_ *fixture, _ exchangeIDs, m *types.MsgRecordCredentialIssuance) { m.SchemaId = 99 }, cstypes.ErrCredentialSchemaNotFound},
		{"entry of another role", func(_ *fixture, ids exchangeIDs, m *types.MsgRecordCredentialIssuance) {
			m.IssuerAccreditationId = ids.grantor
		}, types.ErrInvalidAccreditation},
		{"entry not active", func(f *fixture, ids exchangeIDs, _ *types.MsgRecordCredentialIssuance) {
			f.td.barredP[part(2, obSchema, tdtypes.AccreditationRole_ISSUER)] = true
		}, types.ErrAccreditationNotActive},
		{"signer is not the VS account", func(_ *fixture, _ exchangeIDs, m *types.MsgRecordCredentialIssuance) {
			m.Signer = verifierAccount.String()
		}, errUnauthorized},
		{"message type not authorized", func(f *fixture, _ exchangeIDs, _ *types.MsgRecordCredentialIssuance) {
			vs := f.ob.vsAccounts[2]
			vs.MsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION}
			f.ob.vsAccounts[2] = vs
		}, errUnauthorized},
		{"signer is the corporation account, also the VS account", func(f *fixture, _ exchangeIDs, m *types.MsgRecordCredentialIssuance) {
			vs := f.ob.vsAccounts[2]
			vs.VsAccount = applicantCorp.String()
			f.ob.vsAccounts[2] = vs
			m.Signer = applicantCorp.String()
		}, detypes.ErrVSAccountNotAuthorized},
		{"ecosystem governance framework not accepted", func(f *fixture, _ exchangeIDs, _ *types.MsgRecordCredentialIssuance) {
			f.ob.notAccepted[[2]uint64{obEcosystem, 20}] = true
		}, gftypes.ErrGFNotAccepted},
		{"ecosystem bar", func(f *fixture, _ exchangeIDs, _ *types.MsgRecordCredentialIssuance) {
			f.td.ecosystemBars[[2]uint64{obEcosystem, 20}] = true
		}, tdtypes.ErrEcosystemBarred},
		{"digest missing", func(_ *fixture, _ exchangeIDs, m *types.MsgRecordCredentialIssuance) { m.CredentialDigest = nil }, types.ErrInvalidExchange},
		{"digest under NO_DIGEST", func(f *fixture, _ exchangeIDs, _ *types.MsgRecordCredentialIssuance) {
			f.schema(func(cs *cstypes.CredentialSchema) {
				cs.CredentialAnchoring = cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_NO_DIGEST
			})
		}, types.ErrInvalidExchange},
		{"digest of another size", func(_ *fixture, _ exchangeIDs, m *types.MsgRecordCredentialIssuance) {
			m.CredentialDigest = bytes.Repeat([]byte{7}, 64)
		}, types.ErrInvalidExchange},
		{"valid until under DIGEST", func(_ *fixture, _ exchangeIDs, m *types.MsgRecordCredentialIssuance) {
			m.CredentialValidUntil = at(time.Hour)
		}, types.ErrInvalidExchange},
		{"valid until missing under REVOCABLE_DIGEST", func(f *fixture, _ exchangeIDs, _ *types.MsgRecordCredentialIssuance) {
			f.schema(func(cs *cstypes.CredentialSchema) {
				cs.CredentialAnchoring = cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST
			})
		}, types.ErrInvalidExchange},
		{"valid until not later than now", func(f *fixture, _ exchangeIDs, m *types.MsgRecordCredentialIssuance) {
			f.schema(func(cs *cstypes.CredentialSchema) {
				cs.CredentialAnchoring = cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST
			})
			m.CredentialValidUntil = at(0)
		}, types.ErrInvalidExchange},
		{"vua entry missing", func(_ *fixture, _ exchangeIDs, m *types.MsgRecordCredentialIssuance) {
			m.VuaIssuerAccreditationId = 99
		}, types.ErrAccreditationNotFound},
		{"vua entry of another role", func(_ *fixture, ids exchangeIDs, m *types.MsgRecordCredentialIssuance) {
			m.VuaIssuerAccreditationId = ids.grantor
		}, types.ErrInvalidAccreditation},
		{"vua entry expired", func(f *fixture, ids exchangeIDs, m *types.MsgRecordCredentialIssuance) {
			f.update(t, ids.vua, func(r *types.AccreditationRecord) { r.EffectiveUntil = testNow.Unix() })
			m.VuaIssuerAccreditationId = ids.vua
		}, types.ErrAccreditationNotFound},
		{"vua entry not effective", func(f *fixture, ids exchangeIDs, m *types.MsgRecordCredentialIssuance) {
			f.update(t, ids.vua, func(r *types.AccreditationRecord) { r.EffectiveFrom = unixAt(time.Hour) })
			m.VuaIssuerAccreditationId = ids.vua
		}, types.ErrNotEffective},
		{"funding account cannot pay", func(f *fixture, _ exchangeIDs, _ *types.MsgRecordCredentialIssuance) {
			f.ob.balances[applicantCorp.String()] = coins("119uvna")
		}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, ids := exchangeWorld(t)
			msg := issuanceMsg(ids.issuer)
			tc.setup(f, ids, msg)
			_, err := ms.RecordCredentialIssuance(f.ctx, msg)
			require.Error(t, err)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
			}
			require.Empty(t, lastEvent(f.ctx, types.EventTypeCredentialIssuance))
		})
	}
}

func TestRecordCredentialIssuance_MaxTrustFees(t *testing.T) {
	tests := []struct {
		name  string
		set   bool
		limit uint64
		err   error
	}{
		{"not given", false, 0, nil},
		{"below the fees", true, 99, types.ErrMaxTrustFees},
		{"equal to the fees", true, 100, nil},
		{"above the fees", true, 101, nil},
		{"zero is a limit", true, 0, types.ErrMaxTrustFees},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, ids := exchangeWorld(t)
			msg := issuanceMsg(ids.issuer)
			msg.MaxTrustFeesSet, msg.MaxTrustFees = tc.set, tc.limit
			_, err := ms.RecordCredentialIssuance(f.ctx, msg)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
				require.Empty(t, f.ob.debits)
				require.Empty(t, f.minted())
				require.Empty(t, f.ob.vsSpent)
				return
			}
			require.NoError(t, err)
			require.Len(t, f.ob.debits, 1)
		})
	}
}

// With nothing to pay, a limit of 0 holds.
func TestRecordCredentialIssuance_MaxTrustFeesWithoutFees(t *testing.T) {
	f, ms, ids := exchangeWorld(t)
	f.update(t, ids.root, func(r *types.AccreditationRecord) { r.IssuanceFees = 0 })
	msg := issuanceMsg(ids.issuer)
	msg.MaxTrustFeesSet = true
	_, err := ms.RecordCredentialIssuance(f.ctx, msg)
	require.NoError(t, err)
}

// The fees are compared in the pricing asset before any conversion, after the
// discount, each share rounded down: two fees of 5 at a discount of 0.5 are 2 each.
func TestRecordCredentialPresentation_MaxTrustFees(t *testing.T) {
	tests := []struct {
		name  string
		limit uint64
		err   error
	}{
		{"above the sum", 5, nil},
		{"equal to the sum of the rounded shares", 4, nil},
		{"below the sum of the rounded shares", 3, types.ErrMaxTrustFees},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, ids := exchangeWorld(t)
			f.update(t, ids.root, func(r *types.AccreditationRecord) { r.VerificationFees = 5 })
			f.update(t, ids.grantor, func(r *types.AccreditationRecord) { r.VerificationFees = 5 })
			f.update(t, ids.issuer, func(r *types.AccreditationRecord) { r.VerificationFees = 0 })
			f.update(t, ids.verifier, func(r *types.AccreditationRecord) { r.VerificationFeeDiscount = rate(t, "0.5") })
			msg := presentationMsg(ids)
			msg.MaxTrustFeesSet, msg.MaxTrustFees = true, tc.limit
			_, err := ms.RecordCredentialPresentation(f.ctx, msg)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
				require.Empty(t, f.ob.debits)
				return
			}
			require.NoError(t, err)
			require.Len(t, f.ob.debits, 1)
		})
	}
}

// The limit is compared in the pricing asset before any conversion: the rate
// does not move the sum, and a limit exceeded is reported before a rate failure.
func TestRecordCredentialIssuance_MaxTrustFeesBeforeTheConversion(t *testing.T) {
	f, ms, ids := exchangeWorld(t)
	f.schema(func(cs *cstypes.CredentialSchema) {
		cs.PricingAssetType, cs.PricingAsset = cstypes.PricingAssetType_FIAT, "USD"
	})
	msg := issuanceMsg(ids.issuer)
	msg.MaxTrustFeesSet, msg.MaxTrustFees = true, 100
	_, err := ms.RecordCredentialIssuance(f.ctx, msg)
	require.NoError(t, err)

	f.ob.priceErr = xrtypes.ErrExchangeRateExpired
	msg.MaxTrustFees = 99
	_, err = ms.RecordCredentialIssuance(f.ctx, msg)
	require.ErrorIs(t, err, types.ErrMaxTrustFees)
	msg.MaxTrustFees = 100
	_, err = ms.RecordCredentialIssuance(f.ctx, msg)
	require.ErrorIs(t, err, xrtypes.ErrExchangeRateExpired)
}

func TestRecordCredentialPresentation(t *testing.T) {
	f, ms, ids := exchangeWorld(t)
	root, issuer, payer := f.ob.balance(validatorCorp), f.ob.balance(applicantCorp), f.ob.balance(thirdCorp)
	msg := presentationMsg(ids)
	msg.VuaIssuerAccreditationId = ids.vua
	_, err := ms.RecordCredentialPresentation(f.ctx, msg)
	require.NoError(t, err)

	// Issuer 40, grantor 30 and root 50, 20% deposit-bound each; 5% of each to
	// the vua vendor, 1 of its 5 deposit-bound.
	require.Equal(t, []debit{{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION, coins("149uvna")}}, f.ob.debits)
	require.Equal(t, coins("68uvna"), f.ob.balance(validatorCorp).Sub(root...))
	require.Equal(t, coins("32uvna"), f.ob.balance(applicantCorp).Sub(issuer...))
	require.Equal(t, coins("100uvna"), payer.Sub(f.ob.balance(thirdCorp)...))
	require.Equal(t, []string{
		mintOf(part(1, obSchema, tdtypes.AccreditationRole_ECOSYSTEM), 10, thirdCorp),
		mintOf(part(2, obSchema, tdtypes.AccreditationRole_ISSUER), 8, thirdCorp),
		mintOf(part(1, obSchema, tdtypes.AccreditationRole_VERIFIER_GRANTOR), 6, thirdCorp),
		mintOf(part(1, obSchema+1, tdtypes.AccreditationRole_ISSUER), 1, thirdCorp),
		mintOf(part(3, obSchema, tdtypes.AccreditationRole_VERIFIER), 24, thirdCorp),
	}, f.minted())
	require.Equal(t, coins("149uvna"), f.ob.vsSpent[3])
	require.Equal(t, map[string]string{
		"module": types.ModuleName, "exchange_id": exchangeID, "schema_id": id(obSchema),
		"verifier_accreditation_id": id(ids.verifier), "issuer_accreditation_id": id(ids.issuer),
		"vua_issuer_accreditation_id": id(ids.vua), "now": testNow.Format(time.RFC3339),
	}, lastEvent(f.ctx, types.EventTypeCredentialPresentation))
}

func TestRecordCredentialPresentation_VerifierDiscount(t *testing.T) {
	f, ms, ids := exchangeWorld(t)
	f.update(t, ids.verifier, func(r *types.AccreditationRecord) { r.VerificationFeeDiscount = rate(t, "0.25") })
	_, err := ms.RecordCredentialPresentation(f.ctx, presentationMsg(ids))
	require.NoError(t, err)
	// 30, 22 and 37 after the discount: 6, 4 and 7 deposit-bound per side.
	require.Equal(t, coins("106uvna"), f.ob.debits[0].totals)
}

func TestRecordCredentialPresentation_OddAmounts(t *testing.T) {
	tests := []struct {
		name                     string
		assetType                cstypes.PricingAssetType
		asset                    string
		totals, toRoot, toIssuer string
		mints                    []int64
	}{
		// 53, 28 and 23 after the 0.3 discount; 5 reward, 1 of it deposit-bound.
		{"native", cstypes.PricingAssetType_COIN, "uvna", "128uvna", "66uvna", "23uvna", []int64{10, 5, 4, 1, 19}},
		// The discounted shares priced at 159, 84 and 69uvna; 43, 23 and 19uatom paid.
		{"another coin", cstypes.PricingAssetType_COIN, "uatom", "85uatom,140uvna", "62uatom,16uvna", "23uatom", []int64{31, 16, 13, 4, 60}},
		{"fiat", cstypes.PricingAssetType_FIAT, "USD", "243uvna", "28uvna", "", []int64{53, 28, 23, 7, 104}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, ids := exchangeWorld(t)
			f.schema(func(cs *cstypes.CredentialSchema) { cs.PricingAssetType, cs.PricingAsset = tc.assetType, tc.asset })
			f.update(t, ids.root, func(r *types.AccreditationRecord) { r.VerificationFees = 77 })
			f.update(t, ids.issuer, func(r *types.AccreditationRecord) { r.VerificationFees = 41 })
			f.update(t, ids.grantor, func(r *types.AccreditationRecord) { r.VerificationFees = 33 })
			f.update(t, ids.verifier, func(r *types.AccreditationRecord) { r.VerificationFeeDiscount = rate(t, "0.3") })
			f.update(t, ids.vua, func(r *types.AccreditationRecord) { r.VuaRewardRate = &types.Rate{Value: rate(t, "0.07")} })
			root, issuer := f.ob.balance(validatorCorp), f.ob.balance(applicantCorp)
			msg := presentationMsg(ids)
			msg.VuaIssuerAccreditationId = ids.vua
			_, err := ms.RecordCredentialPresentation(f.ctx, msg)
			require.NoError(t, err)
			require.Equal(t, coins(tc.totals), f.ob.debits[0].totals)
			require.Equal(t, coins(tc.totals), f.ob.vsSpent[3])
			require.Equal(t, coins(tc.toRoot), f.ob.balance(validatorCorp).Sub(root...))
			toIssuer := f.ob.balance(applicantCorp).Sub(issuer...)
			require.True(t, coins(tc.toIssuer).Equal(toIssuer), toIssuer.String())
			require.Equal(t, []string{
				mintOf(part(1, obSchema, tdtypes.AccreditationRole_ECOSYSTEM), tc.mints[0], thirdCorp),
				mintOf(part(2, obSchema, tdtypes.AccreditationRole_ISSUER), tc.mints[1], thirdCorp),
				mintOf(part(1, obSchema, tdtypes.AccreditationRole_VERIFIER_GRANTOR), tc.mints[2], thirdCorp),
				mintOf(part(1, obSchema+1, tdtypes.AccreditationRole_ISSUER), tc.mints[3], thirdCorp),
				mintOf(part(3, obSchema, tdtypes.AccreditationRole_VERIFIER), tc.mints[4], thirdCorp),
			}, f.minted())
		})
	}
}

func TestRecordCredentialPresentation_References(t *testing.T) {
	credential := func(f *fixture) {
		f.schema(func(cs *cstypes.CredentialSchema) {
			cs.VerifierOnboardingMode = cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL
		})
	}
	tests := []struct {
		name   string
		setup  func(*fixture, exchangeIDs, *types.MsgRecordCredentialPresentation)
		err    error
		totals string
	}{
		// Issuer 40 and root 50, no grantor.
		{"verifier without entry", func(f *fixture, _ exchangeIDs, m *types.MsgRecordCredentialPresentation) {
			credential(f)
			m.VerifierAccreditationId, m.VerifierVsId = 0, 5
		}, nil, "108uvna"},
		{"verifier without entry under an onboarding mode", func(_ *fixture, _ exchangeIDs, m *types.MsgRecordCredentialPresentation) {
			m.VerifierAccreditationId, m.VerifierVsId = 0, 5
		}, types.ErrInvalidExchange, ""},
		{"verifier service entry holding an active entry", func(f *fixture, _ exchangeIDs, m *types.MsgRecordCredentialPresentation) {
			credential(f)
			m.VerifierAccreditationId, m.VerifierVsId = 0, 3
		}, types.ErrInvalidExchange, ""},
		// Grantor 30 and root 50.
		{"issuer without entry", func(_ *fixture, _ exchangeIDs, m *types.MsgRecordCredentialPresentation) {
			m.IssuerAccreditationId, m.IssuerVsId = 0, 4
		}, nil, "96uvna"},
		{"issuer service entry holding an active entry", func(_ *fixture, _ exchangeIDs, m *types.MsgRecordCredentialPresentation) {
			m.IssuerAccreditationId, m.IssuerVsId = 0, 2
		}, types.ErrInvalidExchange, ""},
		{"issuer service entry missing", func(_ *fixture, _ exchangeIDs, m *types.MsgRecordCredentialPresentation) {
			m.IssuerAccreditationId, m.IssuerVsId = 0, 9
		}, vstypes.ErrVerifiableServiceNotFound, ""},
		// A barred issuer entry is referenced but not paid: grantor 30 and root 50.
		{"barred issuer entry", func(f *fixture, _ exchangeIDs, _ *types.MsgRecordCredentialPresentation) {
			f.td.barredCo[20] = true
		}, nil, "96uvna"},
		{"issuer entry not yet effective", func(f *fixture, ids exchangeIDs, _ *types.MsgRecordCredentialPresentation) {
			f.update(t, ids.issuer, func(r *types.AccreditationRecord) { r.EffectiveFrom = unixAt(time.Hour) })
		}, types.ErrNotEffective, ""},
		{"issuer entry expired", func(f *fixture, ids exchangeIDs, _ *types.MsgRecordCredentialPresentation) {
			f.update(t, ids.issuer, func(r *types.AccreditationRecord) { r.EffectiveUntil = testNow.Unix() })
		}, types.ErrAccreditationNotFound, ""},
		{"issuer entry of another schema", func(_ *fixture, ids exchangeIDs, m *types.MsgRecordCredentialPresentation) {
			m.IssuerAccreditationId = ids.vua
		}, types.ErrInvalidAccreditation, ""},
		{"verifier entry not active", func(f *fixture, ids exchangeIDs, _ *types.MsgRecordCredentialPresentation) {
			f.update(t, ids.verifier, func(r *types.AccreditationRecord) { r.EffectiveFrom = unixAt(time.Hour) })
		}, types.ErrAccreditationNotActive, ""},
		{"presentation digest required", func(f *fixture, _ exchangeIDs, _ *types.MsgRecordCredentialPresentation) {
			f.schema(func(cs *cstypes.CredentialSchema) { cs.PresentationValidityPeriod = 3600 })
		}, types.ErrInvalidExchange, ""},
		{"presentation digest of another size", func(_ *fixture, _ exchangeIDs, m *types.MsgRecordCredentialPresentation) {
			m.PresentationDigest = digest48[:32]
		}, types.ErrInvalidExchange, ""},
		{"presentation digest", func(f *fixture, _ exchangeIDs, m *types.MsgRecordCredentialPresentation) {
			f.schema(func(cs *cstypes.CredentialSchema) { cs.PresentationValidityPeriod = 3600 })
			m.PresentationDigest = digest48
		}, nil, "144uvna"},
		{"governance framework not accepted", func(f *fixture, _ exchangeIDs, _ *types.MsgRecordCredentialPresentation) {
			f.ob.notAccepted[[2]uint64{obEcosystem, 30}] = true
		}, gftypes.ErrGFNotAccepted, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, ms, ids := exchangeWorld(t)
			msg := presentationMsg(ids)
			tc.setup(f, ids, msg)
			_, err := ms.RecordCredentialPresentation(f.ctx, msg)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
				require.Empty(t, lastEvent(f.ctx, types.EventTypeCredentialPresentation))
				return
			}
			require.NoError(t, err)
			require.Equal(t, coins(tc.totals), f.ob.debits[0].totals)
			ev := lastEvent(f.ctx, types.EventTypeCredentialPresentation)
			if len(msg.PresentationDigest) > 0 {
				require.Equal(t, base64.StdEncoding.EncodeToString(msg.PresentationDigest), ev["presentation_digest"])
			}
			if msg.VerifierVsId != 0 {
				require.Equal(t, id(msg.VerifierVsId), ev["verifier_vs_id"])
			}
		})
	}
}

func TestFindBeneficiaries(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*fixture, exchangeIDs)
		req   func(exchangeIDs) *types.QueryFindBeneficiariesRequest
		want  func(exchangeIDs) []uint64
		code  codes.Code
	}{
		{"issuance", nil, func(ids exchangeIDs) *types.QueryFindBeneficiariesRequest {
			return &types.QueryFindBeneficiariesRequest{SchemaId: obSchema, IssuerAccreditationId: ids.issuer}
		}, func(ids exchangeIDs) []uint64 { return []uint64{ids.root} }, codes.OK},
		{"issuance by service entry", nil, func(ids exchangeIDs) *types.QueryFindBeneficiariesRequest {
			return &types.QueryFindBeneficiariesRequest{SchemaId: obSchema, IssuerVsId: 4}
		}, func(ids exchangeIDs) []uint64 { return []uint64{ids.root} }, codes.OK},
		{"presentation", nil, presentationReq, func(ids exchangeIDs) []uint64 {
			return []uint64{ids.root, ids.issuer, ids.grantor}
		}, codes.OK},
		{"presentation to a verifiable user agent", nil, func(ids exchangeIDs) *types.QueryFindBeneficiariesRequest {
			return &types.QueryFindBeneficiariesRequest{SchemaId: obSchema, Verification: true, IssuerAccreditationId: ids.issuer}
		}, func(ids exchangeIDs) []uint64 { return []uint64{ids.root, ids.issuer} }, codes.OK},
		{"barred grantor", func(f *fixture, _ exchangeIDs) {
			f.td.barredP[part(1, obSchema, tdtypes.AccreditationRole_VERIFIER_GRANTOR)] = true
		}, presentationReq, func(ids exchangeIDs) []uint64 { return []uint64{ids.root, ids.issuer} }, codes.OK},
		{"barred root", func(f *fixture, _ exchangeIDs) {
			f.td.barredP[part(1, obSchema, tdtypes.AccreditationRole_ECOSYSTEM)] = true
		}, presentationReq, func(ids exchangeIDs) []uint64 { return []uint64{ids.issuer, ids.grantor} }, codes.OK},
		{"future issuer entry", func(f *fixture, ids exchangeIDs) {
			f.update(t, ids.issuer, func(r *types.AccreditationRecord) { r.EffectiveFrom = unixAt(time.Hour) })
		}, presentationReq, func(ids exchangeIDs) []uint64 {
			return []uint64{ids.root, ids.issuer, ids.grantor}
		}, codes.OK},
		{"walk stops at a deleted validator", func(f *fixture, ids exchangeIDs) {
			_, err := f.keeper.DeleteAccreditation(f.ctx, ids.grantor)
			require.NoError(t, err)
		}, presentationReq, func(ids exchangeIDs) []uint64 { return []uint64{ids.root, ids.issuer} }, codes.OK},
		{"walk stops at an expired validator", func(f *fixture, ids exchangeIDs) {
			f.update(t, ids.grantor, func(r *types.AccreditationRecord) { r.EffectiveUntil = testNow.Unix() })
		}, presentationReq, func(ids exchangeIDs) []uint64 { return []uint64{ids.root, ids.issuer} }, codes.OK},
		{"two issuer references", nil, func(ids exchangeIDs) *types.QueryFindBeneficiariesRequest {
			return &types.QueryFindBeneficiariesRequest{SchemaId: obSchema, IssuerAccreditationId: ids.issuer, IssuerVsId: 4}
		}, nil, codes.InvalidArgument},
		{"verifier reference in an issuance", nil, func(ids exchangeIDs) *types.QueryFindBeneficiariesRequest {
			return &types.QueryFindBeneficiariesRequest{SchemaId: obSchema, IssuerAccreditationId: ids.issuer, VerifierVsId: 5}
		}, nil, codes.InvalidArgument},
		{"verifier not active", func(f *fixture, ids exchangeIDs) {
			f.update(t, ids.verifier, func(r *types.AccreditationRecord) { r.EffectiveFrom = unixAt(time.Hour) })
		}, presentationReq, nil, codes.InvalidArgument},
		{"issuer of another schema", nil, func(ids exchangeIDs) *types.QueryFindBeneficiariesRequest {
			return &types.QueryFindBeneficiariesRequest{SchemaId: obSchema, IssuerAccreditationId: ids.vua}
		}, nil, codes.InvalidArgument},
		{"issuer missing", nil, func(exchangeIDs) *types.QueryFindBeneficiariesRequest {
			return &types.QueryFindBeneficiariesRequest{SchemaId: obSchema, IssuerAccreditationId: 99}
		}, nil, codes.NotFound},
		{"presentation by service entries", nil, func(exchangeIDs) *types.QueryFindBeneficiariesRequest {
			return &types.QueryFindBeneficiariesRequest{SchemaId: obSchema, Verification: true, IssuerVsId: 4, VerifierVsId: 5}
		}, func(ids exchangeIDs) []uint64 { return []uint64{ids.root} }, codes.OK},
		{"issuer service entry listing an entry awaiting the sweep", func(f *fixture, ids exchangeIDs) {
			due := validated(4, obSchema, tdtypes.AccreditationRole_ISSUER, testNow.Unix())
			due.ValidatorAccreditationId = ids.root
			f.add(t, due)
		}, func(exchangeIDs) *types.QueryFindBeneficiariesRequest {
			return &types.QueryFindBeneficiariesRequest{SchemaId: obSchema, IssuerVsId: 4}
		}, func(ids exchangeIDs) []uint64 { return []uint64{ids.root} }, codes.OK},
		{"issuer service entry missing", nil, func(exchangeIDs) *types.QueryFindBeneficiariesRequest {
			return &types.QueryFindBeneficiariesRequest{SchemaId: obSchema, IssuerVsId: 9}
		}, nil, codes.NotFound},
		{"issuer service entry holding an active entry", nil, func(exchangeIDs) *types.QueryFindBeneficiariesRequest {
			return &types.QueryFindBeneficiariesRequest{SchemaId: obSchema, IssuerVsId: 2}
		}, nil, codes.InvalidArgument},
		{"verifier service entry missing", nil, func(ids exchangeIDs) *types.QueryFindBeneficiariesRequest {
			return &types.QueryFindBeneficiariesRequest{SchemaId: obSchema, Verification: true, IssuerAccreditationId: ids.issuer, VerifierVsId: 9}
		}, nil, codes.NotFound},
		{"verifier service entry holding an active entry", nil, func(ids exchangeIDs) *types.QueryFindBeneficiariesRequest {
			return &types.QueryFindBeneficiariesRequest{SchemaId: obSchema, Verification: true, IssuerAccreditationId: ids.issuer, VerifierVsId: 3}
		}, nil, codes.InvalidArgument},
		{"schema missing", nil, func(ids exchangeIDs) *types.QueryFindBeneficiariesRequest {
			return &types.QueryFindBeneficiariesRequest{SchemaId: 99, IssuerAccreditationId: ids.issuer}
		}, nil, codes.NotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, _, ids := exchangeWorld(t)
			if tc.setup != nil {
				tc.setup(f, ids)
			}
			res, err := keeper.NewQueryServerImpl(f.keeper).FindBeneficiaries(f.ctx, tc.req(ids))
			if tc.code != codes.OK {
				require.Equal(t, tc.code, status.Code(err), err)
				return
			}
			require.NoError(t, err)
			var got []uint64
			for _, a := range res.Accreditations {
				got = append(got, a.Id)
			}
			require.Equal(t, tc.want(ids), got)
		})
	}
}

func presentationReq(ids exchangeIDs) *types.QueryFindBeneficiariesRequest {
	return &types.QueryFindBeneficiariesRequest{
		SchemaId: obSchema, Verification: true, IssuerAccreditationId: ids.issuer, VerifierAccreditationId: ids.verifier,
	}
}
