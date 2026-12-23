# Known deviations

Every expectation the journeys record with `Checks.Known` (lib/known.go): the harness asserts what the VPR v5
spec requires, the node of this repository does something else, and the journey passes as `KNOWN` instead of
failing. When the node changes and the expectation holds, the journey prints
`✅ <expectation> (known deviation ... no longer reproduces)`: remove the `Known` call then, or turn it into a
`Check`.

Spec lines refer to `vpr-spec-v5.md`; code lines to the node at 7f38c1e, where each of these first reproduced.

K1, K2, K3, K6 and K7 to K13 no longer reproduce and are now checks: language tags are matched case-insensitively
(journeys 40 and 41), Update Module Parameters writes only the parameters its `keys` name (902), a `doc_url` of an
`ipfs` scheme is accepted (60), a corporation's fee grant pays no fee for a message of another corporation (317),
Get Credential Schema is served at `/cs/v1/get?id=`, Render JSON Schema answers JSON errors and honours
`x-cosmos-block-height` (1004), the `state` filter of Get Exchange Rate is a boolean (1010), and a query returns a
renewing balance as the next check would leave it (33, 13, 15, 316).

| # | Journey | Expectation (as printed) | Spec rule | Node behaviour and evidence | Kind |
|---|---|---|---|---|---|
| K4 | 204 | a valid schema nested 140 levels deep accepted | MOD-CS-MSG-1-2-1 (L3174): `json_schema` MUST be a valid JSON Schema no larger than `credential_schema_schema_max_size`; no depth limit | Refused: `json schema nests deeper than 64 levels` (`ErrInvalidJSONSchema`), from `MaxJSONSchemaDepth = 64` in `x/cs/types/types.go:111-112`, added to bound validation cost | node stricter than spec |
| K5 | 314 | AUTHZ-CHECK-1 refuses it before the method's entry ownership check | AUTHZ-CHECK (L2065): the authorization checks are preconditions verified before any method-specific check | A delegate authorized for Update Corporation only sends Store Digest on another corporation's entry and is refused with `verifiable service entry is not owned by the corporation` (`ErrNotEntryOwner`) instead of `ErrAuthzMsgTypeNotFound`: `x/di/keeper/msg_store_digest.go:28-29` compares the entry's owner before calling `CheckDelegateAuthorization` (line 39). The message is refused either way; only the winning error differs | node, check order |

## Grouped by cause

- Node stricter than the spec (K4): the node bounds the nesting of a JSON Schema, which the spec does not.
- Check order (K5): only the error code differs.

## Spec gaps the journeys print as observations (not `Known`)

- Whole-second durations and governance framework timestamps, sub-second timestamps and upper-case `exchange_id`
  refused are asserted neither way, the node refusing what the spec leaves open; the area docs list them under
  "Observations" or "Not covered".
