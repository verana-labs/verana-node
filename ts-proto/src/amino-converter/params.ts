import type { AminoConverter } from "@cosmjs/stargate";
import { MsgUpdateParams as AcMsgUpdateParams } from "../codec/verana/ac/v1/tx";
import { MsgUpdateParams as CoMsgUpdateParams } from "../codec/verana/co/v1/tx";
import { MsgUpdateParams as CsMsgUpdateParams } from "../codec/verana/cs/v1/tx";
import { MsgUpdateParams as DeMsgUpdateParams } from "../codec/verana/de/v1/tx";
import { MsgUpdateParams as DiMsgUpdateParams } from "../codec/verana/di/v1/tx";
import { MsgUpdateParams as DsMsgUpdateParams } from "../codec/verana/ds/v1/tx";
import { MsgUpdateParams as EcMsgUpdateParams } from "../codec/verana/ec/v1/tx";
import { MsgUpdateParams as GfMsgUpdateParams } from "../codec/verana/gf/v1/tx";
import { MsgUpdateParams as TdMsgUpdateParams } from "../codec/verana/td/v1/tx";
import { MsgUpdateParams as VsMsgUpdateParams } from "../codec/verana/vs/v1/tx";
import { MsgUpdateParams as XrMsgUpdateParams } from "../codec/verana/xr/v1/tx";
import { aminoToDuration, aminoToU64, clean, durationToAmino, u32ToAmino, u64ToStrIfNonZero } from "./util/helpers";

// "dec" and "dur" are non-nullable on the chain: it signs "0" when they are unset.
type Kind = "str" | "strs" | "dec" | "u32" | "u64" | "bool" | "dur" | "maxGas";
type Field = [amino: string, ts: string, kind: Kind];

const toAminoValue = (kind: Kind, v: any): any => {
  switch (kind) {
    case "str": return v || undefined;
    case "strs": return v?.length ? v : undefined;
    case "dec": return v || "0";
    case "u32": return u32ToAmino(v);
    case "u64": return u64ToStrIfNonZero(v);
    case "bool": return v || undefined;
    case "dur": return durationToAmino(v) ?? "0";
    case "maxGas":
      return v?.length
        ? v.map((e: any) => clean({ msg_type_url: e.msgTypeUrl || undefined, max_gas: u64ToStrIfNonZero(e.maxGas) }))
        : undefined;
  }
};

const fromAminoValue = (kind: Kind, v: any): any => {
  switch (kind) {
    case "str": return v ?? "";
    case "strs": return v ?? [];
    case "dec": return v ?? "";
    case "u32": return v != null ? Number(v) : 0;
    case "u64": return aminoToU64(v);
    case "bool": return v ?? false;
    case "dur": return aminoToDuration(v);
    case "maxGas":
      return (v ?? []).map((e: any) => ({ msgTypeUrl: e.msg_type_url ?? "", maxGas: aminoToU64(e.max_gas) }));
  }
};

// top lists the message's own fields next to signer and params.
const updateParams = (mod: string, Msg: any, fields: Field[], top: Field[] = [["keys", "keys", "strs"]]): AminoConverter => ({
  aminoType: `verana/x/${mod}/MsgUpdateParams`,
  toAmino: (m: any) => {
    const params: Record<string, any> = {};
    for (const [a, t, k] of fields) params[a] = toAminoValue(k, m.params?.[t]);
    const out: Record<string, any> = { signer: m.signer || undefined, params: clean(params) };
    for (const [a, t, k] of top) out[a] = toAminoValue(k, m[t]);
    return clean(out);
  },
  fromAmino: (a: any) => {
    const params: Record<string, any> = {};
    for (const [am, t, k] of fields) params[t] = fromAminoValue(k, a.params?.[am]);
    const msg: Record<string, any> = { signer: a.signer ?? "", params };
    for (const [am, t, k] of top) msg[t] = fromAminoValue(k, a[am]);
    return Msg.fromPartial(msg);
  },
});

export const AcMsgUpdateParamsAminoConverter = updateParams("ac", AcMsgUpdateParams, [
  ["accreditation_max_entries_per_participation", "accreditationMaxEntriesPerParticipation", "u32"],
]);

export const CoMsgUpdateParamsAminoConverter = updateParams("co", CoMsgUpdateParams, [
  ["corporation_creation_fee", "corporationCreationFee", "u64"],
]);

export const CsMsgUpdateParamsAminoConverter = updateParams("cs", CsMsgUpdateParams, [
  ["credential_schema_schema_max_size", "credentialSchemaSchemaMaxSize", "u64"],
  ["credential_schema_issuer_grantor_accreditation_validity_period_max_days", "credentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays", "u32"],
  ["credential_schema_verifier_grantor_accreditation_validity_period_max_days", "credentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays", "u32"],
  ["credential_schema_issuer_accreditation_validity_period_max_days", "credentialSchemaIssuerAccreditationValidityPeriodMaxDays", "u32"],
  ["credential_schema_verifier_accreditation_validity_period_max_days", "credentialSchemaVerifierAccreditationValidityPeriodMaxDays", "u32"],
  ["credential_schema_holder_accreditation_validity_period_max_days", "credentialSchemaHolderAccreditationValidityPeriodMaxDays", "u32"],
  ["credential_schema_presentation_validity_period_max_days", "credentialSchemaPresentationValidityPeriodMaxDays", "u32"],
  ["credential_schema_creation_fee", "credentialSchemaCreationFee", "u64"],
]);

export const DeMsgUpdateParamsAminoConverter = updateParams("de", DeMsgUpdateParams, [
  ["vs_account_fee_period", "vsAccountFeePeriod", "dur"],
]);

export const DiMsgUpdateParamsAminoConverter = updateParams("di", DiMsgUpdateParams, [
  ["digest_creation_fee", "digestCreationFee", "u64"],
]);

export const DsMsgUpdateParamsAminoConverter = updateParams("ds", DsMsgUpdateParams, [
  ["validator_node_budget", "validatorNodeBudget", "dec"],
  ["validator_target_uptime", "validatorTargetUptime", "dec"],
  ["validator_min_uptime", "validatorMinUptime", "dec"],
  ["council_budget", "councilBudget", "dec"],
  ["foundation_budget", "foundationBudget", "dec"],
  ["foundation_account", "foundationAccount", "str"],
  ["vna_holder_max_yield_rate", "vnaHolderMaxYieldRate", "dec"],
  ["unbonding_period", "unbondingPeriod", "dur"],
  ["bonding_enabled", "bondingEnabled", "bool"],
]);

export const EcMsgUpdateParamsAminoConverter = updateParams("ec", EcMsgUpdateParams, [
  ["ecosystem_creation_fee", "ecosystemCreationFee", "u64"],
]);

export const GfMsgUpdateParamsAminoConverter = updateParams("gf", GfMsgUpdateParams, [
  ["gf_acceptance_grace_min", "gfAcceptanceGraceMin", "dur"],
  ["gf_document_creation_fee", "gfDocumentCreationFee", "u64"],
]);

export const TdMsgUpdateParamsAminoConverter = updateParams("td", TdMsgUpdateParams, [
  ["trust_deposit_rate", "trustDepositRate", "dec"],
  ["main_fiat_currency", "mainFiatCurrency", "str"],
  ["tu_peg_value_genesis", "tuPegValueGenesis", "dec"],
  ["tu_decay_rate", "tuDecayRate", "dec"],
  ["epoch_length", "epochLength", "dur"],
  ["vua_reward_rate", "vuaRewardRate", "dec"],
  ["vna_total_supply", "vnaTotalSupply", "u64"],
  ["network_gas_price", "networkGasPrice", "dec"],
  ["max_gas_per_msg_type", "maxGasPerMsgType", "maxGas"],
]);

export const VsMsgUpdateParamsAminoConverter = updateParams("vs", VsMsgUpdateParams, [
  ["vs_creation_fee", "vsCreationFee", "u64"],
  ["vid_rotation_max_transition", "vidRotationMaxTransition", "dur"],
  ["vs_max_published_credentials", "vsMaxPublishedCredentials", "u64"],
  ["vs_max_document_size", "vsMaxDocumentSize", "u64"],
]);

export const XrMsgUpdateParamsAminoConverter = updateParams("xr", XrMsgUpdateParams, [
  ["twap_window", "twapWindow", "dur"],
]);
