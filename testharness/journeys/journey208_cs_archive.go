package journeys

import (
	"context"
	"fmt"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func init() {
	Register(Journey{ID: 208, Area: "cs", Name: "Archive Credential Schema: toggle, preconditions, and what an archived schema refuses", Run: RunCsArchiveJourney})
}

// RunCsArchiveJourney covers MOD-CS-MSG-3 and the effects of CredentialSchema.archived: it hides the schema from
// listings filtered by only_active, and the only messages that refuse it are those naming it in
// verifier_credential_schema_ids; a list that named it before keeps it.
func RunCsArchiveJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	own, eco, err := lib.EcController(client, ctx, "cs208_own", detypes.MsgType_MSG_TYPE_CREATE_ROOT_ACCREDITATION)
	if err != nil {
		return err
	}
	other, otherEco, err := lib.EcController(client, ctx, "cs208_other")
	if err != nil {
		return err
	}
	limited, err := lib.NewCorporation(client, ctx, "cs208_limited", detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM, detypes.MsgType_MSG_TYPE_CREATE_CREDENTIAL_SCHEMA)
	if err != nil {
		return err
	}
	limitedEco, err := limited.CreateEcosystem(client, ctx)
	if err != nil {
		return err
	}
	_, strangerAddr, err := lib.Account(client, ctx, "cs208_stranger")
	if err != nil {
		return err
	}
	stranger, err := client.Account("cs208_stranger")
	if err != nil {
		return err
	}
	create := func(by *lib.Corporation, ecoID uint64, edit func(*cstypes.MsgCreateCredentialSchema)) (uint64, error) {
		m := lib.EcSchemaMsg(by, ecoID)
		if edit != nil {
			edit(m)
		}
		id, _, err := lib.EcSendSchema(client, ctx, by, m)
		return id, err
	}
	public := func(m *cstypes.MsgCreateCredentialSchema) {
		m.PresentationMode = uint32(cstypes.PresentationMode_PRESENTATION_MODE_PUBLIC)
	}
	credential := func(ids ...uint64) func(*cstypes.MsgCreateCredentialSchema) {
		return func(m *cstypes.MsgCreateCredentialSchema) {
			m.VerifierOnboardingMode = uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL)
			m.VerifierCredentialSchemaIds = ids
		}
	}
	pub, err := create(own, eco, public)
	if err != nil {
		return err
	}
	pub2, err := create(own, eco, public)
	if err != nil {
		return err
	}
	naming, err := create(own, eco, credential(pub))
	if err != nil {
		return err
	}
	otherSchema, err := create(other, otherEco, nil)
	if err != nil {
		return err
	}
	limitedSchema, err := create(limited, limitedEco, nil)
	if err != nil {
		return err
	}
	archive := func(id uint64, v bool) *cstypes.MsgArchiveCredentialSchema {
		return &cstypes.MsgArchiveCredentialSchema{Corporation: own.Policy, Signer: own.DelegateAddr, Id: id, Archive: v}
	}
	toggled := func(name string, evs lib.Events, err error, id uint64, want bool) {
		ev := evs.First(cstypes.EventTypeArchiveCredentialSchema)
		s := c.EcGetSchema(client, ctx, id)
		c.Check(name, err == nil && ev["module"] == cstypes.ModuleName && ev.Uint("schema_id") == id && s.Archived == want, err, ev)
	}
	listed := func(onlyActive bool) string {
		r, err := cstypes.NewQueryClient(client.Context()).ListCredentialSchemas(ctx, &cstypes.QueryListCredentialSchemasRequest{EcosystemId: eco, OnlyActive: onlyActive})
		if err != nil {
			return err.Error()
		}
		var ids []uint64
		for _, s := range r.Schemas {
			ids = append(ids, s.Id)
		}
		return fmt.Sprint(ids)
	}

	// Preconditions of MOD-CS-MSG-3-2-1.
	_, err = limited.Send(client, ctx, &cstypes.MsgArchiveCredentialSchema{Corporation: limited.Policy, Signer: limited.DelegateAddr, Id: limitedSchema, Archive: true})
	c.Check("delegate not authorized for Archive Credential Schema refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)
	m := archive(pub, true)
	m.Signer = strangerAddr
	_, err = lib.Send(client, ctx, stranger, m)
	c.Check("account with no delegate authorization refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	_, err = own.Send(client, ctx, archive(otherSchema, true))
	c.Check("schema of another corporation's ecosystem refused", lib.ErrIs(err, cstypes.ErrEcosystemNotControlled), err)
	_, err = own.Send(client, ctx, archive(1<<50, true))
	c.Check("unknown schema refused", lib.ErrIs(err, cstypes.ErrCredentialSchemaNotFound), err)
	_, err = own.Send(client, ctx, archive(0, true))
	c.Check("missing id refused", lib.ErrHas(err, "credential schema id is required"), err)
	_, err = own.Send(client, ctx, archive(pub, false))
	c.Check("unarchiving a schema that is not archived refused", lib.ErrIs(err, cstypes.ErrArchiveState, "is not archived"), err)

	all := listed(false)
	evs, err := own.Send(client, ctx, archive(pub, true))
	toggled("delegate archives a PUBLIC schema", evs, err, pub, true)
	_, err = own.Send(client, ctx, archive(pub, true))
	c.Check("archiving it again refused", lib.ErrIs(err, cstypes.ErrArchiveState, "already archived"), err)

	// What an archived schema refuses, and what it does not.
	c.Check("only_active hides the archived schema", listed(true) == fmt.Sprint([]uint64{pub2, naming}), listed(true))
	c.Check("the unfiltered list still holds it", listed(false) == all && all == fmt.Sprint([]uint64{pub, pub2, naming}), listed(false), all)
	_, err = create(own, eco, credential(pub2, pub))
	c.Check("a new schema naming the archived schema as verifier schema refused", lib.ErrIs(err, cstypes.ErrInvalidVerifierSchemas, "is archived"), err)
	_, err = create(other, otherEco, credential(pub))
	c.Check("a schema of another ecosystem naming it refused too", lib.ErrIs(err, cstypes.ErrInvalidVerifierSchemas, "is archived"), err)
	none := &cstypes.OptionalUInt32{Value: 0}
	upd := &cstypes.MsgUpdateCredentialSchema{Corporation: own.Policy, Signer: own.DelegateAddr, Id: naming, IssuerGrantorAccreditationValidityPeriod: none,
		VerifierGrantorAccreditationValidityPeriod: none, IssuerAccreditationValidityPeriod: none, VerifierAccreditationValidityPeriod: none,
		HolderAccreditationValidityPeriod: none, VerifierCredentialSchemaIds: []uint64{pub}}
	_, err = own.Send(client, ctx, upd)
	c.Check("an update naming the archived schema refused", lib.ErrIs(err, cstypes.ErrInvalidVerifierSchemas, "is archived"), err)
	c.Check("the schema that named it before keeps it", fmt.Sprint(c.EcGetSchema(client, ctx, naming).VerifierCredentialSchemaIds) == fmt.Sprint([]uint64{pub}))
	upd.Id, upd.VerifierCredentialSchemaIds, upd.HolderAccreditationValidityPeriod = pub, nil, &cstypes.OptionalUInt32{Value: 30}
	_, err = own.Send(client, ctx, upd)
	c.Check("the archived schema itself is updated", err == nil && c.EcGetSchema(client, ctx, pub).HolderAccreditationValidityPeriod == 30, err)
	root, err := own.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: pub})
	c.Check("a root accreditation is created under the archived schema", err == nil && root > 0, err)
	participant, err := lib.NewParticipant(client, ctx, "cs208_participant", eco, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION)
	if err != nil {
		return err
	}
	_, err = participant.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: participant.Policy, Signer: participant.DelegateAddr,
		Role: tdtypes.AccreditationRole_ISSUER, ValidatorAccreditationId: root, VsId: participant.VsID})
	c.Check("an issuer of the OPEN archived schema self-creates its entry", err == nil, err)

	evs, err = own.Send(client, ctx, archive(pub, false))
	toggled("delegate unarchives it", evs, err, pub, false)
	_, err = own.Send(client, ctx, archive(pub, false))
	c.Check("unarchiving it again refused", lib.ErrIs(err, cstypes.ErrArchiveState, "is not archived"), err)
	_, err = create(own, eco, credential(pub2, pub))
	c.Check("once unarchived it may be named again", err == nil, err)

	m = archive(pub2, true)
	m.Signer = own.Policy
	evs, err = own.Propose(client, ctx, m)
	toggled("the corporation archives a schema through a group proposal", evs, err, pub2, true)
	c.Check("the proposal path event carries the message", evs.First(cstypes.EventTypeArchiveCredentialSchema)["msg"] != "", evs.First(cstypes.EventTypeArchiveCredentialSchema))
	return c.Err()
}
