# Client changes in v5

What changes for wallets, frontends, indexers and resolvers between the v0.10 chain (VPR v4) and v5 (VPR v5). v5 starts from a new genesis: nothing migrates, and v4 transactions, routes and events do not exist on a v5 chain.

All REST routes are `/<module>/v1/...` with the spec's paths. `docs/static/openapi.yml` lists every route and message.

## Modules

| v4 | v5 | Notes |
|---|---|---|
| `pp` (participants) | `ac` (accreditations) | Every message, query and event is renamed. |
| — | `vs` | Verifiable services: identifier, VS account and its authorization terms. |
| — | `ds` | Distribution. Has a council parameter message and no queries. |
| — | `poa` | Validator set run by the council. |
| `de` | `de` | Operator authorizations become delegate authorizations; sponsorships added; parameter `vs_account_fee_period` (moved from `vs`). |
| `di` | `di` | Revoke added; parameter `digest_creation_fee`. |
| `td` | `td` | Trust units instead of shares; yield reclaim removed. |

## Removed and replaced REST routes

| v4 route | v5 |
|---|---|
| `/pp/v1/get/{id}` | `/ac/v1/get?id=` |
| `/pp/v1/list` | `/ac/v1/list?vs_id=` (optional `schema_id`, `role`, `only_valid`) |
| `/pp/v1/beneficiaries` | `/ac/v1/beneficiaries` |
| `/pp/v1/params` | `/ac/v1/params` |
| `/pp/v1/session/get/{id}`, `/pp/v1/list_session` | Removed. Exchanges are recorded as events (`credential_issuance`, `credential_presentation`) and are not stored. |
| `/co/v1/list`, `/ec/v1/list`, `/cs/v1/list`, `/gf/v1/list`, `/xr/v1/list` | Removed. Listing is an indexer function. Read by id with `/co/v1/get`, `/ec/v1/get`, `/cs/v1/get`, `/gf/v1/get` and `/xr/v1/get`. |
| `/td/v1/get/{corporation_id}` | `/td/v1/get?corporation_id=` |
| `/de/v1/authz/get/{id}` | `/de/v1/authz/get?corporation_id=&delegate=` |
| `/de/v1/vs-authz/get/{id}`, `/de/v1/vs-authz/list` | Removed. A VS account and its terms are on the service entry: `/vs/v1/get`. |

## Changed REST routes

| Route | Change |
|---|---|
| `/di/v1/get?digest=` | `digest` is the raw digest bytes in base64 (URL-encoded), no longer an SRI string. |
| `/de/v1/authz/list` | `corporation_id` is mandatory, and the `operator` filter is gone. |
| `/cs/v1/get?id=` | The spec path. `/cs/v1/get/{id}` still works. |
| `/xr/v1/get` | `state` is a boolean: `true` keeps an enabled entry, `false` a disabled one; absent, no filter. |
| `/de/v1/params`, `/di/v1/params` | Return the module parameters: `vs_account_fee_period`, `digest_creation_fee`. |
| `/gf/v1/params` | Also returns `vpr_id`. |

## New REST routes

| Route | Returns |
|---|---|
| `/ac/v1/get`, `/ac/v1/list`, `/ac/v1/beneficiaries`, `/ac/v1/params` | Accreditations, the entries an exchange pays, parameters |
| `/vs/v1/get`, `/vs/v1/list`, `/vs/v1/params` | Verifiable services, parameters |
| `/gf/v1/acceptance` | Ecosystem acceptance of a corporation |
| `/td/v1/deposit/get` | Participation trust deposit by (`vs_id`, `schema_id`, `role`) |
| `/td/v1/bar/get` | Ecosystem bar by (`ecosystem_id`, `corporation_id`) |
| `/td/v1/gas-price` | Network gas price, native price, epoch, gas caps per message type |
| `/de/v1/sponsorship/get`, `/de/v1/sponsorship/list` | Sponsorships of a sponsor |
| `/poa/v1/council` | The council: policy address, group id, members, seats without a validator and validators without a seat |
| `/poa/v1/holds` | Removed validators whose staking record is kept while evidence against them is admissible: operator, last height in a validator set and its block time |

## Messages

| v4 | v5 |
|---|---|
| `pp.MsgStartParticipantOP` | `ac.MsgStartOnboarding` |
| `pp.MsgRenewParticipantOP` | `ac.MsgRenewOnboarding` |
| `pp.MsgSetParticipantOPToValidated` | `ac.MsgValidateOnboarding` |
| `pp.MsgCancelParticipantOPLastRequest` | `ac.MsgWithdrawOnboardingRequest` |
| `pp.MsgCreateRootParticipant` | `ac.MsgCreateRootAccreditation` |
| `pp.MsgSelfCreateParticipant` | `ac.MsgSelfCreateAccreditation` |
| `pp.MsgSetParticipantEffectiveUntil` | `ac.MsgSetAccreditationEffectiveUntil` |
| `pp.MsgRevokeParticipant` | `ac.MsgRevokeAccreditation` |
| `pp.MsgSlashParticipantTrustDeposit` | `ac.MsgSlashParticipationTrustDeposit` |
| `pp.MsgTriggerResolver` | `ac.MsgTriggerResolver` |
| `pp.MsgCreateOrUpdateParticipantSession` | `ac.MsgRecordCredentialIssuance`, `ac.MsgRecordCredentialPresentation` |
| `pp.MsgRepayParticipantSlashedTrustDeposit`, `td.MsgRepaySlashedTrustDeposit` | `td.MsgRepaySlash` (participation key optional) |
| `de.MsgGrantOperatorAuthorization`, `de.MsgRevokeOperatorAuthorization` | `de.MsgGrantDelegateAuthorization`, `de.MsgRevokeDelegateAuthorization` |
| `td.MsgReclaimTrustDepositYield` | Removed |

New: `xr.MsgRescaleExchangeRate`, `ac.MsgSetParticipationExclusion`, `co.MsgSetSponsor`, `de.MsgGrantSponsorship`, `de.MsgRevokeSponsorship`, `di.MsgRevokeDigest`, `gf.MsgAcceptGovernanceFrameworkVersion`, `gf.MsgAcceptCorporationGovernanceFramework`, `td.MsgSetCorporationExclusion`, `vs.MsgRegisterVerifiableService`, `vs.MsgUpdateVerifiableService`, `vs.MsgRotateVerifiableIdentifier`, `ds.MsgUpdateParams`, `vs.MsgUpdateParams`, `poa.MsgAddValidator`, `poa.MsgRemoveValidator`, `poa.MsgSelfRemoveValidator`.

A corporation's group admin messages, and a seat's council votes, proposals and withdrawals, run only inside the corporation's own proposal. Sent through x/authz, they are refused with `poa` code 16. See Signers below.

The messages of a council proposal are checked in order, and `unbonding_time` must not be below the evidence `max_age_duration` after any of them. To lower both, put the consensus message (`cosmos.consensus.v1.MsgUpdateParams`) first. To raise both, put the staking message (`cosmos.staking.v1beta1.MsgUpdateParams`) first.

### Field changes in messages that keep their name

- The signing account is `signer` in every VPR module. It replaces `authority` (every `MsgUpdateParams`, the council messages of `xr`) and `operator` (the delegable messages of `co`, `ec`, `cs`, `gf`, `td`, `pp`, `di` and `de` in v0.10). In `xr`, the v0.10 `operator` was the feeder, never delegable: it signed Update Exchange Rate and was the grantee of the authorization messages. It is now `signer` and `feeder`. A delegable message also names the `corporation` it acts for. On the group-proposal path, `signer` is the corporation's policy address. The `poa` messages `MsgAddValidator` and `MsgRemoveValidator` keep `authority`.
- Every `MsgUpdateParams` takes `keys`, the names of the parameters to update (their field names in `params`). Only those are written; the other fields of `params` are ignored. An empty list, an unknown or repeated name, and the immutable `td` parameters are refused. Set every field that `keys` names: an unset one is written as zero or `false` where that value is valid, with no error. This applies to the creation fees, `vs_max_published_credentials`, the `ds` budgets, `vna_holder_max_yield_rate`, uptime values and `bonding_enabled`, and the `td` rates `trust_deposit_rate`, `vua_reward_rate` and `tu_decay_rate`. It is the same for every client, also one that sends no decimal at all: the chain encodes the messages of a proposal again when it is submitted. A map such as `max_gas_per_msg_type` is one parameter: the value sent replaces the whole map.
- DIDs are gone from the entities and messages: `Corporation.did` and `Ecosystem.did` are replaced by `vs_id`, a `VerifiableService` entry whose `vid` is the identifier. `MsgUpdateCorporation` and `MsgUpdateEcosystem` take `vs_id`.
- A corporation may have no identifier: `Corporation.vs_id` is 0 until Update Corporation names an entry. `MsgCreateCorporation.vid` is optional; without it no entry is registered, and `vs_account` and every `vs_account_*` field must be empty (else the message aborts). `MsgCreateCorporationResponse.vs_id` is 0 then. Every corporation of a first genesis names a `vs_id` it owns; only an exported genesis may hold a corporation with `vs_id` 0. Every corporation of a genesis administers its own group and group policy, else the genesis is refused.
- `MsgUpdateVerifiableService` clears nothing by omission: a message with no `vs_account` and no `vs_account_*` field leaves the VS account, its configuration and its budget as they are. `clear_vs_account` (11) clears all three and is not given with `vs_account` or a `vs_account_*` field. `vs_account` without `vs_account_msg_types` sets the account and clears its configuration and its budget. The other `vs_account_*` fields need `vs_account_msg_types`, which needs `vs_account`. The event's `vs_account` is the account the entry holds afterwards, absent when it holds none.
- Identifiers: a `vid` is a DID and nothing else (`vs`, `co` and genesis). A new field `reserved_vid` on `VerifiableService` holds a second string for the entry, and `MsgUpdateVerifiableService` takes `reserved_vid` (9) and `release_reserved_vid` (10). `MsgRotateVerifiableIdentifier` no longer introduces a string: its `vid` must be the entry's `reserved_vid`, and the two strings swap. See "Identifiers" below.
- `Ecosystem.corporation_id` and every `modified` field are removed.
- `cs`: `*_validation_validity_period` becomes `*_accreditation_validity_period`, in the schema, `MsgUpdateCredentialSchema` and the parameters.
- `xr`: `ExchangeRateAuthorization.operator` becomes `feeder`; `MsgCreateExchangeRate` drops `state`; the get query takes `expires` instead of `expire_ts`, and a boolean `state` instead of the `StateFilter` enum; the `max_validity_duration` parameter is replaced by `twap_window`.
- `xr` exchange rates: `ExchangeRate` and the genesis entry carry `anchor_rate` and `anchor_epoch` (the rate at the start of the epoch the circuit breaker bounds the updates against; `anchor_rate` equals `rate` and `anchor_epoch` is the epoch of the block at creation). `MsgUpdateExchangeRate` takes `rate_scale` (4) and `rate_scale_set` (5): `rate_scale` is mandatory and 0 is a value, so set `rate_scale_set` to `true` and send the scale of the entry; a message with `rate_scale_set` false, or with a `rate_scale` other than the entry's, aborts. New `MsgRescaleExchangeRate{signer, id, rate_scale, rate_scale_set}`, signed by the council account only, in a council proposal, with the same presence flag. A creation needs `rate` of at least 10000. A grant needs `min_interval` and `max_deviation_bps` on the genesis exchange rate, and `rate` × `max_deviation_bps` of at least 10000 when `max_deviation_bps` is set. An exported genesis carries the anchor fields as exported; a first genesis has `anchor_rate` = `rate`, `anchor_epoch` 0, and a feeder with `min_interval` and `max_deviation_bps` (every authorization of the genesis entry needs both).
- `td`: `TrustDeposit` holds `tu`, `fiat_cost`, `unrepaid_slash`, `unrepaid_fiat` and `excluded` instead of shares and deposit amounts. The share and yield parameters are replaced by the trust unit, epoch and network fee parameters. A `tu_decay_rate` named in `MsgUpdateParams` is stored as the pending rate and applied at the next epoch boundary; the rate in force clears it. `/td/v1/params` returns `pending_tu_decay_rate`, unset when none is pending. An exported genesis carries `last_block_time`, and is refused without it.
- Creation fees: every module that charges one has a parameter for it, in minor units of the main fiat currency: `co` `corporation_creation_fee`, `ec` `ecosystem_creation_fee`, `cs` `credential_schema_creation_fee`, `gf` `gf_document_creation_fee`, `di` `digest_creation_fee`, `vs` `vs_creation_fee`. Each module's `MsgUpdateParams` takes only its own keys; a key of another module is refused. `co` and `ec` had no parameters, and their `MsgUpdateParams` aborted on every key. `de` and `di` keep `MsgUpdateParams` and their params route, with the new parameters.
- `vs` parameters: `vs_registration_deposit` is renamed `vs_creation_fee`; `ecosystem_creation_deposit` is `ec` `ecosystem_creation_fee`; `vs_account_fee_period` is a `de` parameter. Each module's genesis state holds its `params`, and every creation fee must be present in it: a genesis state without one is refused at InitChain.
- New `vs` parameters: `vs_max_published_credentials` (default 16, 0 allowed) and `vs_max_document_size` (default 1048576, above 0). Resolvers and the indexer read them; the node does not enforce them. A genesis without either is refused.
- `gf`: the params query also returns `council_account`, `network_governance_framework_versions`, `ngf_version` and `ngf_acceptance_deadline`.

## Signers

- The account in `signer` signs a VPR message (`authority` for `MsgAddValidator` and `MsgRemoveValidator`, `validator_address` for `MsgSelfRemoveValidator`). A delegable message is signed by a delegate or VS account of the `corporation`, or runs in a proposal of the corporation with its `policy_address` as `signer`.
- A `/verana.*` message inside an `x/authz` `MsgExec` is refused (`poa` code 18). To let another account act for a corporation, use `MsgGrantDelegateAuthorization`.
- A corporation grants no `x/authz` authorization. A `MsgGrant` whose granter is a corporation's `policy_address` is refused (`poa` code 16), in a proposal too, and a genesis that holds such a grant is refused.
- The council account grants none either: `poa` code 12 in a transaction, and a genesis that holds such a grant is refused.
- An enabled ICA host cannot allow a `/verana.*` message or `*` (`poa` code 14).

## Signing (amino JSON)

Every message has an amino name and a converter in `@verana-labs/verana-types/signing` (`createVeranaRegistry`, `createVeranaAminoTypes`), including the council messages carried in group proposals (`*MsgUpdateParams`, `poa`). The `x/group` messages a corporation or the council sends have converters too: `MsgSubmitProposal`, `MsgVote`, `MsgExec`, `MsgWithdrawProposal`, `MsgLeaveGroup`, and the admin messages a proposal carries (`MsgUpdateGroupMembers`, `MsgUpdateGroupAdmin`, `MsgUpdateGroupMetadata`, `MsgUpdateGroupPolicyAdmin`, `MsgUpdateGroupPolicyDecisionPolicy`, `MsgUpdateGroupPolicyMetadata`). The group create messages have none: a corporation's group is created by `co.MsgCreateCorporation`. `ts-proto/test/fixtures/amino-parity.json` holds the chain's amino JSON for every message. CI checks that the converters produce exactly that JSON.

The `gf` amino types are renamed to `verana/x/gf/MsgAddGFDocument` and `verana/x/gf/MsgIncreaseActiveGFVersion`, because Ledger signs amino JSON only for type names of at most 39 characters. Clients with their own converters, or pinned to an older package, get code 4 (signature verification failed) with the old names.

The amino rules the converters follow:

- Zero values, empty strings and empty lists are omitted, with these exceptions:
  - `params` and `description` are always present.
  - `members` of `MsgCreateCorporation` is `null` when empty.
  - Non-nullable decimals and durations are signed as `"0"` when unset. These are `percent`, the fee discounts of `MsgValidateOnboarding`, the decimal and duration parameters, `acceptance_grace` and `validity_duration`. The chain re-encodes each message through its Go type before building the sign doc, so it signs these fields even when the client left them out.
- `uint64` is a decimal string. `uint32` and enums are numbers.
- `rate_scale` of `MsgUpdateExchangeRate` and `MsgRescaleExchangeRate` is signed with `rate_scale_set: true`; a scale of 0 signs as `rate_scale_set` alone, because the chain omits a zero `rate_scale`.
- Durations are nanosecond strings. Timestamps are RFC 3339 UTC without trailing zero fractions.
- Bytes are base64. Coins are `{"amount","denom"}`.
- Decimal fields (fee discounts, rates, percents, decimal parameters) are their 18-digit integer form: `500000000000000000` is 0.5.

Converter fixes in this release:

- `MsgRegisterVerifiableService`: the signature was valid, but the converter silently dropped the `vs_account_*` terms, so the service was registered without them.
- `MsgArchiveEcosystem` and `MsgArchiveCredentialSchema` with `archive: false` (unarchive): the converters signed `false`, which the chain omits, so the signature was refused.
- `MsgValidateOnboarding` without discounts, and the slash messages without `percent`: the converters signed `""` where the chain signs `"0"`. Neither message can pass its stateless checks without those values (Validate Onboarding fails with code 1110), so the change only aligns the signed JSON.

In the TypeScript package, every 64-bit integer field is a `Long` (from `long`). In v0.10 it was a `number`: a value above 2^53 (for example a fee of 0.01 of an 18-decimal coin, or a rate at `rate_scale` 18) was rounded when sent and threw when decoded. Build a `uint64` value with `Long.fromString(s, true)`, never from a `number`. `fromPartial` and `fromJSON` turn a string or number into a signed `Long`: the wire and sign bytes stay right, but a value at or above 2^63 then prints, serializes with `toJSON` and compares as negative until you call `.toUnsigned()`. Binary decoding gives unsigned values. Message-typed fields are now optional (`params?: Params`).

Import converters, the registry and `createVeranaAminoTypes` from the package index (`@verana-labs/verana-types`) or `@verana-labs/verana-types/signing`; the `helpers/aminoConverters` entry point is removed.

## Input forms

| Value | Amino JSON (sign doc) | Proto JSON (CLI tx JSON, proposal files, REST GetTx, event `msg`) | CLI flag | REST query response |
|---|---|---|---|---|
| Decimal | 18-digit integer string: `500000000000000000` is 0.5 | decimal string: `"0.5"`, printed `"0.500000000000000000"` | decimal: `0.5` | decimal string |
| `uint64` | decimal string | decimal string | number | decimal string |
| Accreditation times (`effective_from`, `effective_until`, `credential_valid_until`), digest `expires` | RFC 3339 UTC | RFC 3339 | RFC 3339 | RFC 3339 |
| Digest bytes (`di`, `credential_digest`, `presentation_digest`) | base64 | base64 | hex or base64 | base64 |
| `doc_digest_sri` | exactly one `sha384-<base64>` or `sha512-<base64>` with padding | same | same | same |
| `onboarding_summary_digest` | `<alg>-<base64>`, `alg` being the schema's `digest_algorithm` | same | same | same |
| Durations | nanosecond integer string | `"3600s"` | Go duration (`1h`) | `"3600s"` |
| Enums | number | name | kebab-case name without the type prefix (`issuer-grantor`, `create-ecosystem`) | name |

The same decimal is an integer string in amino and a decimal string everywhere else. An integer string sent in proto JSON is read as an integer: `"500000000000000000"` in a proposal file is 5×10^17, not 0.5.

CLI query output prints `td` decimals (parameters, deposits, gas price) in their 18-digit integer form and accreditation decimals as decimals. REST returns every decimal as a decimal string. Never paste `veranad q td ... -o json` output into a proposal file: write the decimals as decimals.

These times and durations take whole seconds, and a fraction of a second is refused:

- the accreditation times and digest `expires` (di code 1104);
- `vs_account_period` (Create Corporation, Register and Update Verifiable Service);
- `transition` (Rotate Verifiable Identifier, Update Ecosystem);
- `authz_spend_limit_period` and `feegrant_spend_limit_period` (Grant Delegate Authorization), and `period` (Grant Sponsorship);
- gf `acceptance_grace` (Increase Active Governance Framework Version, gf code 1117);
- cs `presentation_validity_period`;
- xr `validity_duration` and `min_interval`;
- the parameters ds `unbonding_period`, de `vs_account_fee_period`, gf `gf_acceptance_grace_min`, vs `vid_rotation_max_transition` and xr `twap_window` (in parameter proposals and genesis);
- in genesis, also td `epoch_length` and the `period` of delegate authorizations, fee allowances, sponsorships and verifiable services.

Grant Exchange Rate Authorization's `expiration` is not refused: it is truncated to the second.

These inputs must have the following form, and any other value is refused:

- `preferred_language` of the `co`, `ec` and `gf` get queries: at most 17 characters, else `InvalidArgument`.
- Language tags (`language` of Create Corporation and Create Ecosystem, `doc_language`): a well-formed BCP 47 tag (RFC 5646) of at most 17 characters, with `-` between subtags. `en_US` is refused: write `en-US`.
- `vid`, `reserved_vid`: a DID of at most 512 characters, `did:` + a method name of lower-case letters and digits + `:` + a method-specific identifier of letters, digits, `.`, `-`, `_`, percent-encodings and `:` that does not end with `:`. No path, query or fragment (a DID URL is refused), `did` in lower case, percent-encodings in upper-case hexadecimal that do not encode a letter, a digit, `.`, `-` or `_`. `DID:web:x`, `did:web:a%2fb`, `did:web:example%2Ecom` and `https://example.com` are refused, at message check and in genesis.
- `doc_url`: an RFC 3986 URI of at most 512 characters, with no fragment, whose scheme is `https` or `ipfs` in lower case; an `https` URI has a non-empty host. Spaces, control characters, raw non-ASCII characters and any other character RFC 3986 requires to be percent-encoded are refused, and every `%` starts a percent-encoded octet. `http` URLs are refused.
- `doc_digest_sri`: exactly one hash expression, `sha384-` or `sha512-` followed by the padded standard base64 of a digest of exactly that algorithm's length (64 or 88 characters). `sha256`, several expressions, options (`?...`), unpadded base64 and the URL-safe alphabet are refused.
- `json_schema` (Create Credential Schema): see Credential schemas below. Invalid UTF-8, a `\u` escape of an unpaired surrogate (`\ud800`) and a Unicode noncharacter (`U+FDD0` to `U+FDEF`, and the last two code points of every plane, such as `U+FFFE` and `U+FFFF`), raw or escaped, are refused.

## Fees

- A transaction pays `ceil(gas_limit × network_gas_price_native)` in `uvna`; `/td/v1/gas-price` returns the price. A fee in another denom is refused (code 10), and so is a lower fee (code 13). The chain deducts exactly that amount, never the excess of a higher declared fee. Validators apply no local minimum gas price.
- A fee-granted transaction names a fee granter other than its signer: a delegate or VS account paid by its corporation, or an account paid by a sponsor. It is refused (code 41) when its `gas_limit` exceeds the gas cap, the sum of `max_gas_per_msg_type` (also in `/td/v1/gas-price`) over its messages. A message type without an entry counts 0.
- A message that creates an entry pays its creation fee in `uvna`, at the rate of the block, to the distribution pool. A fee of 0 costs nothing and needs no exchange rate; a fee above 0 aborts the message while the genesis exchange rate is disabled or expired.
  - Create Corporation: `signer` pays `corporation_creation_fee`, `gf_document_creation_fee` and, when a `vid` is given, `vs_creation_fee`, and must be able to spend their sum before the group is created.
  - Create Ecosystem pays `ecosystem_creation_fee` and `gf_document_creation_fee`, Create Credential Schema `credential_schema_creation_fee`, Register Verifiable Service `vs_creation_fee`, and Store Digest `digest_creation_fee`. The corporation's funding account pays: its sponsor when the sponsorship lists the message type, else its policy address. A delegate's spend limit and a VS account's budget count the fee.
  - Add Governance Framework Document pays `gf_document_creation_fee` when it creates a document, from the corporation's funding account or, when `network` is true, from the council account. A document that replaces an existing one is free.
  - Store Digest pays only when it creates the entry. A digest already stored, and a digest anchored by an issuance, are free.
- Sponsorship `msg_types` also lists Create Credential Schema, Add Governance Framework Document, Store Digest and Update Verifiable Service. A sponsorship without `msg_types` covers them.
- Read the gas caps from `/td/v1/gas-price`. `MsgLeaveGroup` has one, so a corporation can pay for a member who leaves its group.
- Simulate a fee-granted transaction with its fee granter set. Drawing on the allowance costs gas, so an estimate made without the granter is too low and the transaction can run out of gas (code 11) after the granter was charged. CosmJS `simulate()` sends no granter: build the transaction with `fee.granter` and call `cosmos.tx.v1beta1.Service/Simulate`. Then apply the gas adjustment and keep `gas_limit` at or under the cap. Simulation applies neither the fee check nor the cap.

## Identifiers

- A string is held by at most one entry, as its `vid` or as its `reserved_vid`. Register Verifiable Service, Create Corporation and a reservation abort when the string is held, by any entry.
- Update Verifiable Service sets `reserved_vid`: a string that differs from the current reserved one replaces it and pays `vs_creation_fee` (the corporation's funding account, delegate spend counted, sponsor when it lists Update Verifiable Service); the same string again and an omitted `reserved_vid` change nothing. `release_reserved_vid` clears it, and frees the string at once; with nothing reserved it succeeds and still emits the event. The two fields are not given together. A barred corporation may reserve.
- Rotate Verifiable Identifier needs a reserved string: `vid` must equal it, else the message aborts, and so does a proposal whose reserved string was replaced after the vote. It swaps `vid` and `reserved_vid` and charges nothing; the former string stays with the entry as its reserved identifier, and the corporation can rotate back.
- `/vs/v1/get` by `vid` matches the current `vid` only: a reserved string returns NotFound. `/vs/v1/get` by `id`, and the list query, return `reserved_vid`.
- Events: `update_verifiable_service` also carries `former_reserved_vid` and `reserved_vid` when the reservation changed or was released (each absent when null), and `creation_fee` and `funding_account` when a new string was reserved. An update that changes nothing emits nothing, as before. `rotate_verifiable_identifier` is unchanged (`former`, `vid`, `transition_until`).
- Error code 1103 reads "vid is held by an entry as its vid or reserved_vid"; the code is the same.
- Gas: the cap of Update Verifiable Service is measured with a reserved identifier of 512 characters replaced by another and a fee above 0.

## Credential schemas

- The `$id` of a stored schema is `vpr:verana:<vpr_id>:cs:<id>`, whatever `$id` was submitted. `vpr_id` is the chain id of the first genesis without its trailing `-<n>` (`vna-mainnet` for `vna-mainnet-1`, a chain id without such an ending as it is), at most 32 characters of lower-case letters, digits and hyphens starting with a letter; the first genesis of a chain id that gives no such string is invalid. It never changes: a chain restarted under another chain id keeps `vpr_id`, and every stored `$id` is returned unchanged by Get, Render and the events. `/gf/v1/params` and `veranad q gf params` return `vpr_id`.
- A genesis built by hand names `vpr_id` or leaves it empty and takes the chain id. An exported genesis carries `vpr_id` and every `json_schema` as stored; a first genesis that lists schemas writes each root `$id` as `vpr:verana:<vpr_id>:cs:<id>`, else it is invalid.
- Every `json_schema` in a genesis is in its RFC 8785 (JCS) form, else the genesis is invalid with code 1103; the node never rewrites it.
- `json_schema` must be a draft 2020-12 schema: the root `$schema` is exactly `https://json-schema.org/draft/2020-12/schema` (not `http`, not a trailing `#`, no older draft).
- No object below the root has a string `$id` or `$schema` member, and every string `$ref`, `$dynamicRef` or `$recursiveRef` starts with `#`. The rules read the JSON document, whatever the keyword the member sits under (`$defs`, `definitions`, extension keywords) and in the data of `const`, `enum`, `default` and `examples`. A property of the credential named `$id`, `$schema` or `$ref` has a schema as its value, and stays allowed.
- A schema that trust resolution fails (verana-labs/verifiable-trust-spec [TR-3]) is refused, code 1103, at creation and in a genesis: a `pattern`, or a member name under `patternProperties`, outside the regular expressions of [TR-3] (ECMA-262 under the `u` flag, with no lookaround, backreference, named group, inline modifier, `\p{…}`, `\b` or `\0`, and nested counted repetitions whose counts multiply to at most 1,000); a `multipleOf` that is not an integer; one anchor name given by two objects; a `$ref`, `$dynamicRef` or `$recursiveRef` that names neither the root, nor a subschema by a JSON Pointer, nor an anchor of a subschema; a loop of references through `$ref`, `$dynamicRef`, `allOf`, `anyOf`, `oneOf`, `not`, `if`, `then`, `else` or `dependentSchemas`; `definitions`, `dependencies`, `$recursiveAnchor` or `$recursiveRef` at the root or in a subschema. The first three and the references read the whole document, data included; the loops and the four members read the subschemas only.
- The list query `/cs/v1/list` and `veranad q cs list-schemas` are gone.
- Indexers: read the `$id` from the stored or event `json_schema`, or build it from `vpr_id` and the schema id; never from the chain id.

## Accreditation rules

- Validate Onboarding of a renewal aborts (code 1142) when the entry's `effective_until` is set and not later than the block time: the window has ended. The applicant withdraws the request, which refunds the escrow and deletes the entry, and starts a new onboarding.
- Set Accreditation Effective Until aborts (code 1142) when the new `effective_until` is not later than the block time, and when the entry's own `effective_until` is set and not later than the block time (a pending renewal whose window ended); an end in the past is made by revoking the entry.
- `MsgRecordCredentialIssuance` and `MsgRecordCredentialPresentation` take `max_trust_fees_set` and `max_trust_fees`. When the flag is false, `max_trust_fees` must be 0 and no limit applies; when true, 0 is a real limit. The sum of the discounted fees of the beneficiaries, each rounded down as in the settlement, in the pricing asset of the schema and before any conversion, must not exceed it, else the message aborts (code 1203, nothing is charged). The deposit-bound amounts, the reward of the verifiable user agent and the network fee come on top. Amino JSON signs `max_trust_fees_set` only when true and `max_trust_fees` only when not 0; CLI flags `--max-trust-fees-set` and `--max-trust-fees`.
- Slash Participation Trust Deposit revokes by the authority that slashed. The controller of the ecosystem revokes every validated entry of the participation. A validator ancestor revokes only the entries from which its own active entry is reached through the validators; the entries validated under other validators stay, suspended while the participation is barred and valid again when the debt is repaid. An entry under its initial onboarding stays in both cases. The `revoke_accreditation` events are one per entry revoked, so an ancestor slash emits fewer than before.

## Delegation and fee payment

- A corporation pays only for its own messages. When the fee granter of a transaction is the `policy_address` of a corporation, every message must act for that corporation, whatever allowance pays (a `FeeGrant`, a VS account's, a plain allowance to a member, a sponsorship): a message that has a `corporation` field equal to the granter, Accept Corporation Governance Framework with that corporation's `corporation_id`, or one of `MsgSubmitProposal`, `MsgVote`, `MsgExec`, `MsgWithdrawProposal` and `MsgLeaveGroup` that targets the corporation's group policy, one of its proposals or its group. The messages a proposal carries are not examined.
- Any other message (a VPR message of another corporation, one with no `corporation` field such as Create Corporation or an exchange rate update, a message of another module) makes the transaction refused with code 1131 before any allowance is used or fee charged. It is refused at admission and in simulation, left out of a block a proposer builds, and a block that holds it is rejected. Split such a transaction, or pay it from a granter that is no corporation's `policy_address`.
- A delegate of two corporations must name, as fee granter, the corporation its messages act for.
- Get and List Delegate Authorizations and Get and List Sponsorships return a renewing entry as the first check after its cycle ends would leave it: when the cycle has ended, `remaining_spend` is `spend_limit` and `expiration` is the end of the next cycle. Nothing is written. The fee budgets are still read through the `x/feegrant` allowance query.
- Grant Sponsorship is no longer blocked by a `FeeGrant` of the sponsor to the sponsored corporation that ended by expiry (no `period`, `expiration` not later than the block time); the sponsorship's allowance replaces the expired one. The same holds for such an entry in a genesis.

## Events

The events of the VPR modules follow the convention of the per-method catalogue in [verana-node#98](https://github.com/verana-labs/verana-node/issues/98#issuecomment-7114150755). The `poa` events `add_validator` and `remove_validator` are outside it and carry no `module`.

- The event type is the spec method name in snake_case, and every event carries `module`.
- Attribute names are the spec's field names, and block time is `now`.
- A message run through a proposal (corporation group or council) also carries `msg`, the proto JSON of the message.
- In `update_module_parameters` (`update_accreditation_module_parameters` in `ac`), read from `msg.params` only the fields named in `msg.keys`: the others are not the stored values.
- Values use their API form, an absent value is omitted, and a no-op emits nothing.

Creation fees in events:

- The `deposit` attribute of `create_corporation`, `create_ecosystem` and `register_verifiable_service` is renamed `creation_fee`. For `create_corporation` it is the sum of the fees the signer paid (the identifier fee only with a `vid`), for `create_ecosystem` the sum of the ecosystem and document fees.
- `funding_account` is the account that paid. It is absent when the fee is 0. `create_corporation` now carries it (the signer).
- `create_credential_schema` and `store_digest` carry `creation_fee` and `funding_account`.
- `add_governance_framework_document` carries them only when it created a document; a replaced document has neither.
- `create_exchange_rate` carries `anchor_epoch`; `update_exchange_rate` carries `anchor_rate` and `anchor_epoch` (moved by the first update of an epoch); `rescale_exchange_rate` carries `xr_id`, `former_rate_scale`, `rate_scale`, `rate` and `anchor_rate`.
- `create_corporation` carries `vs_id` and `vid` only when an entry was registered, and `vs_account` only with it. `update_corporation` carries `former_vs_id` only when the corporation had an entry.

Event types by module:

| Module | Types |
|---|---|
| ac | `start_onboarding`, `renew_onboarding`, `validate_onboarding`, `withdraw_onboarding_request`, `create_root_accreditation`, `self_create_accreditation`, `set_accreditation_effective_until`, `revoke_accreditation`, `slash_participation_trust_deposit`, `set_participation_exclusion`, `trigger_resolver`, `credential_issuance`, `credential_presentation`, `expire_accreditation`, `expire_accreditation_skipped`, `update_accreditation_module_parameters` |
| co | `create_corporation`, `update_corporation`, `set_sponsor`, `update_module_parameters` |
| cs | `create_credential_schema`, `update_credential_schema`, `archive_credential_schema`, `update_module_parameters` |
| de | `grant_delegate_authorization`, `revoke_delegate_authorization`, `grant_fee_allowance`, `revoke_fee_allowance`, `set_vs_account_authorization`, `revoke_vs_account_authorization`, `grant_sponsorship`, `revoke_sponsorship`, `sponsor_could_not_pay`, `update_module_parameters` |
| di | `store_digest`, `revoke_digest`, `expire_digest`, `expire_digest_skipped`, `update_module_parameters` |
| ds | `close_epoch`, `pay_validator`, `update_module_parameters` |
| ec | `create_ecosystem`, `update_ecosystem`, `archive_ecosystem`, `update_module_parameters` |
| gf | `add_governance_framework_document`, `increase_active_governance_framework_version`, `accept_governance_framework_version`, `accept_corporation_governance_framework`, `update_module_parameters` |
| td | `mint_trust_units`, `slash_trust_deposit`, `repay_slash`, `set_corporation_exclusion`, `close_epoch`, `update_module_parameters` |
| vs | `register_verifiable_service`, `update_verifiable_service`, `rotate_verifiable_identifier`, `update_module_parameters` |
| xr | `create_exchange_rate`, `update_exchange_rate`, `rescale_exchange_rate`, `set_exchange_rate_state`, `grant_exchange_rate_authorization`, `revoke_exchange_rate_authorization`, `update_module_parameters` |
| poa | `add_validator`, `remove_validator`, `hold_validator_record`, `release_validator_record` |

`hold_validator_record` (`validator`, `last_height`) and `release_validator_record` (also `last_time`) mark the kept staking record of a removed validator. Their `validator` is the operator's account address, as in `add_validator`; `/poa/v1/holds` and the `poa` genesis section give the valoper address of the same bytes. The validator can be re-seated at once with its own consensus key, or once the jail ends when it was jailed for downtime. While the first bond is still unbonding, this takes a second bond from the operator's balance. A new key is accepted only once the record is deleted, after both its unbonding completes and its hold is released. `MsgAddValidator` refuses a tombstoned consensus key, so that operator needs a new one.

An `expire_*_skipped` event (the entry's id or digest, and `error`) means the expiry sweep could not delete the entry: it stays stored past its expiry, and the sweep does not retry it.

Indexers rebuild the removed list queries from these events: corporations, ecosystems, governance framework versions, exchange rates, accreditations by corporation or validator, and the exchange records.

## Coordination

- **Frontend:** move to the `ac`, `vs` and `de` routes above, and send `signer` and `corporation` in every delegable message. Register the v5 converters from `@verana-labs/verana-types/signing`; the v4 `pp` converters no longer match any message. Build lists from the indexer instead of the removed list routes.
- **Indexer:** subscribe to the event types above instead of the v4 `pp` and session events. Decoded 64-bit values are `Long`: store them with `toString()`. The `toJSON` output of a decoded message changes shape without any compile error: 64-bit values, Duration `seconds` included, are now JSON strings, no longer numbers. Store exchange records from `credential_issuance` and `credential_presentation`, because the chain keeps no session state. Serve the lists the chain no longer offers.
- **Resolver:** read identifiers from `VerifiableService` entries (`/vs/v1/get`, `vid`) instead of `did` fields, and accreditations from `/ac/v1/*`. A reserved identifier gives no standing and matches no query. After a rotation, the `rotate_verifiable_identifier` event is the only record of the former identifier. The former identifier is valid evidence only until `transition_until`, and for anchored schemas only for credentials issued before the rotation.
