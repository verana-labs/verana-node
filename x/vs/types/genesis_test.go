package types_test

import (
	"math"
	"strings"
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/vs/types"
)

func TestGenesisState_Validate(t *testing.T) {
	require.NoError(t, types.DefaultGenesis().Validate())

	gs := types.DefaultGenesis()
	gs.Params.VidRotationMaxTransition = 0
	require.Error(t, gs.Validate())

	created := time.Unix(1, 0).UTC()
	acc1 := sdk.AccAddress(make([]byte, 20)).String()
	acc2 := sdk.AccAddress(append(make([]byte, 19), 1)).String()
	hour, zero := time.Hour, time.Duration(0)
	halfSecond, oneAndHalf := 500*time.Millisecond, 1500*time.Millisecond
	tooLong := (math.MaxUint32 + 1) * time.Second
	entry := func(id, corp uint64, vid, account string) types.VerifiableService {
		return types.VerifiableService{Id: id, CorporationId: corp, Vid: vid, VsAccount: account, Created: created}
	}
	reserved := func(id uint64, vid, reservedVid string) types.VerifiableService {
		vs := entry(id, id, vid, "")
		vs.ReservedVid = reservedVid
		return vs
	}
	configured := func(mut func(*types.VerifiableService)) types.VerifiableService {
		vs := entry(1, 1, "did:x:a", acc1)
		vs.MsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
		mut(&vs)
		return vs
	}

	testCases := []struct {
		name    string
		entries []types.VerifiableService
		next    uint64
		valid   bool
	}{
		{"valid", []types.VerifiableService{entry(1, 1, "did:x:a", acc1), entry(2, 1, "did:x:b", acc1), entry(3, 2, "did:x:c", "")}, 4, true},
		{"valid configuration", []types.VerifiableService{configured(func(vs *types.VerifiableService) {
			vs.FeeSpendLimit = sdk.NewCoins(sdk.NewInt64Coin("uvna", 1))
		})}, 2, true},
		{"valid reserved vid", []types.VerifiableService{reserved(1, "did:x:a", "did:x:r"), entry(2, 2, "did:x:b", "")}, 3, true},
		{"reserved vid is the vid", []types.VerifiableService{reserved(1, "did:x:a", "did:x:a")}, 2, false},
		{"reserved vid is the vid of another entry", []types.VerifiableService{reserved(1, "did:x:a", "did:x:b"), entry(2, 2, "did:x:b", "")}, 3, false},
		{"reserved vid is the reserved vid of another entry", []types.VerifiableService{reserved(1, "did:x:a", "did:x:r"), reserved(2, "did:x:b", "did:x:r")}, 3, false},
		{"vid is the reserved vid of another entry", []types.VerifiableService{entry(1, 1, "did:x:r", ""), reserved(2, "did:x:b", "did:x:r")}, 3, false},
		{"reserved vid is not a DID", []types.VerifiableService{reserved(1, "did:x:a", "https://example.com/r")}, 2, false},
		{"id zero", []types.VerifiableService{entry(0, 1, "did:x:a", "")}, 2, false},
		{"corporation zero", []types.VerifiableService{entry(1, 0, "did:x:a", "")}, 2, false},
		{"duplicate id", []types.VerifiableService{entry(1, 1, "did:x:a", ""), entry(1, 1, "did:x:b", "")}, 2, false},
		{"id not below next", []types.VerifiableService{entry(2, 1, "did:x:a", "")}, 2, false},
		{"duplicate vid", []types.VerifiableService{entry(1, 1, "did:x:a", ""), entry(2, 2, "did:x:a", "")}, 3, false},
		{"invalid vid", []types.VerifiableService{entry(1, 1, "no scheme", "")}, 2, false},
		{"vs_account serves two corporations", []types.VerifiableService{entry(1, 1, "did:x:a", acc2), entry(2, 2, "did:x:b", acc2)}, 3, false},
		{"vs_account serves two corporations in another spelling", []types.VerifiableService{entry(1, 1, "did:x:a", acc2), entry(2, 2, "did:x:b", strings.ToUpper(acc2))}, 3, false},
		{"invalid vs_account", []types.VerifiableService{entry(1, 1, "did:x:a", "bad")}, 2, false},
		{"missing created", []types.VerifiableService{{Id: 1, CorporationId: 1, Vid: "did:x:a"}}, 2, false},
		{"sub-second created", []types.VerifiableService{{Id: 1, CorporationId: 1, Vid: "did:x:a", Created: created.Add(500 * time.Millisecond)}}, 2, false},
		{"configuration without vs_account", []types.VerifiableService{configured(func(vs *types.VerifiableService) { vs.VsAccount = "" })}, 2, false},
		{"period without msg_types", []types.VerifiableService{configured(func(vs *types.VerifiableService) {
			vs.MsgTypes = nil
			vs.Period = &hour
		})}, 2, false},
		{"msg type not permitted", []types.VerifiableService{configured(func(vs *types.VerifiableService) {
			vs.MsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_UPDATE_CORPORATION}
		})}, 2, false},
		{"zero period", []types.VerifiableService{configured(func(vs *types.VerifiableService) { vs.Period = &zero })}, 2, false},
		{"sub-second period", []types.VerifiableService{configured(func(vs *types.VerifiableService) { vs.Period = &halfSecond })}, 2, false},
		{"fractional period", []types.VerifiableService{configured(func(vs *types.VerifiableService) { vs.Period = &oneAndHalf })}, 2, false},
		{"period beyond uint32 seconds", []types.VerifiableService{configured(func(vs *types.VerifiableService) { vs.Period = &tooLong })}, 2, false},
		{"zero fee spend limit", []types.VerifiableService{configured(func(vs *types.VerifiableService) {
			vs.FeeSpendLimit = sdk.Coins{sdk.NewInt64Coin("uvna", 0)}
		})}, 2, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			gs := types.DefaultGenesis()
			gs.VerifiableServices = tc.entries
			gs.NextVerifiableServiceId = tc.next
			err := gs.Validate()
			if tc.valid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}

func TestGenesisState_ValidateBudgets(t *testing.T) {
	created := time.Unix(1, 0).UTC()
	acc := sdk.AccAddress(make([]byte, 20)).String()
	hour := time.Hour
	end, epoch := created.Add(hour), time.Unix(0, 0).UTC()
	uvna := func(n int64) sdk.Coins { return sdk.NewCoins(sdk.NewInt64Coin("uvna", n)) }
	entry := func(period *time.Duration, msgTypes ...detypes.MsgType) types.VerifiableService {
		return types.VerifiableService{Id: 1, CorporationId: 1, Vid: "did:x:a", VsAccount: acc, MsgTypes: msgTypes, Period: period, Created: created}
	}
	digest := detypes.MsgType_MSG_TYPE_STORE_DIGEST
	budget := func(mut func(*types.VsAccountBudget)) types.VsAccountBudget {
		b := types.VsAccountBudget{VsId: 1, SpendLimit: uvna(10), RemainingSpend: uvna(4), Expiration: &end}
		if mut != nil {
			mut(&b)
		}
		return b
	}
	testCases := []struct {
		name    string
		entry   types.VerifiableService
		budgets []types.VsAccountBudget
		valid   bool
	}{
		{"period with budget", entry(&hour, digest), []types.VsAccountBudget{budget(nil)}, true},
		{"budget without period", entry(nil, digest), []types.VsAccountBudget{budget(func(b *types.VsAccountBudget) { b.Expiration = nil })}, true},
		{"period without budget", entry(&hour, digest), nil, false},
		{"budget of an unknown entry", entry(nil, digest), []types.VsAccountBudget{budget(func(b *types.VsAccountBudget) { b.VsId, b.Expiration = 9, nil })}, false},
		{"budget of an unconfigured entry", entry(nil), []types.VsAccountBudget{budget(func(b *types.VsAccountBudget) { b.Expiration = nil })}, false},
		{"duplicate budget", entry(&hour, digest), []types.VsAccountBudget{budget(nil), budget(nil)}, false},
		{"remaining above the limit", entry(&hour, digest), []types.VsAccountBudget{budget(func(b *types.VsAccountBudget) { b.RemainingSpend = uvna(11) })}, false},
		{"spent remaining", entry(&hour, digest), []types.VsAccountBudget{budget(func(b *types.VsAccountBudget) { b.RemainingSpend = nil })}, true},
		{"zero remaining amount", entry(&hour, digest), []types.VsAccountBudget{budget(func(b *types.VsAccountBudget) { b.RemainingSpend = sdk.Coins{sdk.NewInt64Coin("uvna", 0)} })}, false},
		{"empty spend limit", entry(&hour, digest), []types.VsAccountBudget{budget(func(b *types.VsAccountBudget) { b.SpendLimit, b.RemainingSpend = nil, nil })}, false},
		{"expiration without period", entry(nil, digest), []types.VsAccountBudget{budget(nil)}, false},
		{"period without expiration", entry(&hour, digest), []types.VsAccountBudget{budget(func(b *types.VsAccountBudget) { b.Expiration = nil })}, false},
		{"expiration at the Unix epoch", entry(&hour, digest), []types.VsAccountBudget{budget(func(b *types.VsAccountBudget) { b.Expiration = &epoch })}, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			gs := types.DefaultGenesis()
			gs.VerifiableServices = []types.VerifiableService{tc.entry}
			gs.VsAccountBudgets = tc.budgets
			gs.NextVerifiableServiceId = 2
			if tc.valid {
				require.NoError(t, gs.Validate())
			} else {
				require.Error(t, gs.Validate())
			}
		})
	}
}
