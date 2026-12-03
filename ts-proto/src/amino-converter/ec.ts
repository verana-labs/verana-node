import type { AminoConverter } from "@cosmjs/stargate";
import {
  MsgArchiveEcosystem,
  MsgCreateEcosystem,
  MsgUpdateEcosystem,
} from "../codec/verana/ec/v1/tx";
import { aminoToDuration, aminoToU64, clean, durationToAmino, u64ToStrIfNonZero } from "./util/helpers";

export const MsgCreateEcosystemAminoConverter: AminoConverter = {
  aminoType: "verana/x/ec/MsgCreateEcosystem",
  toAmino: ({ corporation, signer, vsId, language, docUrl, docDigestSri }: MsgCreateEcosystem) => clean({
    corporation: corporation || undefined,
    signer: signer || undefined,
    vs_id: u64ToStrIfNonZero(vsId as any),
    language: language || undefined,
    doc_url: docUrl || undefined,
    doc_digest_sri: docDigestSri || undefined,
  }),
  fromAmino: (value: any) =>
    MsgCreateEcosystem.fromPartial({
      corporation: value.corporation ?? "",
      signer: value.signer ?? "",
      vsId: aminoToU64(value.vs_id),
      language: value.language ?? "",
      docUrl: value.doc_url ?? "",
      docDigestSri: value.doc_digest_sri ?? "",
    }),
};

export const MsgUpdateEcosystemAminoConverter: AminoConverter = {
  aminoType: "verana/x/ec/MsgUpdateEcosystem",
  toAmino: ({ corporation, signer, id, vsId, transition }: MsgUpdateEcosystem) => clean({
    corporation: corporation || undefined,
    signer: signer || undefined,
    id: u64ToStrIfNonZero(id as any),
    vs_id: u64ToStrIfNonZero(vsId as any),
    transition: durationToAmino(transition),
  }),
  fromAmino: (value: any) =>
    MsgUpdateEcosystem.fromPartial({
      corporation: value.corporation ?? "",
      signer: value.signer ?? "",
      id: aminoToU64(value.id),
      vsId: aminoToU64(value.vs_id),
      transition: aminoToDuration(value.transition),
    }),
};

export const MsgArchiveEcosystemAminoConverter: AminoConverter = {
  aminoType: "verana/x/ec/MsgArchiveEcosystem",
  toAmino: ({ corporation, signer, id, archive }: MsgArchiveEcosystem) => clean({
    corporation: corporation || undefined,
    signer: signer || undefined,
    id: u64ToStrIfNonZero(id as any),
    archive: archive || undefined,
  }),
  fromAmino: (value: any) =>
    MsgArchiveEcosystem.fromPartial({
      corporation: value.corporation ?? "",
      signer: value.signer ?? "",
      id: aminoToU64(value.id),
      archive: value.archive ?? false,
    }),
};
