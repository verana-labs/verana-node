package journeys

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

func init() {
	Register(Journey{ID: 8, Area: "co", Name: "Get Corporation and co Params: versions, active only, preferred language", Run: RunCoGetCorporationJourney})
}

// coDocs renders the document languages of each version, sorted, e.g. "1:en 2:en,fr 3:de".
func coDocs(versions []gftypes.GovernanceFrameworkVersionWithDocs) string {
	var parts []string
	for _, v := range versions {
		var langs []string
		for _, d := range v.Documents {
			langs = append(langs, d.Language)
		}
		sort.Strings(langs)
		parts = append(parts, strings.Join([]string{string(rune('0' + v.Version)), strings.Join(langs, ",")}, ":"))
	}
	return strings.Join(parts, " ")
}

// RunCoGetCorporationJourney covers Get Corporation [MOD-CO-QRY-1] with the document selection of
// [MOD-GF-QRY-1-3], and List Module Parameters [MOD-CO-QRY-3].
func RunCoGetCorporationJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	a, err := lib.NewCorporation(client, ctx, "co8",
		detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT, detypes.MsgType_MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION)
	if err != nil {
		return err
	}
	gfp, err := gftypes.NewQueryClient(client.Context()).Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	addDoc := func(version uint32, lang string) error {
		_, err := a.Send(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: a.Policy, Signer: a.DelegateAddr,
			DocLanguage: lang, DocUrl: "https://example.com/cgf-" + lang + ".pdf", DocDigestSri: lib.FixtureDocSRI, Version: version})
		return err
	}
	// v1 [en] active, v2 [fr, en] activated, v3 [de] pending.
	for _, d := range []struct {
		v    uint32
		lang string
	}{{2, "fr"}, {2, "en"}} {
		if err := addDoc(d.v, d.lang); err != nil {
			return err
		}
	}
	resp, _, err := lib.CoSend(client, ctx, a.Delegate, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{
		Corporation: a.Policy, Signer: a.DelegateAddr, AcceptanceGrace: gfp.Params.GfAcceptanceGraceMin})
	if err != nil {
		return err
	}
	activated, err := lib.CoBlockTime(client, ctx, resp.Height)
	if err != nil {
		return err
	}
	if err := addDoc(3, "de"); err != nil {
		return err
	}

	get := func(activeOnly bool, lang string) (cotypes.CorporationWithGF, error) {
		r, err := cotypes.NewQueryClient(client.Context()).GetCorporation(ctx, &cotypes.QueryGetCorporationRequest{CorporationId: a.ID, ActiveGfOnly: activeOnly, PreferredLanguage: lang})
		if err != nil {
			return cotypes.CorporationWithGF{}, err
		}
		return r.Corporation, nil
	}
	co, err := get(false, "")
	c.Check("all versions with all their documents", err == nil && coDocs(co.Versions) == "1:en 2:en,fr 3:de", err, coDocs(co.Versions))
	if err == nil && len(co.Versions) == 3 {
		c.Check("versions 1 and 2 active, version 3 pending", co.Versions[0].ActiveSince != nil && co.Versions[1].ActiveSince != nil &&
			co.Versions[1].ActiveSince.Equal(activated.Truncate(time.Second)) && co.Versions[2].ActiveSince == nil, co.Versions)
	}
	c.Check("active version 2 with the grace of its activation", co.ActiveVersion == 2 && co.AcceptanceDeadline != nil &&
		co.AcceptanceDeadline.Equal(activated.Add(gfp.Params.GfAcceptanceGraceMin).Truncate(time.Second)), co.ActiveVersion, co.AcceptanceDeadline)
	co, err = get(true, "")
	c.Check("active only: the active version and its documents", err == nil && coDocs(co.Versions) == "2:en,fr", err, coDocs(co.Versions))
	co, err = get(false, "fr")
	c.Check("preferred fr: fr when present, else the corporation's language, else the earliest", err == nil && coDocs(co.Versions) == "1:en 2:fr 3:de", err, coDocs(co.Versions))
	co, err = get(false, "en")
	c.Check("preferred en: one document per version", err == nil && coDocs(co.Versions) == "1:en 2:en 3:de", err, coDocs(co.Versions))
	co, err = get(true, "es")
	c.Check("active only, preferred es: the corporation's language", err == nil && coDocs(co.Versions) == "2:en", err, coDocs(co.Versions))

	_, err = get(false, "")
	c.Check("corporation found", err == nil, err)
	_, err = cotypes.NewQueryClient(client.Context()).GetCorporation(ctx, &cotypes.QueryGetCorporationRequest{CorporationId: 1 << 40})
	c.Check("unknown corporation not found", status.Code(err) == codes.NotFound || lib.ErrHas(err, "NotFound"), err)
	_, err = cotypes.NewQueryClient(client.Context()).GetCorporation(ctx, &cotypes.QueryGetCorporationRequest{})
	c.Check("corporation id 0 refused", lib.ErrHas(err, "InvalidArgument", "corporation_id"), err)

	p, err := cotypes.NewQueryClient(client.Context()).Params(ctx, &cotypes.QueryParamsRequest{})
	c.Check("co module parameters: the valid set", err == nil && p.Params.Validate() == nil, err, p)
	code, _, body, err := lib.EcRestGet(ctx, "/co/v1/params")
	c.Check("co Params over REST list corporation_creation_fee", err == nil && code == 200 && strings.Contains(string(body), `"corporation_creation_fee"`), err, code, string(body))
	return c.Err()
}
