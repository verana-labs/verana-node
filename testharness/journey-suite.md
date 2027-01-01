# Verana Test Harness: Built-in Journeys

This file describes the 27 journeys the harness started with. Every other journey documents itself in
`docs/journeys/<area>.md`; `harness list` prints them all. Spec ids refer to the VPR v5 specification
(`MOD-ES-*` is the ecosystem module, `x/ec` in the node).

## 1. Running them

`harness all` runs them in id order, except journey 26, which runs after 202 (section 2). A journey
skips when the run does not meet its needs:

| Need | Journeys |
|---|---|
| `council`: the keyring votes for enough council seats to pass a proposal | 26, 401, 601, 702, 901 |
| `creation-fees`: every creation fee is positive, or `council` is met to set them | 1, 3, 4, 30, 202, 313, 501 |
| `short-epoch`: `epoch_length` ≤ `SHORT_EPOCH_MAX` (5 minutes by default) | 901 |
| `local`: `NETWORK=local` | 26, 702, 901 |

All of them pass on a fresh local chain started by `scripts/local-chain.sh` (`EPOCH_LENGTH=120s`) and
again when run a second time on the same chain.

## 2. Saved results and order

Journeys 1, 20, 101 and 201 save what they create in `journey_results/<journey>.json`; the journeys
after them reuse it:

```text
J001 Corp A ──┬── J002, J003
              └── J020 ec-alpha ── J021, J022, J023, J024, J025
J101 Corp B ───── J102
J201 Corp C ───── J202
```

`harness all` pulls in the source journey when `--area` leaves it out and skips a journey whose source
did not pass. Journey 26 activates a new version of the network governance framework: corporations that
never accept it are refused after its 30 s grace, so it runs after the journeys that reuse the
corporations of 1, 101 and 201. Run alone afterwards, those journeys fail on a chain where 26 has run
until 1, 101 and 201 run again.

The other journeys build their own corporations with the fixtures of section 5 and depend on none.

## 3. Corporation and ecosystem journeys

| ID | Journey | Messages and queries | What it verifies |
|---|---|---|---|
| 1 | Create Corporation (Corp A) and bootstrap delegate authorization | Create Corporation, Grant Delegate Authorization (group proposal), Accept Corporation Governance Framework, Get Corporation, Get Verifiable Service | MOD-CO-MSG-1: a VID that is not a DID in its one spelling refused (a plain string, an `https` URI, a DID URL, `DID:` in upper case, percent-encoding in lower case); a 3-member, 2-of-3 group corporation created with its service entry holding the VID, its signer paying the corporation, document and identifier fees; a corporation created without a VID, whose signer pays the corporation and document fees only, whose event has no `vs_id` or `vid` and which registers its entry afterwards and names it with Update Corporation; MOD-DE-MSG-3: the corporation grants its delegate seven message types through a proposal, and the delegate accepts the corporation's framework (MOD-GF-MSG-4). Saves Corp A |
| 2 | Update Corporation and corporation queries | Get Corporation, Update Corporation | MOD-CO-QRY-1: Get Corporation, NotFound for an unknown id; MOD-CO-MSG-2: refused to a signer without authorization, refused for a service entry the corporation does not own, accepted for its own entry |
| 3 | Corporation governance framework | Add Governance Framework Document, Increase Active Governance Framework Version, Get Corporation, Get Governance Framework Version | MOD-GF-MSG-1: version 2 document paid by the corporation with `gf_document_creation_fee`, version 4 refused while 3 is missing, a French translation; MOD-GF-MSG-2: version 2 activated, a further activation refused without a version 3 document, version 3 added and activated; versions nested in Get Corporation, all and active only; MOD-GF-QRY-1 |
| 20 | Create Ecosystem (ec-alpha) | Create Ecosystem, Get Ecosystem | MOD-ES-MSG-1: refused to a signer without authorization, created by Corp A's delegate on a service entry, the corporation paying `ecosystem_creation_fee` and the fee of the first document; MOD-ES-QRY-1 and NotFound. Saves ec-alpha |
| 21 | Ecosystem framework documents | Add Governance Framework Document | MOD-GF-MSG-1 for ec-alpha: version 2 in English, version 4 refused, French and Spanish translations of version 2, version 3 in English; versions through Get Ecosystem |
| 22 | Ecosystem framework activation | Increase Active Governance Framework Version, Add Governance Framework Document, Get Governance Framework Version | MOD-GF-MSG-2 for ec-alpha: version 1 to 2 and 2 to 3, refused without a version 4 document in the ecosystem's language, version 4 in English and French then activated; MOD-GF-QRY-1 of the active version |
| 23 | Update Ecosystem | Update Ecosystem, Get Ecosystem | MOD-ES-MSG-2: refused to a signer without authorization; ec-alpha moved to the service entry of a fresh VID, which Get Ecosystem reports instead of the former one |
| 24 | Archive Ecosystem | Archive Ecosystem, Get Ecosystem | MOD-ES-MSG-3: refused to a signer without authorization; unarchiving a non-archived ecosystem refused; archived; archiving again refused; unarchived; unarchiving again refused |
| 25 | Ecosystem and framework queries | Get Ecosystem, Get Governance Framework Version | MOD-ES-QRY-1 and NotFound; the versions of ec-alpha, all and active only; MOD-GF-QRY-1 and NotFound |
| 101 | Corp B setup | Create Corporation | a 3-member group corporation whose members are keys of the harness keyring (created on the first run, reused after), its policy address funded. Saves Corp B |
| 102 | Ecosystem operations with delegate authorization | Create, Update and Archive Ecosystem, Add Governance Framework Document, Increase Active Governance Framework Version, Grant Delegate Authorization | AUTHZ-CHECK-1: each message refused to Corp B's delegate until the corporation grants its type through a proposal, then accepted; MOD-ES-MSG-3 unarchive, and unarchiving again refused; a funded account without authorization refused |
| 110 | AUTHZ-CHECK-5 | Grant Delegate Authorization | a message signed by an account that is not a corporation's policy address refused as an unregistered corporation |
| 201 | Corp C setup | Create Corporation | as 101, for the credential schema journeys. Saves Corp C |
| 202 | Credential schema operations with delegate authorization | Create Ecosystem, Create, Update and Archive Credential Schema, Grant Delegate Authorization | an ecosystem of Corp C; MOD-CS-MSG-1, MOD-CS-MSG-2, MOD-CS-MSG-3 each refused until granted, then accepted, the corporation paying `credential_schema_creation_fee`; the stored `$id` is `vpr:verana:<vpr_id>:cs:<id>` (`vpr_id` from the gf params query), a 2019-09 schema, a nested `$id` and an external `$ref` are refused, and properties named `$id` and `$ref` are accepted; unarchive, and unarchiving again refused; a funded account without authorization refused |

## 4. v5 journeys

| ID | Journey | What it verifies |
|---|---|---|
| 4 | co_sponsorship | Create Corporation with a VS account configuration (entry, budget, fee allowance); Grant Sponsorship refused to a delegate and to itself, raise-only re-grant; Set Sponsor refused without a sponsorship, to itself, outside a proposal; a corporation's x/authz grant and an x/authz exec of a VPR message refused; the sponsor pays a registration fee and a digest creation fee from the sponsorship spend; clearing the sponsor; Revoke Sponsorship by a delegate clears the election; a sponsorship refused over a live fee grant of the sponsor to the sponsored policy address and granted once the fee grant ended |
| 26 | gf_acceptance | GF-CHECK-3: acting in an ecosystem needs its active version, a former acceptance holds within the grace only; GF-CHECK-2: a delegate needs the active version of its corporation's framework; GF-CHECK-1: the council activates a network framework version, corporations act within its grace and are refused after the stored deadline until they accept; versions other than the active one refused; grace below `gf_acceptance_grace_min` refused |
| 30 | vs_services | Register Verifiable Service with a VS account (`vs_creation_fee` paid to the pool, events, budget, fee allowance, list by VS account, lookup by VID); the VS account acts for its own service and message types only; refused VID, policy address, delegate and VS account roles; Update moves and clears the configuration; Update reserves an identifier (`vs_creation_fee` once, a reserved string matches no query and no other corporation can register it, refused forms), releases it (also with nothing reserved); Rotate Verifiable Identifier refused outside a proposal and to any string but the reserved one, swaps the two strings with no fee within `vid_rotation_max_transition`, rotates back, and a released string is registered by another corporation |
| 313 | de_grants | Grant Delegate Authorization through a proposal; the delegate needs its governance framework acceptance; operation spend limit consumed and exceeded; fee spend limit realizes and a re-grant revokes the fee allowance; own policy address and unspecified type refused; get and list show the full limit and the next end once a cycle ended; list; Revoke Delegate Authorization by the delegate |
| 401 | td_slash_repay | Council network slash (refused to a corporation), the debt bars registrations; Repay Slash by a delegate pays debt_fiat / P rounded up and restores the slashed trust units and cost basis; slash with exclusion bars until the council lifts it |
| 501 | di_digests | Store Digest under the corporation's service (pays `digest_creation_fee` once, idempotent, refused under another service, in the past, of another size); Revoke Digest by the owner only, a second one a no-op; expiry sweep; an issuer's grantor, which does not control the ecosystem, revokes a digest the issuer anchored (authority set) |
| 601 | xr_exchange_rates | Council creates and enables a rate; a proposal below the threshold is rejected; feeder authorization, updates with `rate_scale` (absent or different refused), bounded by the rate at the start of the epoch (`anchor_rate`), anchor moved by the first update of a new epoch (short `epoch_length` only), rescale by council proposal and its event, Get Price, revocation; state changes reserved to the council |
| 701 | ac_accreditations | Root accreditations: one current root and one successor, no overlap, controller only; self-created ISSUER entries within their root; Set Accreditation Effective Until; expiry sweep with its events; Revoke Accreditation |
| 702 | ac_onboarding | Start Onboarding escrows fees and deposit; Withdraw refunds and deletes; Validate pays the validator net of its deposit and mints both deposits; Renew keeps the fees; withdrawing a renewal keeps the entry; a renewal validated after its window ended is refused and then withdrawn, an end in the past refused; under FIAT and another coin, twice the deposit-bound value is escrowed and halved at validation, coin fees paid net of their deposit-bound portion |
| 703 | ac_slash_resolver | Trigger Resolver by the owner and by the validator's corporation, refused to others; participation slash by the controller revokes the entries and bars the corporation in the ecosystem until repaid; a grantor's slash revokes only its own branch and keeps the entry under another grantor; Set Participation Exclusion by the controller only |
| 704 | ac_exchanges | Record Credential Issuance and Presentation: root and issuer paid net of deposits, payer and VS account budget debited, trust units minted, revocable digest anchored; failure branches; FIAT deposits at Get Price; FindBeneficiaries; the VUA reward; a sponsor pays, and a fee due to a sponsored issuer is credited to its sponsor; the controller revokes an issued digest; max_trust_fees below, at and above the fee sum, and 0 as a limit |
| 801 | network_fees | `network_gas_price_native` of the epoch: the genesis computation in epoch 0, else the target of the boundary that set it (`network_gas_price` × the rate at that block) clamped to half and twice the ending price; required fee = gas × network_gas_price_native, deducted exactly whatever the declared excess; underpaid and non-native fees refused; failed transactions pay; fee-granted transactions paid by the corporation up to the gas cap; a sponsor covering fees pays; a fee grant of a corporation refused for a message of another corporation, alone or with its own, and for another corporation's group message |
| 901 | ds_epoch_payout | At an epoch boundary the pool pays each validator its budget pro-rated and docked by uptime, then the council and foundation budgets at Get Price, burns the residual and is left empty; then the trust unit peg declines by tu_decay_rate |

## 5. Fixtures

- `lib/corporation.go`: `Account` (keyring account funded from the faucet), `NewCorporation` (a 2-of-2
  group with its service entry, a funded policy address and an authorized delegate that accepted the
  corporation's framework), `Propose` (corporation proposal executed in two transactions), `Send`
  (delegate), `CreateEcosystem`, `AcceptEcosystem`, `CreateSchema` (open onboarding, native pricing, the
  four declarations), `CreateRoot`, `RegisterService`, `Sponsor` (grant and election), `SendFunds`
  (from `COOLUSER_ADDRESS`, the faucet pays).
- `lib/ecosystem.go`: `NewEcosystem` (controller, ecosystem, schema and root), `NewParticipant` (a
  corporation that accepted the ecosystem's framework), `NewVSAccount`, `Digest`, `ExchangeID`.
- `lib/fees.go`: the client signs at twice the `network_gas_price_native` of the gas price query, the
  most one boundary can raise it, and the node deducts only `gas × network_gas_price_native`;
  `BroadcastWithFee` signs with an explicit gas limit, fee and fee granter; `NativePrice` converts through
  Get Price.
- `lib/checks.go`: `Checks` records expectations, `Events` reads transaction and block events (`ID` fails
  on a missing id), `ErrIs` matches a refusal by the description of a registered error, `CodeIs` by the
  codespace and code of a transaction result, `Absent` reads only NotFound as absence, and `Balance`
  reads balances at a height; a failed query fails the journey. `Known` (`lib/known.go`) records a
  deviation of the node from the spec without failing the journey.
- `lib/council.go`: `CouncilAct` passes a council proposal with every seat the keyring controls
  (`CouncilDecide` returns the execution events, a failed execution included);
  `EnsureCreationFees` gives every creation fee that is 0 a positive value in one proposal, which the runner
  restores at the end of the run (`RestoreCreationFees`); `QueryNativeFees` and `NativeRegistrationDeposit` price them.
- `lib/platform_*.go`: the faucet (`PlatformFaucet`, `PlatformFund`), the council keys (`HasCouncil`,
  `PlatformCouncil`), the needs of a journey (`PlatformUnmet`), the network presets and REST
  (`PlatformConfig`, `PlatformRESTGet`), the keys of a run (`NewKey`, `PlatformPruneKeys`, which deletes
  them at the end of the run), and the output capture the runner reads statuses from.

## 6. Not sent by any built-in journey

App and keeper tests of the node cover these:

- `poa` `MsgAddValidator`, `MsgRemoveValidator` and `MsgSelfRemoveValidator`: they need more than one
  node (`app/council_test.go`, `app/group_path_test.go`, `x/poa/keeper`).
- The council's `MsgUpdateParams` of `ac`, `co`, `cs`, `de`, `di`, `ec`, `td` and `xr` (`app/group_path_test.go`
  and each module's `msg_update_params_test.go`), including a new `tu_decay_rate`, which td stores as the pending
  rate (`app/params_proposal_test.go`). Built-in journeys send only those of `gf`, `vs` and `ds`.
- The group messages `MsgLeaveGroup`, `MsgUpdateGroupMembers` and `MsgWithdrawProposal` (`app/council_test.go`,
  `app/exchange_fee_test.go`).
