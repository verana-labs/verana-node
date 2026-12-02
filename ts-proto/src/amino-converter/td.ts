import type { AminoConverter } from "@cosmjs/stargate";
import {
  MsgRepaySlash,
  MsgSetCorporationExclusion,
  MsgSlashTrustDeposit,
} from "../codec/verana/td/v1/tx";
import { clean, strToU64, u64ToStrIfNonZero } from "./util/helpers";

const u64 = (s: any) => (strToU64(s) != null ? Number(strToU64(s)!.toString()) : 0);

export const MsgSlashTrustDepositAminoConverter: AminoConverter = {
  aminoType: "verana/x/td/MsgSlashTrustDeposit",
  toAmino: ({ signer, corporationId, percent, exclude }: MsgSlashTrustDeposit) => clean({
    signer,
    corporation_id: u64ToStrIfNonZero(corporationId),
    percent,
    exclude: exclude || undefined,
  }),
  fromAmino: (value: any) =>
    MsgSlashTrustDeposit.fromPartial({
      signer: value.signer,
      corporationId: u64(value.corporation_id),
      percent: value.percent,
      exclude: value.exclude ?? false,
    }),
};

export const MsgRepaySlashAminoConverter: AminoConverter = {
  aminoType: "verana/x/td/MsgRepaySlash",
  toAmino: ({ corporation, signer, vsId, schemaId, role }: MsgRepaySlash) => clean({
    corporation,
    signer,
    vs_id: u64ToStrIfNonZero(vsId),
    schema_id: u64ToStrIfNonZero(schemaId),
    role: role || undefined,
  }),
  fromAmino: (value: any) =>
    MsgRepaySlash.fromPartial({
      corporation: value.corporation,
      signer: value.signer,
      vsId: u64(value.vs_id),
      schemaId: u64(value.schema_id),
      role: value.role ?? 0,
    }),
};

export const MsgSetCorporationExclusionAminoConverter: AminoConverter = {
  aminoType: "verana/x/td/MsgSetCorporationExclusion",
  toAmino: ({ signer, corporationId, excluded }: MsgSetCorporationExclusion) => clean({
    signer,
    corporation_id: u64ToStrIfNonZero(corporationId),
    excluded: excluded || undefined,
  }),
  fromAmino: (value: any) =>
    MsgSetCorporationExclusion.fromPartial({
      signer: value.signer,
      corporationId: u64(value.corporation_id),
      excluded: value.excluded ?? false,
    }),
};
