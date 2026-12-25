# Known deviations

Every expectation the journeys record with `Checks.Known` (lib/known.go): the harness asserts what the VPR v5
spec requires, the node of this repository does something else, and the journey passes as `KNOWN` instead of
failing. When the node changes and the expectation holds, the journey prints
`✅ <expectation> (known deviation ... no longer reproduces)`: remove the `Known` call then, or turn it into a
`Check`.

Spec lines refer to `vpr-spec-v5.md`; code lines to the node at 7f38c1e, where each of these first reproduced.

K1, K2 and K7 to K12 no longer reproduce and are now checks: language tags are matched case-insensitively
(journeys 40 and 41), Update Module Parameters writes only the parameters its `keys` name (902), Get Credential
Schema is served at `/cs/v1/get?id=`, Render JSON Schema answers JSON errors and honours `x-cosmos-block-height`
(1004), and the `state` filter of Get Exchange Rate is a boolean (1010).

| # | Journey | Expectation (as printed) | Spec rule | Node behaviour and evidence | Kind |
|---|---|---|---|---|---|
| K3 | 60 | doc_url of a non-http scheme accepted as a valid URL | MOD-ES-MSG-1-2-1 (L2635): `doc_url` MUST be a valid URL; no scheme is required | `ipfs://bafy…` is refused in simulation (`doc_url must be http/https URL`, `ErrInvalidURL`) while the same message with an `https` URL is accepted. `util/validation/validation.go:72-84` `IsValidURL` accepts only `http` and `https` with a host. The same helper serves every `doc_url` (gf documents, ecosystems) | node stricter than spec |
| K4 | 204 | a valid schema nested 140 levels deep accepted | MOD-CS-MSG-1-2-1 (L3174): `json_schema` MUST be a valid JSON Schema no larger than `credential_schema_schema_max_size`; no depth limit | Refused: `json schema nests deeper than 64 levels` (`ErrInvalidJSONSchema`), from `MaxJSONSchemaDepth = 64` in `x/cs/types/types.go:111-112`, added to bound validation cost | node stricter than spec |
| K5 | 314 | AUTHZ-CHECK-1 refuses it before the method's entry ownership check | AUTHZ-CHECK (L2065): the authorization checks are preconditions verified before any method-specific check | A delegate authorized for Update Corporation only sends Store Digest on another corporation's entry and is refused with `verifiable service entry is not owned by the corporation` (`ErrNotEntryOwner`) instead of `ErrAuthzMsgTypeNotFound`: `x/di/keeper/msg_store_digest.go:28-29` compares the entry's owner before calling `CheckDelegateAuthorization` (line 39). The message is refused either way; only the winning error differs | node, check order |
| K6 | 317 | a corporation's fee grant does not pay for a message of another corporation | AUTHZ-CHECK-2 step 1 (L2086): the fee grant that pays must be the one of the corporation the message acts for (`fg.grantor_corporation_id = co.id`) | A delegate authorized by corporations A and B, holding a fee allowance from A, signs Store Digest for B with A's policy as fee granter: accepted, and A pays the fee (135000uvna in each run). The allowance is a plain x/feegrant `AllowedMsgAllowance` over granter, grantee and type URLs (`x/de/keeper/fee_grant.go:20,119`); the granter is compared with the message's corporation only on the VS account path (`x/de/keeper/authz_check_vs_account.go:73` `CheckVSAccountFeeGrant`). Already raised as verana-labs/verifiable-trust-vpr-spec#200 item 2 | spec gap (realization note vs step 1) |
| K13 | 33 | after the cycle the query returns the stored budget, spent and expiring at the cycle end, until the next operation | MOD-VS-QRY-1-3 (L7192): Get Verifiable Service returns the entry "with, if any, its VsAccountBudget"; VsAccountBudget (L1866): `expiration` is "written to `now() + period` when the row is created and advanced by AUTHZ-CHECK-3 step 5", the next operation | Once the cycle has ended, the query returns `remaining_spend` = `spend_limit` and `expiration` = query time + period, the values AUTHZ-CHECK-3 step 5 would set; the stored row is reset only by the next operation. `x/vs/keeper/query_verifiable_service.go:48-53` applies `ResetCycle` at the block time before returning the budget. Journey 316 asserts the stored view for delegate authorizations (Get Delegate Authorization), so the two queries differ; the spec does not say which view a query returns | spec question (query-time view) |

## Grouped by cause

- Node stricter than the spec (K3, K4): either the spec states the limit (http(s) only; a nesting bound) or the
  node relaxes it.
- Check order (K5): only the error code differs.
- Fee granter not bound to the message's corporation (K6): a spec gap already filed; the realization note of
  AUTHZ-CHECK-2 delegates steps 1–3 to x/feegrant, which cannot see the message's `corporation`.
- Query-time view of a budget (K13): the VS account budget query applies the cycle reset that only the next
  operation stores; the spec should say whether queries return the stored entry or the view at query time.

## Spec gaps the journeys print as observations (not `Known`)

- x/authz (journey 318): a corporation's group can grant an x/authz authorization of its policy for a delegable
  message; the grantee's `MsgExec` then runs on the group-proposal path with AUTHZ-CHECK-5 only. The spec never
  addresses x/authz (verana-labs/verifiable-trust-vpr-spec#200, item 3). See `docs/journeys/de.md`.
- Other node choices where the spec is silent (whole-second durations and governance framework timestamps,
  sub-second timestamps and upper-case `exchange_id` refused) are asserted neither way; the area docs list them
  under "Observations" or "Not covered".
