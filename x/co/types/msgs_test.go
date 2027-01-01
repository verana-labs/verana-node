package types_test

import (
	"strings"
	"testing"
	"time"

	cdctypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// Valid bech32 fixtures (deterministically generated from labels).
const (
	tSigner    = "cosmos1hfyt5r4f3rnu5gqrgfwr4446zgn00gdj0nn7dx"
	tDelegate  = "cosmos1fvz0kp4jfseea3zyduu78dd5yqcwrarwtxthjn"
	tCorp      = "cosmos14wcc52lpsxwuxxhqjxrhvuumhm0xr6z247un93"
	tMember    = "cosmos1jpjwc8r9y5xqpj7q3w9c2qhda0ednjcmxvtna4"
	tAuthority = "cosmos1z39xu0w27yfq58dmqyk7efuyqt43kvfc0jdte2"
)

func validDecisionPolicy(t *testing.T) *cdctypes.Any {
	t.Helper()
	a, err := cdctypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{
		Threshold: "1",
		Windows: &group.DecisionPolicyWindows{
			VotingPeriod: 0,
		},
	})
	require.NoError(t, err)
	return a
}

func TestMsgUpdateParams_ValidateBasic(t *testing.T) {
	t.Run("happy path", func(t *testing.T) {
		require.NoError(t, (&types.MsgUpdateParams{Signer: tAuthority, Params: types.DefaultParams()}).ValidateBasic())
	})
	t.Run("empty authority", func(t *testing.T) {
		require.ErrorIs(t, (&types.MsgUpdateParams{Signer: ""}).ValidateBasic(), sdkerrors.ErrInvalidAddress)
	})
	t.Run("malformed bech32 authority", func(t *testing.T) {
		require.ErrorIs(t, (&types.MsgUpdateParams{Signer: "cosmos1signer", Params: types.DefaultParams()}).ValidateBasic(), sdkerrors.ErrInvalidAddress)
	})
}

func TestMsgCreateCorporation_ValidateBasic(t *testing.T) {
	base := func() *types.MsgCreateCorporation {
		return &types.MsgCreateCorporation{
			Signer:         tSigner,
			Members:        []types.Member{{Address: tMember, Weight: "1"}},
			DecisionPolicy: validDecisionPolicy(t),
			Vid:            "did:example:1",
			Language:       "en",
			DocUrl:         "https://example.com/cgf.pdf",
			DocDigestSri:   "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb",
			NgfVersion:     1,
		}
	}
	require.NoError(t, base().ValidateBasic())

	cases := []struct {
		name    string
		mutate  func(*types.MsgCreateCorporation)
		errKind error // optional: error to assert via ErrorIs
	}{
		{"empty signer", func(m *types.MsgCreateCorporation) { m.Signer = "" }, sdkerrors.ErrInvalidAddress},
		{"malformed bech32 signer", func(m *types.MsgCreateCorporation) { m.Signer = "cosmos1signer" }, sdkerrors.ErrInvalidAddress},
		{"no members", func(m *types.MsgCreateCorporation) { m.Members = nil }, types.ErrInvalidMembers},
		{"member no addr", func(m *types.MsgCreateCorporation) { m.Members = []types.Member{{Weight: "1"}} }, types.ErrInvalidMembers},
		{"member malformed bech32", func(m *types.MsgCreateCorporation) { m.Members = []types.Member{{Address: "cosmos1m", Weight: "1"}} }, sdkerrors.ErrInvalidAddress},
		{"member no weight", func(m *types.MsgCreateCorporation) { m.Members = []types.Member{{Address: tMember}} }, types.ErrInvalidMembers},
		{"nil decision_policy", func(m *types.MsgCreateCorporation) { m.DecisionPolicy = nil }, types.ErrInvalidDecisionPolicy},
		{"vid not a URI", func(m *types.MsgCreateCorporation) { m.Vid = "not a uri" }, vstypes.ErrInvalidVid},
		{"vid too long", func(m *types.MsgCreateCorporation) {
			m.Vid = "did:example:" + strings.Repeat("a", vstypes.MaxVidLength)
		}, vstypes.ErrInvalidVid},
		{"malformed vs_account", func(m *types.MsgCreateCorporation) { m.VsAccount = "cosmos1vs" }, sdkerrors.ErrInvalidAddress},
		{"no ngf_version", func(m *types.MsgCreateCorporation) { m.NgfVersion = 0 }, types.ErrNgfVersionNotInForce},
		{"vs_account parameter without msg types", func(m *types.MsgCreateCorporation) {
			m.VsAccount, m.VsAccountFeeSpendLimit = tDelegate, sdk.NewCoins(sdk.NewInt64Coin("uvna", 1))
		}, vstypes.ErrInvalidRequest},
		{"msg types without vs_account", func(m *types.MsgCreateCorporation) {
			m.VsAccountMsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER}
		}, vstypes.ErrInvalidRequest},
		{"msg type not permitted", func(m *types.MsgCreateCorporation) {
			m.VsAccount, m.VsAccountMsgTypes = tDelegate, []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM}
		}, nil},
		{"period without spend limit", func(m *types.MsgCreateCorporation) {
			p := time.Hour
			m.VsAccount, m.VsAccountMsgTypes, m.VsAccountPeriod = tDelegate, []detypes.MsgType{detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER}, &p
		}, nil},
		{"empty lang", func(m *types.MsgCreateCorporation) { m.Language = "" }, types.ErrInvalidLanguage},
		{"bad lang", func(m *types.MsgCreateCorporation) { m.Language = "x!!" }, types.ErrInvalidLanguage},
		{"underscore lang", func(m *types.MsgCreateCorporation) { m.Language = "sr_Latn_RS" }, types.ErrInvalidLanguage},
		{"empty url", func(m *types.MsgCreateCorporation) { m.DocUrl = "" }, types.ErrInvalidURL},
		{"bad url", func(m *types.MsgCreateCorporation) { m.DocUrl = "not a url" }, types.ErrInvalidURL},
		{"empty digest", func(m *types.MsgCreateCorporation) { m.DocDigestSri = "" }, types.ErrInvalidDigestSRI},
		{"bad digest", func(m *types.MsgCreateCorporation) { m.DocDigestSri = "md5-deadbeef" }, types.ErrInvalidDigestSRI},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := base()
			tc.mutate(m)
			err := m.ValidateBasic()
			require.Error(t, err)
			if tc.errKind != nil {
				require.ErrorIs(t, err, tc.errKind)
			}
		})
	}
}

// A vid is optional; without one there is no entry to configure.
func TestMsgCreateCorporation_WithoutVid(t *testing.T) {
	base := func() *types.MsgCreateCorporation {
		return &types.MsgCreateCorporation{
			Signer: tSigner, Members: []types.Member{{Address: tMember, Weight: "1"}}, DecisionPolicy: validDecisionPolicy(t),
			Language: "en", DocUrl: "https://example.com/cgf.pdf", DocDigestSri: "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb", NgfVersion: 1,
		}
	}
	require.NoError(t, base().ValidateBasic())

	period := time.Hour
	coins := sdk.NewCoins(sdk.NewInt64Coin("uvna", 1))
	for name, mutate := range map[string]func(*types.MsgCreateCorporation){
		"vs_account": func(m *types.MsgCreateCorporation) { m.VsAccount = tDelegate },
		"vs_account_msg_types": func(m *types.MsgCreateCorporation) {
			m.VsAccountMsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER}
		},
		"vs_account_spend_limit":     func(m *types.MsgCreateCorporation) { m.VsAccountSpendLimit = coins },
		"vs_account_fee_spend_limit": func(m *types.MsgCreateCorporation) { m.VsAccountFeeSpendLimit = coins },
		"vs_account_period":          func(m *types.MsgCreateCorporation) { m.VsAccountPeriod = &period },
		"the whole group": func(m *types.MsgCreateCorporation) {
			m.VsAccount, m.VsAccountMsgTypes, m.VsAccountSpendLimit, m.VsAccountPeriod = tDelegate, []detypes.MsgType{detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER}, coins, &period
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := base()
			mutate(m)
			require.ErrorIs(t, m.ValidateBasic(), vstypes.ErrInvalidRequest)
		})
	}

	// With a vid the same account and configuration pass.
	m := base()
	m.Vid, m.VsAccount, m.VsAccountMsgTypes = "did:example:1", tDelegate, []detypes.MsgType{detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER}
	require.NoError(t, m.ValidateBasic())

	m.Vid = "not a did"
	require.ErrorIs(t, m.ValidateBasic(), vstypes.ErrInvalidVid)
}

// Limits arrive in the order of repeated CLI flags; the configuration sorts copies.
func TestMsgCreateCorporation_VsAccountConfigSortsLimits(t *testing.T) {
	inFlagOrder := func() sdk.Coins { return sdk.Coins{sdk.NewInt64Coin("uvna", 10), sdk.NewInt64Coin("uatom", 3)} }
	m := &types.MsgCreateCorporation{
		Signer: tSigner, Members: []types.Member{{Address: tMember, Weight: "1"}}, DecisionPolicy: validDecisionPolicy(t),
		Vid: "did:example:1", Language: "en", DocUrl: "https://example.com/cgf.pdf", DocDigestSri: "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb", NgfVersion: 1,
		VsAccount: tDelegate, VsAccountMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER},
		VsAccountSpendLimit: inFlagOrder(), VsAccountFeeSpendLimit: inFlagOrder(),
	}
	require.NoError(t, m.ValidateBasic())
	cfg := m.VsAccountConfig()
	require.Equal(t, sdk.NewCoins(inFlagOrder()...), cfg.SpendLimit)
	require.Equal(t, sdk.NewCoins(inFlagOrder()...), cfg.FeeSpendLimit)
	require.Equal(t, inFlagOrder(), m.VsAccountSpendLimit)
}

func TestMsgUpdateCorporation_ValidateBasic(t *testing.T) {
	base := func() *types.MsgUpdateCorporation {
		return &types.MsgUpdateCorporation{Corporation: tCorp, Signer: tDelegate, VsId: 2}
	}
	require.NoError(t, base().ValidateBasic())

	cases := []struct {
		name    string
		mutate  func(*types.MsgUpdateCorporation)
		errKind error
	}{
		{"empty corporation", func(m *types.MsgUpdateCorporation) { m.Corporation = "" }, sdkerrors.ErrInvalidAddress},
		{"malformed bech32 corporation", func(m *types.MsgUpdateCorporation) { m.Corporation = "cosmos1corp" }, sdkerrors.ErrInvalidAddress},
		{"empty delegate", func(m *types.MsgUpdateCorporation) { m.Signer = "" }, sdkerrors.ErrInvalidAddress},
		{"malformed bech32 delegate", func(m *types.MsgUpdateCorporation) { m.Signer = "cosmos1op" }, sdkerrors.ErrInvalidAddress},
		{"no vs_id", func(m *types.MsgUpdateCorporation) { m.VsId = 0 }, types.ErrInvalidVsID},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := base()
			tc.mutate(m)
			err := m.ValidateBasic()
			require.Error(t, err)
			if tc.errKind != nil {
				require.ErrorIs(t, err, tc.errKind)
			}
		})
	}
}

func TestMsgSetSponsor_ValidateBasic(t *testing.T) {
	require.NoError(t, (&types.MsgSetSponsor{Signer: tCorp}).ValidateBasic())
	require.NoError(t, (&types.MsgSetSponsor{Signer: tCorp, SponsorCorporationId: 2}).ValidateBasic())
	require.ErrorIs(t, (&types.MsgSetSponsor{Signer: "cosmos1corp"}).ValidateBasic(), sdkerrors.ErrInvalidAddress)
}
