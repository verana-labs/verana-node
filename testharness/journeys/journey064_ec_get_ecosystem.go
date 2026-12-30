package journeys

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

func init() {
	Register(Journey{ID: 64, Area: "ec", Name: "Get Ecosystem: nested versions, active_gf_only, preferred_language selection, params", Run: RunEcGetEcosystemJourney})
}

// RunEcGetEcosystemJourney covers MOD-ES-QRY-1 (with the document selection of MOD-GF-QRY-1-3) and MOD-ES-QRY-3.
func RunEcGetEcosystemJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	own, err := lib.NewCorporation(client, ctx, "ec64_own", detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM,
		detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT, detypes.MsgType_MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION)
	if err != nil {
		return err
	}
	eco, err := own.CreateEcosystem(client, ctx)
	if err != nil {
		return err
	}
	url := func(v uint32, lang string) string { return fmt.Sprintf("%s?v=%d&l=%s", lib.FixtureDocURL, v, lang) }
	add := func(v uint32, lang string) error {
		_, err := own.Send(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: own.Policy, Signer: own.DelegateAddr, EcosystemId: eco,
			DocLanguage: lang, DocUrl: url(v, lang), DocDigestSri: lib.FixtureDocSRI, Version: v})
		return err
	}
	for _, d := range []struct {
		v    uint32
		lang string
	}{{2, "en"}, {2, "fr"}, {2, "de"}} {
		if err := add(d.v, d.lang); err != nil {
			return err
		}
	}
	gfP, err := gftypes.NewQueryClient(client.Context()).Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	grace := gfP.Params.GfAcceptanceGraceMin
	if _, err := own.Send(client, ctx, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: own.Policy, Signer: own.DelegateAddr,
		EcosystemId: eco, AcceptanceGrace: grace}); err != nil {
		return err
	}
	if err := add(3, "fr"); err != nil {
		return err
	}
	if err := add(3, "es"); err != nil {
		return err
	}

	q := ectypes.NewQueryClient(client.Context())
	get := func(active bool, lang string) (ectypes.EcosystemWithVersions, error) {
		r, err := q.GetEcosystem(ctx, &ectypes.QueryGetEcosystemRequest{Id: eco, ActiveGfOnly: active, PreferredLanguage: lang})
		if err != nil {
			return ectypes.EcosystemWithVersions{}, err
		}
		return r.Ecosystem, nil
	}
	// shape renders versions as "v:lang,lang;" with each document checked against its url.
	shape := func(e ectypes.EcosystemWithVersions) string {
		var b strings.Builder
		for _, v := range e.Versions {
			fmt.Fprintf(&b, "%d:", v.Version)
			for i, d := range v.Documents {
				if i > 0 {
					b.WriteString(",")
				}
				b.WriteString(d.Language)
				if d.GfvId != v.Id || (v.Version > 1 && d.Url != url(v.Version, d.Language)) {
					b.WriteString("!")
				}
			}
			b.WriteString(";")
		}
		return b.String()
	}

	all, err := get(false, "")
	c.Check("all versions in version order with all their documents", err == nil && shape(all) == "1:en;2:de,en,fr;3:es,fr;" ||
		err == nil && shape(all) == "1:en;2:en,fr,de;3:fr,es;", err, shape(all))
	if c.Check("three versions of the ecosystem", len(all.Versions) == 3, all.Versions) {
		v1, v2, v3 := all.Versions[0], all.Versions[1], all.Versions[2]
		c.Check("versions belong to the ecosystem only", v1.EcosystemId == eco && v2.EcosystemId == eco && v3.EcosystemId == eco &&
			v1.CorporationId == 0 && v2.CorporationId == 0 && v3.CorporationId == 0, all.Versions)
		c.Check("versions 1 and 2 active, version 3 a draft", v1.ActiveSince != nil && v2.ActiveSince != nil && v3.ActiveSince == nil &&
			v2.ActiveSince.After(*v1.ActiveSince), v1.ActiveSince, v2.ActiveSince, v3.ActiveSince)
		c.Check("active_version 2 with an acceptance deadline of the activation plus the grace", all.ActiveVersion == 2 && all.AcceptanceDeadline != nil &&
			v2.ActiveSince != nil && all.AcceptanceDeadline.Equal(v2.ActiveSince.Truncate(time.Second).Add(grace)), all.AcceptanceDeadline, v2.ActiveSince)
	}
	active, err := get(true, "")
	c.Check("active_gf_only returns the active version only, with all its documents", err == nil && len(active.Versions) == 1 &&
		active.Versions[0].Version == 2 && len(active.Versions[0].Documents) == 3, err, shape(active))
	for _, tc := range []struct{ lang, want, why string }{
		{"fr", "1:en;2:fr;3:fr;", "the preferred language, else the ecosystem language"},
		{"de", "1:en;2:de;3:fr;", "else the earliest document"},
		{"es", "1:en;2:en;3:es;", "one document per version"},
		{"FR", "1:en;2:fr;3:fr;", "language tags compared case-insensitively"},
	} {
		got, err := get(false, tc.lang)
		c.Check(fmt.Sprintf("preferred_language %s: %s", tc.lang, tc.why), err == nil && shape(got) == tc.want, err, shape(got))
	}
	got, err := get(true, "de")
	c.Check("active_gf_only with preferred_language", err == nil && shape(got) == "2:de;", err, shape(got))

	_, err = q.GetEcosystem(ctx, &ectypes.QueryGetEcosystemRequest{Id: 0})
	c.Check("Get Ecosystem without id refused", status.Code(err) == codes.InvalidArgument, err)
	_, err = q.GetEcosystem(ctx, &ectypes.QueryGetEcosystemRequest{Id: 1 << 50})
	c.Check("Get Ecosystem of an unknown id is NotFound", status.Code(err) == codes.NotFound, err)

	// MOD-ES-QRY-3: the module owns one parameter, ecosystem_creation_fee.
	p, err := q.Params(ctx, &ectypes.QueryParamsRequest{})
	c.Check("ec Params returns the valid parameter set", err == nil && p.Params.Validate() == nil, err, p)
	code, _, body, err := lib.EcRestGet(ctx, "/ec/v1/params")
	c.Check("ec Params over REST list ecosystem_creation_fee", err == nil && code == 200 && strings.Contains(string(body), `"ecosystem_creation_fee"`), err, code, string(body))
	return c.Err()
}
