package journeys

import (
	"context"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosaccount"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// exVeranaModules are the modules whose events record the registry's state changes.
var exVeranaModules = map[string]bool{"ac": true, "co": true, "cs": true, "de": true, "di": true, "ds": true, "ec": true, "gf": true, "td": true, "vs": true, "xr": true}

func init() {
	Register(Journey{ID: 743, Area: "ex", Name: "Trigger Resolver: VS account, owner and ancestor paths, refusals, no bar or ecosystem acceptance check",
		Run: RunExTriggerResolverJourney})
}

// RunExTriggerResolverJourney covers the three authorization paths of Trigger Resolver ([MOD-AC-MSG-15-2-2]) in the
// vs_id and id forms, its basic checks, its event, and that neither GF-CHECK-3 nor BAR-CHECK-1 applies.
func RunExTriggerResolverJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	trigger := detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER
	e, err := lib.NewEcosystem(client, ctx, "x743_e", func(m *cstypes.MsgCreateCredentialSchema) {
		exGrantorModes(m)
		m.HolderOnboardingMode = uint32(cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS)
	}, &actypes.MsgCreateRootAccreditation{},
		detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, trigger, detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION)
	if err != nil {
		return err
	}
	g, err := lib.NewParticipant(client, ctx, "x743_g", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, trigger)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "x743_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, trigger)
	if err != nil {
		return err
	}
	z, err := lib.NewParticipant(client, ctx, "x743_z", e.ID, trigger)
	if err != nil {
		return err
	}
	y, err := lib.NewParticipant(client, ctx, "x743_y", e.ID)
	if err != nil {
		return err
	}
	h, err := lib.NewParticipant(client, ctx, "x743_h", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING)
	if err != nil {
		return err
	}
	n, err := lib.NewCorporation(client, ctx, "x743_n", trigger)
	if err != nil {
		return err
	}
	budget := lib.Uvna(math.NewInt(1_000_000))
	gVS, gAcct, gAddr, err := g.NewVSAccount(client, ctx, "x743_gvs", budget, trigger)
	if err != nil {
		return err
	}
	aVS, aAcct, aAddr, err := a.NewVSAccount(client, ctx, "x743_avs", budget, trigger)
	if err != nil {
		return err
	}
	aVS2, aAcct2, aAddr2, err := a.NewVSAccount(client, ctx, "x743_avs2", budget, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE)
	if err != nil {
		return err
	}
	igID, err := lib.ExOnboard(client, ctx, g, e.Corporation, tdtypes.AccreditationRole_ISSUER_GRANTOR, e.RootID, gVS, nil, nil)
	if err != nil {
		return err
	}
	iID, err := lib.ExOnboard(client, ctx, a, g, tdtypes.AccreditationRole_ISSUER, igID, aVS, nil, nil)
	if err != nil {
		return err
	}
	pending, err := lib.ExStartOnboarding(client, ctx, a, tdtypes.AccreditationRole_ISSUER, igID, aVS2, nil)
	if err != nil {
		return err
	}
	hID, err := lib.ExOnboard(client, ctx, h, a, tdtypes.AccreditationRole_HOLDER, iID, h.VsID, nil, nil)
	if err != nil {
		return err
	}
	vid := func(vsID uint64) string {
		r, err := lib.QueryVerifiableService(client, ctx, vsID)
		if err != nil {
			return ""
		}
		return r.VerifiableService.Vid
	}
	msg := func(corp *lib.Corporation, signer string, vsID, id uint64) *actypes.MsgTriggerResolver {
		return &actypes.MsgTriggerResolver{Corporation: corp.Policy, Signer: signer, VsId: vsID, Id: id}
	}
	signed := func(acct cosmosaccount.Account, m sdk.Msg) (lib.Events, error) { return lib.Send(client, ctx, acct, m) }
	// ok checks a trigger passed and its event names the service entry, its identifier and the entry of the id form only.
	ok := func(name string, evs lib.Events, err error, vsID, id uint64) {
		ev := evs.First(actypes.EventTypeTriggerResolver)
		form := ev["accreditation_id"] == ""
		if id != 0 {
			form = ev.Uint("accreditation_id") == id
		}
		others := 0
		for _, x := range evs {
			if exVeranaModules[x["module"]] && x["@type"] != actypes.EventTypeTriggerResolver {
				others++
			}
		}
		c.Check(name, err == nil && ev.Uint("vs_id") == vsID && ev["vid"] == vid(vsID) && ev["vid"] != "" && form && others == 0, err, ev)
	}

	// Path 1: the VS account of the target entry, in both forms.
	evs, err := signed(aAcct, msg(a, aAddr, aVS, 0))
	ok("the VS account of the entry triggers by vs_id", evs, err, aVS, 0)
	evs, err = signed(aAcct, msg(a, aAddr, 0, iID))
	ok("the VS account of the entry triggers by its accreditation", evs, err, aVS, iID)
	_, err = signed(aAcct2, msg(a, aAddr2, aVS2, 0))
	c.Check("a VS account whose entry does not list Trigger Resolver refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)
	_, err = signed(gAcct, msg(g, gAddr, aVS, 0))
	c.Check("another corporation's VS account refused by vs_id", lib.ErrIs(err, actypes.ErrNotAuthorized, "does not own service"), err)

	// Path 2: the owner's delegate or group, vs_id form only.
	evs, err = a.Send(client, ctx, msg(a, a.DelegateAddr, aVS, 0))
	ok("the owner's delegate triggers by vs_id", evs, err, aVS, 0)
	evs, err = a.Propose(client, ctx, msg(a, a.Policy, aVS, 0))
	ok("the owner's group triggers by vs_id", evs, err, aVS, 0)
	c.Check("the group-path event carries the message", evs.First(actypes.EventTypeTriggerResolver)["msg"] != "", evs.First(actypes.EventTypeTriggerResolver))
	_, err = y.Propose(client, ctx, msg(y, y.Policy, aVS, 0))
	c.Check("another corporation's group refused by vs_id", lib.ErrHas(err, "does not own service"), err)
	_, err = y.Send(client, ctx, msg(y, y.DelegateAddr, y.VsID, 0))
	c.Check("a delegate not authorized for Trigger Resolver refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)
	_, err = g.Send(client, ctx, msg(g, g.DelegateAddr, aVS, 0))
	c.Check("another corporation's delegate refused by vs_id", lib.ErrIs(err, actypes.ErrNotAuthorized, "does not own service"), err)
	_, err = g.Send(client, ctx, msg(g, g.DelegateAddr, 0, igID))
	c.Check("the owner's delegate does not trigger by accreditation", lib.ErrIs(err, actypes.ErrNotAuthorized), err)

	// Path 3: ancestors of the entry, through a delegate, a group or the VS account of the ancestor entry.
	evs, err = g.Send(client, ctx, msg(g, g.DelegateAddr, 0, iID))
	ok("the grantor's delegate triggers on its descendant", evs, err, aVS, iID)
	evs, err = signed(gAcct, msg(g, gAddr, 0, iID))
	ok("the VS account of the grantor entry triggers on its descendant", evs, err, aVS, iID)
	evs, err = e.Send(client, ctx, msg(e.Corporation, e.DelegateAddr, 0, iID))
	ok("the root's delegate triggers two levels down", evs, err, aVS, iID)
	evs, err = e.Propose(client, ctx, msg(e.Corporation, e.Policy, 0, iID))
	ok("the root's group triggers two levels down", evs, err, aVS, iID)
	_, err = z.Send(client, ctx, msg(z, z.DelegateAddr, 0, iID))
	c.Check("a corporation outside the tree refused", lib.ErrIs(err, actypes.ErrNotAuthorized), err)
	evs, err = signed(aAcct, msg(a, aAddr, 0, hID))
	ok("the issuer's VS account asks for its holder's re-resolution", evs, err, h.VsID, hID)
	evs, err = a.Send(client, ctx, msg(a, a.DelegateAddr, 0, hID))
	ok("the issuer's delegate asks for its holder's re-resolution", evs, err, h.VsID, hID)

	// Basic checks.
	_, err = e.Send(client, ctx, msg(e.Corporation, e.DelegateAddr, 0, pending))
	c.Check("an entry still pending refused", lib.ErrIs(err, actypes.ErrAccreditationNotActive), err)
	_, err = a.Send(client, ctx, msg(a, a.DelegateAddr, 0, 1<<40))
	c.Check("an unknown accreditation refused", lib.ErrIs(err, actypes.ErrAccreditationNotFound), err)
	_, err = a.Send(client, ctx, msg(a, a.DelegateAddr, 1<<40, 0))
	c.Check("an unknown service entry refused", lib.ErrIs(err, vstypes.ErrVerifiableServiceNotFound), err)
	_, err = a.Send(client, ctx, msg(a, a.DelegateAddr, aVS, iID))
	c.Check("both forms at once refused", lib.ErrHas(err, "exactly one of vs_id and id"), err)
	_, err = a.Send(client, ctx, msg(a, a.DelegateAddr, 0, 0))
	c.Check("neither form refused", lib.ErrHas(err, "exactly one of vs_id and id"), err)

	// Neither GF-CHECK-3 nor BAR-CHECK-1: a corporation outside the ecosystem's framework, or barred in it, still triggers.
	evs, err = n.Send(client, ctx, msg(n, n.DelegateAddr, n.VsID, 0))
	ok("a corporation that accepted no ecosystem governance framework triggers", evs, err, n.VsID, 0)
	exclude := func(excluded bool) error {
		_, err := e.Send(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: aVS, SchemaId: e.SchemaID,
			Role: tdtypes.AccreditationRole_ISSUER, Excluded: excluded})
		return err
	}
	if err := exclude(true); err != nil {
		return err
	}
	evs, err = a.Send(client, ctx, msg(a, a.DelegateAddr, aVS, 0))
	ok("a barred corporation triggers by vs_id", evs, err, aVS, 0)
	evs, err = signed(aAcct, msg(a, aAddr, aVS, 0))
	ok("the VS account of a barred participation triggers by vs_id", evs, err, aVS, 0)
	_, err = g.Send(client, ctx, msg(g, g.DelegateAddr, 0, iID))
	c.Check("the entry of an excluded participation is not active", lib.ErrIs(err, actypes.ErrAccreditationNotActive), err)
	_, err = signed(aAcct, msg(a, aAddr, 0, hID))
	c.Check("an excluded validator entry confers no authority over its holder's entry", lib.ErrIs(err, actypes.ErrNotAuthorized), err)
	if err := exclude(false); err != nil {
		return err
	}
	evs, err = g.Send(client, ctx, msg(g, g.DelegateAddr, 0, iID))
	ok("the entry is active again once the exclusion is lifted", evs, err, aVS, iID)
	return c.Err()
}
