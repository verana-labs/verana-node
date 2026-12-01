package keeper

import (
	"context"
	"hash/fnv"
	"testing"

	"cosmossdk.io/log/v2"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/runtime"
	"github.com/cosmos/cosmos-sdk/store/v2"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	"github.com/stretchr/testify/require"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	"github.com/verana-labs/verana-node/x/pp/keeper"
	"github.com/verana-labs/verana-node/x/pp/types"
)

func ParticipantKeeper(t testing.TB) (keeper.Keeper, *MockCredentialSchemaKeeper, *MockParticipantEcosystemKeeper, *MockParticipantCorporationKeeper, sdk.Context, *MockDelegationKeeper) {
	k, csKeeper, ekKeeper, coKeeper, ctx, delKeeper, _, _ := ParticipantKeeperWithTrustDeposit(t)
	return k, csKeeper, ekKeeper, coKeeper, ctx, delKeeper
}

// ParticipantKeeperWithTrustDeposit is ParticipantKeeper with the trust deposit
// and bank mocks exposed for tests that drive slash or amount behavior.
func ParticipantKeeperWithTrustDeposit(t testing.TB) (keeper.Keeper, *MockCredentialSchemaKeeper, *MockParticipantEcosystemKeeper, *MockParticipantCorporationKeeper, sdk.Context, *MockDelegationKeeper, *MockTrustDepositKeeper, *MockBankKeeper) {
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)

	db := dbm.NewMemDB()
	stateStore := store.NewCommitMultiStore(db, log.NewNopLogger())
	stateStore.MountStoreWithDB(storeKey, storetypes.StoreTypeIAVL, db)
	require.NoError(t, stateStore.LoadLatestVersion())

	registry := codectypes.NewInterfaceRegistry()
	cdc := codec.NewProtoCodec(registry)
	authority := authtypes.NewModuleAddress(govtypes.ModuleName)

	// Create mock keepers
	csKeeper := NewMockCredentialSchemaKeeper()
	ekKeeper := NewMockParticipantEcosystemKeeper()
	coKeeper := NewMockParticipantCorporationKeeper(ekKeeper)
	bankKeeper := NewMockBankKeeper()
	mockTrustDepositKeeper := &MockTrustDepositKeeper{}
	mockDelegationKeeper := &MockDelegationKeeper{}
	mockDigestKeeper := &MockDigestKeeper{}
	k := keeper.NewKeeper(
		cdc,
		runtime.NewKVStoreService(storeKey),
		log.NewNopLogger(),
		authority.String(),
		csKeeper,
		ekKeeper,
		&MockExchangeRateKeeper{},
		coKeeper,
		mockTrustDepositKeeper,
		bankKeeper,
		mockDelegationKeeper,
		mockDigestKeeper,
	)

	ctx := sdk.NewContext(stateStore, cmtproto.Header{}, false, log.NewNopLogger())

	// Initialize params
	if err := k.SetParams(ctx, types.DefaultParams()); err != nil {
		panic(err)
	}

	return k, csKeeper, ekKeeper, coKeeper, ctx, mockDelegationKeeper, mockTrustDepositKeeper, bankKeeper
}

// MockParticipantEcosystemKeeper is a mock implementation of x/pp types.EcosystemKeeper.
// Replaces the legacy MockTrustRegistryKeeper post-MOD-EC rename: stores
// Ecosystem rows keyed by id and a per-mock map of policy_address →
// CorporationView so the linked MockParticipantCorporationKeeper can resolve signers
// back to a corp.id matching ec.CorporationId.
type MockParticipantEcosystemKeeper struct {
	ecosystems              map[uint64]ectypes.Ecosystem
	corporationByPolicyAddr map[string]types.CorporationView
}

func NewMockParticipantEcosystemKeeper() *MockParticipantEcosystemKeeper {
	return &MockParticipantEcosystemKeeper{
		ecosystems:              make(map[uint64]ectypes.Ecosystem),
		corporationByPolicyAddr: make(map[string]types.CorporationView),
	}
}

func (k *MockParticipantEcosystemKeeper) GetEcosystem(ctx context.Context, id uint64) (ectypes.Ecosystem, error) {
	if ec, ok := k.ecosystems[id]; ok {
		return ec, nil
	}
	return ectypes.Ecosystem{}, ectypes.ErrEcosystemNotFound
}

func (k *MockParticipantEcosystemKeeper) ResolveDIDOwner(_ context.Context, did string) (uint64, bool, error) {
	for _, ec := range k.ecosystems {
		if ec.Did == did {
			return ec.CorporationId, true, nil
		}
	}
	return 0, false, nil
}

// CreateMockEcosystem registers an Ecosystem owned by the given signing
// `corporation` (a bech32 policy_address). Also wires the policy_address →
// CorporationView mapping so the paired MockParticipantCorporationKeeper resolves
// the signer to a corp.id matching ec.CorporationId.
func (k *MockParticipantEcosystemKeeper) CreateMockEcosystem(corporation string, did string) uint64 {
	id := uint64(len(k.ecosystems) + 1)
	corpID := id
	k.ecosystems[id] = ectypes.Ecosystem{
		Id:            id,
		Did:           did,
		CorporationId: corpID,
		ActiveVersion: 1,
		Language:      "en",
	}
	k.corporationByPolicyAddr[corporation] = types.CorporationView{
		Id:            corpID,
		PolicyAddress: corporation,
	}
	return id
}

// RegisterCorp maps a policy_address to a Corporation id (idempotent). Lets
// tests that set Participant.corporation_id directly have it reversed back to
// an account by MockParticipantCorporationKeeper.ResolveByID for fund-flows. Ids start
// above the ecosystem-id range to avoid collisions.
func (k *MockParticipantEcosystemKeeper) RegisterCorp(addr string) uint64 {
	if v, ok := k.corporationByPolicyAddr[addr]; ok {
		return v.Id
	}
	id := uint64(100000 + len(k.corporationByPolicyAddr) + 1)
	k.corporationByPolicyAddr[addr] = types.CorporationView{Id: id, PolicyAddress: addr}
	return id
}

// MockParticipantCorporationKeeper resolves a signing policy_address to a
// CorporationView; shares its backing map with MockParticipantEcosystemKeeper so
// the (ec.CorporationId == co.Id) check passes for the same `corporation`
// that registered the Ecosystem. Falls back to always-valid
// CorporationView{Id: 1} when no mapping exists so legacy tests that don't
// register a corporation still pass through ownership checks.
type MockParticipantCorporationKeeper struct {
	corporationByPolicyAddr map[string]types.CorporationView
	policyAddrByID          map[uint64]string
	corpDIDs                map[string]uint64 // Corporation.did -> corp id
	// Unregistered lists the accounts AUTHZ-CHECK-5 rejects.
	Unregistered map[string]bool
}

func NewMockParticipantCorporationKeeper(ekKeeper *MockParticipantEcosystemKeeper) *MockParticipantCorporationKeeper {
	return &MockParticipantCorporationKeeper{
		corporationByPolicyAddr: ekKeeper.corporationByPolicyAddr,
		policyAddrByID:          make(map[uint64]string),
		corpDIDs:                make(map[string]uint64),
		Unregistered:            make(map[string]bool),
	}
}

// RegisterCorpDID records that `did` is the own did of corporation `corpID`.
func (k *MockParticipantCorporationKeeper) RegisterCorpDID(did string, corpID uint64) {
	k.corpDIDs[did] = corpID
}

func (k *MockParticipantCorporationKeeper) ResolveCorporationByPolicyAddress(_ context.Context, policyAddress string) (types.CorporationView, error) {
	if k.Unregistered[policyAddress] {
		return types.CorporationView{}, cotypes.ErrCorporationNotRegistered
	}
	if v, ok := k.corporationByPolicyAddr[policyAddress]; ok {
		k.policyAddrByID[v.Id] = policyAddress
		return v, nil
	}
	// Distinct, deterministic sentinel id per unknown address — never matches a
	// CreateMockEcosystem row (which uses small ids starting at 1) thanks to the
	// high bit, yet stays distinct across addresses so overlap checks treat
	// different corporations as different. Lets "wrong signer" tests still see a
	// strict ownership mismatch.
	h := fnv.New64a()
	_, _ = h.Write([]byte(policyAddress))
	id := h.Sum64() | (uint64(1) << 62)
	v := types.CorporationView{Id: id, PolicyAddress: policyAddress}
	k.policyAddrByID[v.Id] = policyAddress
	return v, nil
}

func (k *MockParticipantCorporationKeeper) ResolveSigner(ctx context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	v, err := k.ResolveCorporationByPolicyAddress(ctx, corporation)
	return v, err == nil && signer == corporation, err
}

// ResolveDIDOwner reports the corporation whose own did equals `did`, for the
// corporation leg of the DID ownership invariant. Empty unless a test registers
// a corp did via RegisterCorpDID.
func (k *MockParticipantCorporationKeeper) ResolveDIDOwner(_ context.Context, did string) (uint64, bool, error) {
	if id, ok := k.corpDIDs[did]; ok {
		return id, true, nil
	}
	return 0, false, nil
}

// ResolveByID reverses corporation_id → policy_address for fund-flow helpers.
func (k *MockParticipantCorporationKeeper) ResolveByID(ctx context.Context, id uint64) (types.CorporationView, bool) {
	for addr, v := range k.corporationByPolicyAddr {
		if v.Id == id {
			return types.CorporationView{Id: id, PolicyAddress: addr}, true
		}
	}
	if addr, ok := k.policyAddrByID[id]; ok {
		return types.CorporationView{Id: id, PolicyAddress: addr}, true
	}
	return types.CorporationView{}, false
}

type MockCredentialSchemaKeeper struct {
	credentialSchemas map[uint64]cstypes.CredentialSchema
}

func NewMockCredentialSchemaKeeper() *MockCredentialSchemaKeeper {
	return &MockCredentialSchemaKeeper{
		credentialSchemas: make(map[uint64]cstypes.CredentialSchema),
	}
}

func (k *MockCredentialSchemaKeeper) UpdateMockCredentialSchema(id uint64, ecosystemID uint64, issuerMode cstypes.IssuerOnboardingMode, verifierMode cstypes.VerifierOnboardingMode) {
	k.credentialSchemas[id] = cstypes.CredentialSchema{
		Id:                     id,
		EcosystemId:            ecosystemID,
		IssuerOnboardingMode:   issuerMode,
		VerifierOnboardingMode: verifierMode,
		PricingAssetType:       cstypes.PricingAssetType_COIN,
		PricingAsset:           "uvna",
	}
}

func (k *MockCredentialSchemaKeeper) GetCredentialSchemaById(ctx sdk.Context, id uint64) (cstypes.CredentialSchema, error) {
	if cs, ok := k.credentialSchemas[id]; ok {
		return cs, nil
	}
	return cstypes.CredentialSchema{}, cstypes.ErrCredentialSchemaNotFound
}

func (k *MockCredentialSchemaKeeper) CreateMockCredentialSchema(id uint64, issuerMode cstypes.IssuerOnboardingMode, verifierMode cstypes.VerifierOnboardingMode) {
	k.credentialSchemas[id] = cstypes.CredentialSchema{
		Id:                     id,
		IssuerOnboardingMode:   issuerMode,
		VerifierOnboardingMode: verifierMode,
		PricingAssetType:       cstypes.PricingAssetType_COIN,
		PricingAsset:           "uvna",
	}
}

func (k *MockCredentialSchemaKeeper) CreateMockCredentialSchemaFull(cs cstypes.CredentialSchema) {
	k.credentialSchemas[cs.Id] = cs
}

func (k *MockCredentialSchemaKeeper) SetHolderOnboardingMode(id uint64, mode cstypes.HolderOnboardingMode) {
	cs := k.credentialSchemas[id]
	cs.HolderOnboardingMode = mode
	k.credentialSchemas[id] = cs
}

// MockDigestKeeper is a permissive mock of the DigestKeeper interface for
// participant module tests. It records each call so assertions can verify that
// participant invoked StoreDigestModuleCall during credential-issuance flows.
type MockDigestKeeper struct {
	Stored []MockDigestRecord
}

type MockDigestRecord struct {
	Corporation string
	Digest      string
}

func (m *MockDigestKeeper) StoreDigestModuleCall(_ context.Context, corporation, digest string) error {
	m.Stored = append(m.Stored, MockDigestRecord{Corporation: corporation, Digest: digest})
	return nil
}
