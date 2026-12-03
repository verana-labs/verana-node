import type { AminoConverter } from "@cosmjs/stargate";
import {
  Member,
  MsgCreateCorporation,
  MsgSetSponsor,
  MsgUpdateCorporation,
} from "../codec/verana/co/v1/tx";
import { decisionPolicyFromAmino, decisionPolicyToAmino } from "./group";
import { aminoToDuration, aminoToU64, clean, durationToAmino, u64ToStrIfNonZero } from "./util/helpers";

// Members serialize as plain objects in amino.
function memberToAmino(m: Member) {
  return clean({
    address: m.address || undefined,
    weight: m.weight || undefined,
    metadata: m.metadata || undefined,
  });
}

function memberFromAmino(a: any): Member {
  return Member.fromPartial({
    address: a.address ?? "",
    weight: a.weight ?? "",
    metadata: a.metadata ?? "",
  });
}

export const MsgCreateCorporationAminoConverter: AminoConverter = {
  aminoType: "verana/x/co/MsgCreateCorporation",
  toAmino: (m: MsgCreateCorporation) => clean({
    signer: m.signer || undefined,
    members: m.members && m.members.length > 0 ? m.members.map(memberToAmino) : null,
    group_metadata: m.groupMetadata || undefined,
    group_policy_metadata: m.groupPolicyMetadata || undefined,
    decision_policy: decisionPolicyToAmino(m.decisionPolicy),
    language: m.language || undefined,
    doc_url: m.docUrl || undefined,
    doc_digest_sri: m.docDigestSri || undefined,
    vid: m.vid || undefined,
    vs_account: m.vsAccount || undefined,
    ngf_version: m.ngfVersion || undefined,
    vs_account_msg_types: m.vsAccountMsgTypes?.length ? m.vsAccountMsgTypes : undefined,
    vs_account_spend_limit: m.vsAccountSpendLimit?.length ? m.vsAccountSpendLimit : undefined,
    vs_account_fee_spend_limit: m.vsAccountFeeSpendLimit?.length ? m.vsAccountFeeSpendLimit : undefined,
    vs_account_period: durationToAmino(m.vsAccountPeriod),
  }),
  fromAmino: (a: any): MsgCreateCorporation =>
    MsgCreateCorporation.fromPartial({
      signer: a.signer ?? "",
      members: Array.isArray(a.members) ? a.members.map(memberFromAmino) : [],
      groupMetadata: a.group_metadata ?? "",
      groupPolicyMetadata: a.group_policy_metadata ?? "",
      decisionPolicy: decisionPolicyFromAmino(a.decision_policy),
      language: a.language ?? "",
      docUrl: a.doc_url ?? "",
      docDigestSri: a.doc_digest_sri ?? "",
      vid: a.vid ?? "",
      vsAccount: a.vs_account ?? "",
      ngfVersion: a.ngf_version ?? 0,
      vsAccountMsgTypes: a.vs_account_msg_types ?? [],
      vsAccountSpendLimit: a.vs_account_spend_limit ?? [],
      vsAccountFeeSpendLimit: a.vs_account_fee_spend_limit ?? [],
      vsAccountPeriod: aminoToDuration(a.vs_account_period),
    }),
};

export const MsgUpdateCorporationAminoConverter: AminoConverter = {
  aminoType: "verana/x/co/MsgUpdateCorporation",
  toAmino: ({ corporation, signer, vsId }: MsgUpdateCorporation) => clean({
    corporation: corporation || undefined,
    signer: signer || undefined,
    vs_id: u64ToStrIfNonZero(vsId as any),
  }),
  fromAmino: (value: any) =>
    MsgUpdateCorporation.fromPartial({
      corporation: value.corporation ?? "",
      signer: value.signer ?? "",
      vsId: aminoToU64(value.vs_id),
    }),
};

export const MsgSetSponsorAminoConverter: AminoConverter = {
  aminoType: "verana/x/co/MsgSetSponsor",
  toAmino: ({ signer, sponsorCorporationId }: MsgSetSponsor) => clean({
    signer: signer || undefined,
    sponsor_corporation_id: u64ToStrIfNonZero(sponsorCorporationId as any),
  }),
  fromAmino: (value: any) =>
    MsgSetSponsor.fromPartial({
      signer: value.signer ?? "",
      sponsorCorporationId: aminoToU64(value.sponsor_corporation_id),
    }),
};
