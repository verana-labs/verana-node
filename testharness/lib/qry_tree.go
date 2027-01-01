package lib

import (
	"context"
	"fmt"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// Fees of the entries of a QryTree, in uvna.
const (
	QryRootValidationFees      = 1_000_000
	QryRootIssuanceFees        = 3_000
	QryRootVerificationFees    = 5_000
	QryGrantorValidationFees   = 500_000
	QryGrantorIssuanceFees     = 1_000
	QryGrantorVerificationFees = 2_000
	QryIssuerIssuanceFees      = 700
	QryIssuerVerificationFees  = 900
)

// QryTree is an ecosystem whose schema onboards issuers through grantors and verifiers through the ecosystem:
// root R, issuer grantor G under R, issuer I under G, verifier V under R, and an outsider O holding a pending
// ISSUER entry under G and a pending VERIFIER entry under R.
type QryTree struct {
	*Ecosystem
	Grantor, Issuer, Verifier, Outsider    *Corporation
	GrantorID, IssuerID, VerifierID        uint64
	PendingIssuerID, PendingVerifierID     uint64
	GrantorDiscount, IssuerDiscount        math.LegacyDec
	VerifierVerificationDiscount, Discount math.LegacyDec
}

// QryStart has c start onboarding for role under validator on its own service entry and returns the pending entry.
func QryStart(client cosmosclient.Client, ctx context.Context, c *Corporation, role tdtypes.AccreditationRole, validator uint64) (uint64, error) {
	evs, err := c.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: c.Policy, Signer: c.DelegateAddr, Role: role, ValidatorAccreditationId: validator, VsId: c.VsID})
	if err != nil {
		return 0, fmt.Errorf("start onboarding as %s: %w", role, err)
	}
	return evs.First(actypes.EventTypeStartOnboarding).ID("accreditation_id")
}

// QryValidate has validator validate entry id with its fees and discounts.
func QryValidate(client cosmosclient.Client, ctx context.Context, validator *Corporation, id, validation, issuance, verification uint64, issuanceDiscount, verificationDiscount math.LegacyDec) error {
	_, err := validator.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: validator.Policy, Signer: validator.DelegateAddr, Id: id,
		ValidationFees: validation, IssuanceFees: issuance, VerificationFees: verification,
		IssuanceFeeDiscount: issuanceDiscount, VerificationFeeDiscount: verificationDiscount})
	if err != nil {
		return fmt.Errorf("validate entry %d: %w", id, err)
	}
	return nil
}

// QryNewTree builds a QryTree named name; the controller's delegate may also validate and set exclusions.
func QryNewTree(client cosmosclient.Client, ctx context.Context, name string) (*QryTree, error) {
	e, err := NewEcosystem(client, ctx, name, func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
		m.VerifierOnboardingMode = uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
	}, &actypes.MsgCreateRootAccreditation{ValidationFees: QryRootValidationFees, IssuanceFees: QryRootIssuanceFees, VerificationFees: QryRootVerificationFees},
		detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION)
	if err != nil {
		return nil, err
	}
	t := &QryTree{Ecosystem: e, GrantorDiscount: math.LegacyMustNewDecFromStr("0.25"), IssuerDiscount: math.LegacyMustNewDecFromStr("0.125"),
		VerifierVerificationDiscount: math.LegacyMustNewDecFromStr("0.125"), Discount: math.LegacyZeroDec()}
	start := detypes.MsgType_MSG_TYPE_START_ONBOARDING
	if t.Grantor, err = NewParticipant(client, ctx, name+"_g", e.ID, start, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING); err != nil {
		return nil, err
	}
	if t.Issuer, err = NewParticipant(client, ctx, name+"_i", e.ID, start); err != nil {
		return nil, err
	}
	if t.Verifier, err = NewParticipant(client, ctx, name+"_v", e.ID, start); err != nil {
		return nil, err
	}
	if t.Outsider, err = NewParticipant(client, ctx, name+"_o", e.ID, start, detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST); err != nil {
		return nil, err
	}
	if t.GrantorID, err = QryStart(client, ctx, t.Grantor, tdtypes.AccreditationRole_ISSUER_GRANTOR, e.RootID); err != nil {
		return nil, err
	}
	if err = QryValidate(client, ctx, e.Corporation, t.GrantorID, QryGrantorValidationFees, QryGrantorIssuanceFees, QryGrantorVerificationFees,
		t.GrantorDiscount, t.Discount); err != nil {
		return nil, err
	}
	if t.IssuerID, err = QryStart(client, ctx, t.Issuer, tdtypes.AccreditationRole_ISSUER, t.GrantorID); err != nil {
		return nil, err
	}
	if err = QryValidate(client, ctx, t.Grantor, t.IssuerID, 0, QryIssuerIssuanceFees, QryIssuerVerificationFees, t.IssuerDiscount, t.Discount); err != nil {
		return nil, err
	}
	if t.VerifierID, err = QryStart(client, ctx, t.Verifier, tdtypes.AccreditationRole_VERIFIER, e.RootID); err != nil {
		return nil, err
	}
	if err = QryValidate(client, ctx, e.Corporation, t.VerifierID, 0, 0, 0, t.Discount, t.VerifierVerificationDiscount); err != nil {
		return nil, err
	}
	if t.PendingIssuerID, err = QryStart(client, ctx, t.Outsider, tdtypes.AccreditationRole_ISSUER, t.GrantorID); err != nil {
		return nil, err
	}
	if t.PendingVerifierID, err = QryStart(client, ctx, t.Outsider, tdtypes.AccreditationRole_VERIFIER, e.RootID); err != nil {
		return nil, err
	}
	fmt.Printf("tree %s: root %d, grantor %d, issuer %d, verifier %d, pending %d and %d\n", name, e.RootID, t.GrantorID, t.IssuerID, t.VerifierID,
		t.PendingIssuerID, t.PendingVerifierID)
	return t, nil
}
