package app_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/log/v2"
	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/baseapp"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/app"
	"github.com/verana-labs/verana-node/util/events"
	ackeeper "github.com/verana-labs/verana-node/x/ac/keeper"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	dekeeper "github.com/verana-labs/verana-node/x/de/keeper"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dikeeper "github.com/verana-labs/verana-node/x/di/keeper"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdkeeper "github.com/verana-labs/verana-node/x/td/keeper"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vskeeper "github.com/verana-labs/verana-node/x/vs/keeper"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

const genesisJSONSchema = `{
  "$id": "vpr:verana:council-test:cs:ID",
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "ExampleCredential",
  "description": "ExampleCredential using JsonSchema",
  "type": "object",
  "properties": {
    "credentialSubject": {
      "type": "object",
      "properties": {"id": {"type": "string", "format": "uri"}},
      "required": ["id"]
    }
  }
}`

func genesisSchema(id uint64, roots ...uint64) cstypes.CredentialSchema {
	created := genesisTime.Add(time.Second)
	return cstypes.CredentialSchema{
		Id: id, EcosystemId: 1, Created: created, JsonSchema: strings.Replace(genesisJSONSchema, "cs:ID", fmt.Sprintf("cs:%d", id), 1),
		IssuerGrantorAccreditationValidityPeriod: 365, VerifierGrantorAccreditationValidityPeriod: 365,
		IssuerAccreditationValidityPeriod: 180, VerifierAccreditationValidityPeriod: 180, HolderAccreditationValidityPeriod: 180,
		IssuerOnboardingMode:       cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		VerifierOnboardingMode:     cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		HolderOnboardingMode:       cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS,
		SubjectKind:                cstypes.SubjectKind_SUBJECT_KIND_SERVICE,
		PresentationMode:           cstypes.PresentationMode_PRESENTATION_MODE_ON_REQUEST,
		CredentialFormat:           cstypes.CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD,
		CredentialAnchoring:        cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_DIGEST,
		PresentationValidityPeriod: 24 * time.Hour, PricingAssetType: cstypes.PricingAssetType_COIN, PricingAsset: tdtypes.BondDenom,
		DigestAlgorithm: "sha384", RootAccreditationIds: roots,
	}
}

func dec(v int64) math.LegacyDec { return math.LegacyNewDec(v) }

// entityGenesis adds consistent entities across modules: ecosystems 1 and 2 of corporation 1, schema 1 with root
// entry 1 of corporation 1, entry 2 of corporation 2 pending with 3000uvna escrowed, their deposits (the second barred
// in ecosystem 1), corporation 1's trust deposit, a sponsorship 1 → 2, a fee grant of 1 to a member and a digest.
func entityGenesis(t *testing.T, a *app.App, gs map[string]json.RawMessage, c []corp) {
	t.Helper()
	t1 := genesisTime.Add(time.Second)
	mutate(t, a, gs, ectypes.ModuleName, func(g *ectypes.GenesisState) {
		g.Ecosystems = []ectypes.Ecosystem{
			{Id: 1, VsId: 1, Language: "en", Created: genesisTime, ActiveVersion: 1},
			{Id: 2, VsId: 1, Language: "en", Created: genesisTime, ActiveVersion: 1},
		}
		g.Counters = []ectypes.Counter{{EntityType: "ec", Value: 2}}
	})
	mutate(t, a, gs, cstypes.ModuleName, func(g *cstypes.GenesisState) {
		g.CredentialSchemas = []cstypes.CredentialSchema{genesisSchema(1, 1)}
		g.SchemaCounter = 1
	})
	mutate(t, a, gs, actypes.ModuleName, func(g *actypes.GenesisState) {
		g.Accreditations = []actypes.Accreditation{
			{Id: 1, SchemaId: 1, Role: tdtypes.AccreditationRole_ECOSYSTEM, VsId: 1, Created: t1, EffectiveFrom: &t1,
				OnboardingState: actypes.OnboardingState_VALIDATED, OnboardingLastStateChange: t1},
			{Id: 2, SchemaId: 1, Role: tdtypes.AccreditationRole_ISSUER_GRANTOR, VsId: 2, Created: t1, ValidatorAccreditationId: 1,
				OnboardingState: actypes.OnboardingState_PENDING, OnboardingLastStateChange: t1,
				OnboardingFees: 1000, OnboardingDeposit: 2000, OnboardingFundingAccount: c[1].member().String()},
		}
		g.NextAccreditationId = 3
	})
	mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) {
		g.TrustDeposits = []tdtypes.TrustDeposit{{CorporationId: 1, Tu: dec(5), FiatCost: dec(7), UnrepaidSlash: dec(0), UnrepaidFiat: dec(0)}}
		g.ParticipationTrustDeposits = []tdtypes.ParticipationTrustDeposit{
			{VsId: 1, SchemaId: 1, Role: tdtypes.AccreditationRole_ECOSYSTEM, Tu: dec(5), FiatCost: dec(7), UnrepaidSlash: dec(0), UnrepaidFiat: dec(0), AccreditationIds: []uint64{1}},
			{VsId: 2, SchemaId: 1, Role: tdtypes.AccreditationRole_ISSUER_GRANTOR, Tu: dec(0), FiatCost: dec(0), UnrepaidSlash: dec(0), UnrepaidFiat: dec(0), Excluded: true, AccreditationIds: []uint64{2}},
		}
		g.EcosystemBars = []tdtypes.EcosystemBar{{EcosystemId: 1, CorporationId: 2, Participations: []tdtypes.Participation{{VsId: 2, SchemaId: 1, Role: tdtypes.AccreditationRole_ISSUER_GRANTOR}}}}
	})
	mutate(t, a, gs, detypes.ModuleName, func(g *detypes.GenesisState) {
		g.Sponsorships = []detypes.Sponsorship{{SponsorCorporationId: 1, SponsoredCorporationId: 2, Created: t1}}
		g.FeeGrants = []detypes.FeeGrant{{GrantorCorporationId: 1, Grantee: c[2].member().String(), MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM}}}
	})
	mutate(t, a, gs, ditypes.ModuleName, func(g *ditypes.GenesisState) {
		g.Digests = []ditypes.Digest{{Digest: make([]byte, 48), VsId: 2, SchemaId: 1, Created: t1}}
	})
	setEscrow(t, a, gs, 3000)
}

// setEscrow gives the ac escrow account amount uvna and keeps vna_total_supply the supply.
func setEscrow(t *testing.T, a *app.App, gs map[string]json.RawMessage, amount int64) {
	t.Helper()
	escrow := authtypes.NewModuleAddress(actypes.ModuleName).String()
	mutate(t, a, gs, banktypes.ModuleName, func(g *banktypes.GenesisState) {
		kept := g.Balances[:0]
		for _, b := range g.Balances {
			if b.Address != escrow {
				kept = append(kept, b)
			}
		}
		g.Balances = kept
		if amount > 0 {
			g.Balances = append(g.Balances, banktypes.Balance{Address: escrow, Coins: uvna(amount)})
		}
		g.Supply = nil
	})
	app.SetGenesisTotalSupply(a.AppCodec(), gs)
}

func TestInitChain_ChecksEntitiesAcrossModules(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*testing.T, *app.App, map[string]json.RawMessage, []corp)
		err    string
	}{
		{"consistent", func(*testing.T, *app.App, map[string]json.RawMessage, []corp) {}, ""},
		{"escrow account holds more", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			setEscrow(t, a, gs, 3001)
		}, ""},
		{"schema of a missing ecosystem", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, cstypes.ModuleName, func(g *cstypes.GenesisState) { g.CredentialSchemas[0].EcosystemId = 3 })
		}, "credential schema 1: ecosystem 3: ecosystem not found"},
		{"entry of a missing schema", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, actypes.ModuleName, func(g *actypes.GenesisState) { g.Accreditations[1].SchemaId = 7 })
		}, "accreditation 2: credential schema 7: credential schema not found"},
		{"entry of a missing service entry", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, actypes.ModuleName, func(g *actypes.GenesisState) { g.Accreditations[1].VsId = 99 })
		}, "accreditation 2: id 99: verifiable service not found"},
		{"root list names a missing entry", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, cstypes.ModuleName, func(g *cstypes.GenesisState) { g.CredentialSchemas[0].RootAccreditationIds = []uint64{1, 99} })
		}, "credential schema 1 lists root_accreditation_ids [1 99], its ECOSYSTEM entries are [1]"},
		{"root entry not listed", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, cstypes.ModuleName, func(g *cstypes.GenesisState) { g.CredentialSchemas[0].RootAccreditationIds = nil })
		}, "credential schema 1 lists root_accreditation_ids [], its ECOSYSTEM entries are [1]"},
		{"escrow not held", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			setEscrow(t, a, gs, 2999)
		}, "its pending entries escrow 3000uvna: insufficient funds"},
		{"deposit of a missing service entry", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) {
				g.ParticipationTrustDeposits = append(g.ParticipationTrustDeposits, tdtypes.ParticipationTrustDeposit{VsId: 99, SchemaId: 1, Role: tdtypes.AccreditationRole_ISSUER,
					Tu: dec(0), FiatCost: dec(1), UnrepaidSlash: dec(0), UnrepaidFiat: dec(0)})
			})
		}, "id 99: verifiable service not found"},
		{"deposit of a missing schema", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) {
				g.ParticipationTrustDeposits = append(g.ParticipationTrustDeposits, tdtypes.ParticipationTrustDeposit{VsId: 1, SchemaId: 9, Role: tdtypes.AccreditationRole_ISSUER,
					Tu: dec(0), FiatCost: dec(1), UnrepaidSlash: dec(0), UnrepaidFiat: dec(0)})
			})
		}, "credential schema not found"},
		{"deposit lists a missing entry", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.ParticipationTrustDeposits[0].AccreditationIds = []uint64{1, 42} })
		}, "lists accreditation 42: accreditation not found"},
		{"entry listed by another deposit", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) {
				g.ParticipationTrustDeposits[0].AccreditationIds = []uint64{1, 2}
				g.ParticipationTrustDeposits[1].AccreditationIds = nil
			})
		}, "accreditation 2 is not an entry of"},
		{"entry listed by two deposits", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.ParticipationTrustDeposits[0].AccreditationIds = []uint64{1, 2} })
		}, "accreditation 2 is listed by"},
		{"trust deposit fiat cost above its parts", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.TrustDeposits[0].FiatCost = dec(8) })
		}, "are not the sums"},
		{"trust deposit above its parts", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.TrustDeposits[0].Tu = dec(6) })
		}, "corporation 1: tu 6.000000000000000000 + unrepaid_slash 0.000000000000000000 and fiat_cost"},
		{"parts without a trust deposit", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.TrustDeposits = nil })
		}, "corporation 1 has no trust deposit"},
		{"trust deposit of a missing corporation", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) {
				g.TrustDeposits = append(g.TrustDeposits, tdtypes.TrustDeposit{CorporationId: 99, Tu: dec(0), FiatCost: dec(0), UnrepaidSlash: dec(0), UnrepaidFiat: dec(0), Excluded: true})
			})
		}, "trust deposit of corporation 99: corporation not found"},
		{"bar under another corporation", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.EcosystemBars[0].CorporationId = 1 })
		}, "ecosystem bar (1, 1) lists"},
		{"bar under another ecosystem", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, tdtypes.ModuleName, func(g *tdtypes.GenesisState) { g.EcosystemBars[0].EcosystemId = 2 })
		}, "ecosystem bar (2, 2) lists"},
		{"sponsorship of a missing corporation", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, detypes.ModuleName, func(g *detypes.GenesisState) { g.Sponsorships[0].SponsoredCorporationId = 99 })
		}, "sponsorship (1, 99): corporation 99: corporation not found"},
		{"sponsorship by a missing corporation", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, detypes.ModuleName, func(g *detypes.GenesisState) { g.Sponsorships[0].SponsorCorporationId = 99 })
		}, "sponsorship (99, 2): corporation 99: corporation not found"},
		{"fee grant on the slot of a sponsorship", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, c []corp) {
			mutate(t, a, gs, detypes.ModuleName, func(g *detypes.GenesisState) { g.FeeGrants[0].Grantee = c[1].policy.String() })
		}, "the policy_address of sponsored corporation 2"},
		{"fee grant on the slot of a sponsorship, upper case", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, c []corp) {
			mutate(t, a, gs, detypes.ModuleName, func(g *detypes.GenesisState) { g.FeeGrants[0].Grantee = strings.ToUpper(c[1].policy.String()) })
		}, "the policy_address of sponsored corporation 2"},
		{"ended fee grant on the slot of a sponsorship", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, c []corp) {
			ended := genesisTime.Add(-time.Hour)
			mutate(t, a, gs, detypes.ModuleName, func(g *detypes.GenesisState) {
				g.FeeGrants[0].Grantee, g.FeeGrants[0].Expiration = c[1].policy.String(), &ended
			})
		}, ""},
		{"live fee grant on the slot of a sponsorship", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, c []corp) {
			live := genesisTime.Add(time.Hour)
			mutate(t, a, gs, detypes.ModuleName, func(g *detypes.GenesisState) {
				g.FeeGrants[0].Grantee, g.FeeGrants[0].Expiration = c[1].policy.String(), &live
			})
		}, "the policy_address of sponsored corporation 2"},
		{"renewing fee grant on the slot of a sponsorship", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, c []corp) {
			ended, period := genesisTime.Add(-time.Hour), 24*time.Hour
			mutate(t, a, gs, detypes.ModuleName, func(g *detypes.GenesisState) {
				g.FeeGrants[0].Grantee, g.FeeGrants[0].Expiration, g.FeeGrants[0].Period = c[1].policy.String(), &ended, &period
			})
		}, "the policy_address of sponsored corporation 2"},
		{"digest of a missing service entry", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, ditypes.ModuleName, func(g *ditypes.GenesisState) { g.Digests[0].VsId = 99 })
		}, "id 99: verifiable service not found"},
		{"digest of a missing schema", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, ditypes.ModuleName, func(g *ditypes.GenesisState) { g.Digests[0].SchemaId = 99 })
		}, "credential schema 99: credential schema not found"},
		{"direct notarization", func(t *testing.T, a *app.App, gs map[string]json.RawMessage, _ []corp) {
			mutate(t, a, gs, ditypes.ModuleName, func(g *ditypes.GenesisState) { g.Digests[0].SchemaId = 0 })
		}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			gs, c := councilGenesis(t, a, 3)
			entityGenesis(t, a, gs, c)
			tc.mutate(t, a, gs, c)
			var err error
			require.NotPanics(t, func() { err = initChain(t, a, gs) })
			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.err)
			}
		})
	}
}

// x/vs InitGenesis refuses a configured VS account on the fee slot of a sponsorship; an unconfigured one is
// reachable (Grant Sponsorship, then Register with no message types).
func TestInitChain_VSAccountOnSponsorshipSlot(t *testing.T) {
	start := func(t *testing.T, msgTypes []detypes.MsgType) func() error {
		a := newTestApp(t)
		gs, c := councilGenesis(t, a, 3)
		entityGenesis(t, a, gs, c)
		withVerifiableServices(t, a, gs, vstypes.VerifiableService{CorporationId: 1, Vid: "did:web:slot.example",
			VsAccount: c[1].policy.String(), MsgTypes: msgTypes, Created: genesisTime})
		return func() error { return initChain(t, a, gs) }
	}
	require.NoError(t, start(t, nil)())

	run := start(t, []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST})
	var refused any
	func() {
		defer func() { refused = recover() }()
		_ = run()
	}()
	err, _ := refused.(error)
	require.ErrorIs(t, err, detypes.ErrSponsorshipSlotTaken)
}

// An export taken after the runtime wrote entities of every module the genesis cross-checks imports.
func TestExportImport_ModuleEntities(t *testing.T) {
	c, corps := seatedChain(t)
	a := c.app
	ctx := a.NewNextBlockContext(cmtproto.Header{ChainID: "council-test", Height: c.height + 1, Time: c.now})
	now := ctx.BlockTime()
	policy := func(i int) string { return corps[i].policy.String() }
	as := func(i int) sdk.Context { return events.WithProposalPolicy(ctx, corps[i].policy) }
	for i := range corps {
		require.NoError(t, a.BankKeeper.SendCoins(ctx, corps[i].member(), corps[i].policy, uvna(1e9)))
	}
	ecID, err := a.EcosystemKeeper.GetNextID(ctx, "ec")
	require.NoError(t, err)
	csID, err := a.CredentialschemaKeeper.GetNextID(ctx, "cs")
	require.NoError(t, err)
	require.Equal(t, [2]uint64{1, 1}, [2]uint64{ecID, csID})
	require.NoError(t, a.EcosystemKeeper.Ecosystem.Set(ctx, 1, ectypes.EcosystemRecord{VsId: 1, Created: now.Unix(), Language: "en", ActiveVersion: 1}))
	schema := genesisSchema(1)
	schema.Created = now
	schema.IssuerOnboardingMode = cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS
	schema.VerifierOnboardingMode = cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS
	require.NoError(t, a.CredentialschemaKeeper.SetCredentialSchema(ctx, schema))
	for _, co := range []uint64{2, 3} {
		require.NoError(t, a.GfKeeper.EcosystemAcceptances.Set(ctx, collections.Join(uint64(1), co),
			gftypes.EcosystemAcceptance{EcosystemId: 1, CorporationId: co, Version: 1, Accepted: now}))
	}
	rootID, err := a.AcKeeper.AddAccreditation(ctx, actypes.AccreditationRecord{
		SchemaId: 1, Role: tdtypes.AccreditationRole_ECOSYSTEM, VsId: 1, Created: now.Unix(), EffectiveFrom: now.Unix(),
		OnboardingState: actypes.OnboardingState_VALIDATED, OnboardingLastStateChange: now.Unix(), ValidationFees: 1000,
	})
	require.NoError(t, err)

	ac := ackeeper.NewMsgServerImpl(a.AcKeeper)
	issuer, err := ac.StartOnboarding(as(1), &actypes.MsgStartOnboarding{
		Corporation: policy(1), Signer: policy(1), Role: tdtypes.AccreditationRole_ISSUER, ValidatorAccreditationId: rootID, VsId: 2,
	})
	require.NoError(t, err)
	_, err = ac.ValidateOnboarding(as(0), &actypes.MsgValidateOnboarding{
		Corporation: policy(0), Signer: policy(0), Id: issuer.Id,
		IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec(),
	})
	require.NoError(t, err)
	_, err = ac.StartOnboarding(as(2), &actypes.MsgStartOnboarding{
		Corporation: policy(2), Signer: policy(2), Role: tdtypes.AccreditationRole_ISSUER, ValidatorAccreditationId: rootID, VsId: 3,
	})
	require.NoError(t, err)
	_, err = ac.SlashParticipationTrustDeposit(as(0), &actypes.MsgSlashParticipationTrustDeposit{
		Corporation: policy(0), Signer: policy(0), VsId: 2, SchemaId: 1, Role: tdtypes.AccreditationRole_ISSUER, Percent: math.LegacyMustNewDecFromStr("0.5"),
	})
	require.NoError(t, err)
	_, err = tdkeeper.NewMsgServerImpl(a.TrustdepositKeeper).SlashTrustDeposit(events.WithProposalPolicy(ctx, sdk.MustAccAddressFromBech32(app.CouncilAuthority)), &tdtypes.MsgSlashTrustDeposit{
		Signer: app.CouncilAuthority, CorporationId: 1, Percent: math.LegacyMustNewDecFromStr("0.5"),
	})
	require.NoError(t, err)
	_, err = dekeeper.NewMsgServerImpl(a.DeKeeper).GrantSponsorship(as(0), &detypes.MsgGrantSponsorship{
		Signer: policy(0), SponsoredCorporationId: 3, SpendLimit: uvna(1000),
	})
	require.NoError(t, err)
	period := time.Hour
	_, err = vskeeper.NewMsgServerImpl(a.VsKeeper).UpdateVerifiableService(as(0), &vstypes.MsgUpdateVerifiableService{
		Corporation: policy(0), Signer: policy(0), VsId: 1, VsAccount: corps[2].member().String(),
		VsAccountMsgTypes:   []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE},
		VsAccountSpendLimit: uvna(1000), VsAccountFeeSpendLimit: uvna(500), VsAccountPeriod: &period,
	})
	require.NoError(t, err)
	_, err = dikeeper.NewMsgServerImpl(a.DiKeeper).StoreDigest(as(1), &ditypes.MsgStoreDigest{
		Corporation: policy(1), Signer: policy(1), Digest: make([]byte, 48), VsId: 2,
	})
	require.NoError(t, err)
	c.block(t)

	ctx = a.NewContext(true)
	escrow, err := a.AcKeeper.PendingEscrow(ctx)
	require.NoError(t, err)
	require.False(t, escrow.IsZero())
	barred, err := a.TrustdepositKeeper.ParticipationBarred(ctx, tdtypes.Participation{VsId: 2, SchemaId: 1, Role: tdtypes.AccreditationRole_ISSUER})
	require.NoError(t, err)
	require.True(t, barred)
	debt, err := a.TrustdepositKeeper.OpenNetworkDebt(ctx, 1)
	require.NoError(t, err)
	require.True(t, debt)

	exported, err := a.ExportAppStateAndValidators(false, nil, nil)
	require.NoError(t, err)
	b := newTestApp(t)
	_, err = b.InitChain(&abci.RequestInitChain{
		ChainId: "council-test", AppStateBytes: exported.AppState, InitialHeight: exported.Height,
		ConsensusParams: &exported.ConsensusParams, Time: c.now,
	})
	require.NoError(t, err)
	(&liveChain{app: b, height: exported.Height - 1, now: c.now.Add(time.Second)}).block(t)
	ctx = b.NewContext(true)
	cs, err := b.CredentialschemaKeeper.CredentialSchema.Get(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, []uint64{rootID}, cs.RootAccreditationIds)
	for name, has := range map[string]func() (bool, error){
		"bar": func() (bool, error) {
			return b.TrustdepositKeeper.EcosystemBar.Has(ctx, collections.Join(uint64(1), uint64(2)))
		},
		"sponsorship": func() (bool, error) { return b.DeKeeper.Sponsorships.Has(ctx, collections.Join(uint64(1), uint64(3))) },
		"fee grant": func() (bool, error) {
			return b.DeKeeper.FeeGrants.Has(ctx, collections.Join(uint64(1), corps[2].member().String()))
		},
		"digest": func() (bool, error) { return b.DiKeeper.Digests.Has(ctx, make([]byte, 48)) },
	} {
		found, err := has()
		require.NoError(t, err, name)
		require.True(t, found, name)
	}
	escrowAfter, err := b.AcKeeper.PendingEscrow(ctx)
	require.NoError(t, err)
	require.Equal(t, escrow, escrowAfter)

	// another chain id: vpr_id and the stored $id stay
	stored, err := b.CredentialschemaKeeper.CredentialSchema.Get(ctx, 1)
	require.NoError(t, err)
	renamed, err := app.New(log.NewNopLogger(), dbm.NewMemDB(), true, simtestutil.NewAppOptionsWithFlagHome(t.TempDir()), baseapp.SetChainID("renamed-chain-9"))
	require.NoError(t, err)
	params := *simtestutil.DefaultConsensusParams
	params.Authority = nil
	_, err = renamed.InitChain(&abci.RequestInitChain{
		ChainId: "renamed-chain-9", AppStateBytes: exported.AppState, InitialHeight: exported.Height,
		ConsensusParams: &params, Time: c.now,
	})
	require.NoError(t, err)
	rctx := renamed.NewContext(false)
	vprID, err := renamed.GfKeeper.VprID(rctx)
	require.NoError(t, err)
	require.Equal(t, "council-test", vprID)
	got, err := renamed.CredentialschemaKeeper.CredentialSchema.Get(rctx, 1)
	require.NoError(t, err)
	require.Equal(t, stored.JsonSchema, got.JsonSchema)
	require.Contains(t, got.JsonSchema, `"$id": "vpr:verana:council-test:cs:1"`)
}
