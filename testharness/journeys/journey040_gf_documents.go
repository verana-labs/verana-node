package journeys

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

func init() {
	Register(Journey{ID: 40, Area: "gf", Name: "Governance framework documents: drafts of a corporation and an ecosystem", Run: RunGfDocumentsJourney})
}

// gfMsgTypes are the delegable messages of a framework's author.
var gfMsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT, detypes.MsgType_MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION}

// gfSRI returns a digest_sri unique to seed.
func gfSRI(seed string) string {
	return "sha384-" + base64.StdEncoding.EncodeToString(lib.Digest(seed))
}

// gfTopVersion returns the highest version of versions.
func gfTopVersion(versions []gftypes.GovernanceFrameworkVersionWithDocs) uint32 {
	var top uint32
	for _, v := range versions {
		if v.Version > top {
			top = v.Version
		}
	}
	return top
}

// gfDoc returns the document of v in lang, or nil.
func gfDoc(v *gftypes.GovernanceFrameworkVersionWithDocs, lang string) *gftypes.GovernanceFrameworkDocument {
	if v == nil {
		return nil
	}
	for i := range v.Documents {
		if v.Documents[i].Language == lang {
			return &v.Documents[i]
		}
	}
	return nil
}

// gfGetVersion returns the version id with its documents, one when lang is set.
func gfGetVersion(client cosmosclient.Client, ctx context.Context, id uint64, lang string) (*gftypes.GovernanceFrameworkVersionWithDocs, error) {
	r, err := gftypes.NewQueryClient(client.Context()).GetGovernanceFrameworkVersion(ctx, &gftypes.QueryGetGovernanceFrameworkVersionRequest{Id: id, PreferredLanguage: lang})
	if err != nil {
		return nil, err
	}
	return &r.Version, nil
}

// gfGenesisTime returns the genesis time from the genesis document, else from the first block.
func gfGenesisTime(client cosmosclient.Client, ctx context.Context) (time.Time, bool) {
	if g, err := client.RPC.Genesis(ctx); err == nil {
		return g.Genesis.GenesisTime, true
	}
	one := int64(1)
	if b, err := client.RPC.Block(ctx, &one); err == nil {
		return b.Block.Time, true
	}
	return time.Time{}, false
}

// gfAddDoc has by's delegate add a document of version v, to ecosystem eco's framework or, when eco is 0, to its own.
func gfAddDoc(client cosmosclient.Client, ctx context.Context, by *lib.Corporation, eco uint64, lang, url, sri string, v uint32) (lib.Events, time.Time, error) {
	return lib.GfSend(client, ctx, by.Delegate, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: by.Policy, Signer: by.DelegateAddr,
		EcosystemId: eco, DocLanguage: lang, DocUrl: url, DocDigestSri: sri, Version: v})
}

// RunGfDocumentsJourney covers Add Governance Framework Document for a corporation's and an ecosystem's framework:
// its refusals, draft creation, replacement of a document by language, the group-proposal path,
// Get Governance Framework Version with its preferred-language selection, and the genesis network version.
func RunGfDocumentsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "gf40_e", nil, nil, gfMsgTypes...)
	if err != nil {
		return err
	}
	o, err := lib.NewCorporation(client, ctx, "gf40_o", gfMsgTypes...)
	if err != nil {
		return err
	}
	stranger, strangerAddr, err := lib.Account(client, ctx, lib.Unique("gf40_stranger"))
	if err != nil {
		return err
	}
	co, err := lib.QueryCorporation(client, ctx, e.Corporation.ID)
	if err != nil {
		return err
	}
	active, top := co.Corporation.ActiveVersion, gfTopVersion(co.Corporation.Versions)
	next := top + 1
	url := func(tag string) string { return fmt.Sprintf("%s?gfd=%s", lib.FixtureDocURL, tag) }
	add := func(eco uint64, lang, u, sri string, v uint32) (lib.Events, time.Time, error) {
		return gfAddDoc(client, ctx, e.Corporation, eco, lang, u, sri, v)
	}

	// [MOD-GF-MSG-1-2-1] basic checks
	_, _, err = add(0, "", lib.FixtureDocURL, lib.FixtureDocSRI, next)
	c.Check("a missing doc_language refused", lib.ErrIs(err, gftypes.ErrInvalidLanguage, "doc_language is required"), err)
	_, _, err = add(0, "not a language!", lib.FixtureDocURL, lib.FixtureDocSRI, next)
	c.Check("a doc_language that is not a BCP 47 tag refused", lib.ErrIs(err, gftypes.ErrInvalidLanguage), err)
	_, _, err = add(0, "en", "", lib.FixtureDocSRI, next)
	c.Check("a missing doc_url refused", lib.ErrIs(err, gftypes.ErrInvalidURL, "doc_url is required"), err)
	_, _, err = add(0, "en", "not a url", lib.FixtureDocSRI, next)
	c.Check("a doc_url that is not a URL refused", lib.ErrIs(err, gftypes.ErrInvalidURL), err)
	_, _, err = add(0, "en", lib.FixtureDocURL, "", next)
	c.Check("a missing doc_digest_sri refused", lib.ErrIs(err, gftypes.ErrInvalidDigestSRI, "doc_digest_sri is required"), err)
	_, _, err = add(0, "en", lib.FixtureDocURL, "md5-AAAA", next)
	c.Check("a doc_digest_sri of an unknown algorithm refused", lib.ErrIs(err, gftypes.ErrInvalidDigestSRI), err)
	_, _, err = add(0, "en", lib.FixtureDocURL, lib.FixtureDocSRI, 0)
	c.Check("version 0 refused", lib.ErrIs(err, gftypes.ErrInvalidVersion, "version must be >= 1"), err)

	// AUTHZ-CHECK-5 and AUTHZ-CHECK-1
	_, err = lib.Send(client, ctx, stranger, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: e.Policy, Signer: strangerAddr,
		DocLanguage: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, Version: next})
	c.Check("a signer the corporation never authorized refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	_, err = e.Send(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: strangerAddr, Signer: e.DelegateAddr,
		DocLanguage: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, Version: next})
	c.Check("a corporation account that is not a registered corporation refused", lib.ErrIs(err, cotypes.ErrCorporationNotRegistered), err)
	d2, d2Addr, err := lib.Account(client, ctx, lib.Unique("gf40_d2"))
	if err != nil {
		return err
	}
	if _, err := e.Propose(client, ctx, &detypes.MsgGrantDelegateAuthorization{Corporation: e.Policy, Signer: e.Policy, Grantee: d2Addr,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM}}); err != nil {
		return err
	}
	if err := lib.AcceptCorporationGovernanceFramework(client, ctx, e.Corporation.ID, d2Addr); err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, d2, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: e.Policy, Signer: d2Addr,
		DocLanguage: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, Version: next})
	c.Check("a delegate not authorized for the message refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound, "MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT"), err)

	// Version: an existing draft or the next one, above the active version.
	_, _, err = add(0, "en", lib.FixtureDocURL, lib.FixtureDocSRI, next+1)
	c.Check("skipping a version refused", lib.ErrIs(err, gftypes.ErrInvalidVersion, fmt.Sprintf("version must be %d", next)), err)
	_, _, err = add(0, "en", lib.FixtureDocURL, lib.FixtureDocSRI, active)
	c.Check("the active version cannot be modified", lib.ErrIs(err, gftypes.ErrInvalidVersion, fmt.Sprintf("must be greater than active_version %d", active)), err)

	// A new draft version of the corporation's own framework.
	evs, at, err := add(0, "en", url("en1"), lib.FixtureDocSRI, next)
	ev := evs.First(gftypes.EventTypeAddGovernanceFrameworkDocument)
	gfvID, gfdEn := ev.Uint(gftypes.AttributeKeyGFVersionID), ev.Uint(gftypes.AttributeKeyGFDocID)
	c.Check("delegate adds a document of the next version", err == nil && gfvID > 0 && gfdEn > 0, err, ev)
	c.Check("event carries the corporation, no message on the delegate path", ev.Uint("corporation_id") == e.Corporation.ID && ev["msg"] == "" && ev["module"] == gftypes.ModuleName, ev)
	v, err := gfGetVersion(client, ctx, gfvID, "")
	c.Check("draft version owned by the corporation, created now, not active", err == nil && v.CorporationId == e.Corporation.ID && v.EcosystemId == 0 &&
		v.Version == next && v.ActiveSince == nil && v.Created.Equal(at.Truncate(time.Second)), err, v)
	d := gfDoc(v, "en")
	c.Check("document recorded with its language, URL and digest, created now", d != nil && d.Id == gfdEn && d.GfvId == gfvID && d.Url == url("en1") &&
		d.DigestSri == lib.FixtureDocSRI && d.Created.Equal(at.Truncate(time.Second)) && len(v.Documents) == 1, v)
	co, err = lib.QueryCorporation(client, ctx, e.Corporation.ID)
	c.Check("corporation lists the draft, active version unchanged", err == nil && co.Corporation.ActiveVersion == active && gfTopVersion(co.Corporation.Versions) == next, err)

	// A document in the same language replaces the former one.
	sri2 := gfSRI(lib.Unique("gf40"))
	evs, _, err = add(0, "en", url("en2"), sri2, next)
	ev = evs.First(gftypes.EventTypeAddGovernanceFrameworkDocument)
	v, _ = gfGetVersion(client, ctx, gfvID, "")
	d2Doc := gfDoc(v, "en")
	c.Check("a document in the same language replaces the former one", err == nil && ev.Uint(gftypes.AttributeKeyGFDocID) == gfdEn &&
		ev.Uint(gftypes.AttributeKeyGFVersionID) == gfvID && len(v.Documents) == 1 && d2Doc != nil && d2Doc.Url == url("en2") &&
		d2Doc.DigestSri == sri2 && d2Doc.Created.Equal(d.Created), err, ev, v)
	evs, _, err = add(0, "fr", url("fr"), lib.FixtureDocSRI, next)
	gfdFr := evs.First(gftypes.EventTypeAddGovernanceFrameworkDocument).Uint(gftypes.AttributeKeyGFDocID)
	v, _ = gfGetVersion(client, ctx, gfvID, "")
	c.Check("a translation adds a document", err == nil && gfdFr > 0 && gfdFr != gfdEn && len(v.Documents) == 2 && gfDoc(v, "fr") != nil, err, v)

	// The corporation adds a document alone, through a group proposal.
	evs, err = e.Propose(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: e.Policy, Signer: e.Policy,
		DocLanguage: "de", DocUrl: url("de"), DocDigestSri: lib.FixtureDocSRI, Version: next})
	ev = evs.First(gftypes.EventTypeAddGovernanceFrameworkDocument)
	c.Check("corporation adds a document through a group proposal", err == nil && ev.Uint(gftypes.AttributeKeyGFVersionID) == gfvID, err, ev)
	c.Check("event of the group-proposal path carries the message", ev.Uint("corporation_id") == e.Corporation.ID && strings.Contains(ev["msg"], url("de")), ev)

	// [MOD-GF-QRY-1] one document per version with a preferred language: that language, else the subject's.
	all, _ := gfGetVersion(client, ctx, gfvID, "")
	pref, _ := gfGetVersion(client, ctx, gfvID, "fr")
	fallback, _ := gfGetVersion(client, ctx, gfvID, "it")
	c.Check("without a preferred language every document", all != nil && len(all.Documents) == 3, all)
	c.Check("the document in the preferred language", pref != nil && len(pref.Documents) == 1 && pref.Documents[0].Language == "fr", pref)
	upper, _ := gfGetVersion(client, ctx, gfvID, "FR")
	c.Check("a language tag matched whatever its case", upper != nil && len(upper.Documents) == 1 && upper.Documents[0].Language == "fr", upper)
	c.Check("else the document in the corporation's language", fallback != nil && len(fallback.Documents) == 1 && fallback.Documents[0].Language == "en", fallback)
	// a version with no document in the corporation's language falls back to its earliest document
	evs, _, err = add(0, "fr", url("next-fr"), lib.FixtureDocSRI, next+1)
	draft2 := evs.First(gftypes.EventTypeAddGovernanceFrameworkDocument).Uint(gftypes.AttributeKeyGFVersionID)
	_, _, err2 := add(0, "de", url("next-de"), lib.FixtureDocSRI, next+1)
	c.Check("a further draft while the next one is a draft", err == nil && err2 == nil && draft2 > 0 && draft2 != gfvID, err, err2)
	earliest, _ := gfGetVersion(client, ctx, draft2, "it")
	c.Check("else the earliest document", earliest != nil && len(earliest.Documents) == 1 && earliest.Documents[0].Language == "fr", earliest)
	_, err = gfGetVersion(client, ctx, 1<<40, "")
	c.Check("an unknown version not found", c.Absent(err), err)

	// A language tag is case-insensitive (BCP 47): the same language in another case is the same document.
	evs, _, err = add(0, "FR", url("fr-upper"), lib.FixtureDocSRI, next)
	v, _ = gfGetVersion(client, ctx, gfvID, "")
	c.Check("a document in an upper-case tag accepted", err == nil, err)
	c.Check("the same language in another case replaces the document", evs.First(gftypes.EventTypeAddGovernanceFrameworkDocument).Uint(gftypes.AttributeKeyGFDocID) == gfdFr &&
		v != nil && len(v.Documents) == 3, evs, v)

	// [NGG] the first network version is version 1 of no subject, in force from genesis, with a document.
	if p, err := lib.GfParams(client, ctx); err == nil && len(p.NetworkGovernanceFrameworkVersions) > 0 {
		g, err := gfGetVersion(client, ctx, p.NetworkGovernanceFrameworkVersions[0], "")
		genesis, known := gfGenesisTime(client, ctx)
		c.Check("the genesis network version: version 1 of no subject, active since the genesis time, with a document", err == nil && g.Version == 1 &&
			g.EcosystemId == 0 && g.CorporationId == 0 && g.ActiveSince != nil && (!known || g.ActiveSince.Equal(genesis.Truncate(time.Second))) && len(g.Documents) > 0, err, g, genesis)
	}

	// An ecosystem's framework: its controller only.
	eco, err := lib.QueryEcosystem(client, ctx, e.ID)
	if err != nil {
		return err
	}
	ecoActive, ecoNext := eco.Ecosystem.ActiveVersion, gfTopVersion(eco.Ecosystem.Versions)+1
	_, _, err = add(1<<40, "en", lib.FixtureDocURL, lib.FixtureDocSRI, 2)
	c.Check("an unknown ecosystem refused", lib.ErrIs(err, gftypes.ErrSubjectNotFound, fmt.Sprintf("ecosystem %d", uint64(1)<<40)), err)
	_, _, err = gfAddDoc(client, ctx, o, e.ID, "en", lib.FixtureDocURL, lib.FixtureDocSRI, ecoNext)
	c.Check("a corporation that does not control the ecosystem refused", lib.ErrIs(err, gftypes.ErrSubjectNotControlled), err)
	_, _, err = add(e.ID, "en", lib.FixtureDocURL, lib.FixtureDocSRI, ecoActive)
	c.Check("the ecosystem's active version cannot be modified", lib.ErrIs(err, gftypes.ErrInvalidVersion, fmt.Sprintf("must be greater than active_version %d", ecoActive)), err)
	_, _, err = add(e.ID, "en", lib.FixtureDocURL, lib.FixtureDocSRI, ecoNext+1)
	c.Check("skipping an ecosystem version refused", lib.ErrIs(err, gftypes.ErrInvalidVersion, fmt.Sprintf("version must be %d", ecoNext)), err)
	evs, at, err = add(e.ID, "en", url("eco-en"), lib.FixtureDocSRI, ecoNext)
	ev = evs.First(gftypes.EventTypeAddGovernanceFrameworkDocument)
	ecoGfv := ev.Uint(gftypes.AttributeKeyGFVersionID)
	v, _ = gfGetVersion(client, ctx, ecoGfv, "")
	c.Check("controller adds a draft of the ecosystem's framework", err == nil && ev.Uint("corporation_id") == e.Corporation.ID && v != nil &&
		v.EcosystemId == e.ID && v.CorporationId == 0 && v.Version == ecoNext && v.ActiveSince == nil && v.Created.Equal(at.Truncate(time.Second)) && gfDoc(v, "en") != nil, err, ev, v)
	_, _, err = add(e.ID, "fr", url("eco-fr"), lib.FixtureDocSRI, ecoNext)
	ecoPref, _ := gfGetVersion(client, ctx, ecoGfv, "it")
	c.Check("else the document in the ecosystem's language", err == nil && ecoPref != nil && len(ecoPref.Documents) == 1 && ecoPref.Documents[0].Language == "en", err, ecoPref)
	eco, err = lib.QueryEcosystem(client, ctx, e.ID)
	c.Check("ecosystem lists the draft, active version unchanged", err == nil && eco.Ecosystem.ActiveVersion == ecoActive && gfTopVersion(eco.Ecosystem.Versions) == ecoNext, err)

	// The network framework is the council's: a delegate is refused.
	_, err = e.Send(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Signer: e.DelegateAddr, Network: true,
		DocLanguage: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, Version: 1})
	c.Check("a network document signed by a delegate refused", lib.ErrIs(err, gftypes.ErrInvalidSigner, "expected "+lib.CouncilAuthority()), err)
	_, err = e.Send(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: e.Policy, Signer: e.DelegateAddr, Network: true,
		DocLanguage: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, Version: 1})
	c.Check("a network document naming a corporation refused", lib.ErrIs(err, gftypes.ErrInvalidSubject, "corporation and ecosystem_id must be absent"), err)
	_, err = e.Send(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Signer: e.DelegateAddr, Network: true, EcosystemId: e.ID,
		DocLanguage: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, Version: 1})
	c.Check("a network document naming an ecosystem refused", lib.ErrIs(err, gftypes.ErrInvalidSubject, "corporation and ecosystem_id must be absent"), err)

	return c.Err()
}
