# Changelog

## [5.0.0](https://github.com/verana-labs/verana-node/compare/v0.10.8...v5.0.0) (2027-01-01)


### ⚠ BREAKING CHANGES

* **poa,app:** council of corporations as the sole authority, fixed native supply ([#93](https://github.com/verana-labs/verana-node/issues/93)) (#123)
* **poa,app:** council governance via x/group and proof-of-authority validator set ([#57](https://github.com/verana-labs/verana-node/issues/57)) (#60)

### Features

* **ac,td:** slash participation trust deposit, set participation exclusion and trigger resolver ([#116](https://github.com/verana-labs/verana-node/issues/116)) ([#151](https://github.com/verana-labs/verana-node/issues/151)) ([5aa7851](https://github.com/verana-labs/verana-node/commit/5aa78516a2282847735908039ca683579fc1e52d))
* **ac:** accreditation module on the service entry with deletion on end, the expiry sweep and the queries ([#112](https://github.com/verana-labs/verana-node/issues/112)) ([#150](https://github.com/verana-labs/verana-node/issues/150)) ([817820d](https://github.com/verana-labs/verana-node/commit/817820d2e9fc2bd7f6f800a9c0fb3e0c90afad08))
* **ac:** create root accreditation, self create accreditation, set accreditation effective until and revoke accreditation ([#114](https://github.com/verana-labs/verana-node/issues/114)) ([#153](https://github.com/verana-labs/verana-node/issues/153)) ([3e92ac1](https://github.com/verana-labs/verana-node/commit/3e92ac1ce9a3f8adc5d68597d7e0ba7dbd33bb57))
* **ac:** start, renew, validate and withdraw onboarding with escrow and mint at validation ([#113](https://github.com/verana-labs/verana-node/issues/113)) ([#154](https://github.com/verana-labs/verana-node/issues/154)) ([53cf5e1](https://github.com/verana-labs/verana-node/commit/53cf5e1bbeb51cd04f65cd468306e39d3b28f634))
* **co,de,gf:** one AUTHZ-CHECK-5 resolver with GF-CHECK-1, GF-CHECK-2 step and v5 VS account checks ([#126](https://github.com/verana-labs/verana-node/issues/126)) ([603db29](https://github.com/verana-labs/verana-node/commit/603db29c03f13b554a92d9f817e480fde5ad41f0))
* **cs:** credential schema declarations, presentation validity period, verifier schemas and root accreditations ([#103](https://github.com/verana-labs/verana-node/issues/103)) ([#149](https://github.com/verana-labs/verana-node/issues/149)) ([5dc7ffa](https://github.com/verana-labs/verana-node/commit/5dc7ffa861981bc573b0a0003e8547f608265080))
* **de,co:** corporation sponsorship, FUND-CHECK resolver and sponsored fee deduction ([#107](https://github.com/verana-labs/verana-node/issues/107)) ([#135](https://github.com/verana-labs/verana-node/issues/135)) ([71d5ef8](https://github.com/verana-labs/verana-node/commit/71d5ef82ef678e52f277e96789c665769cb3d905))
* **de,pp:** carry msg_types as the v5 MsgType enum instead of type URLs ([#124](https://github.com/verana-labs/verana-node/issues/124)) ([35a2b7a](https://github.com/verana-labs/verana-node/commit/35a2b7a7aecc01f6ae01a83c2139df9681c8617b))
* **de:** delegate authorizations keyed by corporation and delegate, v5 grant and revoke rules ([#104](https://github.com/verana-labs/verana-node/issues/104)) ([#136](https://github.com/verana-labs/verana-node/issues/136)) ([0b62274](https://github.com/verana-labs/verana-node/commit/0b62274439350b1764326bde8388d92fd5d0fd41))
* **de:** grant and revoke fee allowances only in an x/feegrant slot the module owns ([#105](https://github.com/verana-labs/verana-node/issues/105)) ([#132](https://github.com/verana-labs/verana-node/issues/132)) ([97d635e](https://github.com/verana-labs/verana-node/commit/97d635e30db76d9f0d876c1674ac5ba29ec5fa1d))
* **di:** digests keyed by raw bytes under a service entry, with expiry, Store Digest paths and Revoke Digest ([#117](https://github.com/verana-labs/verana-node/issues/117)) ([#152](https://github.com/verana-labs/verana-node/issues/152)) ([0e4f320](https://github.com/verana-labs/verana-node/commit/0e4f3205295cbdf5a34ebfb2b22731f82a13b111))
* **ec:** ecosystems on a verifiable service entry with the creation deposit and identifier change ([#101](https://github.com/verana-labs/verana-node/issues/101)) ([#146](https://github.com/verana-labs/verana-node/issues/146)) ([7dd3db8](https://github.com/verana-labs/verana-node/commit/7dd3db8d3bc329bb5a6bc40b6201547502f9fc3b))
* one signer field on every message and the group-proposal path on every delegable message ([#141](https://github.com/verana-labs/verana-node/issues/141)) ([#142](https://github.com/verana-labs/verana-node/issues/142)) ([9ce1d9f](https://github.com/verana-labs/verana-node/commit/9ce1d9fce86600cfba4d1d0cb7562cfee47b5e41))
* **params:** v5 parameter groups in their owning modules, immutable values and ranges ([#97](https://github.com/verana-labs/verana-node/issues/97)) ([#127](https://github.com/verana-labs/verana-node/issues/127)) ([c3334ee](https://github.com/verana-labs/verana-node/commit/c3334eec155e9d8b32dd6b0343f666e488835915))
* **poa,app:** council governance via x/group and proof-of-authority validator set ([#57](https://github.com/verana-labs/verana-node/issues/57)) ([#60](https://github.com/verana-labs/verana-node/issues/60)) ([b8edf2f](https://github.com/verana-labs/verana-node/commit/b8edf2fce1b948df03b6b924cb9d1cc05155bdeb))
* **poa,app:** council of corporations as the sole authority, fixed native supply ([#93](https://github.com/verana-labs/verana-node/issues/93)) ([#123](https://github.com/verana-labs/verana-node/issues/123)) ([f104e33](https://github.com/verana-labs/verana-node/commit/f104e33686a6707fad4636588f8b8fa112edc32c))
* rename operator to delegate and settle the group-path and council signer conventions ([#125](https://github.com/verana-labs/verana-node/issues/125)) ([ef5bb91](https://github.com/verana-labs/verana-node/commit/ef5bb91515a48fa93b8ca8e259ffb4efff44de11))
* **util:** shared event builder for the v5 events convention ([#128](https://github.com/verana-labs/verana-node/issues/128)) ([1d5bd0a](https://github.com/verana-labs/verana-node/commit/1d5bd0a1282d96a2c84f5f75ba6d695f8f42a636))
* **v5:** merge the reviewed join lane into main ([#163](https://github.com/verana-labs/verana-node/issues/163)) ([c0a4fa5](https://github.com/verana-labs/verana-node/commit/c0a4fa5b5e5856ab0a987fdd5824aca4db1bafa9))
* **vs,de:** VS account authorization on the service entry with Set and Revoke VS Account Authorization ([#106](https://github.com/verana-labs/verana-node/issues/106)) ([#147](https://github.com/verana-labs/verana-node/issues/147)) ([7f38c1e](https://github.com/verana-labs/verana-node/commit/7f38c1efc929eb6d4398710d9651ba5da3e6bfb6))
* **vs:** verifiable service entries with register, update and rotate identifier ([#99](https://github.com/verana-labs/verana-node/issues/99)) ([#145](https://github.com/verana-labs/verana-node/issues/145)) ([8e62363](https://github.com/verana-labs/verana-node/commit/8e623633e884fa6d5801b5b7b90e778d33029522))


### Bug Fixes

* v5 live audit node fixes ([#167](https://github.com/verana-labs/verana-node/issues/167)) ([f280846](https://github.com/verana-labs/verana-node/commit/f28084634b7bf24a8307a65b5adab3c17cf76787))


### Reverts

* publish a source bundle image alongside each release ([#83](https://github.com/verana-labs/verana-node/issues/83)) ([#165](https://github.com/verana-labs/verana-node/issues/165)) ([20ca03b](https://github.com/verana-labs/verana-node/commit/20ca03bce85cea679e6083ad270e3bc0328f540a))

## [0.10.8](https://github.com/verana-labs/verana-node/compare/v0.10.7...v0.10.8) (2026-11-20)


### Bug Fixes

* **de,pp:** refuse the corporation's own policy_address as grantee or vs_operator (MOD-DE-MSG-3-2, MOD-DE-MSG-5-2) ([#92](https://github.com/verana-labs/verana-node/issues/92)) ([069e1c0](https://github.com/verana-labs/verana-node/commit/069e1c0c6fbc5065b44236115cbcb25186b29840))
* **pp:** apply session ownership checks to the primary participant only (MOD-PP-MSG-10-2) ([#89](https://github.com/verana-labs/verana-node/issues/89)) ([b9df2b2](https://github.com/verana-labs/verana-node/commit/b9df2b2a9af2cd75e11595f56e2684b7d4f97575))
* **pp:** store the credential digest only in a Credential Issuance (MOD-PP-MSG-10-4) ([#91](https://github.com/verana-labs/verana-node/issues/91)) ([0eb0c32](https://github.com/verana-labs/verana-node/commit/0eb0c32c35e6883038288a8c0291410689ffc0be))
* publish a source bundle image alongside each release ([#83](https://github.com/verana-labs/verana-node/issues/83)) ([d1372ee](https://github.com/verana-labs/verana-node/commit/d1372ee464495234f9b88f8a6ebab4583aefa2bc))
* **xr:** return 0 from Get Price for a zero amount without an exchange rate (MOD-XR-QRY-3-3) ([#90](https://github.com/verana-labs/verana-node/issues/90)) ([886e84d](https://github.com/verana-labs/verana-node/commit/886e84d20e3762557902d0b4952b0e953bc474b2))

## [0.10.7](https://github.com/verana-labs/verana-node/compare/v0.10.6...v0.10.7) (2026-10-27)


### Bug Fixes

* **pp,de:** index participant and vsoa checks instead of walking the store ([#68](https://github.com/verana-labs/verana-node/issues/68)) ([0799231](https://github.com/verana-labs/verana-node/commit/07992311ecbba8e926589dbf9caf201fc659f408))
* **pp:** bound participant slash by deposit minus unrepaid slashed deposit ([#76](https://github.com/verana-labs/verana-node/issues/76)) ([fdb8fea](https://github.com/verana-labs/verana-node/commit/fdb8fea6f4dfea413190d776bc54ce3db7976143))
* **pp:** keep the participant trust deposit on revoke ([#75](https://github.com/verana-labs/verana-node/issues/75)) ([78f68fa](https://github.com/verana-labs/verana-node/commit/78f68faf2d2a1b5c64968210b9944c38f23e5cbb))
* **pp:** read the AUTHZ-CHECK-4 fee granter once per tx ([#74](https://github.com/verana-labs/verana-node/issues/74)) ([1c2e588](https://github.com/verana-labs/verana-node/commit/1c2e588391b46ffa799709183d9521121e8c6c9b))
* **pp:** reject sessions whose issuer and verifier belong to different schemas (MOD-PP-MSG-10-2) ([#78](https://github.com/verana-labs/verana-node/issues/78)) ([cd8caad](https://github.com/verana-labs/verana-node/commit/cd8caad60f778f34ae717c1b0fd3cf5a11097b54))
* revoke self fee grants through the feegrant keeper, not its msg server ([#77](https://github.com/verana-labs/verana-node/issues/77)) ([235ea6c](https://github.com/verana-labs/verana-node/commit/235ea6c4a6c709e4fe4a12b29d4f61530df4378f))
* **ts-proto:** encode amino durations as total nanoseconds so periods can be signed ([#81](https://github.com/verana-labs/verana-node/issues/81)) ([4b7fc6f](https://github.com/verana-labs/verana-node/commit/4b7fc6f98ce6fbf1f2d15b70537c24a38fa7b172))

## [0.10.6](https://github.com/verana-labs/verana-node/compare/v0.10.5...v0.10.6) (2026-10-06)


### Bug Fixes

* stable release ([8e6ba50](https://github.com/verana-labs/verana-node/commit/8e6ba5046a3dd154e509793f4921db09a4da5a98))

## [0.10.5](https://github.com/verana-labs/verana-node/compare/v0.10.4...v0.10.5) (2026-09-23)


### Bug Fixes

* **de,pp:** active-participant gate, periodic fee allowance and window-end queue for VSOA ([#61](https://github.com/verana-labs/verana-node/issues/61)) ([#62](https://github.com/verana-labs/verana-node/issues/62)) ([05d10db](https://github.com/verana-labs/verana-node/commit/05d10dbad8ff65833f3ec4d0dd2274093be9c5e8))

## [0.10.4](https://github.com/verana-labs/verana-node/compare/v0.10.3...v0.10.4) (2026-09-12)


### Bug Fixes

* **pp:** block renewal of self-created participants (MOD-PP-MSG-2-2-2) ([#59](https://github.com/verana-labs/verana-node/issues/59)) ([e6f3937](https://github.com/verana-labs/verana-node/commit/e6f3937036bf3a0297fe602c680f1dc16dba34c7))
* **td,ec,pp,cs:** remove v3 leftover params and renumber param fields ([#53](https://github.com/verana-labs/verana-node/issues/53)) ([769b775](https://github.com/verana-labs/verana-node/commit/769b7756a1ed86e3a03dbc1df503b3cb91bfe5ec))

## [0.10.3](https://github.com/verana-labs/verana-node/compare/v0.10.2...v0.10.3) (2026-08-27)


### Bug Fixes

* **deps:** bump x/feegrant to v0.2.0 to fix panic on fee grants to fresh accounts ([#41](https://github.com/verana-labs/verana-node/issues/41)) ([9b0135b](https://github.com/verana-labs/verana-node/commit/9b0135bd62f6285a0eaec4c38e81f7afe819a88b))
* **pp:** align overlap checks of MSG-3, MSG-7, MSG-8 and MSG-14 ([#51](https://github.com/verana-labs/verana-node/issues/51)) ([5b5ed1e](https://github.com/verana-labs/verana-node/commit/5b5ed1e431dda7c27621d38fa981b6e4828ab717))
* **pp:** block new participants on unrepaid slashes and repay only the outstanding amount ([#50](https://github.com/verana-labs/verana-node/issues/50)) ([9e08400](https://github.com/verana-labs/verana-node/commit/9e08400832561ba85198ce743a72fc76776918b2))
* **pp:** make effective_from optional on root and self-create participant ([#48](https://github.com/verana-labs/verana-node/issues/48)) ([2e1ee14](https://github.com/verana-labs/verana-node/commit/2e1ee14d42858bc5b5b2e187885f334d42260a31))
* **pp:** rework start-OP overlap check to per-DID context ([#49](https://github.com/verana-labs/verana-node/issues/49)) ([60f1d01](https://github.com/verana-labs/verana-node/commit/60f1d0170fd22740a77dcc13cbc779b785f587c6))

## [0.10.2](https://github.com/verana-labs/verana-node/compare/v0.10.1...v0.10.2) (2026-08-13)


### Bug Fixes

* **cs,de,di,gf,pp,td,xr:** normalize REST routes to spec /&lt;mod&gt;/v1/* and regenerate OpenAPI ([#30](https://github.com/verana-labs/verana-node/issues/30)) ([228e711](https://github.com/verana-labs/verana-node/commit/228e7113a3147223da148aa67530d5169638cea6))
* **de:** treat unset VSOA expiration as never-expiring ([#37](https://github.com/verana-labs/verana-node/issues/37)) ([dca0d28](https://github.com/verana-labs/verana-node/commit/dca0d2888d160dd362fcb3f4ce0482a82a43c5e5))
* **pp:** drop signer field from trigger-resolver autocli flags ([#33](https://github.com/verana-labs/verana-node/issues/33)) ([0b52c89](https://github.com/verana-labs/verana-node/commit/0b52c89a3d09cf046c580018496c69c54ac0d9b6))
* **pp:** exclude revoked, slashed and repaid participants from start-OP overlap check ([#35](https://github.com/verana-labs/verana-node/issues/35)) ([b63e0b0](https://github.com/verana-labs/verana-node/commit/b63e0b0099830a453e69ef5ebbb5a7508153c7b3))
* **pp:** require effective_from on self-create participant ([#39](https://github.com/verana-labs/verana-node/issues/39)) ([0fd39dd](https://github.com/verana-labs/verana-node/commit/0fd39ddfddeb580242783963476c5cdec0a80943))

## [0.10.1](https://github.com/verana-labs/verana-node/compare/v0.10.0...v0.10.1) (2026-08-06)


### Features

* add base CI/CD workflows ([#2](https://github.com/verana-labs/verana-node/issues/2)) ([78666f0](https://github.com/verana-labs/verana-node/commit/78666f0e2e3710d3ba2b3aa7f32437c538cc8e3f))
* **co,ec,pp:** enforce global DID ownership invariant ([#23](https://github.com/verana-labs/verana-node/issues/23)) ([f9142ea](https://github.com/verana-labs/verana-node/commit/f9142ea01cb1941c36c753762ce4bffb5b8c1224))
* **td:** set default trust_deposit_rate to 5% (0.05) ([#24](https://github.com/verana-labs/verana-node/issues/24)) ([053d03f](https://github.com/verana-labs/verana-node/commit/053d03f85e4e97f2501cb7d5b28724273ee16b47))


### Bug Fixes

* **cs:** align onboarding mode enum names with spec and fix create-schema CLI help ([#11](https://github.com/verana-labs/verana-node/issues/11)) ([9c54d31](https://github.com/verana-labs/verana-node/commit/9c54d31065ebfe545daafbc4378a9590006d9bd4))
* **cs:** remove SchemaAuthorizationPolicy (postponed to v5) ([#28](https://github.com/verana-labs/verana-node/issues/28)) ([9b2aa44](https://github.com/verana-labs/verana-node/commit/9b2aa44db2e1872f18b1a05a9a0557ba9537eeea))
* **de:** emit events when AUTHZ-CHECK paths debit or renew authorizations ([#13](https://github.com/verana-labs/verana-node/issues/13)) ([d3f2263](https://github.com/verana-labs/verana-node/commit/d3f226387c0331f2dbc0cb9f05503039eb66fa92))
* don't upload to S3 ([#4](https://github.com/verana-labs/verana-node/issues/4)) ([a11041b](https://github.com/verana-labs/verana-node/commit/a11041b1d90da58094d6749036d1f57dc430f348))
* economic modules hardening — delegation signer, participant genesis, and fund accounting (pp/de/td/xr/di) ([#7](https://github.com/verana-labs/verana-node/issues/7)) ([4c2bb1a](https://github.com/verana-labs/verana-node/commit/4c2bb1a374a51d1932153b74280df7e7f1fab8dc))
* **pp:** add amino.dont_omitempty so sign docs match amino wallet output ([#17](https://github.com/verana-labs/verana-node/issues/17)) ([cfa22be](https://github.com/verana-labs/verana-node/commit/cfa22be0408460a117adbee3983917bd0c6ff898))
* registry modules hardening - genesis, events, and SDK ergonomics (co/ec/gf/cs) ([#6](https://github.com/verana-labs/verana-node/issues/6)) ([670dfe9](https://github.com/verana-labs/verana-node/commit/670dfe91c42ca76be83310181b849864ebbc67e0))
* treat digest values as opaque strings ([#27](https://github.com/verana-labs/verana-node/issues/27)) ([eb3c2b1](https://github.com/verana-labs/verana-node/commit/eb3c2b175b14a8f7ea201a06d61a4f7dd0011675))
