package journeys

import (
	"context"
	"strings"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
)

func init() {
	Register(Journey{ID: 210, Area: "cs", Name: "Credential Schema Update Module Parameters: council only, positive values, enforced on later messages", Run: RunCsUpdateParamsJourney,
		Needs: []string{"council"}})
}

// RunCsUpdateParamsJourney covers MOD-CS-MSG-4 and MOD-CS-QRY-4: only the council changes the Credential Schema group,
// every value MUST be > 0, and the new maxima apply to the schemas created or updated after the change. The
// parameters are restored at the end.
func RunCsUpdateParamsJourney(ctx context.Context, client cosmosclient.Client) (err error) {
	var c lib.Checks
	q := cstypes.NewQueryClient(client.Context())
	p, err := q.Params(ctx, &cstypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	orig := p.Params
	own, eco, err := lib.EcController(client, ctx, "cs210_own")
	if err != nil {
		return err
	}
	council := lib.CouncilAuthority()

	acct, addr, err := lib.Account(client, ctx, "cs210_signer")
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, acct, &cstypes.MsgUpdateParams{Signer: addr, Params: orig, Keys: lib.CsParamKeys})
	c.Check("Update Module Parameters signed by another account than the council refused", lib.ErrIs(err, cstypes.ErrInvalidSigner), err)

	zero := orig
	zero.CredentialSchemaSchemaMaxSize = 0
	result, logs, _, err := lib.EcCouncilProposal(client, ctx, "cs schema max size 0", &cstypes.MsgUpdateParams{Signer: council, Params: zero, Keys: []string{"credential_schema_schema_max_size"}})
	c.Check("credential_schema_schema_max_size 0 aborts", err == nil && result == group.PROPOSAL_EXECUTOR_RESULT_FAILURE &&
		strings.Contains(logs, "credential_schema_schema_max_size must be positive"), err, result, logs)
	zero = orig
	zero.CredentialSchemaHolderAccreditationValidityPeriodMaxDays = 0
	result, logs, _, err = lib.EcCouncilProposal(client, ctx, "cs holder max days 0", &cstypes.MsgUpdateParams{Signer: council, Params: zero,
		Keys: []string{"credential_schema_holder_accreditation_validity_period_max_days"}})
	c.Check("a *_max_days value of 0 aborts", err == nil && result == group.PROPOSAL_EXECUTOR_RESULT_FAILURE &&
		strings.Contains(logs, "credential_schema_holder_accreditation_validity_period_max_days must be positive"), err, result, logs)

	// A schema created under the current maxima, with an issuer grantor period the new maximum excludes.
	before := lib.EcSchemaMsg(own, eco)
	before.IssuerGrantorAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 365}
	old, _, err := lib.EcSendSchema(client, ctx, own, before)
	if err != nil {
		return err
	}

	small := lib.EcSchemaMsg(own, eco)
	next := orig
	next.CredentialSchemaSchemaMaxSize = uint64(len(small.JsonSchema) + 20)
	next.CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays = 30
	next.CredentialSchemaPresentationValidityPeriodMaxDays = 1
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		if r, _, _, rerr := lib.EcCouncilProposal(client, ctx, "restore cs params", &cstypes.MsgUpdateParams{Signer: council, Params: orig, Keys: lib.CsParamKeys}); rerr != nil || r != group.PROPOSAL_EXECUTOR_RESULT_SUCCESS {
			if err == nil {
				err = rerr
			}
			c.Check("restore the cs parameters", false, rerr, r)
		}
		p, qerr := q.Params(ctx, &cstypes.QueryParamsRequest{})
		c.Check("cs parameters restored", qerr == nil && p.Params.Equal(orig), qerr, p)
		if err == nil {
			err = c.Err()
		}
	}()
	result, logs, evs, err := lib.EcCouncilProposal(client, ctx, "lower cs maxima", &cstypes.MsgUpdateParams{Signer: council, Params: next, Keys: lib.CsParamKeys})
	ev := evs.First(cstypes.EventTypeUpdateModuleParameters)
	c.Check("the council updates the parameters", err == nil && result == group.PROPOSAL_EXECUTOR_RESULT_SUCCESS && ev["module"] == cstypes.ModuleName && ev["msg"] != "",
		err, result, logs, ev)
	p, err = q.Params(ctx, &cstypes.QueryParamsRequest{})
	c.Check("Params returns the new values", err == nil && p.Params.Equal(next), err, p)

	// The new maxima apply to the messages that follow.
	big := lib.EcSchemaMsg(own, eco)
	d := lib.EcSchemaDoc("Cs210Big")
	d["description"] = strings.Repeat("y", 300)
	big.JsonSchema = lib.EcJSON(d)
	_, _, err = lib.EcSendSchema(client, ctx, own, big)
	c.Check("a schema over the new size maximum refused", lib.ErrIs(err, cstypes.ErrInvalidJSONSchema, "exceeds"), err)
	_, _, err = lib.EcSendSchema(client, ctx, own, small)
	c.Check("a schema within it accepted", err == nil, err)
	m := lib.EcSchemaMsg(own, eco)
	m.JsonSchema = small.JsonSchema
	m.IssuerGrantorAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 31}
	_, _, err = lib.EcSendSchema(client, ctx, own, m)
	c.Check("an issuer grantor period over the new maximum refused", lib.ErrIs(err, cstypes.ErrInvalidValidityPeriod, "issuer_grantor"), err)
	pvp := 24*time.Hour + time.Second
	m.IssuerGrantorAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 30}
	m.PresentationValidityPeriod = &pvp
	_, _, err = lib.EcSendSchema(client, ctx, own, m)
	c.Check("a presentation period over the new one-day maximum refused", lib.ErrIs(err, cstypes.ErrInvalidValidityPeriod, "presentation_validity_period"), err)
	pvp = 24 * time.Hour
	_, _, err = lib.EcSendSchema(client, ctx, own, m)
	c.Check("the new maxima themselves accepted", err == nil, err)

	s := c.EcGetSchema(client, ctx, old)
	c.Check("a schema created before keeps its period", s.IssuerGrantorAccreditationValidityPeriod == 365, s.IssuerGrantorAccreditationValidityPeriod)
	none := &cstypes.OptionalUInt32{Value: 0}
	upd := &cstypes.MsgUpdateCredentialSchema{Corporation: own.Policy, Signer: own.DelegateAddr, Id: old, IssuerGrantorAccreditationValidityPeriod: &cstypes.OptionalUInt32{Value: 365},
		VerifierGrantorAccreditationValidityPeriod: none, IssuerAccreditationValidityPeriod: none, VerifierAccreditationValidityPeriod: none, HolderAccreditationValidityPeriod: none}
	_, err = own.Send(client, ctx, upd)
	c.Check("but an update keeping it is refused", lib.ErrIs(err, cstypes.ErrInvalidValidityPeriod, "issuer_grantor"), err)
	return nil
}
