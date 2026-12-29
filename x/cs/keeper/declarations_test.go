package keeper_test

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"testing"
	"time"

	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/cs/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
)

const declJSONSchema = `{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"d","type":"object","properties":{"name":{"type":"string"}}}`

type declFixture struct {
	ms        types.MsgServer
	ctx       sdk.Context
	corp      string
	delegate  string
	ecosystem uint64
}

func newDeclFixture(t *testing.T) (declFixture, func(id uint64) types.CredentialSchema) {
	k, ms, eco, ctx := setupMsgServer(t)
	corp := sdk.AccAddress([]byte("test_authority______")).String()
	f := declFixture{ms: ms, ctx: sdk.UnwrapSDKContext(ctx).WithBlockTime(time.Unix(1_700_000_000, 0)), corp: corp, delegate: sdk.AccAddress([]byte("test_delegate_______")).String()}
	f.ecosystem = eco.CreateMockEcosystem(corp)
	return f, func(id uint64) types.CredentialSchema {
		cs, err := k.GetCredentialSchemaById(f.ctx, id)
		require.NoError(t, err)
		return cs
	}
}

func (f declFixture) create(t *testing.T, mut func(*types.MsgCreateCredentialSchema)) (uint64, error) {
	msg := createMsg(f.corp, f.delegate, f.ecosystem, declJSONSchema, 365, 365, 180, 180, 180)
	if mut != nil {
		mut(msg)
	}
	if err := msg.ValidateBasic(); err != nil {
		return 0, err
	}
	resp, err := f.ms.CreateCredentialSchema(f.ctx, msg)
	if err != nil {
		return 0, err
	}
	return resp.Id, nil
}

func publicService(m *types.MsgCreateCredentialSchema) {
	m.PresentationMode = uint32(types.PresentationMode_PRESENTATION_MODE_PUBLIC)
}

func TestCreateCredentialSchema_StoresDeclarations(t *testing.T) {
	f, get := newDeclFixture(t)
	pvp := 48 * time.Hour
	id, err := f.create(t, func(m *types.MsgCreateCredentialSchema) {
		m.PresentationMode = uint32(types.PresentationMode_PRESENTATION_MODE_ON_APPROVAL)
		m.CredentialFormat = uint32(types.CredentialFormat_CREDENTIAL_FORMAT_SD_JWT)
		m.CredentialAnchoring = uint32(types.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST)
		m.PresentationValidityPeriod = &pvp
	})
	require.NoError(t, err)
	cs := get(id)
	require.False(t, cs.Archived)
	require.Equal(t, types.SubjectKind_SUBJECT_KIND_SERVICE, cs.SubjectKind)
	require.Equal(t, types.PresentationMode_PRESENTATION_MODE_ON_APPROVAL, cs.PresentationMode)
	require.Equal(t, types.CredentialFormat_CREDENTIAL_FORMAT_SD_JWT, cs.CredentialFormat)
	require.Equal(t, types.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST, cs.CredentialAnchoring)
	require.Equal(t, pvp, cs.PresentationValidityPeriod)
	require.Equal(t, "sha384", cs.DigestAlgorithm)

	attrs := eventAttrs(f.ctx, types.EventTypeCreateCredentialSchema)
	require.Equal(t, "1", attrs["schema_id"])
	require.Equal(t, f.ctx.BlockTime().UTC().Format(time.RFC3339), attrs["now"])
	require.Equal(t, cs.JsonSchema, attrs["json_schema"])
	require.NotContains(t, attrs, types.AttributeKeyCredentialAnchoring)
	require.NotContains(t, attrs, "msg")
}

func TestCreateCredentialSchema_RefusesNonIJSON(t *testing.T) {
	f, _ := newDeclFixture(t)
	_, err := f.create(t, func(m *types.MsgCreateCredentialSchema) {
		m.JsonSchema = `{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"d","type":"object","properties":{"name":{"type":"string","pattern":"^\ud800$"}}}`
	})
	require.ErrorIs(t, err, types.ErrInvalidJSONSchema)
	require.ErrorContains(t, err, "unpaired surrogate")
}

func TestCreateCredentialSchema_RefusesExhaustedCounter(t *testing.T) {
	k, ms, eco, ctx := setupMsgServer(t)
	corp := sdk.AccAddress([]byte("test_authority______")).String()
	delegate := sdk.AccAddress([]byte("test_delegate_______")).String()
	ecoID := eco.CreateMockEcosystem(corp)
	require.NoError(t, k.Counter.Set(ctx, "cs", math.MaxUint64-1))

	_, err := ms.CreateCredentialSchema(ctx, createMsg(corp, delegate, ecoID, declJSONSchema, 365, 365, 180, 180, 180))
	require.ErrorIs(t, err, types.ErrIDCounterExhausted)
	c, err := k.Counter.Get(ctx, "cs")
	require.NoError(t, err)
	require.Equal(t, uint64(math.MaxUint64-1), c)
}

func TestCreateCredentialSchema_AnonCredsDefaultsToNoDigest(t *testing.T) {
	f, get := newDeclFixture(t)
	id, err := f.create(t, func(m *types.MsgCreateCredentialSchema) {
		m.Signer = m.Corporation
		m.CredentialFormat = uint32(types.CredentialFormat_CREDENTIAL_FORMAT_ANONCREDS)
		m.CredentialAnchoring = 0
	})
	require.NoError(t, err)
	require.Equal(t, types.CredentialAnchoring_CREDENTIAL_ANCHORING_NO_DIGEST, get(id).CredentialAnchoring)
	attrs := eventAttrs(f.ctx, types.EventTypeCreateCredentialSchema)
	require.Equal(t, "CREDENTIAL_ANCHORING_NO_DIGEST", attrs[types.AttributeKeyCredentialAnchoring])
	require.Contains(t, attrs["msg"], `"credential_format":2`)
}

func TestCreateCredentialSchema_AnchoringRequired(t *testing.T) {
	f, _ := newDeclFixture(t)
	_, err := f.create(t, func(m *types.MsgCreateCredentialSchema) {
		m.CredentialFormat = uint32(types.CredentialFormat_CREDENTIAL_FORMAT_SD_JWT)
		m.CredentialAnchoring = 0
	})
	require.ErrorContains(t, err, "credential_anchoring is mandatory")
	_, err = f.create(t, func(m *types.MsgCreateCredentialSchema) {
		m.SubjectKind = uint32(types.SubjectKind_SUBJECT_KIND_PERSON)
		m.PresentationMode = 0
		m.HolderOnboardingMode = uint32(types.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS)
		m.CredentialFormat = uint32(types.CredentialFormat_CREDENTIAL_FORMAT_MDOC)
		m.CredentialAnchoring = 0
	})
	require.ErrorContains(t, err, "credential_anchoring is mandatory")
}

func TestCreateCredentialSchema_PresentationValidityPeriod(t *testing.T) {
	f, get := newDeclFixture(t)
	maxDays := types.DefaultParams().CredentialSchemaPresentationValidityPeriodMaxDays
	atMax := time.Duration(maxDays) * 24 * time.Hour
	overMax := atMax + time.Second

	id, err := f.create(t, func(m *types.MsgCreateCredentialSchema) { m.PresentationValidityPeriod = &atMax })
	require.NoError(t, err)
	require.Equal(t, atMax, get(id).PresentationValidityPeriod)

	id, err = f.create(t, nil)
	require.NoError(t, err)
	require.Zero(t, get(id).PresentationValidityPeriod)

	_, err = f.create(t, func(m *types.MsgCreateCredentialSchema) { m.PresentationValidityPeriod = &overMax })
	require.ErrorIs(t, err, types.ErrInvalidValidityPeriod)

	day := 24 * time.Hour
	_, err = f.create(t, func(m *types.MsgCreateCredentialSchema) {
		publicService(m)
		m.PresentationValidityPeriod = &day
	})
	require.ErrorContains(t, err, "must be 0 for a PUBLIC schema")
}

func TestCreateCredentialSchema_VerifierCredentialSchemas(t *testing.T) {
	f, _ := newDeclFixture(t)
	public, err := f.create(t, publicService)
	require.NoError(t, err)
	onRequest, err := f.create(t, nil)
	require.NoError(t, err)
	person, err := f.create(t, func(m *types.MsgCreateCredentialSchema) {
		m.SubjectKind = uint32(types.SubjectKind_SUBJECT_KIND_PERSON)
		m.PresentationMode = 0
		m.HolderOnboardingMode = uint32(types.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS)
	})
	require.NoError(t, err)

	credential := func(ids ...uint64) func(*types.MsgCreateCredentialSchema) {
		return func(m *types.MsgCreateCredentialSchema) {
			m.VerifierOnboardingMode = uint32(types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL)
			m.VerifierCredentialSchemaIds = ids
		}
	}
	_, err = f.create(t, credential(public))
	require.NoError(t, err)
	_, err = f.create(t, credential(public, onRequest))
	require.ErrorIs(t, err, types.ErrInvalidVerifierSchemas)
	_, err = f.create(t, credential(person))
	require.ErrorIs(t, err, types.ErrInvalidVerifierSchemas)
	_, err = f.create(t, credential(99))
	require.ErrorIs(t, err, types.ErrInvalidVerifierSchemas)
	_, err = f.create(t, credential(public, public))
	require.ErrorIs(t, err, types.ErrInvalidVerifierSchemas)
	_, err = f.create(t, credential())
	require.ErrorContains(t, err, "iff verifier_onboarding_mode is CREDENTIAL")

	_, err = f.ms.ArchiveCredentialSchema(f.ctx, &types.MsgArchiveCredentialSchema{Corporation: f.corp, Signer: f.delegate, Id: public, Archive: true})
	require.NoError(t, err)
	_, err = f.create(t, credential(public))
	require.ErrorContains(t, err, "is archived")
}

func TestUpdateCredentialSchema_MutableAttributes(t *testing.T) {
	f, get := newDeclFixture(t)
	day := 24 * time.Hour
	id, err := f.create(t, func(m *types.MsgCreateCredentialSchema) { m.PresentationValidityPeriod = &day })
	require.NoError(t, err)
	public, err := f.create(t, publicService)
	require.NoError(t, err)
	public2, err := f.create(t, publicService)
	require.NoError(t, err)
	credential, err := f.create(t, func(m *types.MsgCreateCredentialSchema) {
		m.VerifierOnboardingMode = uint32(types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL)
		m.VerifierCredentialSchemaIds = []uint64{public}
	})
	require.NoError(t, err)

	update := func(id uint64, mut func(*types.MsgUpdateCredentialSchema)) error {
		msg := updateMsg(f.corp, f.delegate, id, 10, 20, 30, 40, 50)
		if mut != nil {
			mut(msg)
		}
		if err := msg.ValidateBasic(); err != nil {
			return err
		}
		_, err := f.ms.UpdateCredentialSchema(f.ctx, msg)
		return err
	}

	// absent presentation_validity_period keeps the value
	require.NoError(t, update(id, nil))
	require.Equal(t, day, get(id).PresentationValidityPeriod)
	require.Equal(t, uint32(50), get(id).HolderAccreditationValidityPeriod)
	attrs := eventAttrs(f.ctx, types.EventTypeUpdateCredentialSchema)
	require.Equal(t, "86400", attrs[types.AttributeKeyPresentationValidityPeriod])
	require.Equal(t, "10", attrs[types.AttributeKeyIssuerGrantorAccreditationValidityPeriod])
	require.Equal(t, "20", attrs[types.AttributeKeyVerifierGrantorAccreditationValidityPeriod])
	require.Equal(t, "30", attrs[types.AttributeKeyIssuerAccreditationValidityPeriod])
	require.Equal(t, "40", attrs[types.AttributeKeyVerifierAccreditationValidityPeriod])
	require.Equal(t, "50", attrs[types.AttributeKeyHolderAccreditationValidityPeriod])
	require.NotContains(t, attrs, types.AttributeKeyVerifierCredentialSchemaIDs)
	require.Contains(t, attrs, "now")

	zero := time.Duration(0)
	require.NoError(t, update(id, func(m *types.MsgUpdateCredentialSchema) { m.PresentationValidityPeriod = &zero }))
	require.Zero(t, get(id).PresentationValidityPeriod)

	require.ErrorContains(t, update(public, func(m *types.MsgUpdateCredentialSchema) { m.PresentationValidityPeriod = &day }), "must be 0 for a PUBLIC schema")
	require.NoError(t, update(public, func(m *types.MsgUpdateCredentialSchema) { m.PresentationValidityPeriod = &zero }))

	over := time.Duration(types.DefaultParams().CredentialSchemaPresentationValidityPeriodMaxDays)*24*time.Hour + time.Second
	require.ErrorIs(t, update(id, func(m *types.MsgUpdateCredentialSchema) { m.PresentationValidityPeriod = &over }), types.ErrInvalidValidityPeriod)

	half := 1500 * time.Millisecond
	require.ErrorContains(t, update(id, func(m *types.MsgUpdateCredentialSchema) { m.PresentationValidityPeriod = &half }), "whole number of seconds")

	require.ErrorContains(t, update(id, func(m *types.MsgUpdateCredentialSchema) { m.VerifierCredentialSchemaIds = []uint64{public} }), "requires verifier_onboarding_mode CREDENTIAL")
	require.ErrorIs(t, update(credential, func(m *types.MsgUpdateCredentialSchema) { m.VerifierCredentialSchemaIds = []uint64{id} }), types.ErrInvalidVerifierSchemas)
	require.ErrorIs(t, update(credential, func(m *types.MsgUpdateCredentialSchema) { m.VerifierCredentialSchemaIds = []uint64{public, public} }), types.ErrInvalidVerifierSchemas)

	// group path: the event carries msg and every value after the update
	require.NoError(t, update(credential, func(m *types.MsgUpdateCredentialSchema) {
		m.Signer = m.Corporation
		m.VerifierCredentialSchemaIds = []uint64{public, public2}
	}))
	require.Equal(t, []uint64{public, public2}, get(credential).VerifierCredentialSchemaIds)
	attrs = eventAttrs(f.ctx, types.EventTypeUpdateCredentialSchema)
	require.Equal(t, "2,3", attrs[types.AttributeKeyVerifierCredentialSchemaIDs])
	require.Equal(t, "0", attrs[types.AttributeKeyPresentationValidityPeriod])
	require.Contains(t, attrs, "msg")

	// absent list keeps the value
	require.NoError(t, update(credential, nil))
	require.Equal(t, []uint64{public, public2}, get(credential).VerifierCredentialSchemaIds)
}

func TestArchiveCredentialSchema_Event(t *testing.T) {
	f, get := newDeclFixture(t)
	id, err := f.create(t, nil)
	require.NoError(t, err)

	_, err = f.ms.ArchiveCredentialSchema(f.ctx, &types.MsgArchiveCredentialSchema{Corporation: f.corp, Signer: f.corp, Id: id, Archive: true})
	require.NoError(t, err)
	require.True(t, get(id).Archived)
	attrs := eventAttrs(f.ctx, types.EventTypeArchiveCredentialSchema)
	require.Equal(t, "1", attrs["schema_id"])
	require.Contains(t, attrs["msg"], `"archive":true`)
}

func TestGetCredentialSchemaById_UnknownID(t *testing.T) {
	k, _, _, goCtx := setupMsgServer(t)
	_, err := k.GetCredentialSchemaById(sdk.UnwrapSDKContext(goCtx), 99)
	require.ErrorIs(t, err, types.ErrCredentialSchemaNotFound)
}

func TestRootAccreditations(t *testing.T) {
	k, _, eco, goCtx := setupMsgServer(t)
	ctx := sdk.UnwrapSDKContext(goCtx)
	cs := types.CredentialSchema{Id: 1, EcosystemId: eco.CreateMockEcosystem("x"), Created: ctx.BlockTime(), JsonSchema: declJSONSchema, DigestAlgorithm: "sha384"}
	require.NoError(t, k.SetCredentialSchema(ctx, cs))
	roots := func() []uint64 {
		got, err := k.GetCredentialSchemaById(ctx, 1)
		require.NoError(t, err)
		return got.RootAccreditationIds
	}

	require.NoError(t, k.AddRootAccreditation(ctx, 1, 7))
	require.ErrorIs(t, k.AddRootAccreditation(ctx, 1, 7), types.ErrRootAccreditations)
	require.NoError(t, k.AddRootAccreditation(ctx, 1, 9))
	require.Equal(t, []uint64{7, 9}, roots())
	// a third root while an expired one awaits the sweep (MOD-AC-MSG-7-2-4)
	require.NoError(t, k.AddRootAccreditation(ctx, 1, 11))
	require.Equal(t, []uint64{7, 9, 11}, roots())

	require.NoError(t, k.RemoveRootAccreditation(ctx, 1, 7))
	require.ErrorIs(t, k.RemoveRootAccreditation(ctx, 1, 7), types.ErrRootAccreditations)
	require.Equal(t, []uint64{9, 11}, roots())

	require.ErrorIs(t, k.AddRootAccreditation(ctx, 2, 1), types.ErrCredentialSchemaNotFound)
	require.ErrorIs(t, k.RemoveRootAccreditation(ctx, 2, 1), types.ErrCredentialSchemaNotFound)
}

// MOD-CS-MSG-1-2-1 lists verifier_credential_schema_ids before presentation_validity_period.
func TestCreateCredentialSchema_ChecksVerifierSchemasBeforeThePeriod(t *testing.T) {
	f, _ := newDeclFixture(t)
	public, err := f.create(t, publicService)
	require.NoError(t, err)
	_, err = f.ms.ArchiveCredentialSchema(f.ctx, &types.MsgArchiveCredentialSchema{Corporation: f.corp, Signer: f.corp, Id: public, Archive: true})
	require.NoError(t, err)
	over := time.Duration(types.DefaultParams().CredentialSchemaPresentationValidityPeriodMaxDays+1) * 24 * time.Hour
	_, err = f.create(t, func(m *types.MsgCreateCredentialSchema) {
		m.VerifierOnboardingMode = uint32(types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL)
		m.VerifierCredentialSchemaIds = []uint64{public}
		m.PresentationValidityPeriod = &over
	})
	require.ErrorIs(t, err, types.ErrInvalidVerifierSchemas)
}

func TestCreateCredentialSchema_JSONSchemaSizeLimit(t *testing.T) {
	f, _ := newDeclFixture(t)
	limit := int(types.DefaultParams().CredentialSchemaSchemaMaxSize)
	prefix := declJSONSchema[:len(declJSONSchema)-1] + `,"$comment":"`
	sized := func(n int) string { return prefix + strings.Repeat("x", n-len(prefix)-2) + `"}` }
	_, err := f.create(t, func(m *types.MsgCreateCredentialSchema) { m.JsonSchema = sized(limit) })
	require.NoError(t, err)
	_, err = f.create(t, func(m *types.MsgCreateCredentialSchema) { m.JsonSchema = sized(limit + 1) })
	require.ErrorIs(t, err, types.ErrInvalidJSONSchema)
}

// ValidateBasic leaves json_schema to the handler, which bounds it before parsing it.
func TestCreateCredentialSchema_BoundsTheSchemaBeforeParsing(t *testing.T) {
	f, _ := newDeclFixture(t)
	limit := int(types.DefaultParams().CredentialSchemaSchemaMaxSize)
	_, err := f.create(t, func(m *types.MsgCreateCredentialSchema) { m.JsonSchema = "{" + strings.Repeat(" ", limit) })
	require.ErrorIs(t, err, types.ErrInvalidJSONSchema)
	require.ErrorContains(t, err, "exceeds")
}

// An 8 KiB schema of huge exponents, as numbers or as strings next to numbers,
// costs what any other does, on the ValidateBasic and handler path.
func TestCreateCredentialSchema_HugeExponents(t *testing.T) {
	f, _ := newDeclFixture(t)
	var items []string
	for i := 1; len(strings.Join(items, ",")) < 8000; i++ {
		items = append(items, fmt.Sprintf("%de-999999", i))
	}
	numbers := `{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"d","type":"object","properties":{"a":{"enum":[` + strings.Join(items, ",") + `]}}}`

	enum := `{"enum":["1e-999999","2e-999999","3e-999999","4e-999999","5e-999999","6e-999999","7e-999999","8e-999999","9e-999999","10e-999999",0,1,2,3,4,5,6,7,8,9]}`
	var props []string
	for i := 0; len(strings.Join(props, ",")) < 7900; i++ {
		props = append(props, fmt.Sprintf(`"p%d":%s`, i, enum))
	}
	strs := `{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"d","type":"object","properties":{` + strings.Join(props, ",") + `}}`
	require.LessOrEqual(t, len(strs), int(types.DefaultParams().CredentialSchemaSchemaMaxSize))

	for _, tc := range []struct {
		schema string
		valid  bool
	}{{numbers, false}, {strs, true}} {
		start := time.Now()
		_, err := f.create(t, func(m *types.MsgCreateCredentialSchema) { m.JsonSchema = tc.schema })
		if tc.valid {
			require.NoError(t, err)
		} else {
			require.ErrorIs(t, err, types.ErrInvalidJSONSchema)
		}
		require.Less(t, time.Since(start), time.Second)
	}
}

// Patterns of counted repeats fill 8 KiB at the cost of any other schema:
// each pattern is read in one pass, without compiling it.
func TestCreateCredentialSchema_CountedRepeats(t *testing.T) {
	f, _ := newDeclFixture(t)
	var branches []string
	for i := 0; i < 60; i++ {
		branches = append(branches, string(rune(0x100+2*i))+"b")
	}
	for _, tc := range []struct {
		pattern string
		n       int
	}{
		{"^" + strings.Repeat(strings.Repeat("(", 20)+strings.Repeat(")", 20)+"{0,1000}", 40) + "$", 4},
		{"^" + strings.Repeat("(?:"+strings.Join(branches, "|")+"){1000}", 2) + "$", 15},
	} {
		var defs []string
		for i := 0; i < tc.n; i++ {
			defs = append(defs, fmt.Sprintf(`"d%d":{"pattern":%q}`, i, tc.pattern))
		}
		schema := `{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"d","type":"object","properties":{"a":{"type":"string"}},"$defs":{` + strings.Join(defs, ",") + `}}`
		require.LessOrEqual(t, len(schema), int(types.DefaultParams().CredentialSchemaSchemaMaxSize))

		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		_, err := f.create(t, func(m *types.MsgCreateCredentialSchema) { m.JsonSchema = schema })
		elapsed := time.Since(start)
		runtime.ReadMemStats(&after)
		require.NoError(t, err)
		require.Less(t, elapsed, time.Second)
		require.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(64<<20))
	}
}

// json_schema pays per byte before it is parsed, whether it is then accepted or refused.
func TestCreateCredentialSchema_ChargesGasPerSchemaByte(t *testing.T) {
	f, _ := newDeclFixture(t)
	unparseable := "{" + strings.Repeat(" ", 4000)
	for _, js := range []string{declJSONSchema, unparseable} {
		msg := createMsg(f.corp, f.corp, f.ecosystem, js, 365, 365, 180, 180, 180)
		ctx := f.ctx.WithGasMeter(storetypes.NewInfiniteGasMeter())
		_, _ = f.ms.CreateCredentialSchema(ctx, msg)
		require.GreaterOrEqual(t, ctx.GasMeter().GasConsumed(), types.JSONSchemaGasPerByte*uint64(len(js)))
	}

	msg := createMsg(f.corp, f.corp, f.ecosystem, unparseable, 365, 365, 180, 180, 180)
	ctx := f.ctx.WithGasMeter(storetypes.NewGasMeter(types.JSONSchemaGasPerByte * uint64(len(unparseable))))
	require.PanicsWithValue(t, storetypes.ErrorOutOfGas{Descriptor: "json_schema validation"}, func() {
		_, _ = f.ms.CreateCredentialSchema(ctx, msg)
	})
}

func TestCreateCredentialSchema_RequiresAValidJSONSchema(t *testing.T) {
	f, _ := newDeclFixture(t)
	for _, js := range []string{
		`{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"d","type":"object","properties":{"a":{"type":42,"minLength":"x"}},"required":"a"}`,
		`{"$schema":"not-a-uri","title":"T","description":"d","type":"object","properties":{"a":{"type":"string"}}}`,
		`{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"d","type":"object","properties":{"a":{"type":"string","pattern":"(?=a)"}}}`,
	} {
		_, err := f.create(t, func(m *types.MsgCreateCredentialSchema) { m.JsonSchema = js })
		require.ErrorIs(t, err, types.ErrInvalidJSONSchema)
	}
}

// Every refusal reaches the client with a registered code, the same on Create and Update.
func TestCredentialSchema_ErrorCodes(t *testing.T) {
	f, _ := newDeclFixture(t)
	id, err := f.create(t, nil)
	require.NoError(t, err)

	other := sdk.AccAddress([]byte("other_corporation___")).String()
	_, err = f.ms.UpdateCredentialSchema(f.ctx, updateMsg(other, other, id, 1, 1, 1, 1, 1))
	requireCode(t, err, types.ErrEcosystemNotControlled)
	_, err = f.ms.ArchiveCredentialSchema(f.ctx, &types.MsgArchiveCredentialSchema{Corporation: other, Signer: other, Id: id, Archive: true})
	requireCode(t, err, types.ErrEcosystemNotControlled)
	_, err = f.create(t, func(m *types.MsgCreateCredentialSchema) { m.EcosystemId = 99 })
	requireCode(t, err, ectypes.ErrEcosystemNotFound)

	_, err = f.ms.ArchiveCredentialSchema(f.ctx, &types.MsgArchiveCredentialSchema{Corporation: f.corp, Signer: f.corp, Id: id})
	requireCode(t, err, types.ErrArchiveState)
	_, err = f.ms.ArchiveCredentialSchema(f.ctx, &types.MsgArchiveCredentialSchema{Corporation: f.corp, Signer: f.corp, Id: id, Archive: true})
	require.NoError(t, err)
	_, err = f.ms.ArchiveCredentialSchema(f.ctx, &types.MsgArchiveCredentialSchema{Corporation: f.corp, Signer: f.corp, Id: id, Archive: true})
	requireCode(t, err, types.ErrArchiveState)
	requireCode(t, (&types.MsgArchiveCredentialSchema{Corporation: f.corp, Signer: f.corp}).ValidateBasic(), sdkerrors.ErrInvalidRequest)

	day, half := 24*time.Hour, 1500*time.Millisecond
	_, err = f.create(t, func(m *types.MsgCreateCredentialSchema) {
		publicService(m)
		m.PresentationValidityPeriod = &day
	})
	requireCode(t, err, types.ErrInvalidValidityPeriod)
	_, err = f.create(t, func(m *types.MsgCreateCredentialSchema) { m.PresentationValidityPeriod = &half })
	requireCode(t, err, types.ErrInvalidValidityPeriod)
	_, err = f.create(t, func(m *types.MsgCreateCredentialSchema) { m.VerifierCredentialSchemaIds = []uint64{id} })
	requireCode(t, err, types.ErrInvalidVerifierSchemas)

	update := updateMsg(f.corp, f.delegate, id, 1, 1, 1, 1, 1)
	update.PresentationValidityPeriod = &half
	requireCode(t, update.ValidateBasic(), types.ErrInvalidValidityPeriod)
	update = updateMsg(f.corp, f.delegate, id, 1, 1, 1, 1, 1)
	update.VerifierCredentialSchemaIds = []uint64{0}
	requireCode(t, update.ValidateBasic(), types.ErrInvalidVerifierSchemas)
}
