package journeys

import (
	"context"
	"fmt"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

func init() {
	Register(Journey{ID: 63, Area: "ec", Name: "Archive Ecosystem: toggle, preconditions, and an archived ecosystem refusing nothing", Run: RunEcArchiveJourney})
}

// RunEcArchiveJourney covers MOD-ES-MSG-3 and the informational nature of ecosystem.archived: no message
// refuses an archived ecosystem.
func RunEcArchiveJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	own, err := lib.NewCorporation(client, ctx, "ec63_own", detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM, detypes.MsgType_MSG_TYPE_ARCHIVE_ECOSYSTEM,
		detypes.MsgType_MSG_TYPE_CREATE_CREDENTIAL_SCHEMA, detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT,
		detypes.MsgType_MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION, detypes.MsgType_MSG_TYPE_CREATE_ROOT_ACCREDITATION)
	if err != nil {
		return err
	}
	other, err := lib.NewCorporation(client, ctx, "ec63_other", detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM)
	if err != nil {
		return err
	}
	_, strangerAddr, err := lib.Account(client, ctx, "ec63_stranger")
	if err != nil {
		return err
	}
	stranger, err := client.Account("ec63_stranger")
	if err != nil {
		return err
	}
	eco, err := own.CreateEcosystem(client, ctx)
	if err != nil {
		return err
	}
	otherEco, err := other.CreateEcosystem(client, ctx)
	if err != nil {
		return err
	}
	archive := func(id uint64, v bool) *ectypes.MsgArchiveEcosystem {
		return &ectypes.MsgArchiveEcosystem{Corporation: own.Policy, Signer: own.DelegateAddr, Id: id, Archive: v}
	}
	archived := func() bool {
		r, err := lib.QueryEcosystem(client, ctx, eco)
		return err == nil && r.Ecosystem.Archived
	}
	toggled := func(name string, evs lib.Events, err error, want bool) {
		ev := evs.First(ectypes.EventTypeArchiveEcosystem)
		c.Check(name, err == nil && ev["module"] == ectypes.ModuleName && ev.Uint("ecosystem_id") == eco && archived() == want, err, ev)
	}

	// Preconditions of MOD-ES-MSG-3-2-1.
	_, err = other.Send(client, ctx, &ectypes.MsgArchiveEcosystem{Corporation: other.Policy, Signer: other.DelegateAddr, Id: otherEco, Archive: true})
	c.Check("delegate not authorized for Archive Ecosystem refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)
	m := archive(eco, true)
	m.Signer = strangerAddr
	_, err = lib.Send(client, ctx, stranger, m)
	c.Check("account with no delegate authorization refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	_, err = own.Send(client, ctx, archive(otherEco, true))
	c.Check("ecosystem of another corporation refused", lib.ErrIs(err, ectypes.ErrUnauthorizedDelegate), err)
	_, err = own.Send(client, ctx, archive(1<<50, true))
	c.Check("unknown ecosystem refused", lib.ErrIs(err, ectypes.ErrEcosystemNotFound), err)
	_, err = own.Send(client, ctx, archive(0, true))
	c.Check("missing id refused", lib.ErrIs(err, ectypes.ErrInvalidSubject), err)
	_, err = own.Send(client, ctx, archive(eco, false))
	c.Check("unarchiving an ecosystem that is not archived refused", lib.ErrIs(err, ectypes.ErrAlreadyInTargetArchiveState) && !archived(), err)

	evs, err := own.Send(client, ctx, archive(eco, true))
	toggled("delegate archives the ecosystem", evs, err, true)
	_, err = own.Send(client, ctx, archive(eco, true))
	c.Check("archiving it again refused", lib.ErrIs(err, ectypes.ErrAlreadyInTargetArchiveState) && archived(), err)

	// No message refuses an archived ecosystem.
	schema, err := own.CreateSchema(client, ctx, eco, nil)
	c.Check("a schema is created in the archived ecosystem", err == nil && schema > 0, err)
	_, err = own.Send(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: own.Policy, Signer: own.DelegateAddr, EcosystemId: eco,
		DocLanguage: "en", DocUrl: lib.FixtureDocURL + "?v=2", DocDigestSri: lib.FixtureDocSRI, Version: 2})
	c.Check("a governance framework document is added to it", err == nil, err)
	gfP, err := gftypes.NewQueryClient(client.Context()).Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	_, err = own.Send(client, ctx, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: own.Policy, Signer: own.DelegateAddr, EcosystemId: eco,
		AcceptanceGrace: gfP.Params.GfAcceptanceGraceMin})
	r, gerr := lib.QueryEcosystem(client, ctx, eco)
	c.Check("its version 2 is activated", err == nil && gerr == nil && r.Ecosystem.ActiveVersion == 2, err, gerr)
	if schema > 0 {
		root, err := own.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: schema})
		c.Check("a root accreditation is created under its schema", err == nil && root > 0, err)
	}
	_, err = lib.NewParticipant(client, ctx, "ec63_participant", eco)
	c.Check("a corporation accepts its governance framework", err == nil, err)

	evs, err = own.Send(client, ctx, archive(eco, false))
	toggled("delegate unarchives the ecosystem", evs, err, false)
	_, err = own.Send(client, ctx, archive(eco, false))
	c.Check("unarchiving it again refused", lib.ErrIs(err, ectypes.ErrAlreadyInTargetArchiveState), err)

	m = archive(eco, true)
	m.Signer = own.Policy
	evs, err = own.Propose(client, ctx, m)
	toggled("the corporation archives it through a group proposal", evs, err, true)
	c.Check("the proposal path event carries the message", evs.First(ectypes.EventTypeArchiveEcosystem)["msg"] != "", evs.First(ectypes.EventTypeArchiveEcosystem))
	r, err = lib.QueryEcosystem(client, ctx, eco)
	c.Check("archiving changes nothing else", err == nil && r.Ecosystem.VsId == own.VsID && r.Ecosystem.ActiveVersion == 2 && r.Ecosystem.Language == "en",
		err, fmt.Sprint(r))
	return c.Err()
}
