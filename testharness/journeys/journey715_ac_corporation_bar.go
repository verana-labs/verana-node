package journeys

import (
	"context"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 715, Area: "ac", Name: "Accreditations of a corporation excluded by the network", Run: RunAcCorporationBarJourney, Needs: []string{"council"}})
}

// RunAcCorporationBarJourney covers the accreditations of a corporation the council excludes: what it can no
// longer do, what it keeps, and a barred controller.
func RunAcCorporationBarJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "acb_e", acIssuerEcosystem, &actypes.MsgCreateRootAccreditation{ValidationFees: 100},
		detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	if err != nil {
		return err
	}
	open, err := e.CreateSchema(client, ctx, e.ID, nil)
	if err != nil {
		return err
	}
	openRoot, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: open})
	if err != nil {
		return err
	}
	bare, err := e.CreateSchema(client, ctx, e.ID, nil)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "acb_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING,
		detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION, detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION)
	if err != nil {
		return err
	}
	service := func() uint64 {
		id, err := a.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
		if err != nil {
			c.Check("register a service", false, err)
		}
		return id
	}
	start := func(vsID uint64) (uint64, error) {
		evs, err := a.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Role: acIssuer, ValidatorAccreditationId: e.RootID, VsId: vsID})
		return evs.First(actypes.EventTypeStartOnboarding).Uint("accreditation_id"), err
	}
	validate := func(id uint64) error {
		_, err := e.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: e.Policy, Signer: e.DelegateAddr, Id: id,
			IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()})
		return err
	}
	selfCreate := func(vsID uint64) (uint64, error) {
		evs, err := a.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: a.Policy, Signer: a.DelegateAddr, Role: acIssuer,
			ValidatorAccreditationId: openRoot, VsId: vsID})
		return evs.First(actypes.EventTypeSelfCreateAccreditation).Uint("accreditation_id"), err
	}
	exclude := func(id uint64, excluded bool) error {
		return lib.CouncilAct(client, ctx, "corporation exclusion", &tdtypes.MsgSetCorporationExclusion{Signer: lib.CouncilAuthority(), CorporationId: id, Excluded: excluded})
	}
	active := func(vsID uint64) int {
		r, err := actypes.NewQueryClient(client.Context()).ListAccreditations(ctx, &actypes.QueryListAccreditationsRequest{VsId: vsID, OnlyValid: true})
		if err != nil {
			return -1
		}
		return len(r.Accreditations)
	}
	v, err := start(a.VsID)
	if err != nil {
		return err
	}
	c.Check("the applicant's entry validated", validate(v) == nil && active(a.VsID) == 1)
	vsP := service()
	p, err := start(vsP)
	if err != nil {
		return err
	}
	vsS := service()
	s, err := selfCreate(vsS)
	c.Check("the applicant self-creates an entry", err == nil && s > 0 && active(vsS) == 1, err)

	// The council excludes the applicant's corporation.
	vsStart, vsSelf := service(), service()
	c.Check("the council excludes the applicant", exclude(a.ID, true) == nil)
	td, err := tdtypes.NewQueryClient(client.Context()).GetTrustDeposit(ctx, &tdtypes.QueryGetTrustDepositRequest{CorporationId: a.ID})
	c.Check("its trust deposit is excluded", err == nil && td.TrustDeposit.Excluded, err)
	c.Check("its entries are no longer active", active(a.VsID) == 0 && active(vsS) == 0)
	_, err = start(vsStart)
	c.Check("a barred corporation starts no onboarding", lib.ErrIs(err, actypes.ErrBarred, "corporation"), err)
	_, err = a.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Id: v})
	c.Check("nor renews", lib.ErrIs(err, actypes.ErrBarred, "corporation"), err)
	_, err = selfCreate(vsSelf)
	c.Check("nor self-creates", lib.ErrIs(err, actypes.ErrBarred, "corporation"), err)
	c.Check("nor is validated", lib.ErrIs(validate(p), actypes.ErrBarred, "corporation"))
	before := c.Balance(client, ctx, a.Policy)
	_, err = a.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: a.Policy, Signer: a.DelegateAddr, Id: p})
	c.Check("but withdraws its request and recovers its escrow", err == nil && c.Balance(client, ctx, a.Policy).Sub(before).IsPositive(), err)
	_, err = a.Send(client, ctx, &actypes.MsgRevokeAccreditation{Corporation: a.Policy, Signer: a.DelegateAddr, Id: s})
	acc, _ := lib.AcGet(client, ctx, s)
	c.Check("and revokes its own entry", err == nil && acc == nil, err, acc)
	c.Check("the council lifts the exclusion", exclude(a.ID, false) == nil)
	c.Check("the entry is active again", active(a.VsID) == 1)
	_, err = start(service())
	c.Check("the corporation starts again", err == nil, err)

	// A barred controller: its root is not active and it creates no root.
	vsLast := service()
	c.Check("the council excludes the controller", exclude(e.Corporation.ID, true) == nil)
	_, err = start(vsLast)
	c.Check("its root validates no onboarding", lib.ErrIs(err, actypes.ErrInvalidValidator, "not active"), err)
	until := lib.ChainNow(client, ctx).Add(time.Hour).Truncate(time.Second)
	_, err = e.Send(client, ctx, &actypes.MsgCreateRootAccreditation{Corporation: e.Policy, Signer: e.DelegateAddr, SchemaId: bare, VsId: e.VsID,
		EffectiveFrom: &until})
	c.Check("it creates no root", lib.ErrIs(err, actypes.ErrBarred, "corporation"), err)
	c.Check("the council lifts the exclusion", exclude(e.Corporation.ID, false) == nil)
	_, err = start(vsLast)
	c.Check("its root validates again", err == nil, err)
	return c.Err()
}
