package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func init() {
	Register(Journey{ID: 314, Area: "de", Name: "Every delegable message type through a delegate: authorization, funding account, refusals", Run: RunDeEveryMsgTypeJourney, Needs: []string{"council"}})
}

// deStep is one delegable message type of the table.
type deStep struct {
	mt     detypes.MsgType
	prep   func() error
	msg    func(signer string) sdk.Msg
	want   func(evs lib.Events) math.Int // what the corporation pays, negative when it receives
	funder [2]string                     // event type and attribute naming the funding account
	done   func(evs lib.Events) error
}

// deSetEcosystemFee has the council set ecosystem_creation_fee and returns its former value.
func deSetEcosystemFee(ctx context.Context, client cosmosclient.Client, v uint64) (uint64, error) {
	p, err := ectypes.NewQueryClient(client.Context()).Params(ctx, &ectypes.QueryParamsRequest{})
	if err != nil {
		return 0, err
	}
	former := p.Params.EcosystemCreationFee
	if former == v {
		return former, nil
	}
	p.Params.EcosystemCreationFee = v
	return former, lib.CouncilAct(client, ctx, "set ecosystem_creation_fee", &ectypes.MsgUpdateParams{Signer: lib.CouncilAuthority(), Params: p.Params, Keys: []string{"ecosystem_creation_fee"}})
}

// RunDeEveryMsgTypeJourney sends every delegable message type through a delegate: one not authorized for
// the type is refused (AUTHZ-CHECK-1 step 1), one authorized is accepted, the corporation is the funding
// account of what the method debits or credits (FUND-CHECK) and the delegate pays the network fee only.
// The not delegable, VS-account-only and governance-signed messages are refused through the delegate.
func RunDeEveryMsgTypeJourney(ctx context.Context, client cosmosclient.Client) (err error) {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	former, err := deSetEcosystemFee(ctx, client, 3)
	if err != nil {
		return err
	}
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		if _, restore := deSetEcosystemFee(ctx, client, former); restore != nil && err == nil {
			err = restore
		}
	}()

	all := lib.DeDelegableMsgTypes()
	x, err := lib.NewCorporation(client, ctx, "de314_x", all...)
	if err != nil {
		return err
	}
	spend := lib.Uvna(math.NewInt(1_000_000_000_000))
	if _, err := lib.DeGrant(client, ctx, x, &detypes.MsgGrantDelegateAuthorization{Grantee: x.DelegateAddr, MsgTypes: all, AuthzSpendLimit: spend}); err != nil {
		return err
	}
	remaining := func() math.Int {
		a, err := lib.DeAuthorization(client, ctx, x.ID, x.DelegateAddr)
		if err != nil {
			return math.NewInt(-1)
		}
		return a.RemainingSpend.AmountOf("uvna")
	}
	y, err := lib.NewEcosystem(client, ctx, "de314_y", func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
		m.IssuerAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 365}
	}, &actypes.MsgCreateRootAccreditation{ValidationFees: 1000},
		detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, detypes.MsgType_MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT)
	if err != nil {
		return err
	}
	openSchema, err := y.CreateSchema(client, ctx, y.ID, nil)
	if err != nil {
		return err
	}
	openRoot, err := y.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: openSchema})
	if err != nil {
		return err
	}
	p, err := lib.NewCorporation(client, ctx, "de314_p", detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_ACCEPT_GOVERNANCE_FRAMEWORK_VERSION)
	if err != nil {
		return err
	}
	z, err := lib.NewCorporation(client, ctx, "de314_z")
	if err != nil {
		return err
	}
	u1, u1Addr, err := lib.DeNewDelegate(client, ctx, x, "de314_u1", detypes.MsgType_MSG_TYPE_UPDATE_CORPORATION)
	if err != nil {
		return err
	}
	u2, u2Addr, err := lib.DeNewDelegate(client, ctx, x, "de314_u2", detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER)
	if err != nil {
		return err
	}
	_, gAddr, err := lib.Account(client, ctx, "de314_g")
	if err != nil {
		return err
	}
	_, svcAddr, err := lib.Account(client, ctx, lib.Unique("de314_svc"))
	if err != nil {
		return err
	}

	nf, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
	regDeposit, ecoDeposit := nf.Service, nf.Ecosystem.Add(nf.GfDocument)
	tdParams, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	fees := math.NewInt(1000)
	feeDeposit := math.LegacyNewDecFromInt(fees).Mul(tdParams.TrustDepositRate).TruncateInt()
	escrow := fees.Add(feeDeposit)
	gfParams, err := gftypes.NewQueryClient(client.Context()).Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	grace := gfParams.Params.GfAcceptanceGraceMin
	half := math.LegacyMustNewDecFromStr("0.5")
	zeroDec := math.LegacyZeroDec()
	fixed := func(v math.Int) func(lib.Events) math.Int { return func(lib.Events) math.Int { return v } }
	id := func(evs lib.Events, typ, key string, into *uint64) error {
		v, err := evs.First(typ).ID(key)
		*into = v
		return err
	}

	var vs2, e1, s1, r1, pEntry, xa1, xa2, selfEntry uint64
	digest := lib.Digest(lib.Unique("de314"))
	steps := []deStep{
		{mt: detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE,
			msg: func(s string) sdk.Msg {
				return &vstypes.MsgRegisterVerifiableService{Corporation: x.Policy, Signer: s, Vid: lib.GenerateUniqueDID(client, ctx)}
			},
			want: fixed(regDeposit), funder: [2]string{vstypes.EventTypeRegisterVerifiableService, vstypes.AttributeKeyFundingAccount},
			done: func(evs lib.Events) error {
				return id(evs, vstypes.EventTypeRegisterVerifiableService, vstypes.AttributeKeyVsID, &vs2)
			}},
		{mt: detypes.MsgType_MSG_TYPE_UPDATE_CORPORATION,
			msg: func(s string) sdk.Msg {
				return &cotypes.MsgUpdateCorporation{Corporation: x.Policy, Signer: s, VsId: vs2}
			},
			done: func(lib.Events) error {
				co, err := lib.QueryCorporation(client, ctx, x.ID)
				if err == nil && co.Corporation.VsId != vs2 {
					err = fmt.Errorf("corporation service entry %d, want %d", co.Corporation.VsId, vs2)
				}
				return err
			}},
		{mt: detypes.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE,
			msg: func(s string) sdk.Msg {
				return &vstypes.MsgUpdateVerifiableService{Corporation: x.Policy, Signer: s, VsId: vs2, VsAccount: svcAddr,
					VsAccountMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER}}
			}},
		{mt: detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER,
			msg: func(s string) sdk.Msg {
				return &actypes.MsgTriggerResolver{Corporation: x.Policy, Signer: s, VsId: x.VsID}
			}},
		{mt: detypes.MsgType_MSG_TYPE_STORE_DIGEST,
			msg: func(s string) sdk.Msg {
				return &ditypes.MsgStoreDigest{Corporation: x.Policy, Signer: s, Digest: digest, VsId: x.VsID}
			},
			want: fixed(nf.Digest), funder: [2]string{ditypes.EventTypeStoreDigest, ditypes.AttributeKeyFundingAccount}},
		{mt: detypes.MsgType_MSG_TYPE_REVOKE_DIGEST,
			msg: func(s string) sdk.Msg {
				return &ditypes.MsgRevokeDigest{Corporation: x.Policy, Signer: s, Digest: digest}
			}},
		{mt: detypes.MsgType_MSG_TYPE_GRANT_DELEGATE_AUTHORIZATION,
			msg: func(s string) sdk.Msg {
				return &detypes.MsgGrantDelegateAuthorization{Corporation: x.Policy, Signer: s, Grantee: gAddr,
					MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}}
			}},
		{mt: detypes.MsgType_MSG_TYPE_REVOKE_DELEGATE_AUTHORIZATION,
			msg: func(s string) sdk.Msg {
				return &detypes.MsgRevokeDelegateAuthorization{Corporation: x.Policy, Signer: s, Grantee: gAddr}
			}},
		{mt: detypes.MsgType_MSG_TYPE_REVOKE_SPONSORSHIP,
			prep: func() error {
				_, err := x.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: x.Policy, SponsoredCorporationId: z.ID})
				return err
			},
			msg: func(s string) sdk.Msg {
				return &detypes.MsgRevokeSponsorship{Corporation: x.Policy, Signer: s, SponsoredCorporationId: z.ID}
			}},
		{mt: detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM,
			msg: func(s string) sdk.Msg {
				return &ectypes.MsgCreateEcosystem{Corporation: x.Policy, Signer: s, VsId: x.VsID, Language: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI}
			},
			want: fixed(ecoDeposit), funder: [2]string{ectypes.EventTypeCreateEcosystem, ectypes.AttributeKeyFundingAccount},
			done: func(evs lib.Events) error {
				return id(evs, ectypes.EventTypeCreateEcosystem, ectypes.AttributeKeyEcosystemID, &e1)
			}},
		{mt: detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT,
			msg: func(s string) sdk.Msg {
				return &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: x.Policy, Signer: s, EcosystemId: e1, DocLanguage: "en",
					DocUrl: lib.FixtureDocURL + "?v=2", DocDigestSri: lib.FixtureDocSRI, Version: 2}
			},
			want: fixed(nf.GfDocument), funder: [2]string{gftypes.EventTypeAddGovernanceFrameworkDocument, gftypes.AttributeKeyFundingAccount}},
		{mt: detypes.MsgType_MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION,
			msg: func(s string) sdk.Msg {
				return &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: x.Policy, Signer: s, EcosystemId: e1, AcceptanceGrace: grace}
			}},
		{mt: detypes.MsgType_MSG_TYPE_UPDATE_ECOSYSTEM,
			msg: func(s string) sdk.Msg {
				return &ectypes.MsgUpdateEcosystem{Corporation: x.Policy, Signer: s, Id: e1, VsId: vs2}
			}},
		{mt: detypes.MsgType_MSG_TYPE_CREATE_CREDENTIAL_SCHEMA,
			msg: func(s string) sdk.Msg {
				none := &cstypes.OptionalUInt32{Value: 0}
				return &cstypes.MsgCreateCredentialSchema{Corporation: x.Policy, Signer: s, EcosystemId: e1,
					JsonSchema:                                 deSchemaJSON(),
					IssuerGrantorAccreditationValidityPeriod:   none,
					VerifierGrantorAccreditationValidityPeriod: none,
					IssuerAccreditationValidityPeriod:          &cstypes.OptionalUInt32{Value: 365},
					VerifierAccreditationValidityPeriod:        none,
					HolderAccreditationValidityPeriod:          none,
					IssuerOnboardingMode:                       uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS),
					VerifierOnboardingMode:                     uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN),
					HolderOnboardingMode:                       uint32(cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS),
					PricingAssetType:                           uint32(cstypes.PricingAssetType_COIN),
					PricingAsset:                               "uvna",
					DigestAlgorithm:                            "sha384",
					SubjectKind:                                uint32(cstypes.SubjectKind_SUBJECT_KIND_SERVICE),
					PresentationMode:                           uint32(cstypes.PresentationMode_PRESENTATION_MODE_ON_REQUEST),
					CredentialFormat:                           uint32(cstypes.CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD),
					CredentialAnchoring:                        uint32(cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_DIGEST),
				}
			},
			want: fixed(nf.CredentialSchema), funder: [2]string{cstypes.EventTypeCreateCredentialSchema, cstypes.AttributeKeyFundingAccount},
			done: func(evs lib.Events) error { return id(evs, cstypes.EventTypeCreateCredentialSchema, "schema_id", &s1) }},
		{mt: detypes.MsgType_MSG_TYPE_CREATE_ROOT_ACCREDITATION,
			msg: func(s string) sdk.Msg {
				return &actypes.MsgCreateRootAccreditation{Corporation: x.Policy, Signer: s, SchemaId: s1, VsId: x.VsID, ValidationFees: fees.Uint64()}
			},
			done: func(evs lib.Events) error {
				return id(evs, actypes.EventTypeCreateRootAccreditation, "accreditation_id", &r1)
			}},
		{mt: detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING,
			prep: func() error {
				if err := p.AcceptEcosystem(client, ctx, e1); err != nil {
					return err
				}
				evs, err := p.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: p.Policy, Signer: p.DelegateAddr, Role: tdtypes.AccreditationRole_ISSUER,
					ValidatorAccreditationId: r1, VsId: p.VsID})
				if err != nil {
					return err
				}
				return id(evs, actypes.EventTypeStartOnboarding, "accreditation_id", &pEntry)
			},
			msg: func(s string) sdk.Msg {
				return &actypes.MsgValidateOnboarding{Corporation: x.Policy, Signer: s, Id: pEntry, IssuanceFeeDiscount: zeroDec, VerificationFeeDiscount: zeroDec}
			},
			want:   fixed(fees.Sub(feeDeposit).Neg()),
			funder: [2]string{actypes.EventTypeValidateOnboarding, actypes.AttributeKeyValidatorFundingAccount}},
		{mt: detypes.MsgType_MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT,
			msg: func(s string) sdk.Msg {
				return &actypes.MsgSlashParticipationTrustDeposit{Corporation: x.Policy, Signer: s, VsId: p.VsID, SchemaId: s1,
					Role: tdtypes.AccreditationRole_ISSUER, Percent: half}
			}},
		{mt: detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION,
			msg: func(s string) sdk.Msg {
				return &actypes.MsgSetParticipationExclusion{Corporation: x.Policy, Signer: s, VsId: p.VsID, SchemaId: s1,
					Role: tdtypes.AccreditationRole_ISSUER, Excluded: true}
			}},
		{mt: detypes.MsgType_MSG_TYPE_UPDATE_CREDENTIAL_SCHEMA,
			msg: func(s string) sdk.Msg {
				none := &cstypes.OptionalUInt32{Value: 0}
				return &cstypes.MsgUpdateCredentialSchema{Corporation: x.Policy, Signer: s, Id: s1,
					IssuerGrantorAccreditationValidityPeriod: none, VerifierGrantorAccreditationValidityPeriod: none,
					IssuerAccreditationValidityPeriod: &cstypes.OptionalUInt32{Value: 180}, VerifierAccreditationValidityPeriod: none,
					HolderAccreditationValidityPeriod: none}
			}},
		{mt: detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL,
			msg: func(s string) sdk.Msg {
				return &actypes.MsgSetAccreditationEffectiveUntil{Corporation: x.Policy, Signer: s, Id: r1,
					EffectiveUntil: lib.DeTime(lib.ChainNow(client, ctx).Add(48 * time.Hour).Truncate(time.Second))}
			}},
		{mt: detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION,
			msg: func(s string) sdk.Msg {
				return &actypes.MsgRevokeAccreditation{Corporation: x.Policy, Signer: s, Id: r1}
			}},
		{mt: detypes.MsgType_MSG_TYPE_ARCHIVE_CREDENTIAL_SCHEMA,
			msg: func(s string) sdk.Msg {
				return &cstypes.MsgArchiveCredentialSchema{Corporation: x.Policy, Signer: s, Id: s1, Archive: true}
			}},
		{mt: detypes.MsgType_MSG_TYPE_ARCHIVE_ECOSYSTEM,
			msg: func(s string) sdk.Msg {
				return &ectypes.MsgArchiveEcosystem{Corporation: x.Policy, Signer: s, Id: e1, Archive: true}
			}},
		{mt: detypes.MsgType_MSG_TYPE_ACCEPT_GOVERNANCE_FRAMEWORK_VERSION,
			msg: func(s string) sdk.Msg {
				return &gftypes.MsgAcceptGovernanceFrameworkVersion{Corporation: x.Policy, Signer: s, EcosystemId: y.ID, Version: 1}
			}},
		{mt: detypes.MsgType_MSG_TYPE_START_ONBOARDING,
			msg: func(s string) sdk.Msg {
				return &actypes.MsgStartOnboarding{Corporation: x.Policy, Signer: s, Role: tdtypes.AccreditationRole_ISSUER,
					ValidatorAccreditationId: y.RootID, VsId: x.VsID}
			},
			want: fixed(escrow), funder: [2]string{actypes.EventTypeStartOnboarding, actypes.AttributeKeyOnboardingFundingAccount},
			done: func(evs lib.Events) error { return id(evs, actypes.EventTypeStartOnboarding, "accreditation_id", &xa1) }},
		{mt: detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST,
			msg: func(s string) sdk.Msg {
				return &actypes.MsgWithdrawOnboardingRequest{Corporation: x.Policy, Signer: s, Id: xa1}
			},
			want: fixed(escrow.Neg()), funder: [2]string{actypes.EventTypeWithdrawOnboardingRequest, actypes.AttributeKeyOnboardingFundingAccount}},
		{mt: detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING,
			prep: func() error {
				evs, err := x.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: x.Policy, Signer: x.DelegateAddr, Role: tdtypes.AccreditationRole_ISSUER,
					ValidatorAccreditationId: y.RootID, VsId: x.VsID})
				if err != nil {
					return err
				}
				if err := id(evs, actypes.EventTypeStartOnboarding, "accreditation_id", &xa2); err != nil {
					return err
				}
				_, err = y.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: y.Policy, Signer: y.DelegateAddr, Id: xa2,
					IssuanceFeeDiscount: zeroDec, VerificationFeeDiscount: zeroDec})
				return err
			},
			msg:  func(s string) sdk.Msg { return &actypes.MsgRenewOnboarding{Corporation: x.Policy, Signer: s, Id: xa2} },
			want: fixed(escrow), funder: [2]string{actypes.EventTypeRenewOnboarding, actypes.AttributeKeyOnboardingFundingAccount}},
		{mt: detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION,
			msg: func(s string) sdk.Msg {
				return &actypes.MsgSelfCreateAccreditation{Corporation: x.Policy, Signer: s, Role: tdtypes.AccreditationRole_ISSUER,
					ValidatorAccreditationId: openRoot, VsId: x.VsID}
			},
			done: func(evs lib.Events) error {
				return id(evs, actypes.EventTypeSelfCreateAccreditation, "accreditation_id", &selfEntry)
			}},
		{mt: detypes.MsgType_MSG_TYPE_REPAY_SLASH,
			prep: func() error {
				_, err := y.Send(client, ctx, &actypes.MsgSlashParticipationTrustDeposit{Corporation: y.Policy, Signer: y.DelegateAddr, VsId: x.VsID,
					SchemaId: y.SchemaID, Role: tdtypes.AccreditationRole_ISSUER, Percent: half})
				return err
			},
			msg: func(s string) sdk.Msg {
				return &tdtypes.MsgRepaySlash{Corporation: x.Policy, Signer: s, VsId: x.VsID, SchemaId: y.SchemaID, Role: tdtypes.AccreditationRole_ISSUER}
			},
			want: func(evs lib.Events) math.Int {
				v, ok := math.NewIntFromString(evs.First(tdtypes.EventTypeRepaySlash)[tdtypes.AttributeKeyRepayAmount])
				if !ok || !v.IsPositive() {
					return math.NewInt(-1)
				}
				return v
			},
			funder: [2]string{tdtypes.EventTypeRepaySlash, tdtypes.AttributeKeyFundingAccount}},
	}

	covered := map[detypes.MsgType]bool{}
	for _, st := range steps {
		covered[st.mt] = true
	}
	var missing []string
	for _, mt := range all {
		if !covered[mt] {
			missing = append(missing, mt.String())
		}
	}
	c.Check(fmt.Sprintf("the table covers the %d delegable message types", len(all)), len(missing) == 0 && len(steps) == len(all), missing)

	for _, st := range steps {
		name := st.mt.String()
		if st.prep != nil {
			if err := st.prep(); err != nil {
				c.Check(name+": prepare", false, err)
				continue
			}
		}
		u, uAddr := u1, u1Addr
		if st.mt == detypes.MsgType_MSG_TYPE_UPDATE_CORPORATION {
			u, uAddr = u2, u2Addr
		}
		_, err := lib.Send(client, ctx, u, st.msg(uAddr))
		c.Check(name+": delegate authorized for other types refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound, name), err)

		x0, d0, r0 := c.Balance(client, ctx, x.Policy), c.Balance(client, ctx, x.DelegateAddr), remaining()
		evs, err := lib.Send(client, ctx, x.Delegate, st.msg(x.DelegateAddr))
		x1, d1, r1 := c.Balance(client, ctx, x.Policy), c.Balance(client, ctx, x.DelegateAddr), remaining()
		if !c.Check(name+": authorized delegate accepted", err == nil, err) {
			continue
		}
		fee, payer := lib.DeFeePaid(evs)
		c.Check(name+": delegate pays the network fee and nothing else", payer == x.DelegateAddr && fee.IsPositive() && d0.Sub(d1).Equal(fee), payer, " paid ", d0.Sub(d1), " fee ", fee)
		want := math.ZeroInt()
		if st.want != nil {
			want = st.want(evs)
		}
		c.Check(fmt.Sprintf("%s: corporation is the funding account (%s)", name, want), x0.Sub(x1).Equal(want), x0.Sub(x1), " != ", want)
		consumed := math.MaxInt(want, math.ZeroInt())
		c.Check(fmt.Sprintf("%s: the delegate's spend limit is debited by the consumed amount (%s)", name, consumed), r0.Sub(r1).Equal(consumed), r0.Sub(r1))
		if st.funder[0] != "" {
			got := evs.First(st.funder[0])[st.funder[1]]
			c.Check(name+": event names the corporation as funding account", got == x.Policy, st.funder, " = ", got)
		}
		if st.done != nil {
			if err := st.done(evs); err != nil {
				c.Check(name+": result", false, err)
			}
		}
	}

	// Messages reserved to VS accounts are refused to a delegate.
	_, err = lib.Send(client, ctx, x.Delegate, &actypes.MsgRecordCredentialIssuance{Corporation: x.Policy, Signer: x.DelegateAddr, ExchangeId: lib.ExchangeID(),
		SchemaId: openSchema, IssuerAccreditationId: selfEntry, CredentialDigest: lib.Digest(lib.Unique("de314-issued"))})
	c.Check("RecordCredentialIssuance refused to a delegate", lib.ErrIs(err, detypes.ErrVSAccountNotAuthorized), err)
	_, err = lib.Send(client, ctx, x.Delegate, &actypes.MsgRecordCredentialPresentation{Corporation: x.Policy, Signer: x.DelegateAddr, ExchangeId: lib.ExchangeID(),
		SchemaId: openSchema, VerifierVsId: x.VsID, IssuerAccreditationId: selfEntry})
	c.Check("RecordCredentialPresentation refused to a delegate", lib.ErrIs(err, detypes.ErrVSAccountNotAuthorized), err)

	// The authorization checks precede the method's own checks.
	_, err = lib.Send(client, ctx, u1, &ditypes.MsgStoreDigest{Corporation: x.Policy, Signer: u1Addr, Digest: lib.Digest(lib.Unique("de314-order")), VsId: y.VsID})
	c.Check("a delegate not authorized for StoreDigest refused on another corporation's entry", err != nil, err)
	c.Known("AUTHZ-CHECK-1 refuses it before the method's entry ownership check", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound),
		"StoreDigest checks the entry's owner first: "+lib.DeShortErr(err))

	// Not delegable messages: executed through a corporation proposal only.
	d := x.DelegateAddr
	notProposal := func(err error) bool {
		return lib.ErrIs(err, sdkerrors.ErrUnauthorized, "must be executed through a proposal of") || lib.ErrIs(err, cotypes.ErrCorporationNotRegistered)
	}
	for _, m := range []struct {
		name string
		msg  sdk.Msg
	}{
		{"SetSponsor", &cotypes.MsgSetSponsor{Signer: d, SponsorCorporationId: z.ID}},
		{"GrantSponsorship", &detypes.MsgGrantSponsorship{Signer: d, SponsoredCorporationId: z.ID}},
		{"RotateVerifiableIdentifier", &vstypes.MsgRotateVerifiableIdentifier{Signer: d, VsId: x.VsID, Vid: lib.GenerateUniqueDID(client, ctx)}},
	} {
		_, err := lib.Send(client, ctx, x.Delegate, m.msg)
		c.Check("not delegable "+m.name+" refused through a delegate", notProposal(err), err)
	}

	// Governance-signed messages: the council account only.
	council := lib.CouncilAuthority()
	gov, err := deGovernanceMsgs(ctx, client, d, x.ID)
	if err != nil {
		return err
	}
	for _, m := range gov {
		_, err := lib.Send(client, ctx, x.Delegate, m.msg)
		c.Check("governance-signed "+m.name+" refused through a delegate", lib.ErrHas(err, "expected "+council), err)
	}
	return c.Err()
}

type deNamedMsg struct {
	name string
	msg  sdk.Msg
}

// deGovernanceMsgs returns the governance-signed messages, each signed by signer, with valid parameters.
func deGovernanceMsgs(ctx context.Context, client cosmosclient.Client, signer string, corpID uint64) ([]deNamedMsg, error) {
	cc := client.Context()
	ac, err := actypes.NewQueryClient(cc).Params(ctx, &actypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	co, err := cotypes.NewQueryClient(cc).Params(ctx, &cotypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	ec, err := ectypes.NewQueryClient(cc).Params(ctx, &ectypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	de, err := detypes.NewQueryClient(cc).Params(ctx, &detypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	di, err := ditypes.NewQueryClient(cc).Params(ctx, &ditypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	cs, err := cstypes.NewQueryClient(cc).Params(ctx, &cstypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	gf, err := gftypes.NewQueryClient(cc).Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	td, err := tdtypes.NewQueryClient(cc).Params(ctx, &tdtypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	vs, err := vstypes.NewQueryClient(cc).Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	xr, err := xrtypes.NewQueryClient(cc).Params(ctx, &xrtypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	vals, err := stakingtypes.NewQueryClient(cc).Validators(ctx, &stakingtypes.QueryValidatorsRequest{})
	if err != nil || len(vals.Validators) == 0 {
		return nil, fmt.Errorf("validators: %v", err)
	}
	tenth := math.LegacyMustNewDecFromStr("0.1")
	return []deNamedMsg{
		{"ac UpdateParams", &actypes.MsgUpdateParams{Signer: signer, Params: ac.Params, Keys: lib.AcParamKeys}},
		{"co UpdateParams", &cotypes.MsgUpdateParams{Signer: signer, Params: co.Params, Keys: []string{"corporation_creation_fee"}}},
		{"cs UpdateParams", &cstypes.MsgUpdateParams{Signer: signer, Params: cs.Params, Keys: lib.CsParamKeys}},
		{"ds UpdateParams", &dstypes.MsgUpdateParams{Signer: signer, Params: dstypes.DefaultParams(), Keys: lib.DsParamKeys}},
		{"ec UpdateParams", &ectypes.MsgUpdateParams{Signer: signer, Params: ec.Params, Keys: []string{"ecosystem_creation_fee"}}},
		{"de UpdateParams", &detypes.MsgUpdateParams{Signer: signer, Params: de.Params, Keys: []string{"vs_account_fee_period"}}},
		{"di UpdateParams", &ditypes.MsgUpdateParams{Signer: signer, Params: di.Params, Keys: []string{"digest_creation_fee"}}},
		{"gf UpdateParams", &gftypes.MsgUpdateParams{Signer: signer, Params: gf.Params, Keys: lib.GfParamKeys}},
		{"td UpdateParams", &tdtypes.MsgUpdateParams{Signer: signer, Params: td.Params, Keys: []string{"trust_deposit_rate"}}},
		{"vs UpdateParams", &vstypes.MsgUpdateParams{Signer: signer, Params: vs.Params, Keys: lib.VsParamKeys}},
		{"xr UpdateParams", &xrtypes.MsgUpdateParams{Signer: signer, Params: xr.Params, Keys: lib.XrParamKeys}},
		{"td SlashTrustDeposit", &tdtypes.MsgSlashTrustDeposit{Signer: signer, CorporationId: corpID, Percent: tenth}},
		{"td SetCorporationExclusion", &tdtypes.MsgSetCorporationExclusion{Signer: signer, CorporationId: corpID, Excluded: true}},
		{"xr CreateExchangeRate", &xrtypes.MsgCreateExchangeRate{Signer: signer, BaseAssetType: cstypes.PricingAssetType_COIN, BaseAsset: "uatom",
			QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna", Rate: 1_000_000, RateScale: 6, ValidityDuration: time.Hour}},
		{"xr SetExchangeRateState", &xrtypes.MsgSetExchangeRateState{Signer: signer, Id: 1, State: true}},
		{"xr RescaleExchangeRate", &xrtypes.MsgRescaleExchangeRate{Signer: signer, Id: 1, RateScale: 2, RateScaleSet: true}},
		{"xr GrantExchangeRateAuthorization", &xrtypes.MsgGrantExchangeRateAuthorization{Signer: signer, XrId: 1, Feeder: signer,
			Expiration: lib.DeTime(lib.ChainNow(client, ctx).Add(time.Hour))}},
		{"xr RevokeExchangeRateAuthorization", &xrtypes.MsgRevokeExchangeRateAuthorization{Signer: signer, XrId: 1, Feeder: signer}},
		{"gf AddGovernanceFrameworkDocument (network)", &gftypes.MsgAddGovernanceFrameworkDocument{Signer: signer, Network: true, DocLanguage: "en",
			DocUrl: lib.FixtureDocURL + "?ngf", DocDigestSri: lib.FixtureDocSRI, Version: gf.NgfVersion + 1}},
		{"gf IncreaseActiveGovernanceFrameworkVersion (network)", &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Signer: signer, Network: true,
			AcceptanceGrace: gf.Params.GfAcceptanceGraceMin}},
		{"poa RemoveValidator", &poatypes.MsgRemoveValidator{Authority: signer, ValidatorAddress: vals.Validators[0].OperatorAddress}},
	}, nil
}

// deSchemaJSON returns a JSON schema with a title unique to this run.
func deSchemaJSON() string {
	return fmt.Sprintf(`{"$id":"vpr:verana:VPR_CHAIN_ID/cs/v1/js/VPR_CREDENTIAL_SCHEMA_ID","$schema":"https://json-schema.org/draft/2020-12/schema",`+
		`"title":"DeCredential%d","description":"delegation harness","type":"object","properties":{"credentialSubject":{"type":"object",`+
		`"properties":{"id":{"type":"string","format":"uri"}},"required":["id"]}}}`, time.Now().UnixNano())
}
