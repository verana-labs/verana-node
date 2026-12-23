package journeys

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 6, Area: "co", Name: "Create Corporation: every basic and fee check refuses", Run: RunCoCreateRefusalsJourney, Needs: []string{lib.PlatformNeedFees}})
}

// RunCoCreateRefusalsJourney covers the basic checks [MOD-CO-MSG-1-2-1], the fee check [MOD-CO-MSG-1-2-2]
// and the policy-account check of the execution [MOD-CO-MSG-1-3] of Create Corporation.
func RunCoCreateRefusalsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	fees, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
	creation := fees.Corporation.Add(fees.GfDocument).Add(fees.Service)
	ngf, err := coNgfVersion(client, ctx)
	if err != nil {
		return err
	}
	creator, creatorAddr, err := lib.Account(client, ctx, lib.Unique("co6_creator"))
	if err != nil {
		return err
	}
	base := func() *cotypes.MsgCreateCorporation {
		return &cotypes.MsgCreateCorporation{
			Signer: creatorAddr, Members: []cotypes.Member{{Address: creatorAddr, Weight: "1"}}, DecisionPolicy: coThreshold("1", time.Minute),
			Vid: lib.GenerateUniqueDID(client, ctx), Language: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, NgfVersion: ngf,
		}
	}
	refused := func(name string, set func(*cotypes.MsgCreateCorporation), ok func(error) bool) {
		m := base()
		set(m)
		_, err := lib.Send(client, ctx, creator, m)
		c.Check(name, ok(err), err)
	}
	has := func(parts ...string) func(error) bool {
		return func(err error) bool { return lib.ErrHas(err, parts...) }
	}
	is := func(want interface{ Error() string }, parts ...string) func(error) bool {
		return func(err error) bool { return lib.ErrHas(err, append([]string{want.Error()}, parts...)...) }
	}

	// members and decision_policy
	refused("no member refused", func(m *cotypes.MsgCreateCorporation) { m.Members = nil }, is(cotypes.ErrInvalidMembers, "at least one entry"))
	refused("member with an invalid address refused", func(m *cotypes.MsgCreateCorporation) { m.Members[0].Address = "verana1notanaddress" },
		is(sdkerrors.ErrInvalidAddress, "members[0].address"))
	for _, w := range []string{"0", "-1", "abc"} {
		refused(fmt.Sprintf("member weight %q refused", w), func(m *cotypes.MsgCreateCorporation) { m.Members[0].Weight = w },
			is(cotypes.ErrInvalidMembers, "weight must be a positive decimal"))
	}
	refused("member without a weight refused", func(m *cotypes.MsgCreateCorporation) { m.Members[0].Weight = "" }, is(cotypes.ErrInvalidMembers, "weight is required"))
	refused("duplicate member refused", func(m *cotypes.MsgCreateCorporation) { m.Members = append(m.Members, m.Members[0]) }, has("members", "duplicate value"))
	refused("no decision policy refused", func(m *cotypes.MsgCreateCorporation) { m.DecisionPolicy = nil }, is(cotypes.ErrInvalidDecisionPolicy, "decision_policy is required"))
	refused("zero threshold refused", func(m *cotypes.MsgCreateCorporation) { m.DecisionPolicy = coThreshold("0", time.Minute) }, has("threshold: expected a positive decimal"))
	refused("percentage above 1 refused", func(m *cotypes.MsgCreateCorporation) {
		m.DecisionPolicy = coDecisionPolicy(&group.PercentageDecisionPolicy{Percentage: "1.5", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Minute}})
	}, has("percentage must be > 0 and <= 1"))
	refused("zero voting period refused", func(m *cotypes.MsgCreateCorporation) { m.DecisionPolicy = coThreshold("1", 0) }, has("voting period cannot be zero"))
	refused("decision policy of another type refused", func(m *cotypes.MsgCreateCorporation) {
		m.DecisionPolicy = coAny(&banktypes.MsgSend{FromAddress: creatorAddr, ToAddress: creatorAddr})
	}, has("no concrete type registered", "group.DecisionPolicy"))

	// vid
	refused("VS account without a VID refused", func(m *cotypes.MsgCreateCorporation) { m.Vid, m.VsAccount = "", lib.CoRandomAddress() },
		is(vstypes.ErrInvalidRequest, "require vid"))
	refused("VS account parameters without a VID refused", func(m *cotypes.MsgCreateCorporation) {
		m.Vid, m.VsAccountMsgTypes = "", []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	}, is(vstypes.ErrInvalidRequest, "require vid"))
	refused("VID that is no DID refused", func(m *cotypes.MsgCreateCorporation) { m.Vid = "not a did" }, is(vstypes.ErrInvalidVid, "is not a DID"))
	refused("VID that is a DID URL refused", func(m *cotypes.MsgCreateCorporation) { m.Vid = "did:web:example.com#key-1" }, is(vstypes.ErrInvalidVid, "is not a DID"))
	refused("VID of 513 characters refused", func(m *cotypes.MsgCreateCorporation) { m.Vid = "did:example:" + strings.Repeat("a", 501) },
		is(vstypes.ErrInvalidVid, "exceeds 512"))

	// an existing entry and its VS account
	owner := lib.CoRandomAddress()
	taken := lib.GenerateUniqueDID(client, ctx)
	m := base()
	m.Vid, m.VsAccount = taken, owner
	_, evs, err := lib.CoSend(client, ctx, creator, m)
	c.Check("corporation with a VS account created", err == nil, err)
	refused("VID of an existing entry refused", func(m *cotypes.MsgCreateCorporation) { m.Vid = taken }, is(vstypes.ErrVidTaken))
	refused("VS account of another corporation's entry refused", func(m *cotypes.MsgCreateCorporation) { m.VsAccount = owner },
		is(vstypes.ErrInvalidVsAccount, fmt.Sprintf("is the VS account of corporation %s", evs.First(cotypes.EventTypeCreateCorporation)["corporation_id"])))

	// the VS account configuration group
	limit := lib.Uvna(math.NewInt(1_000_000))
	hour := time.Hour
	refused("spend limit without message types refused", func(m *cotypes.MsgCreateCorporation) {
		m.VsAccount, m.VsAccountSpendLimit = lib.CoRandomAddress(), limit
	}, is(vstypes.ErrInvalidRequest, "require vs_account_msg_types"))
	refused("fee spend limit without message types refused", func(m *cotypes.MsgCreateCorporation) {
		m.VsAccount, m.VsAccountFeeSpendLimit = lib.CoRandomAddress(), limit
	}, is(vstypes.ErrInvalidRequest, "require vs_account_msg_types"))
	refused("period without message types refused", func(m *cotypes.MsgCreateCorporation) {
		m.VsAccount, m.VsAccountPeriod = lib.CoRandomAddress(), &hour
	}, is(vstypes.ErrInvalidRequest, "require vs_account_msg_types"))
	refused("message types without a VS account refused", func(m *cotypes.MsgCreateCorporation) {
		m.VsAccountMsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	}, is(vstypes.ErrInvalidRequest, "require vs_account"))
	refused("message type a VS account cannot hold refused", func(m *cotypes.MsgCreateCorporation) {
		m.VsAccount, m.VsAccountMsgTypes = lib.CoRandomAddress(), []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM}
	}, is(detypes.ErrInvalidMsgType, "not permitted"))
	refused("zero fee spend limit refused", func(m *cotypes.MsgCreateCorporation) {
		m.VsAccount, m.VsAccountMsgTypes = lib.CoRandomAddress(), []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
		m.VsAccountFeeSpendLimit = sdk.Coins{sdk.Coin{Denom: "uvna", Amount: math.ZeroInt()}}
	}, is(detypes.ErrInvalidVSAccountConfig, "fee_spend_limit"))
	refused("period without a spend limit refused", func(m *cotypes.MsgCreateCorporation) {
		m.VsAccount, m.VsAccountMsgTypes, m.VsAccountPeriod = lib.CoRandomAddress(), []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, &hour
	}, is(detypes.ErrInvalidVSAccountConfig, "a period requires a spend_limit"))
	refused("invalid VS account refused", func(m *cotypes.MsgCreateCorporation) { m.VsAccount = "verana1notanaddress" }, is(sdkerrors.ErrInvalidAddress, "vs_account"))
	next, err := lib.CoNextPolicyAddress(client, ctx)
	if err != nil {
		return err
	}
	refused("VS account that is the new policy account refused", func(m *cotypes.MsgCreateCorporation) { m.VsAccount = next },
		is(vstypes.ErrInvalidVsAccount, "must not be the corporation's policy_address"))

	// language, document and network framework version
	refused("missing language refused", func(m *cotypes.MsgCreateCorporation) { m.Language = "" }, is(cotypes.ErrInvalidLanguage, "language is required"))
	refused("malformed language tag refused", func(m *cotypes.MsgCreateCorporation) { m.Language = "english!" }, is(cotypes.ErrInvalidLanguage))
	refused("language tag of 18 characters refused", func(m *cotypes.MsgCreateCorporation) { m.Language = "zh-Hant-TW-x-abcde" }, is(cotypes.ErrInvalidLanguage))
	refused("missing document URL refused", func(m *cotypes.MsgCreateCorporation) { m.DocUrl = "" }, is(cotypes.ErrInvalidURL, "doc_url is required"))
	refused("invalid document URL refused", func(m *cotypes.MsgCreateCorporation) { m.DocUrl = "not a url" }, is(cotypes.ErrInvalidURL))
	refused("missing document digest refused", func(m *cotypes.MsgCreateCorporation) { m.DocDigestSri = "" }, is(cotypes.ErrInvalidDigestSRI, "doc_digest_sri is required"))
	refused("invalid document digest refused", func(m *cotypes.MsgCreateCorporation) { m.DocDigestSri = "md5-AAAA" }, is(cotypes.ErrInvalidDigestSRI))
	refused("missing NGF version refused", func(m *cotypes.MsgCreateCorporation) { m.NgfVersion = 0 }, is(cotypes.ErrNgfVersionNotInForce, "ngf_version is required"))
	refused("NGF version not in force refused", func(m *cotypes.MsgCreateCorporation) { m.NgfVersion = ngf + 1 },
		is(cotypes.ErrNgfVersionNotInForce, fmt.Sprintf("version in force %d", ngf)))
	m = base()
	m.Language = "zh-Hant-TW-x-abcd"
	_, err = lib.Send(client, ctx, creator, m)
	c.Check("language tag of 17 characters accepted", err == nil, err)

	// The signer must hold the sum of the creation fees once the fee is paid.
	poor, poorAddr, err := lib.NewKey(client, lib.Unique("co6_poor"))
	if err != nil {
		return err
	}
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	gas := uint64(2_000_000)
	fee := lib.RequiredFee(gp.NetworkGasPriceNative, gas)
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, poorAddr, lib.Uvna(fee.Add(creation).SubRaw(1))); err != nil {
		return err
	}
	m = base()
	m.Signer, m.Members = poorAddr, []cotypes.Member{{Address: poorAddr, Weight: "1"}}
	resp, err := lib.BroadcastWithFee(client, ctx, poor, lib.TxFee{Gas: gas, Fee: lib.Uvna(fee)}, m)
	c.Check("signer short of the creation fees by 1 refused in execution", err == nil && lib.CodeIs(resp, sdkerrors.ErrInsufficientFunds) &&
		strings.Contains(resp.RawLog, "the creation fees are "+creation.String()), err, resp)
	c.Check("refused creation charged the fee only", c.Balance(client, ctx, poorAddr).Equal(creation.SubRaw(1)), c.Balance(client, ctx, poorAddr))
	_, err = vstypes.NewQueryClient(client.Context()).GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Vid: m.Vid})
	c.Check("nothing registered under the VID", c.Absent(err), err)
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, poorAddr, lib.Uvna(fee.AddRaw(1))); err != nil {
		return err
	}
	resp, err = lib.BroadcastWithFee(client, ctx, poor, lib.TxFee{Gas: gas, Fee: lib.Uvna(fee)}, m)
	c.Check("signer holding exactly the creation fees after the fee creates the corporation", err == nil && resp.Code == 0, err, resp)
	c.Check("signer left with nothing", c.Balance(client, ctx, poorAddr).IsZero(), c.Balance(client, ctx, poorAddr))
	return c.Err()
}
