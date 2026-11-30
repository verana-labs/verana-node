import type { AminoConverter } from "@cosmjs/stargate";
import {
  MsgCreateRootAccreditation,
  MsgRevokeAccreditation,
  MsgSelfCreateAccreditation,
  MsgSetAccreditationEffectiveUntil,
} from "../codec/verana/ac/v1/tx";
import { clean, dateToIsoAmino, isoToDate, strToU64, u64ToStr, u64ToStrIfNonZero } from "./util/helpers";

const num = (s?: string) => (strToU64(s) != null ? Number(strToU64(s)!.toString()) : 0);

export const MsgCreateRootAccreditationAminoConverter: AminoConverter = {
  aminoType: "verana/x/ac/MsgCreateRootAccreditation",
  toAmino: (m: MsgCreateRootAccreditation) => clean({
    corporation: m.corporation ?? "",
    signer: m.signer ?? "",
    schema_id: u64ToStrIfNonZero(m.schemaId),
    vs_id: u64ToStrIfNonZero(m.vsId),
    effective_from: dateToIsoAmino(m.effectiveFrom),
    effective_until: dateToIsoAmino(m.effectiveUntil),
    validation_fees: u64ToStrIfNonZero(m.validationFees),
    issuance_fees: u64ToStrIfNonZero(m.issuanceFees),
    verification_fees: u64ToStrIfNonZero(m.verificationFees),
  }),
  fromAmino: (a: any): MsgCreateRootAccreditation =>
    MsgCreateRootAccreditation.fromPartial({
      corporation: a.corporation,
      signer: a.signer,
      schemaId: num(a.schema_id),
      vsId: num(a.vs_id),
      effectiveFrom: isoToDate(a.effective_from),
      effectiveUntil: isoToDate(a.effective_until),
      validationFees: num(a.validation_fees),
      issuanceFees: num(a.issuance_fees),
      verificationFees: num(a.verification_fees),
    }),
};

export const MsgSetAccreditationEffectiveUntilAminoConverter: AminoConverter = {
  aminoType: "verana/x/ac/MsgSetEffectiveUntil",
  toAmino: (m: MsgSetAccreditationEffectiveUntil) => clean({
    corporation: m.corporation ?? "",
    signer: m.signer ?? "",
    id: u64ToStr(m.id),
    effective_until: dateToIsoAmino(m.effectiveUntil),
  }),
  fromAmino: (a: any): MsgSetAccreditationEffectiveUntil =>
    MsgSetAccreditationEffectiveUntil.fromPartial({
      corporation: a.corporation,
      signer: a.signer,
      id: num(a.id),
      effectiveUntil: isoToDate(a.effective_until),
    }),
};

export const MsgRevokeAccreditationAminoConverter: AminoConverter = {
  aminoType: "verana/x/ac/MsgRevokeAccreditation",
  toAmino: (m: MsgRevokeAccreditation) => clean({
    corporation: m.corporation ?? "",
    signer: m.signer ?? "",
    id: u64ToStr(m.id),
  }),
  fromAmino: (a: any): MsgRevokeAccreditation =>
    MsgRevokeAccreditation.fromPartial({ corporation: a.corporation, signer: a.signer, id: num(a.id) }),
};

export const MsgSelfCreateAccreditationAminoConverter: AminoConverter = {
  aminoType: "verana/x/ac/MsgSelfCreateAccreditation",
  toAmino: (m: MsgSelfCreateAccreditation) => clean({
    corporation: m.corporation ?? "",
    signer: m.signer ?? "",
    role: m.role || undefined,
    validator_accreditation_id: u64ToStrIfNonZero(m.validatorAccreditationId),
    vs_id: u64ToStrIfNonZero(m.vsId),
    effective_from: dateToIsoAmino(m.effectiveFrom),
    effective_until: dateToIsoAmino(m.effectiveUntil),
    verification_fees: u64ToStrIfNonZero(m.verificationFees),
    validation_fees: u64ToStrIfNonZero(m.validationFees),
  }),
  fromAmino: (a: any): MsgSelfCreateAccreditation =>
    MsgSelfCreateAccreditation.fromPartial({
      corporation: a.corporation,
      signer: a.signer,
      role: a.role ?? 0,
      validatorAccreditationId: num(a.validator_accreditation_id),
      vsId: num(a.vs_id),
      effectiveFrom: isoToDate(a.effective_from),
      effectiveUntil: isoToDate(a.effective_until),
      verificationFees: num(a.verification_fees),
      validationFees: num(a.validation_fees),
    }),
};
