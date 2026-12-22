# Verana Test Harness Journey Suite

## 1. Scope

Every v5 module except POA has journeys: CO, GF, EC, VS, CS, DE, TD, AC, DI, XR, DS, and the network fees.
Sections 2 to 6 describe the corporation and ecosystem journeys (J001–J025, J101–J102); section 7
lists the journeys built on the shared fixtures of section 8.

No journey sends these messages; app and keeper tests cover them:

- `poa` `MsgAddValidator`, `MsgRemoveValidator` and `MsgSelfRemoveValidator`: they need more than one node,
  and CI runs one (`app/council_test.go`, `app/group_path_test.go`, `x/poa/keeper`).
- The council's `MsgUpdateParams` of `ac`, `cs`, `td` and `xr` (`app/group_path_test.go` and each module's
  `msg_update_params_test.go`), including a new `tu_decay_rate`, which td stores as the pending rate
  (`app/params_proposal_test.go`). Journeys send only those of `gf`, `vs` and `ds`.
- `MsgUpdateParams` of `co` and `ec`, which is always refused (`x/co/keeper`, `x/ec/keeper`).
- The group messages `MsgUpdateGroupMembers` and `MsgWithdrawProposal` (`app/council_test.go`,
  `app/exchange_fee_test.go`).

---

## 2. Data Models (proto-derived)

### Corporation (x/co)
```
id                      uint64
policy_address          string     // group policy address; signs all delegable msgs
created                 Timestamp
language                string     // BCP-47, max 17 chars
active_version          uint32     // starts at 1
sponsor_corporation_id  uint64     // elected sponsor, 0 when none
accepted_ngf_version    uint32     // network framework version accepted
acceptance_deadline     Timestamp  // grace of the delegates after a framework activation
vs_id                   uint64     // the corporation's own service entry, which holds its VID
```

### GovernanceFrameworkVersion (x/gf)
```
id               uint64
ecosystem_id     uint64   // set when subject is Ecosystem; null when subject is Corporation
corporation_id   uint64   // set when subject is Corporation; null when subject is Ecosystem
created          Timestamp
version          uint32
active_since     Timestamp  // null until IncreaseActiveGFV promotes this version
```

### GovernanceFrameworkDocument (x/gf)
```
id               uint64
gfv_id           uint64
created          Timestamp
language         string   // BCP-47
url              string
digest_sri       string
```

### Ecosystem (x/ec)
```
id                   uint64
vs_id                uint64     // service entry of the controller corporation, which holds the VID
created              Timestamp
archived             bool       // false at creation
language             string     // BCP-47, max 17 chars
active_version       uint32     // starts at 1
acceptance_deadline  Timestamp  // grace of the corporations acting in it after an activation
```

### DelegateAuthorization (x/de)
```
corporation_id        uint64   // key
delegate              string   // key, grantee account
msg_types             []MsgType
expiration            Timestamp (optional)
spend_limit           []Coin (optional)
remaining_spend       []Coin
period                Duration (optional)
accepted_cgf_version  uint32   // 0 until the delegate accepts
```

---

## 3. Account Fixtures

All accounts are derived from deterministic mnemonics so runs are reproducible.
Prefix: `verana` (address encoder).

### Corp A — primary test corporation (used by J001–J006)
| Role | Name in harness | Purpose |
|------|----------------|---------|
| Group admin | `co_admin` | Creates the corporation, submits group proposals |
| Group member 1 | `co_member1` | Votes on group proposals |
| Group member 2 | `co_member2` | Votes on group proposals |
| Delegate | `co_delegate` | Executes delegable messages on behalf of Corp A |

Decision policy: ThresholdDecisionPolicy, threshold = 2 of 3 members (weight 1 each), voting_period = 30s.

### Corp B — secondary corporation (used by J101–J102, existing journeys)
| Role | Name in harness | Purpose |
|------|----------------|---------|
| Group admin | `ec_admin` | Creates Corp B |
| Group member 1 | `ec_member1` | Votes |
| Group member 2 | `ec_member2` | Votes |
| Delegate | `ec_delegate` | Executes delegable messages on behalf of Corp B |

### Corp C — adversary (used for cross-corp negative tests)
| Role | Name in harness |
|------|----------------|
| Group admin | `corp_c_admin` |
| Delegate | `corp_c_delegate` |

Corp C is created at the start of J003 (the first journey that needs a VID conflict test). Corp C creation uses `MsgCreateCorporation` signed by `corp_c_admin` with a fresh VID. Corp C does NOT need a bootstrap delegate authz for the purposes of the journeys below (it is used only as an adversary whose VID or ecosystem id is referenced in negative tests).

### System accounts
| Name | Address | Role |
|------|---------|------|
| cooluser | verana16mzeyu9l6kua2cdg9x0jk5g6e7h0kk8q6uadu4 | Funded faucet in genesis |

---

## 4. Balance Requirements

All funded accounts must hold **at least 50 VNA (50_000_000 uvna)** before any journey starts.

Per-transaction fee: ~750_000 uvna (gas auto, 1.5x adjustment). Each account must have enough for all transactions it signs in a journey. Accounts using feegrant need 0 uvna for message fees but still need the base tx fee from their own balance if feegrant does not cover it — default setup grants feegrant so alice_delegate pays 0.

Corp policy addresses must hold **≥ 5 VNA** to:
- Cover feegrant spend for the delegate
- Survive multi-step journeys without draining

---

## 5. Transaction Dependency Graph

```
[funded accounts]
       │
       ▼
  J001: CreateCorporation (Corp A)
       │
       ▼
  J002: Bootstrap DelegateAuthorization (Corp A → co_delegate)
       │
       ├──▶ J003: UpdateCorporation
       │
       ├──▶ J004: Corp CGF – AddGFDocument (v2, no ecosystem_id)
       │         │
       │         └──▶ J005: Corp CGF – IncreaseActiveGFV (v1→v2)
       │
       ├──▶ J006: CO + GF Queries (GetCorporation, GetGFV, ListGFVs)
       │
       ├──▶ J020: CreateEcosystem
       │         │
       │         ├──▶ J021: EC GF – AddGFDocument (v2, ecosystem_id set)
       │         │         │
       │         │         └──▶ J022: EC GF – IncreaseActiveGFV (v1→v2)
       │         │
       │         ├──▶ J023: UpdateEcosystem (service entry move)
       │         │
       │         ├──▶ J024: ArchiveEcosystem + Unarchive
       │         │
       │         └──▶ J025: EC Queries (GetEcosystem)
       │
       └──▶ J007: RevokeDelegateAuthorization (cleanup)

[Corp B accounts funded]
       │
       ▼
  J101: Corp B setup (EC group + authz)
       │
       ▼
  J102: EC + GF authz operations
```

J201–J202 (credential schemas with delegate authorization) follow the same pattern as J101–J102. The
journeys of section 7 build their own corporations and depend on no other journey.

---

## 6. Journey Catalog

---

### J001 — CreateCorporation (Corp A)

**Spec**: MOD-CO-MSG-1  
**Signer**: co_admin (any funded account — no corporation required)  
**Prerequisites**: co_admin, co_member1, co_member2, co_delegate accounts funded (≥ 50 VNA each)  
**No AUTHZ-CHECK** (MOD-CO-MSG-1 is explicitly exempt per AUTHZ-CHECK-5)

#### Inputs
| Field | Value |
|-------|-------|
| signer | co_admin |
| members | [{co_admin, weight:1}, {co_member1, weight:1}, {co_member2, weight:1}] |
| decision_policy | ThresholdDecisionPolicy{threshold:2, voting_period:30s} |
| vid | "did:verana:co:corp-a" |
| language | "en" |
| doc_url | "https://corp-a.example.com/cgf-v1.pdf" |
| doc_digest_sri | "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb" |
| ngf_version | network GF version in force |

#### Expected chain state
- Corporation entry: `co.id = auto, co.policy_address = group_policy_addr, co.vs_id = vs.id, co.language = "en", co.active_version = 1, co.accepted_ngf_version = ngf_version, co.created = block_time`
- VerifiableService entry: `vs.vid = "did:verana:co:corp-a", vs.corporation_id = co.id`, registration deposit paid by the signer
- GovernanceFrameworkVersion: `gfv.version = 1, gfv.corporation_id = co.id, gfv.ecosystem_id = null, gfv.active_since = block_time`
- GovernanceFrameworkDocument: `gfd.gfv_id = gfv.id, gfd.language = "en", gfd.url = doc_url`

#### Verification
- Query GetCorporation by co.id → assert all fields
- Query GetGFV by gfv.id → assert version=1, active_since set
- Confirm `create_corporation` event emitted with correct attributes

#### Saves to J001.json
`corp_a_id, corp_a_policy_addr, corp_a_group_id, co_admin_addr, co_member1_addr, co_member2_addr, co_delegate_addr`

---

### J002 — Bootstrap DelegateAuthorization (Corp A → co_delegate)

**Spec**: MOD-DE-MSG-3  
**Mechanism**: Group proposal (co_admin submits, co_admin + co_member1 vote YES, MsgExec runs with group policy as signer)  
**Prerequisites**: J001 complete; co_delegate funded (≥ 5 VNA); corp_a_policy_addr funded (≥ 5 VNA for feegrant)

#### Why group proposal
On first authorization, no DelegateAuthorization exists yet. The corporation executes GrantDelegateAuthorization via x/group MsgExec. When x/group runs a proposal, the inner message signers are replaced by the group_policy_address (the executor). The implementation must allow the group_policy_address to pass AUTHZ-CHECK when it acts as its own delegate — this is the bootstrap path used in existing journeys (lib.GrantDelegateAuthorizationViaGroup). Verify at implementation time by reading x/de/keeper/msg_grant_delegate_authorization.go to confirm the self-authorization check.

#### Inputs
| Field | Value |
|-------|-------|
| corporation | corp_a_policy_addr (from J001) |
| delegate | corp_a_policy_addr (self — bootstrap) |
| grantee | co_delegate_addr |
| msg_types | [MsgUpdateCorporation, MsgAddGFD, MsgIncreaseActiveGFV, MsgCreateEcosystem, MsgUpdateEcosystem, MsgArchiveEcosystem, MsgGrantDelegateAuthorization, MsgRevokeDelegateAuthorization] |
| feegrant_spend_limit | set |
| expiration | (unset — no expiry) |

#### Expected chain state
- DelegateAuthorization: `authz.corporation_id = corp_a_id, authz.delegate = co_delegate_addr, authz.msg_types = above`
- FeeGrant: `fg.grantor_corporation_id = corp_a_id, fg.grantee = co_delegate_addr`

#### Verification
- Query ListDelegateAuthorizations(corporation_id=corp_a_id) → find co_delegate entry
- Confirm feegrant by querying x/feegrant

#### Saves to J002.json
`corporation_id`, `delegate`

---

### J003 — UpdateCorporation

**Spec**: MOD-CO-MSG-2  
**Signer**: corporation = corp_a_policy_addr, delegate = co_delegate  
**Prerequisites**: J001, J002  
**AUTHZ-CHECK**: Must pass for (corp_a, co_delegate, MsgUpdateCorporation)

#### Test steps

**Step 1 — Happy path: move to another own entry**
| Field | Value |
|-------|-------|
| corporation | corp_a_policy_addr |
| delegate | co_delegate_addr |
| vs_id | a second entry of corp_a |

Expected: co.vs_id updated, `update_corporation` event emitted.

**Step 2 — No-op: same vs_id**
Send UpdateCorporation with the current vs_id.  
Expected: succeeds, nothing changes, no event.

**Step 3 — Entry of another corporation**
Send UpdateCorporation(corp_a, co_delegate, vs_id = an entry of corp_c).  
Expected: abort with ErrVerifiableServiceNotOwned.

**Step 4 — Wrong delegate (unauthorized)**
Send UpdateCorporation(corp_a, corp_c_delegate_addr, ...).  
Expected: abort with authorization error (AUTHZ-CHECK-1 fails).

#### Verification
- After Step 1: GetCorporation → assert vs_id = the second entry
- After Step 2: GetCorporation → assert vs_id unchanged

---

### J004 — Corp CGF: AddGovernanceFrameworkDocument (version 2, corporation subject)

**Spec**: MOD-GF-MSG-1 (ecosystem_id = null → subject is Corporation)  
**Signer**: corporation = corp_a_policy_addr, delegate = co_delegate  
**Prerequisites**: J001, J002  
**AUTHZ-CHECK**: Must pass for (corp_a, co_delegate, MsgAddGFD)

#### Key spec rule
`version` MUST be greater than `subject.active_version` (currently 1). Must be exactly `max_existing_version + 1` or refer to an already-existing GFV. First call: version = 2.

#### Test steps

**Step 1 — Happy path: add v2 document**
| Field | Value |
|-------|-------|
| corporation | corp_a_policy_addr |
| delegate | co_delegate_addr |
| ecosystem_id | (not set) |
| doc_language | "en" |
| doc_url | "https://corp-a.example.com/cgf-v2.pdf" |
| doc_digest_sri | "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb" |
| version | 2 |

Expected: GFV(v2, corp_id=corp_a_id, ecosystem_id=null) created; GFD created for it; `add_governance_framework_document` event emitted.

**Step 2 — Replace same-language doc for same version**
Send again with doc_url = "https://corp-a.example.com/cgf-v2-updated.pdf", version = 2.  
Expected: existing GFD for (gfv_id, language="en") is UPDATED in place (no new GFD created).

**Step 3 — Add second language for same version**
Send version=2, doc_language="fr", doc_url = "https://corp-a.example.com/cgf-v2-fr.pdf".  
Expected: second GFD created under the same GFV(v2).

**Step 4 — Attempt to modify active version (version=1)**
Send version = 1 (active version).  
Expected: abort — spec MOD-GF-MSG-1-2-1 states "version MUST be greater than subject.active_version".

**Step 5 — Attempt to skip a version (version=3 when max=2)**
Send version = 3 (no existing GFV at v2+1=3, and 3 ≠ max+1=3... wait: if v2 already exists, max is 2, so v3 = max+1 is allowed). Instead test version=4 when only v2 exists: expected abort since 4 ≠ 2+1 and no GFV at v4 exists.

**Step 5 — Wrong ecosystem_id (not owned by corp)**
Send ecosystem_id = <ecosystem owned by Corp C>.  
Expected: abort with authorization error.

#### Verification
- GetGFV(gfv_id) → assert version=2, active_since=null (not yet promoted)
- ListGFVs(corporation_id=corp_a_id) → 2 entries (v1, v2)

#### Saves to J004.json
`corp_a_gfv2_id`

---

### J005 — Corp CGF: IncreaseActiveGovernanceFrameworkVersion (v1 → v2)

**Spec**: MOD-GF-MSG-2 (ecosystem_id = null → subject is Corporation)  
**Signer**: corporation = corp_a_policy_addr, delegate = co_delegate  
**Prerequisites**: J001, J002, J004 (GFV v2 with at least one GFD in subject.language must exist)  
**AUTHZ-CHECK**: Must pass for (corp_a, co_delegate, MsgIncreaseActiveGFV)

#### Key spec rules
- GFV at `active_version + 1` must exist.
- A GFD for `gfv.id` with `language = subject.language` ("en") MUST exist. If no default-language document exists for the next version, abort.

#### Test steps

**Step 1 — Happy path: promote v2**
| Field | Value |
|-------|-------|
| corporation | corp_a_policy_addr |
| delegate | co_delegate_addr |
| ecosystem_id | (not set) |

Expected: corp.active_version bumped 1→2; gfv(v2).active_since set to block_time; `increase_active_governance_framework_version` event emitted.

**Step 2 — Attempt to promote again (no v3 exists)**
Send IncreaseActiveGFV again immediately.  
Expected: abort — no GFV at active_version+1 (3) exists.

**Step 3 — Missing default-language document**
Precondition: add GFV v3 with only "fr" document (not "en").  
Send IncreaseActiveGFV.  
Expected: abort — no GFD for gfv(v3) with language = "en" exists.

#### Verification
- GetCorporation → assert active_version = 2, modified > prior
- GetGFV(gfv2_id) → assert active_since is set

---

### J006 — CO + GF Queries

**Spec**: MOD-CO-QRY-1, MOD-GF-QRY-1, MOD-GF-QRY-2  
**Prerequisites**: J001, J004, J005 (need both corporations and multiple versions)

#### MOD-CO-QRY-1: GetCorporation
- `GetCorporation(id=corp_a_id, active_gf_only=false, preferred_language="")` → returns all GFVs and all GFDs
- `GetCorporation(id=corp_a_id, active_gf_only=true, preferred_language="en")` → returns only active version GFV + one GFD per version
- `GetCorporation(id=99999)` → not found error

#### MOD-GF-QRY-1: GetGFV
- `GetGFV(id=corp_a_gfv2_id, preferred_language="en")` → returns GFV with one GFD
- `GetGFV(id=corp_a_gfv2_id, preferred_language="fr")` → returns GFV with French GFD
- `GetGFV(id=99999)` → not found error

#### MOD-GF-QRY-2: ListGFVs
- `ListGFVs(corporation_id=corp_a_id)` → both GFVs, ordered by version asc
- `ListGFVs(corporation_id=corp_a_id, active_only=true)` → only GFV at active_version (2)
- `ListGFVs(ecosystem_id=ec_alpha_id)` → ecosystem's GFVs, ordered by version asc
- `ListGFVs(ecosystem_id=X, corporation_id=Y)` → error (both set — exactly one must be set)
- `ListGFVs(ecosystem_id=0, corporation_id=0)` → error (neither set — exactly one must be set)

---

### J007 — RevokeDelegateAuthorization

**Spec**: MOD-DE-MSG-4  
**Signer**: corporation = corp_a_policy_addr, delegate = co_delegate  
**Prerequisites**: J001, J002  
**AUTHZ-CHECK**: Must pass for (corp_a, co_delegate, MsgRevokeDelegateAuthorization)  
**Note**: Run LAST in Corp A sequence — revocation removes co_delegate's ability to act.

#### Inputs
| Field | Value |
|-------|-------|
| corporation | corp_a_policy_addr |
| delegate | co_delegate_addr |
| grantee | co_delegate_addr |

#### Expected chain state
- DelegateAuthorization for (corp_a_id, co_delegate_addr) deleted
- FeeGrant for (corp_a_id, co_delegate_addr) revoked

#### Verification
- ListDelegateAuthorizations(corporation_id=corp_a_id) → no entry for co_delegate
- Subsequent delegable message from co_delegate → AUTHZ-CHECK-1 fails

---

### J020 — CreateEcosystem

**Spec**: MOD-EC-MSG-1  
**Signer**: corporation = corp_a_policy_addr, delegate = co_delegate  
**Prerequisites**: J001, J002  
**AUTHZ-CHECK**: Must pass for (corp_a, co_delegate, MsgCreateEcosystem)

#### Test steps

**Step 1 — Unauthorized caller**
A delegate without the message type sends CreateEcosystem. Expected: abort (AUTHZ-CHECK-1).

**Step 2 — Happy path**
The authorized delegate registers a service entry for a fresh VID and creates ec-alpha on it (`vs_id`,
language "en", document URL and SRI). Expected: the ecosystem with `active_version` 1, its version 1
active, event `create_ecosystem`.

**Step 3 — Get Ecosystem**
Expected: the ecosystem resolves to the VID of its service entry.

#### Saves to J020.json
`ec_alpha_id, ec_alpha_gfv1_id`

---

### J021 — Ecosystem GF: AddGovernanceFrameworkDocument (version 2, ecosystem subject)

**Spec**: MOD-GF-MSG-1 (ecosystem_id set → subject is Ecosystem)  
**Signer**: corporation = corp_a_policy_addr, delegate = co_delegate  
**Prerequisites**: J001, J002, J020  
**AUTHZ-CHECK**: Must pass for (corp_a, co_delegate, MsgAddGFD)

#### Key spec rules (same as J004 but subject is ecosystem)
- `ecosystem_id` must be set and owned by corp_a
- `version` must be > ec.active_version (currently 1); first new version = 2
- GFV with version = max+1 is auto-created if it does not yet exist

#### Test steps

**Step 1 — Happy path: add v2 document for ecosystem**
| Field | Value |
|-------|-------|
| corporation | corp_a_policy_addr |
| delegate | co_delegate_addr |
| ecosystem_id | ec_alpha_id (from J020) |
| doc_language | "en" |
| doc_url | "https://corp-a.example.com/ec-gf-v2.pdf" |
| doc_digest_sri | "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb" |
| version | 2 |

Expected: GFV(v2, ecosystem_id=ec_alpha_id, corporation_id=null) created; GFD created.

**Step 2 — ecosystem_id owned by different corp**
Send with ecosystem_id = <ecosystem owned by Corp C>.  
Expected: abort (subject.corporation_id ≠ co.id).

**Step 3 — version ≤ active_version**
Send version = 1 (active version).  
Expected: abort (spec: version MUST be greater than subject.active_version).

**Step 4 — skip a version (gap in version sequence)**
After GFV(v2) exists for ec_alpha, send version = 4 (skipping v3).  
Expected: abort — spec: version must equal existing GFV version OR exactly max_existing_version + 1. v4 ≠ v2+1=3 and no GFV(v4) exists.

#### Saves to J021.json
`ec_alpha_gfv2_id`

---

### J022 — Ecosystem GF: IncreaseActiveGovernanceFrameworkVersion (v1 → v2)

**Spec**: MOD-GF-MSG-2 (ecosystem_id set → subject is Ecosystem)  
**Signer**: corporation = corp_a_policy_addr, delegate = co_delegate  
**Prerequisites**: J001, J002, J020, J021  
**AUTHZ-CHECK**: Must pass for (corp_a, co_delegate, MsgIncreaseActiveGFV)

#### Test steps

**Step 1 — Happy path**
| Field | Value |
|-------|-------|
| corporation | corp_a_policy_addr |
| delegate | co_delegate_addr |
| ecosystem_id | ec_alpha_id |

Expected: ec.active_version bumped 1→2; ec.acceptance_deadline set; gfv(v2).active_since set.

**Step 2 — No next version exists**
Send again after Step 1 (no v3 GFV).  
Expected: abort (no GFV at active_version+1).

**Step 3 — Next version exists but missing default-language GFD**
Setup: call MsgAddGFD(ecosystem_id=ec_alpha_id, version=3, doc_language="fr", doc_url=..., doc_digest_sri=...) to create GFV(v3) with only a French document.  
Send IncreaseActiveGFV(ecosystem_id=ec_alpha_id).  
Expected: abort — spec MOD-GF-MSG-2-2-1: "Find a GovernanceFrameworkDocument gfd for gfd.gfv_id = gfv.id and gfd.language = subject.language. If no document is found, transaction MUST abort." ec.language = "en", no "en" GFD exists for v3.

#### Verification
- GetEcosystem(ec_alpha_id) → assert active_version=2, acceptance_deadline set
- GetGFV(ec_alpha_gfv2_id) → assert active_since set

---

### J023 — UpdateEcosystem (service entry move)

**Spec**: MOD-EC-MSG-2  
**Signer**: corporation = corp_a_policy_addr, delegate = co_delegate  
**Prerequisites**: J001, J020  

#### Test steps

**Step 1 — Unauthorized caller**: expected abort (AUTHZ-CHECK-1).

**Step 2 — Happy path**: the delegate moves ec-alpha to a service entry of a fresh VID (`vs_id`).
Expected: event `update_ecosystem`.

**Step 3 — Get Ecosystem**: the ecosystem resolves to the new VID.

**Step 4 — Former VID**: the ecosystem no longer resolves to the former VID.

---

### J024 — ArchiveEcosystem and Unarchive

**Spec**: MOD-EC-MSG-3  
**Signer**: corporation = corp_a_policy_addr, delegate = co_delegate  
**Prerequisites**: J001, J002, J020  
**AUTHZ-CHECK**: Must pass for (corp_a, co_delegate, MsgArchiveEcosystem)

#### Test steps

**Step 1 — Happy path: archive**
| Field | Value |
|-------|-------|
| corporation | corp_a_policy_addr |
| delegate | co_delegate_addr |
| id | ec_alpha_id |
| archive | true |

Expected: ec.archived=true, `archive_ecosystem` event with ecosystem_id.

**Step 2 — Idempotency abort: archive already archived**
Send archive=true again.  
Expected: abort ErrAlreadyInTargetArchiveState.

**Step 3 — Happy path: unarchive**
Send archive=false.  
Expected: ec.archived=false, `archive_ecosystem` event with ecosystem_id.

**Step 4 — Idempotency abort: unarchive already unarchived**
Send archive=false again.  
Expected: abort ErrAlreadyInTargetArchiveState.

**Step 5 — Wrong corporation**
Send with corporation = corp_b_policy_addr.  
Expected: abort ErrUnauthorizedDelegate.

---

### J025 — EC Queries

**Spec**: MOD-EC-QRY-1 (List Ecosystems is void)  
**Prerequisites**: J020, J021, J022

#### MOD-EC-QRY-1: GetEcosystem
- `GetEcosystem(id=ec_alpha_id, active_gf_only=false, preferred_language="")` → returns all GFVs and GFDs
- `GetEcosystem(id=ec_alpha_id, active_gf_only=true, preferred_language="en")` → only active GFV (v2) with one GFD
- `GetEcosystem(id=99999)` → not found error

---

### J101 — Corp B Setup

**Spec**: MOD-CO-MSG-1, MOD-DE-MSG-3 (bootstrap)  
**Accounts**: ec_admin, ec_member1, ec_member2, ec_delegate (Corp B)

Same structure as J001+J002, with Corp B accounts.

**Steps**:
1. Create/recover ec_admin, ec_member1, ec_member2, ec_delegate from mnemonics
2. Fund all accounts (50 VNA each) from cooluser
3. CreateCorporation (Corp B) via ec_admin
4. Fund Corp B policy_address (5 VNA)
5. Bootstrap DelegateAuthorization via group proposal for ec_delegate
6. Save: corp_b_policy_addr, corp_b_group_id, ec_delegate_addr

---

### J102 — EC + GF Authz Operations

**Spec**: MOD-EC-MSG-1/2/3, MOD-GF-MSG-1/2  
**Accounts**: Corp B (from J101)  
**Pattern**: For each operation: (a) attempt without auth → expect failure, (b) grant auth, (c) attempt with auth → expect success

#### Operations tested (each with fail-then-pass)
1. CreateEcosystem (MsgCreateEcosystem)
2. AddGFDocument for ecosystem (MsgAddGFD with ecosystem_id set)
3. IncreaseActiveGFVersion for ecosystem (MsgIncreaseActiveGFV with ecosystem_id set)
4. UpdateEcosystem (MsgUpdateEcosystem)
5. ArchiveEcosystem (MsgArchiveEcosystem) — includes archive+unarchive+idempotency

---

## 7. v5 Journeys

Each journey builds its own corporations through the fixtures of section 8, so it runs alone on any
chain started by `scripts/setup_primary_validator.sh`.

| ID | Journey | What it verifies |
|----|---------|------------------|
| J004 | co_sponsorship | Create Corporation with a VS account configuration (entry, budget, fee allowance); Grant Sponsorship refused to a delegate and to itself, raise-only re-grant; Set Sponsor refused without a sponsorship, to itself, outside a proposal, through x/authz and in another corporation's proposal; the sponsor pays a registration deposit from the sponsorship spend; clearing the sponsor; Revoke Sponsorship by a delegate clears the election |
| J026 | gf_acceptance | GF-CHECK-3: acting in an ecosystem needs its active version, a former acceptance holds within the grace only; GF-CHECK-2: a delegate needs the active version of its corporation's framework; GF-CHECK-1: the council activates a network framework version, corporations act within its grace and are refused after the stored deadline until they accept; versions other than the active one refused; grace below `gf_acceptance_grace_min` refused |
| J030 | vs_services | Register Verifiable Service with a VS account (deposit, events, budget, fee allowance, list by VS account, lookup by VID); the VS account acts for its own service and message types only; refused VID, policy address, delegate and VS account roles; Update moves and clears the configuration; Rotate Verifiable Identifier refused outside a proposal, by the corporation within `vid_rotation_max_transition` |
| J313 | de_grants | Grant Delegate Authorization through a proposal; the delegate needs its governance framework acceptance; operation spend limit consumed and exceeded; fee spend limit realizes and a re-grant revokes the fee allowance; own policy address and unspecified type refused; list; Revoke Delegate Authorization by the delegate |
| J401 | td_slash_repay | Council network slash (refused to a corporation), the debt bars registrations; Repay Slash by a delegate pays debt_fiat / P rounded up and restores the slashed trust units and cost basis; slash with exclusion bars until the council lifts it |
| J501 | di_digests | Store Digest under the corporation's service (idempotent, refused under another service, in the past, of another size); Revoke Digest by the owner only, a second one a no-op; expiry sweep; an issuer's grantor, which does not control the ecosystem, revokes a digest the issuer anchored (authority set) |
| J601 | xr_exchange_rates | Council creates and enables a rate; a proposal below the threshold is rejected; feeder authorization, updates within `max_deviation_bps`, Get Price, revocation; state changes reserved to the council |
| J701 | ac_accreditations | Root accreditations: one current root and one successor, no overlap, controller only; self-created ISSUER entries within their root; Set Accreditation Effective Until; expiry sweep with its events; Revoke Accreditation |
| J702 | ac_onboarding | Start Onboarding escrows fees and deposit; Withdraw refunds and deletes; Validate pays the validator net of its deposit and mints both deposits; Renew keeps the fees; withdrawing a renewal keeps the entry; under FIAT and another coin, twice the deposit-bound value is escrowed and halved at validation, coin fees paid net of their deposit-bound portion |
| J703 | ac_slash_resolver | Trigger Resolver by the owner and by the validator's corporation, refused to others; participation slash by the controller revokes the entries and bars the corporation in the ecosystem until repaid; Set Participation Exclusion by the controller only |
| J704 | ac_exchanges | Record Credential Issuance and Presentation: root and issuer paid net of deposits, payer and VS account budget debited, trust units minted, revocable digest anchored; failure branches; FIAT deposits at Get Price; FindBeneficiaries; the VUA reward; a sponsor pays, and a fee due to a sponsored issuer is credited to its sponsor; the controller revokes an issued digest |
| J801 | network_fees | Required fee = gas × network_gas_price_native, deducted exactly whatever the declared excess; underpaid and non-native fees refused; failed transactions pay; fee-granted transactions paid by the corporation up to the gas cap; a sponsor covering fees pays |
| J901 | ds_epoch_payout | At an epoch boundary the pool pays each validator its budget pro-rated and docked by uptime, then the council and foundation budgets at Get Price, burns the residual and is left empty; then the trust unit peg declines by tu_decay_rate |

---

## 8. Fixtures

- `lib/corporation.go`: `Account` (keyring account funded from cooluser), `NewCorporation` (a 2-of-2 group
  with its service entry, a funded policy address and an authorized delegate that accepted the
  corporation's framework), `Propose` (corporation proposal executed in two transactions), `Send`
  (delegate), `CreateEcosystem`, `AcceptEcosystem`, `CreateSchema` (open onboarding, native pricing, the
  four declarations), `CreateRoot`, `RegisterService`, `Sponsor` (grant and election).
- `lib/ecosystem.go`: `NewEcosystem` (controller, ecosystem, schema and root), `NewParticipant` (a
  corporation that accepted the ecosystem's framework), `NewVSAccount`, `Digest`, `ExchangeID`.
- `lib/fees.go`: the client pays `gas × network_gas_price_native` from the gas price query;
  `BroadcastWithFee` signs with an explicit gas limit, fee and fee granter; `NativePrice` converts through Get Price.
- `lib/checks.go`: `Checks` records expectations, `Events` reads transaction and block events (`ID` fails
  on a missing id), `ErrIs` matches a refusal by the description of a registered error, `CodeIs` by the
  codespace and code of a transaction result, `Absent` reads only NotFound as absence, and `Balance`
  reads balances at a height; a failed query fails the journey.
- `lib/council.go`: `CouncilAct` passes a council proposal with every seat the keyring controls;
  `EnsureRegistrationDeposit` sets a positive service registration deposit, `NativeRegistrationDeposit` prices it.

---

## 9. Running

`scripts/run_all.sh` runs every journey. J901 needs an epoch boundary within minutes: start the chain
with `EPOCH_LENGTH=120s ./scripts/setup_primary_validator.sh`, as CI does. J702 prices a schema in the second
coin that script gives the validator.
