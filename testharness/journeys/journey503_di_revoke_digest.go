package journeys

import (
	"context"
	"encoding/base64"
	"fmt"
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

func init() {
	Register(Journey{ID: 503, Area: "ex", Name: "Revoke Digest: owner, ancestor and controller paths, authority set, anchoring of issued digests",
		Run: RunExRevokeDigestJourney})
}

// RunExRevokeDigestJourney covers who may revoke a digest ([MOD-DI-MSG-2-2-1]): the owner through its VS account, a
// delegate or its group; an active ancestor of the issuer's current entries through a delegate or the VS account of
// its entry; the ecosystem controller whatever the tree; and nobody else. It also covers the anchoring of a revocable
// credential digest by its issuance ([MOD-AC-MSG-10-2], [MOD-AC-MSG-10-4]) and the event of a revocation.
func RunExRevokeDigestJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	revoke := detypes.MsgType_MSG_TYPE_REVOKE_DIGEST
	e, err := lib.NewEcosystem(client, ctx, "x503_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
		m.CredentialAnchoring = uint32(cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST)
	}, &actypes.MsgCreateRootAccreditation{}, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, revoke,
		detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION, detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION)
	if err != nil {
		return err
	}
	g, err := lib.NewParticipant(client, ctx, "x503_g", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, revoke)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "x503_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, revoke, detypes.MsgType_MSG_TYPE_STORE_DIGEST)
	if err != nil {
		return err
	}
	z, err := lib.NewParticipant(client, ctx, "x503_z", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, revoke)
	if err != nil {
		return err
	}
	budget := lib.Uvna(math.NewInt(1_000_000))
	gVS, gAcct, gAddr, err := g.NewVSAccount(client, ctx, "x503_gvs", budget, revoke)
	if err != nil {
		return err
	}
	aVS, aAcct, aAddr, err := a.NewVSAccount(client, ctx, "x503_avs", budget, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE, revoke)
	if err != nil {
		return err
	}
	zVS, zAcct, zAddr, err := z.NewVSAccount(client, ctx, "x503_zvs", budget, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE)
	if err != nil {
		return err
	}
	igID, err := lib.ExOnboard(client, ctx, g, e.Corporation, tdtypes.AccreditationRole_ISSUER_GRANTOR, e.RootID, gVS, nil, nil)
	if err != nil {
		return err
	}
	iID, err := lib.ExOnboard(client, ctx, a, g, tdtypes.AccreditationRole_ISSUER, igID, aVS, nil, nil)
	if err != nil {
		return err
	}
	zID, err := lib.ExOnboard(client, ctx, z, g, tdtypes.AccreditationRole_ISSUER, igID, zVS, nil, nil)
	if err != nil {
		return err
	}
	diQ := ditypes.NewQueryClient(client.Context())
	get := func(d []byte) *ditypes.Digest {
		r, err := diQ.GetDigest(ctx, &ditypes.QueryGetDigestRequest{Digest: d})
		if err != nil {
			return nil
		}
		return r.Digest
	}
	until := lib.ChainNow(client, ctx).Add(24 * time.Hour).Truncate(time.Second)
	issue := func(seed string) []byte {
		d := lib.Digest(lib.Unique(seed))
		evs, err := lib.Send(client, ctx, aAcct, &actypes.MsgRecordCredentialIssuance{Corporation: a.Policy, Signer: aAddr, ExchangeId: lib.ExchangeID(), SchemaId: e.SchemaID,
			IssuerAccreditationId: iID, CredentialDigest: d, CredentialValidUntil: &until})
		r, ev := get(d), evs.First(actypes.EventTypeCredentialIssuance)
		c.Check("issue "+seed+": anchored at the issuance time, with no store_digest event", err == nil && r != nil && len(evs.Of(ditypes.EventTypeStoreDigest)) == 0 &&
			r.Created.UTC().Format(time.RFC3339) == ev["now"] && ev["credential_valid_until"] == until.Format(time.RFC3339), err, r, ev)
		return d
	}
	msg := func(corp *lib.Corporation, signer string, d []byte, accreditation uint64) *ditypes.MsgRevokeDigest {
		return &ditypes.MsgRevokeDigest{Corporation: corp.Policy, Signer: signer, Digest: d, AccreditationId: accreditation}
	}
	revoked := func(name string, evs lib.Events, err error, d []byte, accreditation uint64) {
		ev := evs.First(ditypes.EventTypeRevokeDigest)
		ctxOK := ev["accreditation_id"] == ""
		if accreditation != 0 {
			ctxOK = ev.Uint("accreditation_id") == accreditation
		}
		r := get(d)
		c.Check(name, err == nil && ev["digest"] == base64.StdEncoding.EncodeToString(d) && ev.Uint("vs_id") == aVS && ev.Uint("schema_id") == e.SchemaID &&
			ctxOK && ev["now"] != "" && r != nil && r.Revoked != nil, err, ev, r)
	}

	// The issuance anchors the digest under the issuer's service and schema, until the credential's expiry.
	d1 := issue("x503-1")
	r := get(d1)
	c.Check("the issued digest is anchored under the issuer's service and schema, expiring with the credential", r != nil && r.VsId == aVS && r.SchemaId == e.SchemaID &&
		r.Expires != nil && r.Expires.Equal(until) && r.Revoked == nil, r)
	digests := make([][]byte, 0, 9)
	for i := 0; i < 9; i++ {
		digests = append(digests, issue(fmt.Sprintf("x503-%d", i+2)))
	}

	// The owner: its VS account, its delegate, its group.
	evs, err := lib.Send(client, ctx, aAcct, msg(a, aAddr, digests[0], 0))
	revoked("the VS account of the anchoring service revokes", evs, err, digests[0], 0)
	evs, err = a.Send(client, ctx, msg(a, a.DelegateAddr, digests[1], 0))
	revoked("the owner's delegate revokes", evs, err, digests[1], 0)
	evs, err = a.Propose(client, ctx, msg(a, a.Policy, digests[2], 0))
	revoked("the owner's group revokes", evs, err, digests[2], 0)
	c.Check("the group-path event carries the message", evs.First(ditypes.EventTypeRevokeDigest)["msg"] != "")

	// An active ancestor of the issuer's entry: its delegate, or the VS account of its entry naming it.
	evs, err = g.Send(client, ctx, msg(g, g.DelegateAddr, digests[3], 0))
	revoked("the grantor's delegate revokes", evs, err, digests[3], 0)
	evs, err = lib.Send(client, ctx, gAcct, msg(g, gAddr, digests[4], igID))
	revoked("the VS account of the grantor entry revokes in its context", evs, err, digests[4], igID)
	_, err = lib.Send(client, ctx, gAcct, msg(g, gAddr, digests[5], iID))
	c.Check("a context entry of another corporation refused", lib.ErrIs(err, ditypes.ErrRevokeNotAuthorized), err)
	_, err = lib.Send(client, ctx, gAcct, msg(g, gAddr, digests[5], zID))
	c.Check("a context entry outside the authority set refused", lib.ErrIs(err, ditypes.ErrNotInAuthoritySet), err)
	_, err = g.Propose(client, ctx, msg(g, g.Policy, digests[5], igID))
	c.Check("a group naming a context entry refused", lib.ErrHas(err, "accreditation_id is only given by a VS account"), err)
	_, err = z.Send(client, ctx, msg(z, z.DelegateAddr, digests[5], 0))
	c.Check("a sibling issuer refused", lib.ErrIs(err, ditypes.ErrRevokeNotAuthorized), err)

	// The ecosystem controller: its delegate and its group.
	evs, err = e.Send(client, ctx, msg(e.Corporation, e.DelegateAddr, digests[5], 0))
	revoked("the controller's delegate revokes", evs, err, digests[5], 0)
	evs, err = e.Propose(client, ctx, msg(e.Corporation, e.Policy, digests[6], 0))
	revoked("the controller's group revokes", evs, err, digests[6], 0)

	// A barred ancestor confers nothing; a barred owner still revokes.
	exclude := func(p tdtypes.Participation, excluded bool) error {
		_, err := e.Send(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: p.VsId, SchemaId: p.SchemaId,
			Role: p.Role, Excluded: excluded})
		return err
	}
	grantor := tdtypes.Participation{VsId: gVS, SchemaId: e.SchemaID, Role: tdtypes.AccreditationRole_ISSUER_GRANTOR}
	issuer := tdtypes.Participation{VsId: aVS, SchemaId: e.SchemaID, Role: tdtypes.AccreditationRole_ISSUER}
	if err := exclude(grantor, true); err != nil {
		return err
	}
	_, err = g.Send(client, ctx, msg(g, g.DelegateAddr, digests[7], 0))
	c.Check("an excluded grantor is no active ancestor", lib.ErrIs(err, ditypes.ErrRevokeNotAuthorized), err)
	if err := exclude(grantor, false); err != nil {
		return err
	}
	if err := exclude(issuer, true); err != nil {
		return err
	}
	evs, err = a.Send(client, ctx, msg(a, a.DelegateAddr, digests[7], 0))
	revoked("a barred owner still revokes", evs, err, digests[7], 0)
	if err := exclude(issuer, false); err != nil {
		return err
	}

	// Anchoring: a digest anchored by one issuer or stored directly is not the anchor of another issuance.
	_, err = lib.Send(client, ctx, zAcct, &actypes.MsgRecordCredentialIssuance{Corporation: z.Policy, Signer: zAddr, ExchangeId: lib.ExchangeID(), SchemaId: e.SchemaID,
		IssuerAccreditationId: zID, CredentialDigest: d1, CredentialValidUntil: &until})
	c.Check("another issuer cannot anchor a digest already anchored", lib.ErrIs(err, actypes.ErrDigestAnchored), err)
	direct := lib.Digest(lib.Unique("x503-direct"))
	if _, err := a.Send(client, ctx, &ditypes.MsgStoreDigest{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: aVS, Digest: direct}); err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, aAcct, &actypes.MsgRecordCredentialIssuance{Corporation: a.Policy, Signer: aAddr, ExchangeId: lib.ExchangeID(), SchemaId: e.SchemaID,
		IssuerAccreditationId: iID, CredentialDigest: direct, CredentialValidUntil: &until})
	c.Check("a digest notarized directly cannot become a credential's anchor", lib.ErrIs(err, actypes.ErrDigestAnchored), err)
	_, err = e.Send(client, ctx, msg(e.Corporation, e.DelegateAddr, direct, 0))
	c.Check("the controller cannot revoke a digest stored directly", lib.ErrIs(err, ditypes.ErrRevokeNotAuthorized), err)
	_, err = g.Send(client, ctx, msg(g, g.DelegateAddr, direct, 0))
	c.Check("nor can an ancestor", lib.ErrIs(err, ditypes.ErrRevokeNotAuthorized), err)
	before := get(digests[0])
	_, err = lib.Send(client, ctx, aAcct, &actypes.MsgRecordCredentialIssuance{Corporation: a.Policy, Signer: aAddr, ExchangeId: lib.ExchangeID(), SchemaId: e.SchemaID,
		IssuerAccreditationId: iID, CredentialDigest: digests[0], CredentialValidUntil: &until})
	after := get(digests[0])
	c.Check("re-sending the issuance of a revoked digest keeps its tombstone", err == nil && before != nil && after != nil && after.Created.Equal(before.Created) &&
		after.Revoked != nil && after.Revoked.Equal(*before.Revoked), err, after)

	// Once the issuer holds no entry, only the owner and the controller remain.
	if _, err := e.Send(client, ctx, &actypes.MsgRevokeAccreditation{Corporation: e.Policy, Signer: e.DelegateAddr, Id: iID}); err != nil {
		return err
	}
	_, err = g.Send(client, ctx, msg(g, g.DelegateAddr, digests[8], 0))
	c.Check("the grantor of a revoked entry no longer revokes", lib.ErrIs(err, ditypes.ErrRevokeNotAuthorized), err)
	evs, err = lib.Send(client, ctx, aAcct, msg(a, aAddr, digests[8], 0))
	revoked("the owner's VS account revokes after its entry ended", evs, err, digests[8], 0)
	evs, err = e.Send(client, ctx, msg(e.Corporation, e.DelegateAddr, d1, 0))
	revoked("the controller revokes whatever the tree", evs, err, d1, 0)
	return c.Err()
}
