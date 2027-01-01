package journeys

import (
	"context"
	"fmt"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
)

func init() {
	Register(Journey{ID: 207, Area: "cs", Name: "Update Credential Schema: mutable attributes, event history, immutables, preconditions", Run: RunCsUpdateJourney})
}

// RunCsUpdateJourney covers MOD-CS-MSG-2: the five validity periods, presentation_validity_period and
// verifier_credential_schema_ids (unchanged when absent), the event carrying every value after the update,
// the immutable attributes, and every precondition.
func RunCsUpdateJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	own, eco, err := lib.EcController(client, ctx, "cs207_own")
	if err != nil {
		return err
	}
	other, otherEco, err := lib.EcController(client, ctx, "cs207_other")
	if err != nil {
		return err
	}
	limited, err := lib.NewCorporation(client, ctx, "cs207_limited", detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM, detypes.MsgType_MSG_TYPE_CREATE_CREDENTIAL_SCHEMA)
	if err != nil {
		return err
	}
	limitedEco, err := limited.CreateEcosystem(client, ctx)
	if err != nil {
		return err
	}
	_, strangerAddr, err := lib.Account(client, ctx, "cs207_stranger")
	if err != nil {
		return err
	}
	stranger, err := client.Account("cs207_stranger")
	if err != nil {
		return err
	}
	create := func(by *lib.Corporation, ecoID uint64, edit func(*cstypes.MsgCreateCredentialSchema)) uint64 {
		m := lib.EcSchemaMsg(by, ecoID)
		if edit != nil {
			edit(m)
		}
		id, _, err := lib.EcSendSchema(client, ctx, by, m)
		c.Check("create a schema to update", err == nil, err)
		return id
	}
	public := func(m *cstypes.MsgCreateCredentialSchema) {
		m.PresentationMode = uint32(cstypes.PresentationMode_PRESENTATION_MODE_PUBLIC)
	}
	p1, p2, p3 := create(own, eco, public), create(own, eco, public), create(other, otherEco, public)
	onRequest := create(own, eco, nil)
	hour := time.Hour
	target := create(own, eco, func(m *cstypes.MsgCreateCredentialSchema) {
		m.VerifierOnboardingMode = uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL)
		m.VerifierCredentialSchemaIds = []uint64{p1}
		m.PresentationValidityPeriod = &hour
	})
	plain := create(own, eco, nil)
	pub := create(own, eco, public)
	initial := c.EcGetSchema(client, ctx, target)

	days := func(v uint32) *cstypes.OptionalUInt32 { return &cstypes.OptionalUInt32{Value: v} }
	update := func(id uint64, periods [5]uint32, pvp *time.Duration, ids ...uint64) *cstypes.MsgUpdateCredentialSchema {
		return &cstypes.MsgUpdateCredentialSchema{Corporation: own.Policy, Signer: own.DelegateAddr, Id: id,
			IssuerGrantorAccreditationValidityPeriod: days(periods[0]), VerifierGrantorAccreditationValidityPeriod: days(periods[1]),
			IssuerAccreditationValidityPeriod: days(periods[2]), VerifierAccreditationValidityPeriod: days(periods[3]),
			HolderAccreditationValidityPeriod: days(periods[4]), PresentationValidityPeriod: pvp, VerifierCredentialSchemaIds: ids}
	}
	dur := func(d time.Duration) *time.Duration { return &d }
	// updated sends m and checks the stored values and the event against them.
	updated := func(name string, send func() (lib.Events, error), id uint64, periods [5]uint32, pvp time.Duration, ids []uint64) lib.Event {
		evs, err := send()
		ev := evs.First(cstypes.EventTypeUpdateCredentialSchema)
		s := c.EcGetSchema(client, ctx, id)
		c.Check(name, err == nil && s.IssuerGrantorAccreditationValidityPeriod == periods[0] && s.VerifierGrantorAccreditationValidityPeriod == periods[1] &&
			s.IssuerAccreditationValidityPeriod == periods[2] && s.VerifierAccreditationValidityPeriod == periods[3] && s.HolderAccreditationValidityPeriod == periods[4] &&
			s.PresentationValidityPeriod == pvp && fmt.Sprint(s.VerifierCredentialSchemaIds) == fmt.Sprint(ids), err, s)
		idList := ""
		for i, v := range ids {
			if i > 0 {
				idList += ","
			}
			idList += fmt.Sprint(v)
		}
		c.Check(name+": event carries the values after the update and now", ev["module"] == cstypes.ModuleName && ev.Uint("schema_id") == id &&
			ev.Uint("issuer_grantor_accreditation_validity_period") == uint64(periods[0]) && ev.Uint("verifier_grantor_accreditation_validity_period") == uint64(periods[1]) &&
			ev.Uint("issuer_accreditation_validity_period") == uint64(periods[2]) && ev.Uint("verifier_accreditation_validity_period") == uint64(periods[3]) &&
			ev.Uint("holder_accreditation_validity_period") == uint64(periods[4]) && ev["presentation_validity_period"] == fmt.Sprint(int64(pvp/time.Second)) &&
			ev["verifier_credential_schema_ids"] == idList && ev["now"] != "", ev)
		return ev
	}

	// Preconditions of MOD-CS-MSG-2-2-1.
	ls := create(limited, limitedEco, nil)
	_, err = limited.Send(client, ctx, &cstypes.MsgUpdateCredentialSchema{Corporation: limited.Policy, Signer: limited.DelegateAddr, Id: ls,
		IssuerGrantorAccreditationValidityPeriod: days(1), VerifierGrantorAccreditationValidityPeriod: days(1), IssuerAccreditationValidityPeriod: days(1),
		VerifierAccreditationValidityPeriod: days(1), HolderAccreditationValidityPeriod: days(1)})
	c.Check("delegate not authorized for Update Credential Schema refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)
	m := update(target, [5]uint32{1, 1, 1, 1, 1}, nil)
	m.Signer = strangerAddr
	_, err = lib.Send(client, ctx, stranger, m)
	c.Check("account with no delegate authorization refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	refused := func(name string, m *cstypes.MsgUpdateCredentialSchema, parts ...string) {
		_, err := own.Send(client, ctx, m)
		c.Check(name, lib.ErrHas(err, parts...), err)
	}
	refused("schema of another corporation's ecosystem refused", update(p3, [5]uint32{}, nil), cstypes.ErrEcosystemNotControlled.Error())
	refused("unknown schema refused", update(1<<50, [5]uint32{}, nil), cstypes.ErrCredentialSchemaNotFound.Error())
	refused("missing id refused", update(0, [5]uint32{}, nil), "id cannot be 0")
	p, err := cstypes.NewQueryClient(client.Context()).Params(ctx, &cstypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	maxes := [5]uint32{p.Params.CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays, p.Params.CredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays,
		p.Params.CredentialSchemaIssuerAccreditationValidityPeriodMaxDays, p.Params.CredentialSchemaVerifierAccreditationValidityPeriodMaxDays,
		p.Params.CredentialSchemaHolderAccreditationValidityPeriodMaxDays}
	names := []string{"issuer_grantor", "verifier_grantor", "issuer", "verifier", "holder"}
	for i := range maxes {
		over := maxes
		over[i]++
		refused(names[i]+"_accreditation_validity_period over its maximum refused", update(target, over, nil), cstypes.ErrInvalidValidityPeriod.Error(), names[i])
		absent := update(target, [5]uint32{}, nil)
		[]func(){
			func() { absent.IssuerGrantorAccreditationValidityPeriod = nil },
			func() { absent.VerifierGrantorAccreditationValidityPeriod = nil },
			func() { absent.IssuerAccreditationValidityPeriod = nil },
			func() { absent.VerifierAccreditationValidityPeriod = nil },
			func() { absent.HolderAccreditationValidityPeriod = nil },
		}[i]()
		refused(names[i]+"_accreditation_validity_period absent refused", absent, "is mandatory")
	}
	maxPVP := time.Duration(p.Params.CredentialSchemaPresentationValidityPeriodMaxDays) * 24 * time.Hour
	refused("presentation_validity_period over its maximum refused", update(target, [5]uint32{}, dur(maxPVP+time.Second)), cstypes.ErrInvalidValidityPeriod.Error())
	refused("presentation_validity_period of a fraction of a second refused", update(target, [5]uint32{}, dur(1500*time.Millisecond)), cstypes.ErrInvalidValidityPeriod.Error())
	refused("presentation_validity_period on a PUBLIC schema refused", update(pub, [5]uint32{}, dur(time.Minute)), cstypes.ErrInvalidValidityPeriod.Error(), "PUBLIC")
	invalidIDs := cstypes.ErrInvalidVerifierSchemas.Error()
	refused("verifier schemas on a schema whose mode is not CREDENTIAL refused", update(plain, [5]uint32{}, nil, p1), invalidIDs, "CREDENTIAL")
	refused("ON_REQUEST verifier schema refused", update(target, [5]uint32{}, nil, onRequest), invalidIDs, "not a SERVICE and PUBLIC schema")
	refused("unknown verifier schema refused", update(target, [5]uint32{}, nil, 1<<50), invalidIDs, "not found")
	refused("repeated verifier schema refused", update(target, [5]uint32{}, nil, p1, p1), invalidIDs, "distinct")
	s := c.EcGetSchema(client, ctx, target)
	c.Check("refused updates changed nothing", s.IssuerGrantorAccreditationValidityPeriod == 0 && s.PresentationValidityPeriod == hour &&
		fmt.Sprint(s.VerifierCredentialSchemaIds) == fmt.Sprint([]uint64{p1}), s)

	// Updates: every mutable attribute, then absent optional attributes left unchanged.
	updated("delegate updates the periods, the presentation period and the verifier schemas", func() (lib.Events, error) {
		return own.Send(client, ctx, update(target, [5]uint32{365, 366, 180, 181, 90}, dur(2*time.Hour), p2, p3))
	}, target, [5]uint32{365, 366, 180, 181, 90}, 2*time.Hour, []uint64{p2, p3})
	updated("absent presentation period and verifier schemas are left unchanged", func() (lib.Events, error) {
		return own.Send(client, ctx, update(target, maxes, nil))
	}, target, maxes, 2*time.Hour, []uint64{p2, p3})
	updated("periods set to 0 and presentation period to its maximum", func() (lib.Events, error) {
		return own.Send(client, ctx, update(target, [5]uint32{}, dur(maxPVP)))
	}, target, [5]uint32{}, maxPVP, []uint64{p2, p3})
	updated("presentation period 0 on a PUBLIC schema accepted", func() (lib.Events, error) {
		return own.Send(client, ctx, update(pub, [5]uint32{7, 7, 7, 7, 7}, dur(0)))
	}, pub, [5]uint32{7, 7, 7, 7, 7}, 0, nil)
	ev := updated("the corporation updates through a group proposal", func() (lib.Events, error) {
		m := update(target, [5]uint32{1, 2, 3, 4, 5}, dur(time.Minute), p1)
		m.Signer = own.Policy
		return own.Propose(client, ctx, m)
	}, target, [5]uint32{1, 2, 3, 4, 5}, time.Minute, []uint64{p1})
	c.Check("the proposal path event carries the message", ev["msg"] != "", ev)

	final := c.EcGetSchema(client, ctx, target)
	c.Check("immutable attributes unchanged", final.JsonSchema == initial.JsonSchema && final.EcosystemId == initial.EcosystemId && final.Created.Equal(initial.Created) &&
		final.IssuerOnboardingMode == initial.IssuerOnboardingMode && final.VerifierOnboardingMode == initial.VerifierOnboardingMode &&
		final.HolderOnboardingMode == initial.HolderOnboardingMode && final.SubjectKind == initial.SubjectKind && final.PresentationMode == initial.PresentationMode &&
		final.CredentialFormat == initial.CredentialFormat && final.CredentialAnchoring == initial.CredentialAnchoring &&
		final.PricingAssetType == initial.PricingAssetType && final.PricingAsset == initial.PricingAsset && final.DigestAlgorithm == initial.DigestAlgorithm && !final.Archived, final)
	return c.Err()
}
