package journeys

import (
	"bytes"
	"context"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// RunDigestsJourney covers Store and Revoke Digest under a service entry, and the expiry of digests.
func RunDigestsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	msgTypes := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST}
	owner, err := lib.NewCorporation(client, ctx, "di_owner", msgTypes...)
	if err != nil {
		return err
	}
	other, err := lib.NewCorporation(client, ctx, "di_other", msgTypes...)
	if err != nil {
		return err
	}
	diQ := ditypes.NewQueryClient(client.Context())
	get := func(d []byte) (*ditypes.Digest, error) {
		r, err := diQ.GetDigest(ctx, &ditypes.QueryGetDigestRequest{Digest: d})
		if err != nil {
			return nil, err
		}
		return r.Digest, nil
	}
	store := func(by *lib.Corporation, d []byte, vsID uint64, expires *time.Time) (lib.Events, error) {
		return by.Send(client, ctx, &ditypes.MsgStoreDigest{Corporation: by.Policy, Signer: by.DelegateAddr, Digest: d, VsId: vsID, Expires: expires})
	}
	revoke := func(by *lib.Corporation, d []byte) (lib.Events, error) {
		return by.Send(client, ctx, &ditypes.MsgRevokeDigest{Corporation: by.Policy, Signer: by.DelegateAddr, Digest: d})
	}

	d1 := lib.Digest(lib.Unique("di-1"))
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	evs, err := store(owner, d1, owner.VsID, &expires)
	c.Check("delegate stores a digest under its service", err == nil && evs.First(ditypes.EventTypeStoreDigest).Uint("vs_id") == owner.VsID, err)
	d, err := get(d1)
	c.Check("digest recorded with its service, no schema, its expiry", err == nil && bytes.Equal(d.Digest, d1) && d.VsId == owner.VsID && d.SchemaId == 0 &&
		d.Expires != nil && !d.Expires.Before(expires) && d.Revoked == nil, err, d)
	evs, err = store(owner, d1, owner.VsID, nil)
	c.Check("storing it again is a no-op", err == nil && len(evs.Of(ditypes.EventTypeStoreDigest)) == 0, err)
	_, err = store(other, lib.Digest(lib.Unique("di-x")), owner.VsID, nil)
	c.Check("storing under another corporation's service refused", lib.ErrHas(err, "not owned by the corporation"), err)
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	_, err = store(owner, lib.Digest(lib.Unique("di-past")), owner.VsID, &past)
	c.Check("an expiry in the past refused", lib.ErrHas(err, "later than now"), err)
	_, err = store(owner, []byte("short"), owner.VsID, nil)
	c.Check("a digest of another size refused", lib.ErrHas(err, "digest must be 48 or 64 bytes"), err)

	_, err = revoke(other, d1)
	c.Check("another corporation cannot revoke it", lib.ErrHas(err, "may not revoke the digest"), err)
	evs, err = revoke(owner, d1)
	c.Check("the owner revokes it", err == nil && evs.First(ditypes.EventTypeRevokeDigest).Uint("vs_id") == owner.VsID, err)
	d, err = get(d1)
	c.Check("digest marked revoked", err == nil && d.Revoked != nil, err, d)
	evs, err = revoke(owner, d1)
	again, _ := get(d1)
	c.Check("a second revocation is a no-op", err == nil && len(evs.Of(ditypes.EventTypeRevokeDigest)) == 0 && again != nil && d != nil &&
		again.Revoked != nil && d.Revoked != nil && again.Revoked.Equal(*d.Revoked), err, again)

	// A digest is swept once it expires.
	d2 := lib.Digest(lib.Unique("di-2"))
	soon := time.Now().Add(15 * time.Second).Truncate(time.Second)
	_, err = store(owner, d2, owner.VsID, &soon)
	c.Check("store a digest expiring in 15s", err == nil, err)
	if err := lib.WaitForBlockTime(client, ctx, soon.Add(2*time.Second)); err != nil {
		return err
	}
	_, err = get(d2)
	c.Check("expired digest swept", c.Absent(err), err)
	_, err = revoke(owner, d2)
	c.Check("revoking a swept digest refused", lib.ErrHas(err, "digest not found"), err)

	// An ancestor of the issuer that does not control the ecosystem revokes a digest the issuer anchored.
	e, err := lib.NewEcosystem(client, ctx, "di_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
		m.CredentialAnchoring = uint32(cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST)
	}, &actypes.MsgCreateRootAccreditation{}, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	if err != nil {
		return err
	}
	grantor, err := lib.NewParticipant(client, ctx, "di_grantor", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING,
		detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST)
	if err != nil {
		return err
	}
	issuer, err := lib.NewParticipant(client, ctx, "di_issuer", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING)
	if err != nil {
		return err
	}
	vsID, acct, acctAddr, err := issuer.NewVSAccount(client, ctx, "di_vs", lib.Uvna(math.NewInt(1_000_000)), detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE)
	if err != nil {
		return err
	}
	onboard := func(applicant, validator *lib.Corporation, role tdtypes.AccreditationRole, validatorID, vs uint64) (uint64, error) {
		evs, err := applicant.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: applicant.Policy, Signer: applicant.DelegateAddr, Role: role,
			ValidatorAccreditationId: validatorID, VsId: vs})
		if err != nil {
			return 0, err
		}
		id, err := evs.First(actypes.EventTypeStartOnboarding).ID("accreditation_id")
		if err != nil {
			return 0, err
		}
		_, err = validator.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: validator.Policy, Signer: validator.DelegateAddr, Id: id,
			IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()})
		return id, err
	}
	grantorEntry, err := onboard(grantor, e.Corporation, tdtypes.AccreditationRole_ISSUER_GRANTOR, e.RootID, grantor.VsID)
	if err != nil {
		return err
	}
	issuerEntry, err := onboard(issuer, grantor, tdtypes.AccreditationRole_ISSUER, grantorEntry, vsID)
	if err != nil {
		return err
	}
	issued := lib.Digest(lib.Unique("di-issued"))
	until := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	_, err = lib.Send(client, ctx, acct, &actypes.MsgRecordCredentialIssuance{Corporation: issuer.Policy, Signer: acctAddr, ExchangeId: lib.ExchangeID(),
		SchemaId: e.SchemaID, IssuerAccreditationId: issuerEntry, CredentialDigest: issued, CredentialValidUntil: &until})
	c.Check("the issuer's VS account records an issuance", err == nil, err)
	d, err = get(issued)
	c.Check("issuer anchors a revocable digest under its entry's service and schema", err == nil && d.VsId == vsID && d.SchemaId == e.SchemaID, err, d)
	_, err = revoke(other, issued)
	c.Check("a corporation outside the authority set cannot revoke it", lib.ErrHas(err, "may not revoke the digest"), err)
	_, err = revoke(grantor, issued)
	d, _ = get(issued)
	c.Check("the issuer's grantor, not the controller, revokes it", err == nil && d != nil && d.Revoked != nil, err, d)
	return c.Err()
}
