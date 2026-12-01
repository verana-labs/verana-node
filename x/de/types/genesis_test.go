package types_test

import (
	"strings"
	"testing"
	"time"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/verana-node/x/de/types"
)

func TestGenesisState_Validate(t *testing.T) {
	addr := sdk.AccAddress([]byte("delegate____________")).String()
	withDA := func(mts ...types.MsgType) *types.GenesisState {
		return &types.GenesisState{DelegateAuthorizations: []types.DelegateAuthorization{
			{CorporationId: 1, Delegate: addr, MsgTypes: mts},
		}}
	}
	withDAs := func(das ...types.DelegateAuthorization) *types.GenesisState {
		for i := range das {
			das[i].MsgTypes = []types.MsgType{types.MsgType_MSG_TYPE_STORE_DIGEST}
		}
		return &types.GenesisState{DelegateAuthorizations: das}
	}
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 10))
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
	digest := []types.MsgType{types.MsgType_MSG_TYPE_STORE_DIGEST}
	vsoa := func(id, corporationID uint64, vsOperator string) types.VSOperatorAuthorization {
		return types.VSOperatorAuthorization{Id: id, CorporationId: corporationID, VsOperator: vsOperator,
			Records: []types.ParticipantAuthorizationRecord{{ParticipantId: id, MsgTypes: []types.MsgType{types.MsgType_MSG_TYPE_VALIDATE_ONBOARDING}}}}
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
		{desc: "delegate authorization delegable value", genState: withDA(types.MsgType_MSG_TYPE_STORE_DIGEST), valid: true},
		{desc: "delegate authorization issuance value", genState: withDA(types.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE), valid: false},
		{desc: "delegate authorization without values", genState: withDA(), valid: false},
		{desc: "delegate authorization without corporation", genState: withDAs(types.DelegateAuthorization{Delegate: addr}), valid: false},
		{desc: "delegate authorization invalid delegate", genState: withDAs(types.DelegateAuthorization{CorporationId: 1, Delegate: "x"}), valid: false},
		{desc: "delegate authorizations of two corporations", genState: withDAs(
			types.DelegateAuthorization{CorporationId: 1, Delegate: addr},
			types.DelegateAuthorization{CorporationId: 2, Delegate: addr},
		), valid: true},
		{desc: "delegate authorization duplicate key", genState: withDAs(
			types.DelegateAuthorization{CorporationId: 1, Delegate: addr},
			types.DelegateAuthorization{CorporationId: 1, Delegate: strings.ToUpper(addr)},
		), valid: false},
		{desc: "delegate authorization cycle", genState: withDAs(types.DelegateAuthorization{
			CorporationId: 1, Delegate: addr, SpendLimit: limit, RemainingSpend: limit, Expiration: &exp, Period: &period,
		}), valid: true},
		{desc: "delegate authorization period without expiration", genState: withDAs(types.DelegateAuthorization{
			CorporationId: 1, Delegate: addr, SpendLimit: limit, RemainingSpend: limit, Period: &period,
		}), valid: false},
		{desc: "delegate authorization remaining without limit", genState: withDAs(types.DelegateAuthorization{
			CorporationId: 1, Delegate: addr, RemainingSpend: limit,
		}), valid: false},
		{desc: "delegate authorization spent", genState: withDAs(types.DelegateAuthorization{
			CorporationId: 1, Delegate: addr, SpendLimit: limit,
		}), valid: true},
		{desc: "delegate authorization remaining above limit", genState: withDAs(types.DelegateAuthorization{
			CorporationId: 1, Delegate: addr, SpendLimit: limit, RemainingSpend: limit.Add(limit...),
		}), valid: false},
		{desc: "delegate authorization unsorted limit", genState: withDAs(types.DelegateAuthorization{
			CorporationId: 1, Delegate: addr, SpendLimit: sdk.Coins{sdk.NewInt64Coin("uvna", 1), sdk.NewInt64Coin("uatom", 1)},
		}), valid: false},
		{desc: "delegate authorization period without limit", genState: withDAs(types.DelegateAuthorization{
			CorporationId: 1, Delegate: addr, Expiration: &exp, Period: &period,
		}), valid: false},
		{desc: "delegate authorization zero period", genState: withDAs(types.DelegateAuthorization{
			CorporationId: 1, Delegate: addr, SpendLimit: limit, RemainingSpend: limit, Expiration: &exp, Period: new(time.Duration),
		}), valid: false},
		{desc: "fee grant session value", genState: withFG(types.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION), valid: true},
		{desc: "fee grant unspecified value", genState: withFG(types.MsgType_MSG_TYPE_UNSPECIFIED), valid: false},
		{desc: "fee grant duplicate key", genState: &types.GenesisState{FeeGrants: []types.FeeGrant{
			{GrantorCorporationId: 1, Grantee: addr, MsgTypes: digest},
			{GrantorCorporationId: 1, Grantee: strings.ToUpper(addr), MsgTypes: digest},
		}}, valid: false},
		{desc: "vs operator authorization duplicate key", genState: &types.GenesisState{VsOperatorAuthorizations: []types.VSOperatorAuthorization{
			vsoa(1, 1, addr), vsoa(2, 1, strings.ToUpper(addr)),
		}}, valid: false},
		{desc: "delegate that is a vs operator of its corporation", genState: &types.GenesisState{
			DelegateAuthorizations:   []types.DelegateAuthorization{{CorporationId: 1, Delegate: addr, MsgTypes: digest}},
			VsOperatorAuthorizations: []types.VSOperatorAuthorization{vsoa(1, 1, strings.ToUpper(addr))},
		}, valid: false},
		{desc: "delegate that is a vs operator of another corporation", genState: &types.GenesisState{
			DelegateAuthorizations:   []types.DelegateAuthorization{{CorporationId: 1, Delegate: addr, MsgTypes: digest}},
			VsOperatorAuthorizations: []types.VSOperatorAuthorization{vsoa(1, 2, addr)},
		}, valid: true},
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
