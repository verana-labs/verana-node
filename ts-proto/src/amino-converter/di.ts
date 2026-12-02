import type { AminoConverter } from "@cosmjs/stargate";
import { MsgRevokeDigest, MsgStoreDigest } from "../codec/verana/di/v1/tx";
import { aminoToBytes, bytesToAmino, clean, dateToIsoAmino, isoToDate, u64ToStrIfNonZero } from "./util/helpers";

export const MsgStoreDigestAminoConverter: AminoConverter = {
  aminoType: "verana/x/di/MsgStoreDigest",
  toAmino: (m: MsgStoreDigest) => clean({
    corporation: m.corporation || undefined,
    signer: m.signer || undefined,
    digest: bytesToAmino(m.digest),
    vs_id: u64ToStrIfNonZero(m.vsId),
    expires: dateToIsoAmino(m.expires),
  }),
  fromAmino: (a: any): MsgStoreDigest =>
    MsgStoreDigest.fromPartial({
      corporation: a.corporation ?? "",
      signer: a.signer ?? "",
      digest: aminoToBytes(a.digest),
      vsId: a.vs_id != null ? Number(a.vs_id) : 0,
      expires: isoToDate(a.expires),
    }),
};

export const MsgRevokeDigestAminoConverter: AminoConverter = {
  aminoType: "verana/x/di/MsgRevokeDigest",
  toAmino: (m: MsgRevokeDigest) => clean({
    corporation: m.corporation || undefined,
    signer: m.signer || undefined,
    digest: bytesToAmino(m.digest),
    accreditation_id: u64ToStrIfNonZero(m.accreditationId),
  }),
  fromAmino: (a: any): MsgRevokeDigest =>
    MsgRevokeDigest.fromPartial({
      corporation: a.corporation ?? "",
      signer: a.signer ?? "",
      digest: aminoToBytes(a.digest),
      accreditationId: a.accreditation_id != null ? Number(a.accreditation_id) : 0,
    }),
};
