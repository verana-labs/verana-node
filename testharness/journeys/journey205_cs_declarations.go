package journeys

import (
	"context"
	"fmt"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
)

func init() {
	Register(Journey{ID: 205, Area: "cs", Name: "Create Credential Schema: subject kind, presentation mode, format and anchoring rules", Run: RunCsDeclarationsJourney})
}

// RunCsDeclarationsJourney covers the declaration checks of MOD-CS-MSG-1-2-1 and their stored values: subject_kind,
// presentation_mode (SERVICE only), credential_format (W3C_JSONLD when PUBLIC, MDOC for PERSON only) and
// credential_anchoring (NO_DIGEST or absent for ANONCREDS, DIGEST or REVOCABLE_DIGEST for W3C_JSONLD, present
// otherwise), and holder_onboarding_mode NO_ONBOARDING_PROCESS for PERSON.
func RunCsDeclarationsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	own, eco, err := lib.EcController(client, ctx, "cs205_own")
	if err != nil {
		return err
	}
	const (
		service, person                = cstypes.SubjectKind_SUBJECT_KIND_SERVICE, cstypes.SubjectKind_SUBJECT_KIND_PERSON
		none, public, request, approve = cstypes.PresentationMode_PRESENTATION_MODE_UNSPECIFIED, cstypes.PresentationMode_PRESENTATION_MODE_PUBLIC,
			cstypes.PresentationMode_PRESENTATION_MODE_ON_REQUEST, cstypes.PresentationMode_PRESENTATION_MODE_ON_APPROVAL
		w3c, anon, sdjwt, mdoc = cstypes.CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD, cstypes.CredentialFormat_CREDENTIAL_FORMAT_ANONCREDS,
			cstypes.CredentialFormat_CREDENTIAL_FORMAT_SD_JWT, cstypes.CredentialFormat_CREDENTIAL_FORMAT_MDOC
		absent, nodigest, digest, revocable = cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_UNSPECIFIED, cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_NO_DIGEST,
			cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_DIGEST, cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST
		issuerHolder, noHolder = cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS, cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS
	)
	type decl struct {
		subject cstypes.SubjectKind
		mode    cstypes.PresentationMode
		format  cstypes.CredentialFormat
		anchor  cstypes.CredentialAnchoring
		holder  cstypes.HolderOnboardingMode
	}
	send := func(d decl) (uint64, lib.Events, error) {
		m := lib.EcSchemaMsg(own, eco)
		m.SubjectKind, m.PresentationMode, m.CredentialFormat = uint32(d.subject), uint32(d.mode), uint32(d.format)
		m.CredentialAnchoring, m.HolderOnboardingMode = uint32(d.anchor), uint32(d.holder)
		return lib.EcSendSchema(client, ctx, own, m)
	}
	name := func(d decl) string {
		return fmt.Sprintf("%v/%v/%v/%v/%v", d.subject, d.mode, d.format, d.anchor, d.holder)
	}

	for _, tc := range []struct {
		d      decl
		stored cstypes.CredentialAnchoring
	}{
		{decl{service, public, w3c, digest, issuerHolder}, digest},
		{decl{service, request, w3c, revocable, noHolder}, revocable},
		{decl{service, approve, anon, absent, issuerHolder}, nodigest},
		{decl{service, request, anon, nodigest, issuerHolder}, nodigest},
		{decl{service, request, sdjwt, nodigest, noHolder}, nodigest},
		{decl{service, approve, sdjwt, revocable, issuerHolder}, revocable},
		{decl{person, none, sdjwt, digest, noHolder}, digest},
		{decl{person, none, mdoc, revocable, noHolder}, revocable},
		{decl{person, none, mdoc, nodigest, noHolder}, nodigest},
		{decl{person, none, w3c, digest, noHolder}, digest},
		{decl{person, none, anon, absent, noHolder}, nodigest},
	} {
		id, evs, err := send(tc.d)
		s := c.EcGetSchema(client, ctx, id)
		ok := err == nil && s.SubjectKind == tc.d.subject && s.PresentationMode == tc.d.mode && s.CredentialFormat == tc.d.format &&
			s.CredentialAnchoring == tc.stored && s.HolderOnboardingMode == tc.d.holder
		c.Check("accepted and stored: "+name(tc.d), ok, err, s.SubjectKind, s.PresentationMode, s.CredentialFormat, s.CredentialAnchoring)
		if err == nil && tc.d.anchor == absent {
			c.Check("event names the defaulted anchoring NO_DIGEST", evs.First(cstypes.EventTypeCreateCredentialSchema)["credential_anchoring"] == nodigest.String(),
				evs.First(cstypes.EventTypeCreateCredentialSchema))
		}
	}

	for _, tc := range []struct {
		d   decl
		why string
	}{
		{decl{0, request, w3c, digest, noHolder}, "subject_kind absent"},
		{decl{3, none, w3c, digest, noHolder}, "subject_kind out of range"},
		{decl{service, none, w3c, digest, noHolder}, "presentation_mode absent for SERVICE"},
		{decl{service, 4, w3c, digest, noHolder}, "presentation_mode out of range"},
		{decl{person, request, sdjwt, digest, noHolder}, "presentation_mode present for PERSON"},
		{decl{person, none, sdjwt, digest, issuerHolder}, "PERSON with holder_onboarding_mode ISSUER_ONBOARDING_PROCESS"},
		{decl{service, public, sdjwt, digest, noHolder}, "PUBLIC not in W3C_JSONLD"},
		{decl{service, public, anon, nodigest, noHolder}, "PUBLIC in ANONCREDS"},
		{decl{service, request, mdoc, digest, noHolder}, "MDOC for SERVICE"},
		{decl{service, request, 0, digest, noHolder}, "credential_format absent"},
		{decl{service, request, 5, digest, noHolder}, "credential_format out of range"},
		{decl{service, request, w3c, nodigest, noHolder}, "W3C_JSONLD with NO_DIGEST"},
		{decl{service, request, w3c, absent, noHolder}, "W3C_JSONLD without anchoring"},
		{decl{service, request, anon, digest, noHolder}, "ANONCREDS with DIGEST"},
		{decl{service, request, anon, revocable, noHolder}, "ANONCREDS with REVOCABLE_DIGEST"},
		{decl{service, request, sdjwt, absent, noHolder}, "SD_JWT without anchoring"},
		{decl{person, none, mdoc, absent, noHolder}, "MDOC without anchoring"},
		{decl{service, request, sdjwt, 4, noHolder}, "credential_anchoring out of range"},
	} {
		_, _, err := send(tc.d)
		c.Check("refused: "+tc.why, lib.ErrHas(err, "invalid request"), err)
	}
	return c.Err()
}
