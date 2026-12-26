package ac

import (
	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"

	"github.com/verana-labs/verana-node/x/ac/types"
)

func (am AppModule) AutoCLIOptions() *autocliv1.ModuleOptions {
	return &autocliv1.ModuleOptions{
		Query: &autocliv1.ServiceCommandDescriptor{
			Service: types.Query_serviceDesc.ServiceName,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod: "Params",
					Use:       "params",
					Short:     "Shows the parameters of the module",
				},
				{
					RpcMethod:      "GetAccreditation",
					Use:            "get [id]",
					Short:          "Get an accreditation entry",
					Long:           "[MOD-AC-QRY-2]",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "id"}},
				},
				{
					RpcMethod:      "FindBeneficiaries",
					Use:            "beneficiaries [schema-id]",
					Short:          "Find the fee beneficiaries of a credential exchange",
					Long:           "[MOD-AC-QRY-4] The entries paid by an issuance (--issuer-accreditation-id or --issuer-vs-id) or, with --verification, by a presentation (plus --verifier-accreditation-id or --verifier-vs-id, none for a verifiable user agent), ordered by id.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "schema_id"}},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"verification":              {Usage: "a presentation; an issuance without it"},
						"issuer_accreditation_id":   {Usage: "the issuer's ISSUER entry for the schema, in any state"},
						"issuer_vs_id":              {Usage: "the issuer's service entry, when it holds no active ISSUER entry for the schema"},
						"verifier_accreditation_id": {Usage: "the verifier's active VERIFIER entry for the schema"},
						"verifier_vs_id":            {Usage: "the verifier's service entry, when it holds no active VERIFIER entry for the schema"},
					},
				},
				{
					RpcMethod:      "ListAccreditations",
					Use:            "list [vs-id]",
					Short:          "List the accreditation entries of a verifiable service entry",
					Long:           "[MOD-AC-QRY-1] Entries of the service entry, optionally of one schema and role, ordered by id. --only-valid keeps the active ones.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "vs_id"}},
				},
			},
		},
		Tx: &autocliv1.ServiceCommandDescriptor{
			Service:              types.Msg_serviceDesc.ServiceName,
			EnhanceCustomCommand: true,
			RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{
					RpcMethod: "UpdateParams",
					Skip:      true, // skipped because authority gated
				},
				{
					RpcMethod: "StartOnboarding",
					Use:       "start-onboarding [corporation] [role] [validator-accreditation-id] [vs-id]",
					Short:     "Start an onboarding process under a validator entry",
					Long:      "[MOD-AC-MSG-1] Escrows the validation fees and the deposit-bound amount from the corporation's funding account. The signer (--from) is a delegate of the corporation, or its policy_address on the group-proposal path. role is issuer-grantor, verifier-grantor, issuer, verifier or holder.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"},
						{ProtoField: "role"},
						{ProtoField: "validator_accreditation_id"},
						{ProtoField: "vs_id"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"validation_fees":   {Usage: "requested validation fees of the entry, in the schema's pricing asset; the validator sets the agreed ones"},
						"issuance_fees":     {Usage: "requested issuance fees of the entry, in the schema's pricing asset; the validator sets the agreed ones"},
						"verification_fees": {Usage: "requested verification fees of the entry, in the schema's pricing asset; the validator sets the agreed ones"},
						"vua_reward_rate":   {Usage: "reward rate of an issuer entry, a decimal such as 0.05 (unset: the global rate)"},
					},
				},
				{
					RpcMethod:      "RenewOnboarding",
					Use:            "renew-onboarding [corporation] [id]",
					Short:          "Renew the onboarding process of a validated entry",
					Long:           "[MOD-AC-MSG-2] Same validator; escrows the validation fees and the deposit-bound amount again.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "corporation"}, {ProtoField: "id"}},
				},
				{
					RpcMethod: "ValidateOnboarding",
					Use:       "validate-onboarding [corporation] [id] [issuance-fee-discount] [verification-fee-discount]",
					Short:     "Validate a pending onboarding process",
					Long:      "[MOD-AC-MSG-3] corporation is the validator's. The signer (--from) is a delegate, the VS account of the validator entry, or the policy_address on the group-proposal path. The discounts are decimals in [0, 1], such as 0.5; 0 for none. A renewal repeats the fees and discounts of the entry, and is refused once the window of the entry has ended: withdraw it. --onboarding-summary-digest is an SRI string in the schema's digest algorithm (sha384-<base64>).",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"},
						{ProtoField: "id"},
						{ProtoField: "issuance_fee_discount"},
						{ProtoField: "verification_fee_discount"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"effective_until":           {Usage: "end of the window, exclusive, RFC 3339 in whole seconds (unset: the onboarding expiration)"},
						"validation_fees":           {Usage: "agreed validation fees of the entry, in the schema's pricing asset"},
						"issuance_fees":             {Usage: "agreed issuance fees of the entry, in the schema's pricing asset"},
						"verification_fees":         {Usage: "agreed verification fees of the entry, in the schema's pricing asset"},
						"onboarding_summary_digest": {Usage: "SRI digest of the onboarding summary, in the digest algorithm of the schema"},
					},
				},
				{
					RpcMethod:      "WithdrawOnboardingRequest",
					Use:            "withdraw-onboarding-request [corporation] [id]",
					Short:          "Withdraw a pending onboarding process and refund its escrow",
					Long:           "[MOD-AC-MSG-6] The escrow returns to the account that funded it.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "corporation"}, {ProtoField: "id"}},
				},
				{
					RpcMethod:      "CreateRootAccreditation",
					Use:            "create-root [corporation] [schema-id] [vs-id] [validation-fees] [issuance-fees] [verification-fees]",
					Short:          "Create the root ECOSYSTEM accreditation of a credential schema",
					Long:           "[MOD-AC-MSG-7]",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "corporation"}, {ProtoField: "schema_id"}, {ProtoField: "vs_id"}, {ProtoField: "validation_fees"}, {ProtoField: "issuance_fees"}, {ProtoField: "verification_fees"}},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"effective_from":  {Usage: "start of the window, RFC 3339 in whole seconds, not before the block time (default the block time)"},
						"effective_until": {Usage: "end of the window, exclusive, RFC 3339 in whole seconds (unset: no end)"},
					},
				},
				{
					RpcMethod:      "SetAccreditationEffectiveUntil",
					Use:            "set-effective-until [corporation] [id] [effective-until]",
					Short:          "Set the end of an accreditation's window",
					Long:           "[MOD-AC-MSG-8] effective-until takes whole seconds and must be later than now; the window of an entry that has ended is not reopened.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "corporation"}, {ProtoField: "id"}, {ProtoField: "effective_until"}},
				},
				{
					RpcMethod:      "RevokeAccreditation",
					Use:            "revoke [corporation] [id]",
					Short:          "Revoke a validated accreditation",
					Long:           "[MOD-AC-MSG-9]",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "corporation"}, {ProtoField: "id"}},
				},
				{
					RpcMethod:      "SelfCreateAccreditation",
					Use:            "self-create [corporation] [role] [validator-accreditation-id] [vs-id]",
					Short:          "Self-create an ISSUER or VERIFIER accreditation under a root",
					Long:           "[MOD-AC-MSG-14] role is issuer or verifier.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{{ProtoField: "corporation"}, {ProtoField: "role"}, {ProtoField: "validator_accreditation_id"}, {ProtoField: "vs_id"}},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"effective_from":    {Usage: "start of the window, RFC 3339 in whole seconds, not before the block time and inside the root's window (default the block time)"},
						"effective_until":   {Usage: "end of the window, exclusive, RFC 3339 in whole seconds; required under a root that ends, and not after it"},
						"verification_fees": {Usage: "fees a verifier pays this issuer per verification, in the schema's pricing asset (issuer only)"},
						"validation_fees":   {Usage: "fees a holder pays this issuer per onboarding process, in the schema's pricing asset (issuer only)"},
					},
				},
				{
					RpcMethod: "SlashParticipationTrustDeposit",
					Use:       "slash-participation-trust-deposit [corporation] [vs-id] [schema-id] [role] [percent]",
					Short:     "Slash a participation's trust units",
					Long:      "Slash the given fraction, a decimal in (0, 1] such as 0.5, of the trust units of participation (vs-id, schema-id, role); with --exclude the ecosystem controller also excludes it. The controller revokes every validated entry of the participation; a validator ancestor only the entries of its own branch. role is issuer, verifier, issuer-grantor, verifier-grantor, holder or ecosystem.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"}, {ProtoField: "vs_id"}, {ProtoField: "schema_id"}, {ProtoField: "role"}, {ProtoField: "percent"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"exclude": {Usage: "also exclude the participation until the ecosystem controller lifts it (controller only)"},
					},
				},
				{
					RpcMethod: "SetParticipationExclusion",
					Use:       "set-participation-exclusion [corporation] [vs-id] [schema-id] [role] [excluded]",
					Short:     "Set or lift the exclusion of a participation",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"}, {ProtoField: "vs_id"}, {ProtoField: "schema_id"}, {ProtoField: "role"}, {ProtoField: "excluded"},
					},
				},
				{
					RpcMethod: "RecordCredentialIssuance",
					Use:       "record-issuance [corporation] [exchange-id] [schema-id]",
					Short:     "Record the issuance of a credential and pay its issuance fees",
					Long:      "[MOD-AC-MSG-10] Signed by the VS account of the issuer's service entry. Exactly one of --issuer-accreditation-id and --issuer-vs-id; --credential-digest (base64 or hex) unless the schema anchors no digest; --credential-valid-until, in whole seconds, under REVOCABLE_DIGEST only; --max-trust-fees-set with --max-trust-fees to refuse an exchange whose trust fees exceed it.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"},
						{ProtoField: "exchange_id"},
						{ProtoField: "schema_id"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"issuer_accreditation_id":     {Usage: "the issuer's active ISSUER entry for the schema"},
						"issuer_vs_id":                {Usage: "the issuer's service entry, when it holds no active ISSUER entry (OPEN issuer onboarding only)"},
						"vua_issuer_accreditation_id": {Usage: "with a verifiable user agent as holder, the ISSUER entry of its vendor"},
						"credential_digest":           {Usage: "the credential digest, base64, hex or a file; unless the schema anchors no digest"},
						"credential_valid_until":      {Usage: "the expiry of the credential under REVOCABLE_DIGEST, RFC 3339 in whole seconds"},
						"max_trust_fees_set":          {Usage: "set to apply --max-trust-fees, which may be 0"},
						"max_trust_fees":              {Usage: "the most accepted as the sum of the discounted trust fees, in the schema's pricing asset; needs --max-trust-fees-set"},
					},
				},
				{
					RpcMethod: "RecordCredentialPresentation",
					Use:       "record-presentation [corporation] [exchange-id] [schema-id]",
					Short:     "Record the presentation of a credential to a verifier and pay its verification fees",
					Long:      "[MOD-AC-MSG-16] Signed by the VS account of the verifier's service entry. Exactly one of --verifier-accreditation-id and --verifier-vs-id, and one of --issuer-accreditation-id and --issuer-vs-id; --presentation-digest (base64 or hex) is required when the schema's presentation_validity_period is positive; --max-trust-fees-set with --max-trust-fees to refuse an exchange whose trust fees exceed it.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"},
						{ProtoField: "exchange_id"},
						{ProtoField: "schema_id"},
					},
					FlagOptions: map[string]*autocliv1.FlagOptions{
						"verifier_accreditation_id":   {Usage: "the verifier's active VERIFIER entry for the schema"},
						"verifier_vs_id":              {Usage: "the verifier's service entry, when it holds no active VERIFIER entry (OPEN or CREDENTIAL verifier onboarding)"},
						"issuer_accreditation_id":     {Usage: "the issuer's ISSUER entry the credential was anchored under, or an effective one"},
						"issuer_vs_id":                {Usage: "the issuer's service entry, when it holds no active ISSUER entry"},
						"vua_issuer_accreditation_id": {Usage: "with a verifiable user agent as holder, the ISSUER entry of its vendor"},
						"presentation_digest":         {Usage: "the presentation digest, base64, hex or a file"},
						"max_trust_fees_set":          {Usage: "set to apply --max-trust-fees, which may be 0"},
						"max_trust_fees":              {Usage: "the most accepted as the sum of the discounted trust fees, in the schema's pricing asset; needs --max-trust-fees-set"},
					},
				},
				{
					RpcMethod: "TriggerResolver",
					Use:       "trigger-resolver [corporation]",
					Short:     "Ask for a trust resolution of a service entry",
					Long:      "Ask for a trust resolution of the service entry --vs-id, or of the entry of accreditation --id; exactly one of the two.",
					PositionalArgs: []*autocliv1.PositionalArgDescriptor{
						{ProtoField: "corporation"},
					},
				},
			},
		},
	}
}
