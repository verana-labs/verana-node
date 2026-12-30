package journeys

import (
	"bytes"
	"context"
	"encoding/base64"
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
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	fees, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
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
	expires := lib.ChainNow(client, ctx).Add(time.Hour).Truncate(time.Second)
	before := c.Balance(client, ctx, owner.Policy)
	evs, err := store(owner, d1, owner.VsID, &expires)
	c.Check("delegate stores a digest under its service", err == nil && evs.First(ditypes.EventTypeStoreDigest).Uint("vs_id") == owner.VsID, err)
	stored := evs.First(ditypes.EventTypeStoreDigest)
	c.Check("the corporation paid digest_creation_fee to the pool", before.Sub(c.Balance(client, ctx, owner.Policy)).Equal(fees.Digest) &&
		stored[ditypes.AttributeKeyCreationFee] == fees.Digest.String() && (fees.Digest.IsZero() || stored[ditypes.AttributeKeyFundingAccount] == owner.Policy), stored)
	d, err := get(d1)
	c.Check("digest recorded with its service, no schema, its expiry", err == nil && bytes.Equal(d.Digest, d1) && d.VsId == owner.VsID && d.SchemaId == 0 &&
		d.Expires != nil && !d.Expires.Before(expires) && d.Revoked == nil, err, d)
	before = c.Balance(client, ctx, owner.Policy)
	evs, err = store(owner, d1, owner.VsID, nil)
	c.Check("storing it again is a no-op that pays nothing", err == nil && len(evs.Of(ditypes.EventTypeStoreDigest)) == 0 && c.Balance(client, ctx, owner.Policy).Equal(before), err)
	_, err = store(other, lib.Digest(lib.Unique("di-x")), owner.VsID, nil)
	c.Check("storing under another corporation's service refused", lib.ErrHas(err, "not owned by the corporation"), err)
	past := lib.ChainNow(client, ctx).Add(-time.Hour).Truncate(time.Second)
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

	// A digest is swept once it expires, with an expire_digest block event; it can then be anchored anew.
	d2 := lib.Digest(lib.Unique("di-2"))
	soon := lib.BlockTimeIn(client, ctx, 15*time.Second).Truncate(time.Second)
	h0, err := client.LatestBlockHeight(ctx)
	if err != nil {
		return err
	}
	_, err = store(owner, d2, owner.VsID, &soon)
	c.Check("store a digest expiring in 15s", err == nil, err)
	if err := lib.WaitForBlockTime(client, ctx, soon.Add(2*time.Second)); err != nil {
		return err
	}
	_, err = get(d2)
	c.Check("expired digest swept", c.Absent(err), err)
	ev := exDigestExpiry(ctx, client, h0, d2)
	c.Check("the sweep emits expire_digest with the service and the expiry, no schema", ev != nil && ev.Uint("vs_id") == owner.VsID && ev["schema_id"] == "" &&
		ev["expires"] == soon.UTC().Format(time.RFC3339), ev)
	_, err = revoke(owner, d2)
	c.Check("revoking a swept digest refused", lib.ErrHas(err, "digest not found"), err)
	evs, err = store(other, d2, other.VsID, nil)
	d, _ = get(d2)
	c.Check("another corporation anchors the swept digest anew", err == nil && len(evs.Of(ditypes.EventTypeStoreDigest)) == 1 && d != nil && d.VsId == other.VsID &&
		d.Expires == nil, err, d)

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
	until := lib.ChainNow(client, ctx).Add(48 * time.Hour).Truncate(time.Second)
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

	// An issued digest lives until the credential's expiry, then the same issuance anchors it anew.
	short := lib.Digest(lib.Unique("di-short"))
	soon = lib.BlockTimeIn(client, ctx, 15*time.Second).Truncate(time.Second)
	if h0, err = client.LatestBlockHeight(ctx); err != nil {
		return err
	}
	issue := func(until time.Time) (lib.Events, error) {
		return lib.Send(client, ctx, acct, &actypes.MsgRecordCredentialIssuance{Corporation: issuer.Policy, Signer: acctAddr, ExchangeId: lib.ExchangeID(),
			SchemaId: e.SchemaID, IssuerAccreditationId: issuerEntry, CredentialDigest: short, CredentialValidUntil: &until})
	}
	evs, err = issue(soon)
	first, _ := get(short)
	c.Check("an issuance anchors its digest until the credential's expiry, with no store_digest event", err == nil && first != nil && first.Expires != nil &&
		first.Expires.Equal(soon) && len(evs.Of(ditypes.EventTypeStoreDigest)) == 0, err, first)
	if err := lib.WaitForBlockTime(client, ctx, soon.Add(2*time.Second)); err != nil {
		return err
	}
	_, err = get(short)
	c.Check("the credential's digest swept at its expiry", c.Absent(err), err)
	ev = exDigestExpiry(ctx, client, h0, short)
	c.Check("its expire_digest event names the schema", ev != nil && ev.Uint("vs_id") == vsID && ev.Uint("schema_id") == e.SchemaID, ev)
	_, err = issue(lib.ChainNow(client, ctx).Add(-time.Minute).Truncate(time.Second))
	c.Check("a credential_valid_until already past refused", lib.ErrIs(err, actypes.ErrInvalidExchange, "credential_valid_until"), err)
	_, err = issue(lib.ChainNow(client, ctx).Add(time.Hour).Truncate(time.Second))
	again, _ = get(short)
	c.Check("the same issuance anchors it anew, created later", err == nil && first != nil && again != nil && again.Created.After(first.Created) && again.Revoked == nil, err, again)
	return c.Err()
}

// exDigestExpiry returns the expire_digest event of digest d emitted from height from on, nil when none.
func exDigestExpiry(ctx context.Context, client cosmosclient.Client, from int64, d []byte) lib.Event {
	to, err := client.LatestBlockHeight(ctx)
	if err != nil {
		return nil
	}
	want := base64.StdEncoding.EncodeToString(d)
	for h := from; h <= to; h++ {
		evs, err := lib.BlockEvents(client, ctx, h)
		if err != nil {
			continue
		}
		for _, ev := range evs.Of(ditypes.EventTypeExpireDigest) {
			if ev["digest"] == want {
				return ev
			}
		}
	}
	return nil
}
