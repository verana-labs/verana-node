package types_test

import (
	"time"

	"testing"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/verana-node/x/de/types"
)

func TestGenesisState_Validate(t *testing.T) {
	addr := sdk.AccAddress([]byte("delegate____________")).String()
	withOA := func(mts ...types.MsgType) *types.GenesisState {
		return &types.GenesisState{DelegateAuthorizations: []types.DelegateAuthorization{
			{Id: 1, CorporationId: 1, Delegate: addr, MsgTypes: mts},
		}}
	}
	withFG := func(mts ...types.MsgType) *types.GenesisState {
		return &types.GenesisState{FeeGrants: []types.FeeGrant{
			{GrantorCorporationId: 1, Grantee: addr, MsgTypes: mts},
		}}
	}
	withRecord := func(mts ...types.MsgType) *types.GenesisState {
		return &types.GenesisState{VsOperatorAuthorizations: []types.VSOperatorAuthorization{
			{Id: 1, CorporationId: 1, VsOperator: addr, Records: []types.ParticipantAuthorizationRecord{{ParticipantId: 1, MsgTypes: mts}}},
		}}
	}
	period, zero, exp := time.Hour, time.Duration(0), time.Unix(100, 0)
	uvna := func(n int64) sdk.Coins { return sdk.NewCoins(sdk.NewInt64Coin("uvna", n)) }
	unsorted := sdk.Coins{sdk.NewInt64Coin("uvna", 1), sdk.NewInt64Coin("uatom", 1)}
	withSp := func(s ...types.Sponsorship) *types.GenesisState {
		return &types.GenesisState{Sponsorships: s}
	}
	tests := []struct {
		desc     string
		genState *types.GenesisState
		valid    bool
	}{
		{
			desc:     "default is valid",
			genState: types.DefaultGenesis(),
			valid:    true,
		},
		{
			desc:     "empty genesis state",
			genState: &types.GenesisState{},
			valid:    true,
		},
		{
			desc: "queue entry without participant is invalid",
			genState: &types.GenesisState{
				WindowEndQueue: []types.WindowEndQueueEntry{{ParticipantId: 0}},
			},
			valid: false,
		},
		{desc: "delegate authorization delegable value", genState: withOA(types.MsgType_MSG_TYPE_STORE_DIGEST), valid: true},
		{desc: "delegate authorization issuance value", genState: withOA(types.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE), valid: false},
		{desc: "delegate authorization without values", genState: withOA(), valid: false},
		{desc: "fee grant session value", genState: withFG(types.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION), valid: true},
		{desc: "fee grant unspecified value", genState: withFG(types.MsgType_MSG_TYPE_UNSPECIFIED), valid: false},
		{desc: "record vs value", genState: withRecord(types.MsgType_MSG_TYPE_VALIDATE_ONBOARDING), valid: true},
		{desc: "record non-vs value", genState: withRecord(types.MsgType_MSG_TYPE_CREATE_ECOSYSTEM), valid: false},
		{desc: "sponsorship", genState: withSp(types.Sponsorship{SponsorCorporationId: 1, SponsoredCorporationId: 2}), valid: true},
		{desc: "sponsorship of itself", genState: withSp(types.Sponsorship{SponsorCorporationId: 1, SponsoredCorporationId: 1}), valid: false},
		{desc: "sponsorship without sponsor", genState: withSp(types.Sponsorship{SponsoredCorporationId: 1}), valid: false},
		{desc: "duplicate sponsorship", genState: withSp(
			types.Sponsorship{SponsorCorporationId: 1, SponsoredCorporationId: 2},
			types.Sponsorship{SponsorCorporationId: 1, SponsoredCorporationId: 2},
		), valid: false},
		{desc: "sponsorship value outside its list", genState: withSp(types.Sponsorship{
			SponsorCorporationId: 1, SponsoredCorporationId: 2, MsgTypes: []types.MsgType{types.MsgType_MSG_TYPE_STORE_DIGEST},
		}), valid: false},
		{desc: "sponsorship value without a message", genState: withSp(types.Sponsorship{
			SponsorCorporationId: 1, SponsoredCorporationId: 2, MsgTypes: []types.MsgType{types.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE},
		}), valid: true},
		{desc: "cycling sponsorship without expiration", genState: withSp(types.Sponsorship{
			SponsorCorporationId: 1, SponsoredCorporationId: 2, Period: &period,
		}), valid: false},
		{desc: "cycling sponsorship", genState: withSp(types.Sponsorship{
			SponsorCorporationId: 1, SponsoredCorporationId: 2, Period: &period, Expiration: &exp, SpendLimit: uvna(5), RemainingSpend: uvna(2),
		}), valid: true},
		{desc: "cycling sponsorship without spend limit", genState: withSp(types.Sponsorship{
			SponsorCorporationId: 1, SponsoredCorporationId: 2, Period: &period, Expiration: &exp,
		}), valid: false},
		{desc: "zero period", genState: withSp(types.Sponsorship{
			SponsorCorporationId: 1, SponsoredCorporationId: 2, Period: &zero, Expiration: &exp, SpendLimit: uvna(5),
		}), valid: false},
		{desc: "invalid spend limit", genState: withSp(types.Sponsorship{SponsorCorporationId: 1, SponsoredCorporationId: 2, SpendLimit: unsorted}), valid: false},
		{desc: "invalid remaining spend", genState: withSp(types.Sponsorship{
			SponsorCorporationId: 1, SponsoredCorporationId: 2, SpendLimit: sdk.NewCoins(unsorted...), RemainingSpend: unsorted,
		}), valid: false},
		{desc: "invalid fee spend limit", genState: withSp(types.Sponsorship{
			SponsorCorporationId: 1, SponsoredCorporationId: 2, CoversFees: true, FeeSpendLimit: sdk.Coins{sdk.Coin{Denom: "uvna", Amount: sdkmath.ZeroInt()}},
		}), valid: false},
		{desc: "remaining spend without spend limit", genState: withSp(types.Sponsorship{SponsorCorporationId: 1, SponsoredCorporationId: 2, RemainingSpend: uvna(1)}), valid: false},
		{desc: "remaining spend above spend limit", genState: withSp(types.Sponsorship{
			SponsorCorporationId: 1, SponsoredCorporationId: 2, SpendLimit: uvna(5), RemainingSpend: uvna(6),
		}), valid: false},
		{desc: "remaining spend in a denom outside the limit", genState: withSp(types.Sponsorship{
			SponsorCorporationId: 1, SponsoredCorporationId: 2, SpendLimit: uvna(5), RemainingSpend: sdk.NewCoins(sdk.NewInt64Coin("uatom", 1)),
		}), valid: false},
		{desc: "fee spend limit without fees", genState: withSp(types.Sponsorship{SponsorCorporationId: 1, SponsoredCorporationId: 2, FeeSpendLimit: uvna(5)}), valid: false},
		{desc: "fee spend limit with fees", genState: withSp(types.Sponsorship{
			SponsorCorporationId: 1, SponsoredCorporationId: 2, CoversFees: true, FeeSpendLimit: uvna(5),
		}), valid: true},
	}
	for _, tc := range tests {
		t.Run(tc.desc, func(t *testing.T) {
			err := tc.genState.Validate()
			if tc.valid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}
