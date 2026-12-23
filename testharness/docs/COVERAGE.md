# Coverage

Which journeys exercise each of the 58 messages of the node (every `rpc` of the `Msg` services in
`proto/verana/*/v1/tx.proto`) and each query RPC of `proto/verana/*/v1/query.proto`, computed on the node and
harness of this tree (VPR v5 spec 5976ff7). The poa Holds query (`/poa/v1/holds`) has no journey.

## How it was computed

From the code, not from the journey descriptions:

- **Static call graph.** A `go/packages` + `go/types` pass over `cmd/`, `journeys/` and `lib/` starts from the
  `Run` function of each registered journey (118) and follows every function and method it references,
  transitively. A message counts when a composite literal of `Msg<Name>` from a `verana-node/x/<module>/types`
  package (or a `NewMsg<Name>` constructor) is reachable; a query counts when a method of that module's
  `QueryClient` is called; a REST route counts when its path appears as a string.
- **Journeys that test it** are those that build the message (or call the query) in their own file or in an
  area helper (`lib/<area>_*.go`), or whose area owns the module (`ac` and the exchanges area `ex` own x/ac
  and x/di; `net` and `fees` own x/td and x/poa). **Also sent as a fixture by** are the other journeys that
  reach it through the shared fixtures (`lib.NewCorporation`, `CreateEcosystem`, `CreateRoot`, ...), where it
  sets up state rather than being under test.
- **Refused through a delegate** is journey 314 for the messages a delegate may not send: the governance-signed
  ones (every Update Module Parameters, td Slash Trust Deposit and Set Corporation Exclusion, the xr council
  messages, poa Remove Validator), the not delegable ones (Set Sponsor, Grant Sponsorship, Rotate Verifiable
  Identifier) and the VS-account-only exchanges. 314 asserts each refusal, a check of the authorization rules
  rather than of the message, so it is not counted among the journeys that test it.
- **Executed on chain** counts the successful executions seen in the block results of the chain of the final
  verification after both runs (heights 1–30148, 2026-12-23): the event each message emits (`create_corporation`,
  `credential_issuance`, ...), for Update Module Parameters the parameter event of that module, and for the
  validator messages the `remove_validator` event with or without `authority`. Refusals (most negative
  checks) never reach a block and are not counted there; the journeys assert them in simulation.
- **Journeys passing** is how many of the journeys listed passed (PASS or KNOWN) in both runs of the final
  verification (2026-12-23, below).

The final verification (2026-12-23) ran the 118 journeys twice in a row on one local Docker chain
(`scripts/local-chain.sh`, one validator, the genesis council, `EPOCH_LENGTH=120s`). The first run took 3 h 7 min and
ended with 115 PASS, 2 KNOWN and 1 FAIL: journey 950, whose interchain accounts check was refused at submission instead of
at execution; fixed and rerun green. The second took 2 h 24 min: 116 PASS and 2 KNOWN, no failure, no skip. The KNOWN
ones are the 2 deviations of `KNOWN-DEVIATIONS.md` (journeys 204 and 314). "Executed on chain" counts both runs.

## Messages (58)

| Module | Message | Journeys that test it | Also sent as a fixture by | Refused through a delegate | Executed on chain | Journeys passing |
|---|---|---|---|---|---|---|
| ac | UpdateParams | 714, 950 | – | 314 | 16 | 2/2 |
| ac | CreateRootAccreditation | 26, 33, 42, 46, 63, 208, 314, 320, 401, 403, 501, 503, 701, 702, 703, 704, 705, 706, 707, 708, 709, 710, 711, 712, 713, 714, 715, 716, 740, 741, 743, 744, 745, 746, 747, 1005, 1008 | 903 | – | 211 | 38/38 |
| ac | SetAccreditationEffectiveUntil | 314, 701, 702, 708, 709, 710, 711 | – | – | 38 | 7/7 |
| ac | RevokeAccreditation | 46, 314, 503, 701, 709, 711, 712, 714, 715, 740 | – | – | 72 | 10/10 |
| ac | SelfCreateAccreditation | 26, 42, 46, 208, 314, 701, 704, 710, 712, 715, 716, 741, 744, 746 | – | – | 91 | 14/14 |
| ac | SlashParticipationTrustDeposit | 314, 703, 744, 746, 747, 1008 | – | – | 29 | 6/6 |
| ac | SetParticipationExclusion | 314, 503, 703, 709, 710, 711, 712, 713, 741, 743, 744, 745, 1005, 1008 | – | – | 175 | 14/14 |
| ac | TriggerResolver | 46, 314, 703, 743, 744 | – | – | 58 | 5/5 |
| ac | StartOnboarding | 46, 314, 320, 501, 503, 702, 703, 705, 706, 707, 708, 709, 711, 712, 713, 714, 715, 716, 740, 741, 743, 744, 745, 747, 1005, 1008 | – | – | 312 | 26/26 |
| ac | RenewOnboarding | 314, 702, 706, 707, 708, 711, 712, 713, 714, 715, 744, 747 | – | – | 54 | 12/12 |
| ac | ValidateOnboarding | 314, 320, 501, 503, 702, 703, 705, 706, 707, 708, 711, 712, 713, 714, 715, 740, 741, 743, 744, 745, 747, 1005, 1008 | – | – | 250 | 23/23 |
| ac | WithdrawOnboardingRequest | 46, 314, 320, 702, 706, 707, 708, 711, 712, 714, 715, 744, 1005 | – | – | 68 | 13/13 |
| ac | RecordCredentialIssuance | 33, 401, 403, 501, 503, 704, 740, 741, 745, 746, 747 | 903 | 314 | 149 | 12/12 |
| ac | RecordCredentialPresentation | 704, 740, 741, 745, 746, 747 | – | 314 | 57 | 6/6 |
| co | UpdateParams | 9, 950 | 1, 3, 4, 5, 6, 11, 14, 15, 16, 17, 20, 21, … (28 in all) | 314 | 26 | 30/30 |
| co | CreateCorporation | 1, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 44, 802 | 26, 30, 31, 32, 33, 34, 35, 36, 37, 40, 41, 42, … (82 in all) | – | 852 | 99/99 |
| co | UpdateCorporation | 1, 2, 7, 110, 314, 316 | – | – | 19 | 6/6 |
| co | SetSponsor | 4, 10, 11, 12, 13, 14, 15, 16, 17, 44, 110, 1006 | 31, 61, 320, 704, 707, 801 | 314 | 136 | 18/18 |
| cs | UpdateParams | 210, 950 | 1, 3, 4, 5, 6, 11, 14, 15, 16, 17, 20, 21, … (28 in all) | 314 | 26 | 30/30 |
| cs | CreateCredentialSchema | 202, 203, 204, 205, 206, 207, 208, 209, 210, 314, 1004 | 26, 33, 40, 41, 42, 46, 63, 320, 401, 403, 501, 503, … (38 in all) | – | 415 | 49/49 |
| cs | UpdateCredentialSchema | 202, 207, 208, 210, 314 | – | – | 25 | 5/5 |
| cs | ArchiveCredentialSchema | 202, 208, 209, 314, 1004 | – | – | 26 | 5/5 |
| de | UpdateParams | 36, 950 | – | 314 | 18 | 2/2 |
| de | GrantDelegateAuthorization | 4, 30, 40, 43, 110, 313, 314, 315, 316, 317, 318, 319, 320, 1006 | 1, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, … (82 in all) | – | 1081 | 96/96 |
| de | RevokeDelegateAuthorization | 11, 110, 313, 314, 315, 317 | – | – | 28 | 6/6 |
| de | GrantSponsorship | 4, 10, 11, 12, 13, 14, 15, 16, 17, 31, 61, 110, 315, 318, 320, 704, 707, 801, 1006 | 314 | 314 | 177 | 20/20 |
| de | RevokeSponsorship | 4, 12, 17, 314, 320, 707 | – | – | 28 | 6/6 |
| di | UpdateParams | 950 | 1, 3, 4, 5, 6, 11, 14, 15, 16, 17, 20, 21, … (28 in all) | 314 | 20 | 29/29 |
| di | StoreDigest | 4, 16, 30, 32, 33, 34, 36, 44, 46, 110, 314, 316, 317, 318, 319, 402, 501, 502, 503, 801, 1007 | – | – | 170 | 21/21 |
| di | RevokeDigest | 30, 314, 319, 501, 503, 704, 1007 | – | – | 46 | 7/7 |
| ds | UpdateParams | 901, 903, 904, 950 | – | 314 | 25 | 4/4 |
| ec | UpdateParams | 61, 65, 950 | 1, 3, 4, 5, 6, 11, 14, 15, 16, 17, 20, 21, … (29 in all) | 314 | 34 | 32/32 |
| ec | CreateEcosystem | 20, 60, 61, 62, 63, 64, 65, 66, 102, 110, 314, 1002, 1003, 1004 | 26, 33, 40, 41, 42, 44, 46, 202, 203, 204, 205, 206, … (47 in all) | – | 244 | 61/61 |
| ec | UpdateEcosystem | 23, 62, 102, 314 | – | – | 28 | 4/4 |
| ec | ArchiveEcosystem | 24, 42, 62, 63, 102, 314, 1002 | – | – | 37 | 7/7 |
| gf | UpdateParams | 26, 44, 45, 46, 714, 950 | 1, 3, 4, 5, 6, 11, 14, 15, 16, 17, 20, 21, … (28 in all) | 314 | 56 | 34/34 |
| gf | AddGovernanceFrameworkDocument | 3, 8, 26, 40, 41, 42, 43, 44, 45, 46, 63, 64, 314, 316, 714, 1001, 1002, 1003 | 21, 22, 102 | – | 221 | 21/21 |
| gf | IncreaseActiveGovernanceFrameworkVersion | 3, 8, 26, 41, 42, 43, 44, 45, 46, 63, 64, 314, 316, 714, 1001, 1002, 1003 | 22, 102 | – | 117 | 19/19 |
| gf | AcceptGovernanceFrameworkVersion | 26, 42, 44, 46, 314, 714 | 33, 63, 208, 320, 401, 403, 501, 503, 701, 702, 703, 704, … (34 in all) | – | 267 | 40/40 |
| gf | AcceptCorporationGovernanceFramework | 26, 40, 41, 42, 43, 44, 45, 46, 316, 317, 318 | 1, 4, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, … (85 in all) | – | 781 | 96/96 |
| poa | AddValidator | 960 | – | – | 6 | 1/1 |
| poa | RemoveValidator | 960 | – | 314 | 3 | 1/1 |
| poa | SelfRemoveValidator | 960 | – | – | 3 | 1/1 |
| td | UpdateParams | 402, 802, 902, 950 | – | 314 | 26 | 4/4 |
| td | SlashTrustDeposit | 401, 403, 746, 903 | – | 314 | 21 | 4/4 |
| td | RepaySlash | 314, 401, 403, 703, 744, 746, 903, 1008 | – | – | 37 | 8/8 |
| td | SetCorporationExclusion | 401, 403, 715, 746 | – | 314 | 30 | 4/4 |
| vs | UpdateParams | 36, 950 | 1, 3, 4, 5, 6, 11, 14, 15, 16, 17, 20, 21, … (28 in all) | 314 | 28 | 30/30 |
| vs | RegisterVerifiableService | 1, 2, 4, 7, 11, 14, 15, 17, 26, 30, 31, 32, 33, 34, 35, 36, 37, 42, 43, 44, 46, 60, 62, 110, 313, 314, 315, 316, 317, 318, 319, 320, 401, 403, 502, 701, 704, 706, 708, 709, 710, 711, 712, 713, 714, 715, 747, 901, 903, 904, 1009 | 20, 23, 102, 202, 501, 503, 740, 741, 743, 745, 746 | – | 800 | 62/62 |
| vs | UpdateVerifiableService | 30, 32, 33, 34, 35, 36, 37, 314, 1009 | – | – | 130 | 9/9 |
| vs | RotateVerifiableIdentifier | 30, 34, 36, 110, 1009 | – | 314 | 30 | 5/5 |
| xr | UpdateParams | 950 | – | 314 | 10 | 1/1 |
| xr | CreateExchangeRate | 601, 602, 603, 702, 741, 1010 | – | 314 | 12 | 6/6 |
| xr | UpdateExchangeRate | 601, 602, 603, 741 | – | – | 24 | 4/4 |
| xr | SetExchangeRateState | 37, 66, 601, 602, 603, 702, 741, 903, 1010 | – | 314 | 37 | 9/9 |
| xr | GrantExchangeRateAuthorization | 601, 603, 741, 1010 | – | 314 | 18 | 4/4 |
| xr | RevokeExchangeRateAuthorization | 601, 603 | – | 314 | 7 | 2/2 |
| xr | RescaleExchangeRate | 601 | – | 314 | 3 | 1/1 |

## Query RPCs (33)

| Module | Query | REST route | Journeys that test it | Also called as a fixture by | REST route called by |
|---|---|---|---|---|---|
| ac | Params | `/ac/v1/params` | 314, 714, 716, 950, 1000 | – | 1000 |
| ac | ListAccreditations | `/ac/v1/list` | 701, 706, 708, 709, 715, 716, 1005 | – | 1005 |
| ac | GetAccreditation | `/ac/v1/get` | 701, 702, 703, 705, 706, 707, 708, 709, 710, 711, 712, 713, 714, 715, 716, 740, 744, 745, 746, 747, 1005 | – | 1005 |
| ac | FindBeneficiaries | `/ac/v1/beneficiaries` | 704, 740, 741, 745, 746, 747, 1005 | – | 1005 |
| co | Params | `/co/v1/params` | 1, 4, 5, 6, 8, 9, 11, 14, 15, 16, 17, 314, 950, 1000 | 3, 20, 21, 30, 31, 32, 33, 36, 37, 60, 61, 65, … (29 in all) | 8, 1000 |
| co | GetCorporation | `/co/v1/get` | 1, 2, 4, 5, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 41, 1001, 1003, 1006 | 3, 21, 22, 25, 26, 30, 31, 32, 33, 34, 35, 36, … (83 in all) | 1001, 1003 |
| cs | Params | `/cs/v1/params` | 202, 203, 204, 206, 207, 209, 210, 314, 950, 1000 | 1, 3, 4, 5, 6, 9, 11, 14, 15, 16, 17, 20, … (37 in all) | 209, 1000 |
| cs | GetCredentialSchema | `/cs/v1/get/{id}` | 202, 203, 204, 205, 206, 207, 208, 209, 210, 1004 | 709 | 1004 |
| cs | RenderJsonSchema | `/cs/v1/js/{id}` | 203, 209, 1004 | – | 209, 1004 |
| de | Params | `/de/v1/params` | 5, 32, 36, 314, 319, 950, 1000 | – | 1000 |
| de | ListDelegateAuthorizations | `/de/v1/authz/list` | 313, 315, 1006 | – | 1006 |
| de | GetDelegateAuthorization | `/de/v1/authz/get` | 14, 26, 31, 43, 61, 110, 313, 314, 315, 316, 317, 318, 319, 320, 706, 1006 | 1, 4, 7, 8, 9, 10, 11, 12, 13, 15, 16, 17, … (80 in all) | 1003, 1006 |
| de | GetSponsorship | `/de/v1/sponsorship/get` | 4, 13, 31, 61, 704, 707, 1006 | 11, 12, 14, 15 | 1006 |
| de | ListSponsorships | `/de/v1/sponsorship/list` | 4, 13, 1006 | 10, 12, 15 | 1006 |
| di | Params | `/di/v1/params` | 314, 501, 502, 801, 950, 1000 | 1, 3, 4, 5, 6, 9, 11, 14, 15, 16, 17, 20, … (37 in all) | 1000 |
| di | GetDigest | `/di/v1/get` | 34, 318, 501, 502, 503, 704, 740, 747, 1007 | – | 1007 |
| ec | Params | `/ec/v1/params` | 20, 21, 60, 61, 64, 65, 314, 950, 1000 | 1, 3, 4, 5, 6, 9, 11, 14, 15, 16, 17, 30, … (34 in all) | 64, 1000 |
| ec | GetEcosystem | `/ec/v1/get` | 20, 21, 22, 23, 24, 25, 41, 60, 62, 63, 64, 102, 1002, 1003 | 2, 3, 26, 33, 40, 42, 46, 202, 208, 314, 320, 401, … (41 in all) | 1002 |
| gf | Params | `/gf/v1/params` | 3, 4, 5, 8, 26, 40, 41, 42, 43, 44, 45, 46, 63, 64, 314, 316, 714, 802, 950, 1000, 1001, 1002, 1003 | 1, 6, 7, 9, 10, 11, 12, 13, 14, 15, 16, 17, … (83 in all) | 1000 |
| gf | GetGovernanceFrameworkVersion | `/gf/v1/get` | 3, 26, 40, 41, 44, 45, 1000, 1003 | 21, 22, 25 | 1003 |
| gf | GetEcosystemAcceptance | `/gf/v1/acceptance` | 26, 42, 1003 | – | 1003 |
| poa | Council | `/poa/v1/council` | 802, 950, 960, 1000 | 1, 3, 4, 5, 6, 9, 11, 14, 15, 16, 17, 20, … (49 in all) | 1000 |
| td | Params | `/td/v1/params` | 314, 401, 402, 403, 601, 702, 801, 802, 901, 902, 903, 950, 960, 1000 | 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, … (97 in all) | 1000 |
| td | GetTrustDeposit | `/td/v1/get` | 401, 403, 706, 715, 1008 | 744, 746 | 1008 |
| td | GetParticipationTrustDeposit | `/td/v1/deposit/get` | 401, 702, 703, 745, 1008 | 701, 706, 708, 709, 710, 711, 712, 714, 740, 741, 744, 746, … (13 in all) | 1008 |
| td | GetEcosystemBar | `/td/v1/bar/get` | 703, 1008 | 744, 745, 747 | 1008 |
| td | GetNetworkGasPrice | `/td/v1/gas-price` | 401, 402, 403, 801, 802, 950, 960, 1000 | 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, … (96 in all) | 1000 |
| vs | Params | `/vs/v1/params` | 30, 31, 32, 33, 34, 35, 36, 37, 62, 314, 950, 1000 | 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, … (97 in all) | 1000 |
| vs | GetVerifiableService | `/vs/v1/get` | 4, 5, 6, 7, 14, 30, 31, 32, 33, 34, 35, 319, 704, 1009 | 1, 20, 23, 62, 102, 202, 713, 740, 741, 743, 745, 746, … (13 in all) | 1001, 1009 |
| vs | ListVerifiableServices | `/vs/v1/list` | 30, 32, 35, 1009 | – | 1009 |
| xr | Params | `/xr/v1/params` | 314, 950, 1000 | – | 1000 |
| xr | GetExchangeRate | `/xr/v1/get` | 37, 66, 401, 601, 602, 603, 702, 741, 801, 902, 903, 1000, 1008, 1010 | 403, 706, 740, 744, 745, 746, 747 | 1010 |
| xr | GetPrice | `/xr/v1/price` | 601, 602, 603, 1010 | 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, … (105 in all) | 1010 |

## Other paths the journeys drive

| What | Journeys |
|---|---|
| End-of-block expiry sweeps: `expire_accreditation` | 701, 708 (and 709 through the expiry queue) |
| End-of-block expiry sweeps: `expire_digest` | 501 |
| Epoch boundary (`close_epoch`, DIST-1 `pay_validator`, burn of the residual, Trust Unit Index steps 3–5, network gas price recomputed within its clamp) | 901, 902, 903, 904 |
| Network fees: NET-FEE-1 gas price, NET-FEE-2 required fee, NET-FEE-3 gas caps of fee-granted transactions, fee routed to the distribution pool | 801, 802, 16 (sponsored fees), 317 and 319 (delegate and VS account allowances) |
| Group proposals (`cosmos.group.v1` Submit Proposal, Vote, Exec) as the corporation path and the council path | 110 journeys (every corporation proposal and council decision) |
| `cosmos.group.v1.MsgCreateGroupWithPolicy` of a group that is no corporation (AUTHZ-CHECK-5, Set Sponsor) | 10, 11, 110 |
| `cosmos.group.v1.MsgUpdateGroupMetadata` / `MsgUpdateGroupPolicyMetadata` | 5 |
| x/authz `MsgGrant` / `MsgExec` (refused paths: a corporation grants none, no exec carries a VPR message) | 4, 11, 318 |
| x/feegrant `MsgGrantAllowance` outside x/de (slot ownership, plain allowances, gas caps) | 11, 16, 802 |
| bank `MsgSend` (funding, and through proposals to move a corporation's funds) | 106 journeys |

## Flags

- **Every one of the 58 messages and of the 33 query RPCs is exercised by at least one journey that tests it.**
  `proto/verana/*/v1/query.proto` declares 33 query RPCs besides Holds (x/ds has no query service, and the spec
  has no MOD-DS-QRY); the `/cs/v1/js/{id}` route is the hand-written REST handler of `RenderJsonSchema`
  (`app/app.go:509`), counted with that RPC.
- **Every Update Module Parameters executes successfully**, co, de, di and ec included since each owns a creation
  fee or a period: journeys 9 (co), 65 (ec) and 36 (de, with vs) change it and restore it, 950 changes every
  module's at once through the council, and 314 asserts each refused through a delegate.
- **Every query is called over REST as well as gRPC**: journey 1000 calls each module's `/<mod>/v1/params`
  route (built from the module name), the other qry journeys the remaining routes, and each REST answer is
  compared field by field with the gRPC answer at the same height (`lib.QrySameAsGRPC`).
- **Only a few journeys** test: xr Update Module Parameters (950), xr Rescale Exchange Rate (601), poa Add
  Validator, Remove Validator and Self Remove Validator (960 alone), di Update Module Parameters (950), ac Update
  Module Parameters (714, 950), co Update Module Parameters (9, 950), gf Get Ecosystem Acceptance (26, 42, 1003),
  de List Delegate Authorizations (313, 315, 1006).

## Not covered

What the journeys leave out, from the areas' own notes (`docs/journeys/<area>.md`), checked against the code:

- **Chain-level.** Genesis export and import (no journey halts and restarts the chain): the gf genesis rules
  (`ngf_acceptance_deadline` null, `accepted_ngf_version` 1 for genesis corporations) beyond the first network
  version, the genesis-time check of `app/verifiable_service.go`, the epoch state after export/import, and
  catch-up of missed epoch boundaries after a halt. A second signing validator: DIST-1 pro-rated across
  validators, membership changes within an epoch, jailing, Add Validator for a seat with delegations, and the
  `max_validators` bound. The rejection at block execution of a transaction paying below the required fee
  (a client only sees admission).
- **Exchange rates.** The genesis rate expired (as opposed to disabled, which 37, 66 and 903 cover) for Create
  Corporation, Register Verifiable Service and Create Ecosystem; a mint refused while the genesis rate is
  disabled (903 checks Repay Slash, which reads the same price); `ibc/` denoms in Create Exchange Rate (no IBC
  trace on a local chain); `twap_window` is checked only as a parameter.
- **Accreditations and exchanges.** The two-entries-per-validator bound of MOD-AC-MSG-1-2-4 on Start Onboarding
  (exercised on Self Create, 710); an entry or digest due but not yet swept (the sweep runs in the block that
  reaches the time); BAR-CHECK-1's Withdraw exemption for a corporation barred in one ecosystem (only a
  network bar, 715, and a lapsed acceptance, 714); a slash by a grantor two levels up, and of a validated entry
  whose window has not opened; FUND-CHECK with a sponsor for exchanges (VUA reward to the sponsor of a sponsored
  issuer, a sponsorship whose types exclude an exchange, a sponsor paying Case B coin fees); a Case B shortfall
  in the pricing coin; rounding between per-beneficiary and batched mints (exact at the genesis price); the
  AUTHZ-CHECK-3 step 5 cycle reset for an exchange's VS account (covered for Store Digest in 33 and 319).
- **Delegation.** AUTHZ-CHECK-3 step 1 (inactive primary entry) through a VS account (the messages that take a
  primary entry refuse it in their own checks first); x/authz paths for governance-signed messages (every VPR message is refused through an x/authz exec); two
  delegates of one corporation in the same block.
- **Governance frameworks.** A sponsor paying a delegate's Accept Corporation Governance Framework fee; GF-CHECK-1
  on Set Sponsor, Grant/Revoke Sponsorship and Update Corporation beyond journey 44.
- **Corporations.** Grant Sponsorship on a periodic sponsorship whose cycle has ended (the node resets the cycle
  before the raise-only checks; an open spec question, deliberately not asserted).
- **Queries.** The default page of 64 is checked for List Delegate Authorizations only; network-level values never set by the query journeys (a non-empty `validators_without_seat`); Find
  Beneficiaries with a future entry or with `vua_reward_rate` set. The `network_gas_price_native` formula is
  checked in every epoch (801: in epoch 0 against the genesis rate while it has not moved; later against the
  boundary block that set the price, its target from `network_gas_price` and the rate at that block, clamped to
  half and twice the ending price), except when the node no longer serves the state of that block.
- **Asserted neither way** (the node refuses, the spec is silent): sub-second durations and timestamps,
  upper-case `exchange_id`, a JSON Schema `pattern` that is not a valid regular expression (accepted), an
  `ftp://` doc URL.
- **Networks.** No run on devnet or testnet: on 2026-12-09 both serve v0.10.8 (v4), and the harness stops before
  any journey (`network gas price of vna-devnet-1, which a v5 node serves`). The full suite
  (`.github/workflows/harness-full.yml`) runs nightly, on demand and on pull requests labelled `full-harness`;
  pull requests and pushes to `main` run the smoke set (`test-harness` in `ci.yml`).
