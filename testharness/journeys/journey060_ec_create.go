package journeys

import (
	"context"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 60, Area: "ec", Name: "Create Ecosystem: preconditions, state, events, shared identifier, group path", Run: RunEcCreateJourney})
}

// RunEcCreateJourney covers MOD-ES-MSG-1: every precondition that can be triggered, the entries it creates
// (ecosystem, version 1 active, its document), its event and funding, and the group-proposal path.
func RunEcCreateJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	own, err := lib.NewCorporation(client, ctx, "ec60_own", detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM, detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	other, err := lib.NewCorporation(client, ctx, "ec60_other", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	stranger, strangerAddr, err := lib.Account(client, ctx, "ec60_stranger")
	if err != nil {
		return err
	}
	msg := func(m func(*ectypes.MsgCreateEcosystem)) *ectypes.MsgCreateEcosystem {
		x := &ectypes.MsgCreateEcosystem{Corporation: own.Policy, Signer: own.DelegateAddr, VsId: own.VsID, Language: "en",
			DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI}
		if m != nil {
			m(x)
		}
		return x
	}
	refused := func(name string, m func(*ectypes.MsgCreateEcosystem), parts ...string) {
		_, err := own.Send(client, ctx, msg(m))
		c.Check(name, lib.ErrHas(err, parts...), err)
	}

	// AUTHZ-CHECK-5 and AUTHZ-CHECK-1.
	_, err = other.Send(client, ctx, &ectypes.MsgCreateEcosystem{Corporation: other.Policy, Signer: other.DelegateAddr, VsId: other.VsID,
		Language: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI})
	c.Check("delegate not authorized for Create Ecosystem refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)
	_, err = lib.Send(client, ctx, stranger, msg(func(m *ectypes.MsgCreateEcosystem) { m.Signer = strangerAddr }))
	c.Check("account with no delegate authorization refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	_, err = lib.Send(client, ctx, stranger, msg(func(m *ectypes.MsgCreateEcosystem) { m.Corporation, m.Signer = strangerAddr, strangerAddr }))
	c.Check("corporation that is not a registered policy address refused (AUTHZ-CHECK-5)", lib.ErrIs(err, cotypes.ErrCorporationNotRegistered), err)

	// Basic checks of MOD-ES-MSG-1-2-1.
	refused("vs_id of another corporation refused (VID ownership)", func(m *ectypes.MsgCreateEcosystem) { m.VsId = other.VsID },
		ectypes.ErrVerifiableServiceNotOwned.Error())
	refused("unknown vs_id refused", func(m *ectypes.MsgCreateEcosystem) { m.VsId = 1 << 50 }, vstypes.ErrVerifiableServiceNotFound.Error())
	refused("missing vs_id refused", func(m *ectypes.MsgCreateEcosystem) { m.VsId = 0 }, ectypes.ErrInvalidSubject.Error())
	refused("missing language refused", func(m *ectypes.MsgCreateEcosystem) { m.Language = "" }, ectypes.ErrInvalidLanguage.Error())
	refused("malformed language tag refused", func(m *ectypes.MsgCreateEcosystem) { m.Language = "en_US!" }, ectypes.ErrInvalidLanguage.Error())
	refused("language tag over 17 characters refused", func(m *ectypes.MsgCreateEcosystem) { m.Language = "en-US-x-abcd-efghi" }, ectypes.ErrInvalidLanguage.Error())
	refused("missing doc_url refused", func(m *ectypes.MsgCreateEcosystem) { m.DocUrl = "" }, ectypes.ErrInvalidURL.Error())
	refused("doc_url that is not a URL refused", func(m *ectypes.MsgCreateEcosystem) { m.DocUrl = "governance framework" }, ectypes.ErrInvalidURL.Error())
	refused("doc_url without host refused", func(m *ectypes.MsgCreateEcosystem) { m.DocUrl = "https://" }, ectypes.ErrInvalidURL.Error())
	refused("missing doc_digest_sri refused", func(m *ectypes.MsgCreateEcosystem) { m.DocDigestSri = "" }, ectypes.ErrInvalidDigestSRI.Error())
	refused("doc_digest_sri of an unknown algorithm refused", func(m *ectypes.MsgCreateEcosystem) { m.DocDigestSri = "md5-MzNNbQTWCSUSi0bb" },
		ectypes.ErrInvalidDigestSRI.Error())
	refused("doc_digest_sri that is not base64 refused", func(m *ectypes.MsgCreateEcosystem) { m.DocDigestSri = "sha384-not base64!" },
		ectypes.ErrInvalidDigestSRI.Error())

	// A URL of another scheme is a valid URL.
	_, err = own.Send(client, ctx, msg(func(m *ectypes.MsgCreateEcosystem) {
		m.DocUrl = "ipfs://bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi"
	}))
	c.Known("doc_url of a non-http scheme accepted as a valid URL", err == nil, "node accepts only http(s) URLs (util/validation.IsValidURL)")

	// Happy path: the delegate creates an ecosystem on its corporation's service entry.
	deposit, err := lib.EcCreationDeposit(client, ctx)
	if err != nil {
		return err
	}
	before := c.Balance(client, ctx, own.Policy)
	evs, err := own.Send(client, ctx, msg(func(m *ectypes.MsgCreateEcosystem) { m.Language = "en-US-x-abcd-efgh" }))
	if !c.Check("authorized delegate creates an ecosystem with a 17-character tag", err == nil, err) {
		return c.Err()
	}
	ev := evs.First(ectypes.EventTypeCreateEcosystem)
	ecoID, gfvID, gfdID := ev.Uint("ecosystem_id"), ev.Uint("gfv_id"), ev.Uint("gfd_id")
	c.Check("create_ecosystem carries module, ecosystem, version, document, deposit and now", ev["module"] == ectypes.ModuleName && ecoID > 0 &&
		gfvID > 0 && gfdID > 0 && ev["deposit"] == deposit.String() && ev["now"] != "" && ev["msg"] == "", ev)
	after := c.Balance(client, ctx, own.Policy)
	c.Check("the policy address pays exactly the creation deposit", before.Sub(after).Equal(deposit), before, " -> ", after, " deposit ", deposit)
	if deposit.IsPositive() {
		c.Check("the deposit goes to the distribution pool", ev["funding_account"] == own.Policy &&
			lib.EcTransferred(evs, own.Policy, lib.EcModuleAddress("ds"), lib.Uvna(deposit)), ev)
	} else {
		c.Check("no funding account with a zero deposit", ev["funding_account"] == "", ev)
	}

	got, err := lib.QueryEcosystem(client, ctx, ecoID)
	if !c.Check("Get Ecosystem returns the new ecosystem", err == nil, err) {
		return c.Err()
	}
	e := got.Ecosystem
	now, _ := time.Parse(time.RFC3339, ev["now"])
	c.Check("ecosystem: vs_id, created now, not archived, language, version 1, no acceptance deadline", e.Id == ecoID && e.VsId == own.VsID &&
		e.Created.Truncate(time.Second).Equal(now) && !e.Archived && e.Language == "en-US-x-abcd-efgh" && e.ActiveVersion == 1 && e.AcceptanceDeadline == nil, e)
	sec := func(t time.Time) time.Time { return t.Truncate(time.Second) }
	if c.Check("one governance framework version", len(e.Versions) == 1, e.Versions) {
		v := e.Versions[0]
		c.Check("version 1 of the ecosystem, active since creation", v.Id == gfvID && v.Version == 1 && v.EcosystemId == ecoID && v.CorporationId == 0 &&
			sec(v.Created).Equal(now) && v.ActiveSince != nil && v.ActiveSince.Equal(v.Created), v)
		c.Check("its document in the ecosystem language", len(v.Documents) == 1 && v.Documents[0].Id == gfdID && v.Documents[0].GfvId == gfvID &&
			v.Documents[0].Language == "en-US-x-abcd-efgh" && v.Documents[0].Url == lib.FixtureDocURL && v.Documents[0].DigestSri == lib.FixtureDocSRI &&
			v.Documents[0].Created.Equal(v.Created), v.Documents)
	}

	// Several ecosystems may share one identifier.
	evs, err = own.Send(client, ctx, msg(nil))
	second := evs.First(ectypes.EventTypeCreateEcosystem).Uint("ecosystem_id")
	got2, gerr := lib.QueryEcosystem(client, ctx, second)
	c.Check("a second ecosystem on the same service entry gets the next id", err == nil && gerr == nil && second > ecoID && got2.Ecosystem.VsId == own.VsID, err, gerr)

	// Group-proposal path: the corporation signs for itself.
	vsID, err := own.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	if err != nil {
		return err
	}
	evs, err = own.Propose(client, ctx, msg(func(m *ectypes.MsgCreateEcosystem) { m.Signer, m.VsId = own.Policy, vsID }))
	ev = evs.First(ectypes.EventTypeCreateEcosystem)
	gid := ev.Uint("ecosystem_id")
	got, gerr = lib.QueryEcosystem(client, ctx, gid)
	c.Check("the corporation creates an ecosystem through a group proposal", err == nil && gerr == nil && got.Ecosystem.VsId == vsID, err, gerr)
	c.Check("the proposal path event carries the message", ev["msg"] != "", ev)
	_, err = own.Propose(client, ctx, msg(func(m *ectypes.MsgCreateEcosystem) { m.Signer, m.VsId = own.Policy, other.VsID }))
	c.Check("group path still checks VID ownership", lib.ErrHas(err, "not executed", ectypes.ErrVerifiableServiceNotOwned.Error()), err)

	_, err = lib.QueryEcosystem(client, ctx, 1<<50)
	c.Check("Get Ecosystem of an unknown id is NotFound", c.Absent(err), err)
	return c.Err()
}
