import type { AminoConverter } from "@cosmjs/stargate";
import {
  MsgRepaySlash,
  MsgSetCorporationExclusion,
  MsgSlashTrustDeposit,
} from "../codec/verana/td/v1/tx";
import { aminoToU64, clean, u64ToStrIfNonZero } from "./util/helpers";


export const MsgSlashTrustDepositAminoConverter: AminoConverter = {
  aminoType: "verana/x/td/MsgSlashTrustDeposit",
  toAmino: ({ signer, corporationId, percent, exclude }: MsgSlashTrustDeposit) => clean({
    signer: signer || undefined,
    corporation_id: u64ToStrIfNonZero(corporationId),
    percent: percent || "0",
    exclude: exclude || undefined,
  }),
  fromAmino: (value: any) =>
    MsgSlashTrustDeposit.fromPartial({
      signer: value.signer,
      corporationId: aminoToU64(value.corporation_id),
      percent: value.percent,
      exclude: value.exclude ?? false,
    }),
};

export const MsgRepaySlashAminoConverter: AminoConverter = {
  aminoType: "verana/x/td/MsgRepaySlash",
  toAmino: ({ corporation, signer, vsId, schemaId, role }: MsgRepaySlash) => clean({
    corporation: corporation || undefined,
    signer: signer || undefined,
    vs_id: u64ToStrIfNonZero(vsId),
    schema_id: u64ToStrIfNonZero(schemaId),
    role: role || undefined,
  }),
  fromAmino: (value: any) =>
    MsgRepaySlash.fromPartial({
      corporation: value.corporation,
      signer: value.signer,
      vsId: aminoToU64(value.vs_id),
      schemaId: aminoToU64(value.schema_id),
      role: value.role ?? 0,
    }),
};

export const MsgSetCorporationExclusionAminoConverter: AminoConverter = {
  aminoType: "verana/x/td/MsgSetCorporationExclusion",
  toAmino: ({ signer, corporationId, excluded }: MsgSetCorporationExclusion) => clean({
    signer: signer || undefined,
    corporation_id: u64ToStrIfNonZero(corporationId),
    excluded: excluded || undefined,
  }),
  fromAmino: (value: any) =>
    MsgSetCorporationExclusion.fromPartial({
      signer: value.signer,
      corporationId: aminoToU64(value.corporation_id),
      excluded: value.excluded ?? false,
    }),
};
