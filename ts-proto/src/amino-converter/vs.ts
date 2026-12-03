import type { AminoConverter } from "@cosmjs/stargate";
import { MsgRegisterVerifiableService } from "../codec/verana/vs/v1/tx";
import { clean } from "./util/helpers";

export const MsgRegisterVerifiableServiceAminoConverter: AminoConverter = {
  aminoType: "verana/x/vs/MsgRegisterVS",
  toAmino: ({ corporation, signer, vid, vsAccount }: MsgRegisterVerifiableService) => clean({
    corporation: corporation || undefined,
    signer: signer || undefined,
    vid: vid || undefined,
    vs_account: vsAccount || undefined,
  }),
  fromAmino: (value: any) =>
    MsgRegisterVerifiableService.fromPartial({
      corporation: value.corporation ?? "",
      signer: value.signer ?? "",
      vid: value.vid ?? "",
      vsAccount: value.vs_account ?? "",
    }),
};
