package journeys

import (
	"context"
	"slices"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 709, Area: "ac", Name: "Root accreditations: creation checks, future roots, window and expiry queue", Run: RunAcRootsJourney})
}

// RunAcRootsJourney covers Create Root Accreditation and, on roots, Set Accreditation Effective Until and
// Revoke Accreditation: each precondition, the entry written, future roots and the expiry queue.
func RunAcRootsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "acr_e", acIssuerEcosystem, nil,
		detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL, detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION,
		detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION, detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	p, err := lib.NewParticipant(client, ctx, "acr_p", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL)
	if err != nil {
		return err
	}
	z, err := lib.NewCorporation(client, ctx, "acr_z", detypes.MsgType_MSG_TYPE_CREATE_ROOT_ACCREDITATION)
	if err != nil {
		return err
	}
	narrow, narrowAddr, err := lib.Account(client, ctx, lib.Unique("acr_narrow"))
	if err != nil {
		return err
	}
	if err := lib.GrantDelegateAuthorizationViaGroup(client, ctx, e.Admin, e.Member, e.Policy, narrowAddr, narrowAddr,
		[]detypes.MsgType{detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL}); err != nil {
		return err
	}
	get := func(id uint64) *actypes.Accreditation {
		r, err := lib.AcGet(client, ctx, id)
		if err != nil {
			c.Check("query accreditation", false, err)
		}
		return r
	}
	roots := func(schema uint64) []uint64 {
		r, err := lib.QueryCredentialSchema(client, ctx, schema)
		if err != nil {
			return nil
		}
		return r.Schema.RootAccreditationIds
	}
	root := func(m *actypes.MsgCreateRootAccreditation) (lib.Events, error) {
		if m.Corporation == "" {
			m.Corporation, m.Signer = e.Policy, e.DelegateAddr
		}
		if m.SchemaId == 0 && m.VsId == 0 {
			m.SchemaId, m.VsId = e.SchemaID, e.VsID
		}
		return e.Send(client, ctx, m)
	}
	setUntil := func(by *lib.Corporation, id uint64, until time.Time) (lib.Events, error) {
		return by.Send(client, ctx, &actypes.MsgSetAccreditationEffectiveUntil{Corporation: by.Policy, Signer: by.DelegateAddr, Id: id, EffectiveUntil: &until})
	}
	at := func(t time.Time) *time.Time { return &t }
	now, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	t0 := now.Truncate(time.Second)

	// Each precondition of Create Root Accreditation refused.
	_, err = e.Send(client, ctx, &actypes.MsgCreateRootAccreditation{Corporation: e.DelegateAddr, Signer: e.DelegateAddr, SchemaId: e.SchemaID, VsId: e.VsID})
	c.Check("an account that is no corporation refused", lib.ErrIs(err, cotypes.ErrCorporationNotRegistered), err)
	_, err = lib.Send(client, ctx, narrow, &actypes.MsgCreateRootAccreditation{Corporation: e.Policy, Signer: narrowAddr, SchemaId: e.SchemaID, VsId: e.VsID})
	c.Check("a delegate not authorized for the message refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)
	_, err = z.Send(client, ctx, &actypes.MsgCreateRootAccreditation{Corporation: z.Policy, Signer: z.DelegateAddr, SchemaId: e.SchemaID, VsId: z.VsID})
	c.Check("a corporation that never accepted the ecosystem's framework refused", lib.ErrIs(err, gftypes.ErrGFNotAccepted), err)
	_, err = root(&actypes.MsgCreateRootAccreditation{SchemaId: 0, VsId: e.VsID})
	c.Check("no schema_id refused", lib.ErrHas(err, "schema_id and vs_id are mandatory"), err)
	_, err = root(&actypes.MsgCreateRootAccreditation{SchemaId: 1 << 40, VsId: e.VsID})
	c.Check("an unknown schema refused", lib.ErrIs(err, cstypes.ErrCredentialSchemaNotFound), err)
	_, err = root(&actypes.MsgCreateRootAccreditation{SchemaId: e.SchemaID, VsId: 1 << 40})
	c.Check("an unknown service entry refused", lib.ErrIs(err, vstypes.ErrVerifiableServiceNotFound), err)
	_, err = root(&actypes.MsgCreateRootAccreditation{SchemaId: e.SchemaID, VsId: z.VsID})
	c.Check("another corporation's service entry refused", lib.ErrIs(err, actypes.ErrServiceNotOwned), err)
	_, err = root(&actypes.MsgCreateRootAccreditation{EffectiveFrom: at(t0.Add(-time.Minute))})
	c.Check("an effective_from in the past refused", lib.ErrIs(err, actypes.ErrInvalidWindow, "must not be before the block time"), err)
	_, err = root(&actypes.MsgCreateRootAccreditation{EffectiveFrom: at(t0.Add(time.Hour)), EffectiveUntil: at(t0.Add(time.Hour))})
	c.Check("an effective_until not after effective_from refused", lib.ErrIs(err, actypes.ErrInvalidWindow, "must be after effective_from"), err)
	_, err = root(&actypes.MsgCreateRootAccreditation{EffectiveUntil: at(t0.Add(-time.Minute))})
	c.Check("an effective_until before the block time refused", lib.ErrIs(err, actypes.ErrInvalidWindow, "must be after effective_from"), err)
	_, err = root(&actypes.MsgCreateRootAccreditation{EffectiveUntil: at(t0.Add(time.Hour + 300*time.Millisecond))})
	c.Check("a timestamp below the second refused", lib.ErrHas(err, "whole number of seconds"), err)

	// The corporation creates a root alone through a proposal; its delegate creates the successor.
	r1End := t0.Add(300 * time.Second)
	evs, err := e.Propose(client, ctx, &actypes.MsgCreateRootAccreditation{Corporation: e.Policy, Signer: e.Policy, SchemaId: e.SchemaID, VsId: e.VsID,
		EffectiveUntil: at(r1End), ValidationFees: 5, IssuanceFees: 6, VerificationFees: 7})
	ev := evs.First(actypes.EventTypeCreateRootAccreditation)
	r1 := ev.Uint("accreditation_id")
	created, _ := time.Parse(time.RFC3339, ev["now"])
	c.Check("root created through a proposal: event carries the entry and the message", err == nil && r1 > 0 && ev.Uint("schema_id") == e.SchemaID &&
		ev["role"] == acEcosystem.String() && ev.Uint("vs_id") == e.VsID && ev["effective_from"] == ev["now"] && ev["msg"] != "", err, ev)
	a := get(r1)
	c.Check("root entry written as the spec defines", a != nil && a.Role == acEcosystem && a.SchemaId == e.SchemaID && a.VsId == e.VsID &&
		a.ValidatorAccreditationId == 0 && a.Created.Equal(created) && a.EffectiveFrom != nil && a.EffectiveFrom.Equal(created) && a.EffectiveUntil.Equal(r1End) &&
		a.ValidationFees == 5 && a.IssuanceFees == 6 && a.VerificationFees == 7 && a.OnboardingState == actypes.OnboardingState_VALIDATED &&
		a.OnboardingLastStateChange.Equal(created) && a.OnboardingFees == 0 && a.OnboardingDeposit == 0 && a.OnboardingFundingAccount == "" &&
		a.OnboardingExp == nil && a.IssuanceFeeDiscount.IsZero() && a.VerificationFeeDiscount.IsZero() && a.VuaRewardRate == nil, a)
	d, err := lib.AcDeposit(client, ctx, e.VsID, e.SchemaID, acEcosystem)
	c.Check("root listed on the schema and on its participation", slices.Contains(roots(e.SchemaID), r1) && err == nil && d != nil && slices.Contains(d.AccreditationIds, r1), roots(e.SchemaID), d)
	r2End := t0.Add(600 * time.Second)
	evs, err = root(&actypes.MsgCreateRootAccreditation{EffectiveFrom: at(r1End), EffectiveUntil: at(r2End)})
	ev = evs.First(actypes.EventTypeCreateRootAccreditation)
	r2 := ev.Uint("accreditation_id")
	c.Check("a future successor root created by the delegate", err == nil && r2 > r1 && ev["effective_from"] == "" && ev["msg"] == "" &&
		get(r2) != nil && get(r2).EffectiveFrom.Equal(r1End), err, ev)
	valid, err := actypes.NewQueryClient(client.Context()).ListAccreditations(ctx, &actypes.QueryListAccreditationsRequest{VsId: e.VsID, SchemaId: e.SchemaID, OnlyValid: true})
	c.Check("only the current root is active", err == nil && len(valid.Accreditations) == 1 && valid.Accreditations[0].Id == r1, err, valid)
	_, err = p.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: p.Policy, Signer: p.DelegateAddr, Role: acIssuer, ValidatorAccreditationId: r2, VsId: p.VsID})
	c.Check("a future root validates no onboarding yet", lib.ErrIs(err, actypes.ErrInvalidValidator, "not active"), err)

	// A barred participation creates no root.
	vs2, err := e.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	if err != nil {
		return err
	}
	other, err := e.CreateSchema(client, ctx, e.ID, acIssuerEcosystem)
	if err != nil {
		return err
	}
	exclude := func(excluded bool) error {
		_, err := e.Send(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: vs2, SchemaId: other,
			Role: acEcosystem, Excluded: excluded})
		return err
	}
	c.Check("the controller excludes one of its root participations", exclude(true) == nil)
	_, err = root(&actypes.MsgCreateRootAccreditation{SchemaId: other, VsId: vs2})
	c.Check("a root of a barred participation refused", lib.ErrIs(err, actypes.ErrBarred, "participation"), err)
	c.Check("the exclusion lifted", exclude(false) == nil)

	// Set Accreditation Effective Until on a root: its owner only, within its window, the expiry queue in step.
	_, err = setUntil(p, r1, r1End.Add(-time.Minute))
	c.Check("another corporation may not set a root's end", lib.ErrIs(err, actypes.ErrNotAuthorized, "does not own"), err)
	_, err = setUntil(e.Corporation, r1, created)
	c.Check("an end not after effective_from refused", lib.ErrIs(err, actypes.ErrInvalidWindow), err)
	_, err = setUntil(e.Corporation, r1, r1End.Add(time.Second))
	c.Check("an end overlapping the successor refused", lib.ErrIs(err, actypes.ErrOverlap), err)
	now, err = lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	reduced := now.Truncate(time.Second).Add(20 * time.Second)
	extended := reduced.Add(15 * time.Second)
	evs, err = setUntil(e.Corporation, r1, reduced)
	ev = evs.First(actypes.EventTypeSetAccreditationEffectiveUntil)
	c.Check("the owner reduces the root's end", err == nil && ev.Uint("accreditation_id") == r1 && ev["effective_until"] == reduced.Format(time.RFC3339) && ev["now"] != "", err, ev)
	_, err = setUntil(e.Corporation, r1, extended)
	c.Check("then extends it", err == nil && get(r1).EffectiveUntil.Equal(extended), err)
	height, err := client.LatestBlockHeight(ctx)
	if err != nil {
		return err
	}
	if err := lib.WaitForBlockTime(client, ctx, reduced.Add(2*time.Second)); err != nil {
		return err
	}
	c.Check("the root outlives its former end", get(r1) != nil)
	if err := lib.WaitForBlockTime(client, ctx, extended.Add(2*time.Second)); err != nil {
		return err
	}
	expired, err := acExpired(client, ctx, height)
	c.Check("the root swept at its extended end", err == nil && get(r1) == nil && expired[r1]["effective_until"] == extended.Format(time.RFC3339) &&
		!slices.Contains(roots(e.SchemaID), r1), err, expired)

	// An end set where none was; Revoke by the owner removes the root from its schema.
	evs, err = root(&actypes.MsgCreateRootAccreditation{SchemaId: other, VsId: e.VsID})
	r3 := evs.First(actypes.EventTypeCreateRootAccreditation).Uint("accreditation_id")
	c.Check("a root without an end", err == nil && r3 > 0 && get(r3).EffectiveUntil == nil, err)
	_, err = setUntil(e.Corporation, r3, t0.Add(24*time.Hour))
	c.Check("its owner sets an end", err == nil && get(r3).EffectiveUntil.Equal(t0.Add(24*time.Hour)), err)
	evs, err = e.Send(client, ctx, &actypes.MsgRevokeAccreditation{Corporation: e.Policy, Signer: e.DelegateAddr, Id: r2})
	ev = evs.First(actypes.EventTypeRevokeAccreditation)
	d, _ = lib.AcDeposit(client, ctx, e.VsID, e.SchemaID, acEcosystem)
	c.Check("the owner revokes the future root", err == nil && ev.Uint("accreditation_id") == r2 && ev.Uint("schema_id") == e.SchemaID && ev["role"] == acEcosystem.String() &&
		ev.Uint("vs_id") == e.VsID && ev["now"] != "" && get(r2) == nil && !slices.Contains(roots(e.SchemaID), r2) && (d == nil || !slices.Contains(d.AccreditationIds, r2)), err, ev, d)
	return c.Err()
}
