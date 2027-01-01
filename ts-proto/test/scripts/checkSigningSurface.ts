import assert from "node:assert/strict";
import { createVeranaAminoTypes, createVeranaRegistry, veranaTypeUrls } from "../../src/signing";
import { MsgCreateCorporation, MsgSetSponsor, MsgUpdateCorporation } from "../../src/codec/verana/co/v1/tx";
import { MsgGrantDelegateAuthorization } from "../../src/codec/verana/de/v1/tx";
import {
  MsgAcceptCorporationGovernanceFramework,
  MsgAcceptGovernanceFrameworkVersion,
  MsgAddGovernanceFrameworkDocument,
  MsgIncreaseActiveGovernanceFrameworkVersion,
} from "../../src/codec/verana/gf/v1/tx";
import { MsgRevokeDigest, MsgStoreDigest } from "../../src/codec/verana/di/v1/tx";
import Long from "long";
import {
  ExchangeRate,
  MsgCreateExchangeRate,
  MsgGrantExchangeRateAuthorization,
  MsgRescaleExchangeRate,
  MsgRevokeExchangeRateAuthorization,
  MsgSetExchangeRateState,
  MsgUpdateExchangeRate,
} from "../../src/codec/verana/xr/v1/tx";
import { MsgType } from "../../src/codec/verana/de/v1/msg_type";
import { MsgSlashParticipationTrustDeposit, MsgTriggerResolver } from "../../src/codec/verana/ac/v1/tx";
import { AccreditationRole } from "../../src/codec/verana/td/v1/types";

const registry = createVeranaRegistry();
const amino = createVeranaAminoTypes() as any;
// Messages are equal when they encode to the same bytes (a Long's signedness is not on the wire).
const sameMessage = (typeUrl: string, got: any, want: any) =>
  assert.deepEqual(registry.encode({ typeUrl, value: got }), registry.encode({ typeUrl, value: want }), typeUrl);

const requiredMappings = Object.keys(veranaTypeUrls) as (keyof typeof veranaTypeUrls)[];

for (const key of requiredMappings) {
  assert.ok(registry.lookupType(veranaTypeUrls[key]), `missing registry mapping for ${key}`);
  assert.ok(amino.register[veranaTypeUrls[key]], `missing amino mapping for ${key}`);
}

const slashConverter = amino.register[veranaTypeUrls.MsgSlashParticipationTrustDeposit];
const slashMsg = MsgSlashParticipationTrustDeposit.fromPartial({
  corporation: "verana1authority0000000000000000000000000000000",
  signer: "verana1delegate0000000000000000000000000000000",
  vsId: 4,
  schemaId: 5,
  role: AccreditationRole.ISSUER,
  percent: "500000000000000000",
  exclude: true,
});
assert.deepEqual(slashConverter.toAmino(slashMsg), {
  corporation: slashMsg.corporation,
  signer: slashMsg.signer,
  vs_id: "4",
  schema_id: "5",
  role: AccreditationRole.ISSUER,
  percent: "500000000000000000",
  exclude: true,
});
sameMessage(veranaTypeUrls.MsgSlashParticipationTrustDeposit, slashConverter.fromAmino(slashConverter.toAmino(slashMsg)), slashMsg);

const triggerConverter = amino.register[veranaTypeUrls.MsgTriggerResolver];
const triggerById = MsgTriggerResolver.fromPartial({ corporation: slashMsg.corporation, signer: slashMsg.signer, id: 9 });
assert.deepEqual(triggerConverter.toAmino(triggerById), { corporation: slashMsg.corporation, signer: slashMsg.signer, id: "9" });
sameMessage(veranaTypeUrls.MsgTriggerResolver, triggerConverter.fromAmino(triggerConverter.toAmino(triggerById)), triggerById);

const deConverter = amino.register[veranaTypeUrls.MsgGrantDelegateAuthorization];
const deMsg = MsgGrantDelegateAuthorization.fromPartial({
  corporation: "verana1authority0000000000000000000000000000000",
  signer: "verana1delegate0000000000000000000000000000000",
  grantee: "verana1grantee00000000000000000000000000000000",
  msgTypes: [MsgType.MSG_TYPE_CREATE_ECOSYSTEM, MsgType.MSG_TYPE_SELF_CREATE_ACCREDITATION],
  expiration: new Date("2026-04-01T12:00:00.123Z"),
  authzSpendLimit: [{ denom: "uvna", amount: "42" }],
  authzSpendLimitPeriod: { seconds: 3600, nanos: 5 },
  feegrantSpendLimit: [{ denom: "uvna", amount: "7" }],
  feegrantSpendLimitPeriod: { seconds: 7200, nanos: 0 },
});
const deRoundTrip = deConverter.fromAmino(deConverter.toAmino(deMsg));
assert.equal(deRoundTrip.msgTypes.length, 2);
assert.equal(String(deRoundTrip.authzSpendLimitPeriod?.seconds), "3600");
assert.equal(deRoundTrip.authzSpendLimitPeriod?.nanos, 5);
assert.equal(String(deRoundTrip.feegrantSpendLimitPeriod?.seconds), "7200");

// The chain's aminojson writes a Duration as a string of total nanoseconds
// (x/tx/signing/aminojson marshalDuration). The sign bytes break if this drifts
// back to a {seconds, nanos} object, so pin the wire shape, not just the
// round trip.
const deAmino = deConverter.toAmino(deMsg);
assert.equal(deAmino.authz_spend_limit_period, "3600000000005");
assert.equal(deAmino.feegrant_spend_limit_period, "7200000000000");

// A one-year period is past 2^53 nanoseconds, so the conversion has to keep
// 64-bit precision instead of going through a JS number.
const deLongPeriod = deConverter.toAmino(
  MsgGrantDelegateAuthorization.fromPartial({
    authzSpendLimitPeriod: { seconds: 31536000, nanos: 0 },
  }),
);
assert.equal(deLongPeriod.authz_spend_limit_period, "31536000000000000");

// A period that is set but zero is still written; only an absent one is omitted.
const deZeroPeriod = deConverter.toAmino(
  MsgGrantDelegateAuthorization.fromPartial({ authzSpendLimitPeriod: { seconds: 0, nanos: 0 } }),
);
assert.equal(deZeroPeriod.authz_spend_limit_period, "0");
assert.ok(
  !("authz_spend_limit_period" in deConverter.toAmino(MsgGrantDelegateAuthorization.fromPartial({}))),
  "an absent period must not be written",
);

// The gf messages as the chain's aminojson writes them: zero values omitted,
// uint64 as strings, a Duration as total nanoseconds.
const thirtyDays = { seconds: 2592000, nanos: 0 };
const gfCases: Array<[string, string, unknown, Record<string, unknown>]> = [
  [
    veranaTypeUrls.MsgIncreaseActiveGovernanceFrameworkVersion,
    "verana/x/gf/MsgIncreaseActiveGFVersion",
    MsgIncreaseActiveGovernanceFrameworkVersion.fromPartial({ signer: "council", network: true, acceptanceGrace: thirtyDays }),
    { acceptance_grace: "2592000000000000", network: true, signer: "council" },
  ],
  [
    veranaTypeUrls.MsgIncreaseActiveGovernanceFrameworkVersion,
    "verana/x/gf/MsgIncreaseActiveGFVersion",
    MsgIncreaseActiveGovernanceFrameworkVersion.fromPartial({ corporation: "corp", signer: "del", ecosystemId: 7, acceptanceGrace: thirtyDays }),
    { acceptance_grace: "2592000000000000", corporation: "corp", ecosystem_id: "7", signer: "del" },
  ],
  [
    veranaTypeUrls.MsgAddGovernanceFrameworkDocument,
    "verana/x/gf/MsgAddGFDocument",
    MsgAddGovernanceFrameworkDocument.fromPartial({ signer: "council", network: true, docLanguage: "en", version: 2 }),
    { doc_language: "en", network: true, signer: "council", version: 2 },
  ],
  [
    veranaTypeUrls.MsgAcceptGovernanceFrameworkVersion,
    "verana/x/gf/MsgAcceptGFVersion",
    MsgAcceptGovernanceFrameworkVersion.fromPartial({ corporation: "corp", signer: "del", network: true, version: 1 }),
    { corporation: "corp", network: true, signer: "del", version: 1 },
  ],
  [
    veranaTypeUrls.MsgAcceptGovernanceFrameworkVersion,
    "verana/x/gf/MsgAcceptGFVersion",
    MsgAcceptGovernanceFrameworkVersion.fromPartial({ corporation: "corp", signer: "del", ecosystemId: 7, version: 3 }),
    { corporation: "corp", ecosystem_id: "7", signer: "del", version: 3 },
  ],
  [
    veranaTypeUrls.MsgAcceptCorporationGovernanceFramework,
    "verana/x/gf/MsgAcceptCorporationGF",
    MsgAcceptCorporationGovernanceFramework.fromPartial({ signer: "del", corporationId: 1, version: 2 }),
    { corporation_id: "1", signer: "del", version: 2 },
  ],
];
for (const [typeUrl, aminoType, msg, want] of gfCases) {
  const converter = amino.register[typeUrl];
  assert.equal(converter.aminoType, aminoType);
  assert.deepEqual(converter.toAmino(msg), want, typeUrl);
}

const coCreateConverter = amino.register[veranaTypeUrls.MsgCreateCorporation];
const coCreateAmino = coCreateConverter.toAmino(MsgCreateCorporation.fromPartial({
  signer: "verana1signer000000000000000000000000000000000",
  vid: "did:example:corp",
  vsAccount: "verana1vsaccount00000000000000000000000000000",
  ngfVersion: 2,
  language: "en",
}));
assert.equal(coCreateAmino.vid, "did:example:corp");
assert.equal(coCreateAmino.ngf_version, 2);
assert.equal(coCreateConverter.fromAmino(coCreateAmino).vsAccount, "verana1vsaccount00000000000000000000000000000");
assert.ok(!("vs_account_msg_types" in coCreateAmino) && !("vs_account_period" in coCreateAmino));
const coConfigMsg = MsgCreateCorporation.fromPartial({
  signer: "verana1signer000000000000000000000000000000000",
  vid: "did:example:corp",
  vsAccount: "verana1vsaccount00000000000000000000000000000",
  vsAccountMsgTypes: [MsgType.MSG_TYPE_TRIGGER_RESOLVER, MsgType.MSG_TYPE_UPDATE_CORPORATION],
  vsAccountSpendLimit: [{ denom: "uvna", amount: "70" }],
  vsAccountFeeSpendLimit: [{ denom: "uvna", amount: "40" }],
  vsAccountPeriod: { seconds: 3600, nanos: 5 },
});
const coConfigAmino = coCreateConverter.toAmino(coConfigMsg);
assert.deepEqual(coConfigAmino.vs_account_msg_types, [20, 1]);
assert.deepEqual(coConfigAmino.vs_account_spend_limit, [{ denom: "uvna", amount: "70" }]);
assert.deepEqual(coConfigAmino.vs_account_fee_spend_limit, [{ denom: "uvna", amount: "40" }]);
assert.equal(coConfigAmino.vs_account_period, "3600000000005");
const coConfigBack = coCreateConverter.fromAmino(coConfigAmino);
assert.deepEqual(coConfigBack.vsAccountMsgTypes, coConfigMsg.vsAccountMsgTypes);
assert.deepEqual(coConfigBack.vsAccountSpendLimit, coConfigMsg.vsAccountSpendLimit);
assert.deepEqual(coConfigBack.vsAccountFeeSpendLimit, coConfigMsg.vsAccountFeeSpendLimit);
assert.equal(Number(coConfigBack.vsAccountPeriod?.seconds), 3600);
assert.equal(coConfigBack.vsAccountPeriod?.nanos, 5);

const coUpdateConverter = amino.register[veranaTypeUrls.MsgUpdateCorporation];
const coUpdateAmino = coUpdateConverter.toAmino(MsgUpdateCorporation.fromPartial({
  corporation: "verana1corp0000000000000000000000000000000000",
  signer: "verana1delegate0000000000000000000000000000000",
  vsId: 7,
}));
assert.equal(coUpdateAmino.vs_id, "7");
assert.equal(Number(coUpdateConverter.fromAmino(coUpdateAmino).vsId), 7);

const coSponsorConverter = amino.register[veranaTypeUrls.MsgSetSponsor];
assert.equal(coSponsorConverter.toAmino(MsgSetSponsor.fromPartial({ signer: "verana1corp0000000000000000000000000000000000" })).sponsor_corporation_id, undefined);
assert.equal(coSponsorConverter.toAmino(MsgSetSponsor.fromPartial({ signer: "verana1corp0000000000000000000000000000000000", sponsorCorporationId: 3 })).sponsor_corporation_id, "3");

const digestBytes = Uint8Array.from({ length: 48 }, (_, i) => i);
const digestB64 = Buffer.from(digestBytes).toString("base64");
const diConverter = amino.register[veranaTypeUrls.MsgStoreDigest];
assert.equal(diConverter.aminoType, "verana/x/di/MsgStoreDigest");
const diMsg = MsgStoreDigest.fromPartial({
  corporation: "verana1corp0000000000000000000000000000000000",
  signer: "verana1delegate0000000000000000000000000000000",
  digest: digestBytes,
  vsId: 7,
  expires: new Date("2026-01-02T03:04:05Z"),
});
assert.deepEqual(diConverter.toAmino(diMsg), {
  corporation: diMsg.corporation,
  signer: diMsg.signer,
  digest: digestB64,
  vs_id: "7",
  expires: "2026-01-02T03:04:05Z",
});
sameMessage(veranaTypeUrls.MsgStoreDigest, diConverter.fromAmino(diConverter.toAmino(diMsg)), diMsg);
const diRevokeConverter = amino.register[veranaTypeUrls.MsgRevokeDigest];
assert.equal(diRevokeConverter.aminoType, "verana/x/di/MsgRevokeDigest");
const diRevokeMsg = MsgRevokeDigest.fromPartial({ corporation: diMsg.corporation, signer: diMsg.signer, digest: digestBytes });
assert.deepEqual(diRevokeConverter.toAmino(diRevokeMsg), { corporation: diMsg.corporation, signer: diMsg.signer, digest: digestB64 });
sameMessage(veranaTypeUrls.MsgRevokeDigest, diRevokeConverter.fromAmino(diRevokeConverter.toAmino({ ...diRevokeMsg, accreditationId: 3 })), { ...diRevokeMsg, accreditationId: 3 });

const xrCreateConverter = amino.register[veranaTypeUrls.MsgCreateExchangeRate];
const xrCreateMsg = MsgCreateExchangeRate.fromPartial({
  signer: "verana1authority0000000000000000000000000000000",
  baseAssetType: 3,
  baseAsset: "EUR",
  quoteAssetType: 3,
  quoteAsset: "USD",
  rate: 10705,
  rateScale: 4,
  validityDuration: { seconds: 1800, nanos: 9 },
});
const xrCreateAmino = xrCreateConverter.toAmino(xrCreateMsg);
assert.equal(xrCreateAmino.rate, "10705");
const xrCreateRoundTrip = xrCreateConverter.fromAmino(xrCreateAmino);
assert.equal(xrCreateRoundTrip.baseAsset, "EUR");
assert.equal(String(xrCreateRoundTrip.rate), "10705");
assert.equal(String(xrCreateRoundTrip.validityDuration?.seconds), "1800");
assert.equal(xrCreateRoundTrip.validityDuration?.nanos, 9);

const xrUpdateConverter = amino.register[veranaTypeUrls.MsgUpdateExchangeRate];
const xrUpdateMsg = MsgUpdateExchangeRate.fromPartial({
  signer: "verana1feeder000000000000000000000000000000000",
  id: 12,
  rate: 10800,
});
const xrUpdateRoundTrip = xrUpdateConverter.fromAmino(xrUpdateConverter.toAmino(xrUpdateMsg));
assert.equal(String(xrUpdateRoundTrip.id), "12");
assert.equal(xrUpdateRoundTrip.signer, "verana1feeder000000000000000000000000000000000");
assert.equal(String(xrUpdateRoundTrip.rate), "10800");
// uint64 rates past 2^63 stay unsigned in the sign bytes
const xrUpdateHighRate = MsgUpdateExchangeRate.fromPartial({ id: 1, rate: "9223372036854775808" });
assert.equal(xrUpdateConverter.toAmino(xrUpdateHighRate).rate, "9223372036854775808");
assert.equal(String(xrUpdateConverter.fromAmino(xrUpdateConverter.toAmino(xrUpdateHighRate)).rate), "9223372036854775808");
// ts-proto's fromJSON and fromPartial build signed Longs from strings: the bytes are right,
// the printed value at or above 2^63 is not until .toUnsigned(); an unsigned Long stays unsigned.
const above63 = "10000000000000000000";
const rateFromJson = ExchangeRate.fromJSON({ id: "1", rate: above63 });
assert.equal(rateFromJson.rate.toString(), "-8446744073709551616");
assert.equal(rateFromJson.rate.toUnsigned().toString(), above63);
const updateFromJson = MsgUpdateExchangeRate.fromJSON({ signer: "verana1feeder000000000000000000000000000000000", id: "1", rate: above63 });
const updateUnsigned = MsgUpdateExchangeRate.fromPartial({ signer: updateFromJson.signer, id: 1, rate: Long.fromString(above63, true) });
assert.equal(MsgUpdateExchangeRate.toJSON(updateUnsigned).rate, above63);
assert.equal(MsgUpdateExchangeRate.toJSON(updateFromJson).rate, "-8446744073709551616");
assert.deepEqual(MsgUpdateExchangeRate.encode(updateFromJson).finish(), MsgUpdateExchangeRate.encode(updateUnsigned).finish());
assert.equal(xrUpdateConverter.toAmino(updateFromJson).rate, above63);
assert.equal(String(xrUpdateConverter.fromAmino(xrUpdateConverter.toAmino(updateFromJson)).rate), above63);
// a uint64 that is not a canonical decimal is refused, not wrapped
assert.throws(() => xrUpdateConverter.fromAmino({ signer: "s", id: "1", rate: "18446744073709551617" }));
assert.throws(() => xrUpdateConverter.fromAmino({ signer: "s", id: "1", rate: "-2048" }));

// rate_scale 0 is a value: the flag carries it, and an unset message signs without either field
const xrScaleZero = xrUpdateConverter.toAmino(MsgUpdateExchangeRate.fromPartial({ id: 1, rate: 10000, rateScaleSet: true }));
assert.equal(xrScaleZero.rate_scale_set, true);
assert.equal(xrScaleZero.rate_scale, undefined);
assert.equal(xrUpdateConverter.fromAmino(xrScaleZero).rateScaleSet, true);
const xrScaleSix = xrUpdateConverter.fromAmino(xrUpdateConverter.toAmino(MsgUpdateExchangeRate.fromPartial({ id: 1, rate: 10000, rateScale: 6, rateScaleSet: true })));
assert.equal(xrScaleSix.rateScale, 6);
assert.equal(xrScaleSix.rateScaleSet, true);
assert.equal(xrUpdateConverter.toAmino(MsgUpdateExchangeRate.fromPartial({ id: 1, rate: 10000 })).rate_scale_set, undefined);

const xrRescaleConverter = amino.register[veranaTypeUrls.MsgRescaleExchangeRate];
const xrRescaleRoundTrip = xrRescaleConverter.fromAmino(xrRescaleConverter.toAmino(MsgRescaleExchangeRate.fromPartial({
  signer: "verana1authority0000000000000000000000000000000",
  id: 12,
  rateScale: 9,
  rateScaleSet: true,
})));
assert.equal(String(xrRescaleRoundTrip.id), "12");
assert.equal(xrRescaleRoundTrip.rateScale, 9);
assert.equal(xrRescaleRoundTrip.rateScaleSet, true);
assert.equal(xrRescaleConverter.fromAmino(xrRescaleConverter.toAmino(MsgRescaleExchangeRate.fromPartial({ id: 12, rateScaleSet: true }))).rateScaleSet, true);

const xrSetStateConverter = amino.register[veranaTypeUrls.MsgSetExchangeRateState];
const xrSetStateMsg = MsgSetExchangeRateState.fromPartial({
  signer: "verana1authority0000000000000000000000000000000",
  id: 12,
  state: false,
});
const xrSetStateRoundTrip = xrSetStateConverter.fromAmino(xrSetStateConverter.toAmino(xrSetStateMsg));
assert.equal(String(xrSetStateRoundTrip.id), "12");
assert.equal(xrSetStateRoundTrip.state, false);

const xrGrantConverter = amino.register[veranaTypeUrls.MsgGrantExchangeRateAuthorization];
const xrGrantMsg = MsgGrantExchangeRateAuthorization.fromPartial({
  signer: "verana1authority0000000000000000000000000000000",
  xrId: 12,
  feeder: "verana1feeder000000000000000000000000000000000",
  expiration: new Date("2026-09-01T08:30:00.456Z"),
  minInterval: { seconds: 600, nanos: 7 },
  maxDeviationBps: 250,
});
const xrGrantRoundTrip = xrGrantConverter.fromAmino(xrGrantConverter.toAmino(xrGrantMsg));
assert.equal(String(xrGrantRoundTrip.xrId), "12");
assert.equal(xrGrantRoundTrip.feeder, "verana1feeder000000000000000000000000000000000");
assert.equal(String(xrGrantRoundTrip.minInterval?.seconds), "600");
assert.equal(xrGrantRoundTrip.minInterval?.nanos, 7);
assert.equal(xrGrantRoundTrip.maxDeviationBps, 250);

const xrRevokeConverter = amino.register[veranaTypeUrls.MsgRevokeExchangeRateAuthorization];
const xrRevokeMsg = MsgRevokeExchangeRateAuthorization.fromPartial({
  signer: "verana1authority0000000000000000000000000000000",
  xrId: 12,
  feeder: "verana1feeder000000000000000000000000000000000",
});
const xrRevokeRoundTrip = xrRevokeConverter.fromAmino(xrRevokeConverter.toAmino(xrRevokeMsg));
assert.equal(String(xrRevokeRoundTrip.xrId), "12");
assert.equal(xrRevokeRoundTrip.feeder, "verana1feeder000000000000000000000000000000000");

// Validate Onboarding keeps its mandatory discounts and the optional window.
const acConverter = amino.register[veranaTypeUrls.MsgValidateOnboarding];
const acAmino = acConverter.toAmino({
  corporation: "verana1corporation000000000000000000000000000000",
  signer: "verana1signer0000000000000000000000000000000000",
  id: 7,
  effectiveUntil: new Date("2027-01-01T00:00:00Z"),
  validationFees: 0,
  issuanceFees: 3,
  verificationFees: 0,
  onboardingSummaryDigest: "",
  issuanceFeeDiscount: "0",
  verificationFeeDiscount: "0",
});
assert.equal(acAmino.id, "7");
assert.equal(acAmino.issuance_fees, "3");
assert.equal(acAmino.validation_fees, undefined);
assert.equal(acAmino.issuance_fee_discount, "0");
assert.equal(acAmino.effective_until, "2027-01-01T00:00:00Z");
const acRoundTrip = acConverter.fromAmino(acAmino);
assert.equal(String(acRoundTrip.id), "7");
assert.equal(acRoundTrip.effectiveUntil?.toISOString(), "2027-01-01T00:00:00.000Z");

// The decimal fields go out in their wire form, as x/tx aminojson renders them
// (x/ac/types/amino_test.go pins the same bytes).
const sortKeys = (v: any): any =>
  Array.isArray(v) ? v.map(sortKeys)
    : v && typeof v === "object" ? Object.fromEntries(Object.keys(v).sort().map((k) => [k, sortKeys(v[k])]))
      : v;
const aminoJSON = (typeUrl: string, msg: any) => {
  const c = amino.register[typeUrl];
  return JSON.stringify(sortKeys({ type: c.aminoType, value: c.toAmino(msg) }));
};
assert.equal(
  aminoJSON(veranaTypeUrls.MsgValidateOnboarding, {
    corporation: "verana1corporation", signer: "verana1signer", id: 7,
    effectiveUntil: new Date("2027-01-01T00:00:00Z"), validationFees: 0, issuanceFees: 3, verificationFees: 0,
    onboardingSummaryDigest: "sha384-abc", issuanceFeeDiscount: "500000000000000000", verificationFeeDiscount: "250000000000000000",
  }),
  '{"type":"verana/x/ac/MsgValidateOnboarding","value":{"corporation":"verana1corporation","effective_until":"2027-01-01T00:00:00Z","id":"7","issuance_fee_discount":"500000000000000000","issuance_fees":"3","onboarding_summary_digest":"sha384-abc","signer":"verana1signer","verification_fee_discount":"250000000000000000"}}',
);
assert.equal(
  aminoJSON(veranaTypeUrls.MsgStartOnboarding, {
    corporation: "verana1corporation", signer: "verana1signer", role: AccreditationRole.ISSUER,
    validatorAccreditationId: 3, validationFees: 5, issuanceFees: 0, verificationFees: 0,
    vuaRewardRate: "50000000000000000", vsId: 2,
  }),
  '{"type":"verana/x/ac/MsgStartOnboarding","value":{"corporation":"verana1corporation","role":1,"signer":"verana1signer","validation_fees":"5","validator_accreditation_id":"3","vs_id":"2","vua_reward_rate":"50000000000000000"}}',
);

// The exchange records sign their digests in base64 (x/ac/types/amino_test.go pins the same bytes).
const issuanceMsg = {
  corporation: "verana1corporation", signer: "verana1signer", exchangeId: "0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d",
  schemaId: 5, issuerAccreditationId: 2, issuerVsId: 0, vuaIssuerAccreditationId: 9,
  credentialDigest: new Uint8Array([1, 2, 3]), credentialValidUntil: new Date("2027-01-01T00:00:00Z"),
};
assert.equal(
  aminoJSON(veranaTypeUrls.MsgRecordCredentialIssuance, issuanceMsg),
  '{"type":"verana/x/ac/MsgRecordIssuance","value":{"corporation":"verana1corporation","credential_digest":"AQID","credential_valid_until":"2027-01-01T00:00:00Z","exchange_id":"0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d","issuer_accreditation_id":"2","schema_id":"5","signer":"verana1signer","vua_issuer_accreditation_id":"9"}}',
);
const issuanceConverter = amino.register[veranaTypeUrls.MsgRecordCredentialIssuance];
sameMessage(veranaTypeUrls.MsgRecordCredentialIssuance, issuanceConverter.fromAmino(issuanceConverter.toAmino(issuanceMsg)), issuanceMsg);
const limitedIssuanceMsg = {
  corporation: "verana1corporation", signer: "verana1signer", exchangeId: "0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d",
  schemaId: 5, issuerAccreditationId: 0, issuerVsId: 2, vuaIssuerAccreditationId: 0,
  credentialDigest: new Uint8Array(), maxTrustFeesSet: true, maxTrustFees: 7,
};
assert.equal(
  aminoJSON(veranaTypeUrls.MsgRecordCredentialIssuance, limitedIssuanceMsg),
  '{"type":"verana/x/ac/MsgRecordIssuance","value":{"corporation":"verana1corporation","exchange_id":"0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d","issuer_vs_id":"2","max_trust_fees":"7","max_trust_fees_set":true,"schema_id":"5","signer":"verana1signer"}}',
);
sameMessage(veranaTypeUrls.MsgRecordCredentialIssuance, issuanceConverter.fromAmino(issuanceConverter.toAmino(limitedIssuanceMsg)), limitedIssuanceMsg);
const presentationMsg = {
  corporation: "verana1corporation", signer: "verana1signer", exchangeId: "0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d",
  schemaId: 5, verifierAccreditationId: 0, verifierVsId: 3, issuerAccreditationId: 2, issuerVsId: 0,
  vuaIssuerAccreditationId: 0, presentationDigest: new Uint8Array([1, 2, 3]),
};
assert.equal(
  aminoJSON(veranaTypeUrls.MsgRecordCredentialPresentation, presentationMsg),
  '{"type":"verana/x/ac/MsgRecordPresentation","value":{"corporation":"verana1corporation","exchange_id":"0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d","issuer_accreditation_id":"2","presentation_digest":"AQID","schema_id":"5","signer":"verana1signer","verifier_vs_id":"3"}}',
);
const presentationConverter = amino.register[veranaTypeUrls.MsgRecordCredentialPresentation];
sameMessage(veranaTypeUrls.MsgRecordCredentialPresentation, presentationConverter.fromAmino(presentationConverter.toAmino(presentationMsg)), presentationMsg);

// A limit of 0 is signed as the flag alone.
const zeroLimitMsg = {
  corporation: "verana1corporation", signer: "verana1signer", exchangeId: "0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d",
  schemaId: 5, verifierAccreditationId: 0, verifierVsId: 3, issuerAccreditationId: 0, issuerVsId: 2,
  vuaIssuerAccreditationId: 0, presentationDigest: new Uint8Array(), maxTrustFeesSet: true, maxTrustFees: 0,
};
assert.equal(
  aminoJSON(veranaTypeUrls.MsgRecordCredentialPresentation, zeroLimitMsg),
  '{"type":"verana/x/ac/MsgRecordPresentation","value":{"corporation":"verana1corporation","exchange_id":"0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d","issuer_vs_id":"2","max_trust_fees_set":true,"schema_id":"5","signer":"verana1signer","verifier_vs_id":"3"}}',
);
sameMessage(veranaTypeUrls.MsgRecordCredentialPresentation, presentationConverter.fromAmino(presentationConverter.toAmino(zeroLimitMsg)), zeroLimitMsg);

console.log("signing surface check passed");
