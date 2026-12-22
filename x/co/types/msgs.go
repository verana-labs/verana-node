package types

import (
	"cosmossdk.io/errors"
	"cosmossdk.io/math"
	cdctypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/verana-labs/cosmos-group"
	"github.com/verana-labs/verana-node/util/validation"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// allowedDecisionPolicyTypes are the x/group decision policies MOD-CO-MSG-1 permits.
var allowedDecisionPolicyTypes = map[string]struct{}{
	"/cosmos.group.v1.ThresholdDecisionPolicy":  {},
	"/cosmos.group.v1.PercentageDecisionPolicy": {},
}

// UnpackInterfaces implements UnpackInterfacesMessage so the codec resolves
// `decision_policy` (a google.protobuf.Any wrapping a group.DecisionPolicy)
// when the transaction is decoded off the wire. Without this, the Any's
// cached concrete value stays nil and x/group.CreateGroupWithPolicy aborts
// with "request decision policy: expected <nil>, got <nil>: invalid type"
// when MOD-CO passes the Any through. Mirrors x/group's
// MsgCreateGroupWithPolicy.UnpackInterfaces exactly.
func (m MsgCreateCorporation) UnpackInterfaces(unpacker cdctypes.AnyUnpacker) error {
	var decisionPolicy group.DecisionPolicy
	return unpacker.UnpackAny(m.DecisionPolicy, &decisionPolicy)
}

// ValidateBasic on MsgUpdateParams: signer must be a valid bech32 address; the handler checks the values.
func (m *MsgUpdateParams) ValidateBasic() error {
	if m.Signer == "" {
		return errors.Wrap(sdkerrors.ErrInvalidAddress, "signer is required")
	}
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		return errors.Wrapf(sdkerrors.ErrInvalidAddress, "signer: %s", err)
	}
	return nil
}

// ValidateBasic on MsgCreateCorporation — MOD-CO-MSG-1.
func (m *MsgCreateCorporation) ValidateBasic() error {
	if m.Signer == "" {
		return errors.Wrap(sdkerrors.ErrInvalidAddress, "signer is required")
	}
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		return errors.Wrapf(sdkerrors.ErrInvalidAddress, "signer: %s", err)
	}
	if len(m.Members) == 0 {
		return errors.Wrap(ErrInvalidMembers, "members must contain at least one entry")
	}
	for i, mem := range m.Members {
		if mem.Address == "" {
			return errors.Wrapf(ErrInvalidMembers, "members[%d].address is required", i)
		}
		if _, err := sdk.AccAddressFromBech32(mem.Address); err != nil {
			return errors.Wrapf(sdkerrors.ErrInvalidAddress, "members[%d].address: %s", i, err)
		}
		if mem.Weight == "" {
			return errors.Wrapf(ErrInvalidMembers, "members[%d].weight is required", i)
		}
		if w, err := math.LegacyNewDecFromStr(mem.Weight); err != nil || !w.IsPositive() {
			return errors.Wrapf(ErrInvalidMembers, "members[%d].weight must be a positive decimal", i)
		}
	}
	if m.DecisionPolicy == nil {
		return errors.Wrap(ErrInvalidDecisionPolicy, "decision_policy is required")
	}
	if _, ok := allowedDecisionPolicyTypes[m.DecisionPolicy.TypeUrl]; !ok {
		return errors.Wrapf(ErrInvalidDecisionPolicy, "unsupported decision_policy type %q", m.DecisionPolicy.TypeUrl)
	}
	if m.Vid != "" {
		if err := vstypes.ValidateVid(m.Vid); err != nil {
			return err
		}
	} else if m.VsAccount != "" || len(m.VsAccountMsgTypes) > 0 || len(m.VsAccountSpendLimit) > 0 ||
		len(m.VsAccountFeeSpendLimit) > 0 || m.VsAccountPeriod != nil {
		return errors.Wrap(vstypes.ErrInvalidRequest, "vs_account and the vs_account_* parameters require vid")
	}
	if m.VsAccount != "" {
		if _, err := sdk.AccAddressFromBech32(m.VsAccount); err != nil {
			return errors.Wrapf(sdkerrors.ErrInvalidAddress, "vs_account: %s", err)
		}
	}
	if m.NgfVersion == 0 {
		return errors.Wrap(ErrNgfVersionNotInForce, "ngf_version is required")
	}
	if err := vstypes.ValidateVsAccountGroup(m.VsAccountConfig()); err != nil {
		return err
	}
	if m.Language == "" {
		return errors.Wrap(ErrInvalidLanguage, "language is required")
	}
	if !IsValidBCP47(m.Language) {
		return errors.Wrap(ErrInvalidLanguage, m.Language)
	}
	if m.DocUrl == "" {
		return errors.Wrap(ErrInvalidURL, "doc_url is required")
	}
	if !IsValidDocURL(m.DocUrl) {
		return errors.Wrap(ErrInvalidURL, m.DocUrl)
	}
	if m.DocDigestSri == "" {
		return errors.Wrap(ErrInvalidDigestSRI, "doc_digest_sri is required")
	}
	if !validation.IsValidDigestSRI(m.DocDigestSri) {
		return errors.Wrap(ErrInvalidDigestSRI, m.DocDigestSri)
	}
	return nil
}

// VsAccountConfig returns the VS account configuration group of m.
func (m *MsgCreateCorporation) VsAccountConfig() detypes.VSAccountConfig {
	return detypes.VSAccountConfig{
		VsAccount: m.VsAccount, MsgTypes: m.VsAccountMsgTypes, SpendLimit: m.VsAccountSpendLimit,
		Period: m.VsAccountPeriod, FeeSpendLimit: m.VsAccountFeeSpendLimit,
	}.Normalized()
}

// ValidateBasic on MsgUpdateCorporation — MOD-CO-MSG-2.
func (m *MsgUpdateCorporation) ValidateBasic() error {
	if m.Corporation == "" {
		return errors.Wrap(sdkerrors.ErrInvalidAddress, "corporation is required")
	}
	if _, err := sdk.AccAddressFromBech32(m.Corporation); err != nil {
		return errors.Wrapf(sdkerrors.ErrInvalidAddress, "corporation: %s", err)
	}
	if m.Signer == "" {
		return errors.Wrap(sdkerrors.ErrInvalidAddress, "signer is required")
	}
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		return errors.Wrapf(sdkerrors.ErrInvalidAddress, "signer: %s", err)
	}
	if m.VsId == 0 {
		return errors.Wrap(ErrInvalidVsID, "vs_id is required")
	}
	return nil
}

// ValidateBasic on MsgSetSponsor — MOD-CO-MSG-4.
func (m *MsgSetSponsor) ValidateBasic() error {
	if _, err := sdk.AccAddressFromBech32(m.Signer); err != nil {
		return errors.Wrapf(sdkerrors.ErrInvalidAddress, "signer: %s", err)
	}
	return nil
}
