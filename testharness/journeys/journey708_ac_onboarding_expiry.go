package journeys

import (
	"context"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 708, Area: "ac", Name: "Onboarded entries: expiry sweep, renewals before and after expiry, successors", Run: RunAcOnboardingExpiryJourney})
}

// acExpired returns the expire_accreditation events of the blocks after from, by accreditation id.
func acExpired(client cosmosclient.Client, ctx context.Context, from int64) (map[uint64]lib.Event, error) {
	to, err := client.LatestBlockHeight(ctx)
	if err != nil {
		return nil, err
	}
	out := map[uint64]lib.Event{}
	for h := from + 1; h <= to; h++ {
		evs, err := lib.BlockEvents(client, ctx, h)
		if err != nil {
			return nil, err
		}
		for _, x := range evs.Of(actypes.EventTypeExpireAccreditation) {
			out[x.Uint("accreditation_id")] = x
		}
	}
	return out, nil
}

// RunAcOnboardingExpiryJourney covers the window an onboarding writes and its end: the expiry sweep, pending
// renewals, renewals before and after expiry, and successors.
func RunAcOnboardingExpiryJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "acx_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
		m.IssuerAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 1}
	}, &actypes.MsgCreateRootAccreditation{ValidationFees: 100}, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING,
		detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL)
	if err != nil {
		return err
	}
	forever, err := e.CreateSchema(client, ctx, e.ID, func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
	})
	if err != nil {
		return err
	}
	foreverRoot, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: forever})
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "acx_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING,
		detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING, detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST)
	if err != nil {
		return err
	}
	vs := []uint64{a.VsID}
	for range 2 {
		id, err := a.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
		if err != nil {
			return err
		}
		vs = append(vs, id)
	}
	get := func(id uint64) *actypes.Accreditation {
		r, err := lib.AcGet(client, ctx, id)
		if err != nil {
			c.Check("query accreditation", false, err)
		}
		return r
	}
	start := func(vsID, root uint64) (uint64, error) {
		evs, err := a.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Role: acIssuer, ValidatorAccreditationId: root, VsId: vsID})
		return evs.First(actypes.EventTypeStartOnboarding).Uint("accreditation_id"), err
	}
	validate := func(id uint64, until *time.Time) (lib.Events, error) {
		return e.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: e.Policy, Signer: e.DelegateAddr, Id: id, EffectiveUntil: until,
			IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()})
	}
	renew := func(id uint64) error {
		_, err := a.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Id: id})
		return err
	}
	at := func(t time.Time) *time.Time { return &t }
	day := 24 * time.Hour
	now, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	base := now.Truncate(time.Second)
	height, err := client.LatestBlockHeight(ctx)
	if err != nil {
		return err
	}

	// Validate writes a window that ends after now and no later than the onboarding expiration.
	x := make([]uint64, 3)
	for k := range x {
		if x[k], err = start(vs[k], e.RootID); err != nil {
			return err
		}
	}
	_, err = validate(x[0], at(base.Add(-10*time.Second)))
	c.Check("an effective_until in the past refused", lib.ErrIs(err, actypes.ErrInvalidWindow, "must be later than"), err)
	_, err = validate(x[0], at(base.Add(2*day)))
	c.Check("an effective_until beyond the onboarding expiration refused", lib.ErrIs(err, actypes.ErrInvalidWindow, "onboarding expiration"), err)
	end := base.Add(80 * time.Second)
	for k := range x {
		evs, err := validate(x[k], at(end))
		ev := evs.First(actypes.EventTypeValidateOnboarding)
		validatedAt, _ := time.Parse(time.RFC3339, ev["now"])
		acc := get(x[k])
		c.Check("validate with a short effective_until", err == nil && acc != nil && acc.EffectiveUntil != nil && acc.EffectiveUntil.Equal(end) &&
			acc.OnboardingExp != nil && acc.OnboardingExp.Equal(validatedAt.Add(day)) && ev["effective_until"] == end.Format(time.RFC3339) &&
			ev["onboarding_exp"] == validatedAt.Add(day).Format(time.RFC3339), err, acc, ev)
	}
	c.Check("renew two of them before they expire", renew(x[0]) == nil && renew(x[1]) == nil)
	exp0 := *get(x[0]).OnboardingExp

	// A never-expiring entry blocks a successor until its validator sets its end.
	y, err := start(vs[0], foreverRoot)
	if err != nil {
		return err
	}
	_, err = validate(y, nil)
	acc := get(y)
	c.Check("an entry of a schema without validity period never expires", err == nil && acc != nil && acc.EffectiveUntil == nil && acc.OnboardingExp == nil, err, acc)
	_, err = start(vs[0], foreverRoot)
	c.Check("a successor refused while the entry never expires", lib.ErrIs(err, actypes.ErrOverlap, "never expires"), err)
	_, err = e.Send(client, ctx, &actypes.MsgSetAccreditationEffectiveUntil{Corporation: e.Policy, Signer: e.DelegateAddr, Id: y, EffectiveUntil: at(end)})
	c.Check("the validator sets its end", err == nil && get(y).EffectiveUntil.Equal(end), err)
	y2, err := start(vs[0], foreverRoot)
	c.Check("a successor started once the entry ends", err == nil && y2 > y, err)
	_, err = validate(y2, nil)
	c.Check("the successor not validated while the entry is effective", lib.ErrIs(err, actypes.ErrOverlap), err)

	// The sweep deletes the validated entry at its end and keeps the pending renewals.
	if err := lib.WaitForBlockTime(client, ctx, end.Add(2*time.Second)); err != nil {
		return err
	}
	expired, err := acExpired(client, ctx, height)
	if err != nil {
		return err
	}
	ev := expired[x[2]]
	c.Check("the validated entry swept with its event", get(x[2]) == nil && ev.Uint("vs_id") == vs[2] && ev.Uint("schema_id") == e.SchemaID &&
		ev["role"] == acIssuer.String() && ev["effective_until"] == end.Format(time.RFC3339), ev)
	c.Check("the entry with its end set swept", get(y) == nil && expired[y] != nil, expired)
	d, err := lib.AcDeposit(client, ctx, vs[2], e.SchemaID, acIssuer)
	c.Check("its participation keeps its trust units, without the entry", err == nil && d != nil && len(d.AccreditationIds) == 0 && d.Tu.IsPositive(), err, d)
	p0, p1 := get(x[0]), get(x[1])
	c.Check("pending renewals outlive their window", p0 != nil && p1 != nil && p0.OnboardingState == actypes.OnboardingState_PENDING &&
		p1.OnboardingState == actypes.OnboardingState_PENDING && expired[x[0]] == nil && expired[x[1]] == nil, p0, p1)
	list, err := actypes.NewQueryClient(client.Context()).ListAccreditations(ctx, &actypes.QueryListAccreditationsRequest{VsId: vs[0], SchemaId: e.SchemaID})
	valid, verr := actypes.NewQueryClient(client.Context()).ListAccreditations(ctx, &actypes.QueryListAccreditationsRequest{VsId: vs[0], SchemaId: e.SchemaID, OnlyValid: true})
	c.Check("a pending renewal past its window is listed, but not as active", err == nil && verr == nil && len(list.Accreditations) == 1 && len(valid.Accreditations) == 0, err, verr, list, valid)
	err = renew(x[2])
	c.Check("an expired entry cannot renew", lib.ErrIs(err, actypes.ErrAccreditationNotFound), err)
	again, err := start(vs[2], e.RootID)
	c.Check("its participation onboards afresh", err == nil && again > x[2], err)
	d, _ = lib.AcDeposit(client, ctx, vs[2], e.SchemaID, acIssuer)
	c.Check("the new entry shares the participation's deposit", d != nil && len(d.AccreditationIds) == 1 && d.AccreditationIds[0] == again, d)

	// Withdrawing a renewal whose window ended deletes the entry; validating one writes a new window.
	evs, err := a.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: a.Policy, Signer: a.DelegateAddr, Id: x[1]})
	c.Check("withdrawing a renewal past its window deletes the entry", err == nil && evs.First(actypes.EventTypeWithdrawOnboardingRequest)[actypes.AttributeKeyOutcome] == actypes.OutcomeDeleted &&
		get(x[1]) == nil, err, evs.First(actypes.EventTypeWithdrawOnboardingRequest))
	_, err = validate(x[0], at(end))
	c.Check("a renewal must extend the window", lib.ErrIs(err, actypes.ErrInvalidWindow, "must be later than"), err)
	now, err = lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	end2 := now.Truncate(time.Second).Add(25 * time.Second)
	height, _ = client.LatestBlockHeight(ctx)
	evs, err = validate(x[0], at(end2))
	acc = get(x[0])
	c.Check("a renewal validated after its window ended takes a new window", err == nil && acc != nil && acc.OnboardingState == actypes.OnboardingState_VALIDATED &&
		acc.EffectiveUntil.Equal(end2) && acc.OnboardingExp.Equal(exp0.Add(day)) && acc.EffectiveFrom.Before(end), err, acc)
	_, err = validate(y2, nil)
	c.Check("the successor validated once the entry ended", err == nil && get(y2) != nil && get(y2).OnboardingState == actypes.OnboardingState_VALIDATED, err)
	if err := lib.WaitForBlockTime(client, ctx, end2.Add(2*time.Second)); err != nil {
		return err
	}
	expired, err = acExpired(client, ctx, height)
	c.Check("the renewed entry swept at its new end", err == nil && get(x[0]) == nil && expired[x[0]]["effective_until"] == end2.Format(time.RFC3339), err, expired)
	return c.Err()
}
