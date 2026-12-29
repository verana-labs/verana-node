import type { AminoConverter } from "@cosmjs/stargate";
import {
  MsgRegisterVerifiableService,
  MsgRotateVerifiableIdentifier,
  MsgUpdateVerifiableService,
} from "../codec/verana/vs/v1/tx";
import { aminoToDuration, aminoToU64, clean, durationToAmino, u64ToStrIfNonZero } from "./util/helpers";

export const MsgRegisterVerifiableServiceAminoConverter: AminoConverter = {
  aminoType: "verana/x/vs/MsgRegisterVS",
  toAmino: (m: MsgRegisterVerifiableService) => clean({
    corporation: m.corporation || undefined,
    signer: m.signer || undefined,
    vid: m.vid || undefined,
    vs_account: m.vsAccount || undefined,
    vs_account_msg_types: m.vsAccountMsgTypes?.length ? m.vsAccountMsgTypes : undefined,
    vs_account_spend_limit: m.vsAccountSpendLimit?.length ? m.vsAccountSpendLimit : undefined,
    vs_account_fee_spend_limit: m.vsAccountFeeSpendLimit?.length ? m.vsAccountFeeSpendLimit : undefined,
    vs_account_period: durationToAmino(m.vsAccountPeriod),
  }),
  fromAmino: (a: any) =>
    MsgRegisterVerifiableService.fromPartial({
      corporation: a.corporation ?? "",
      signer: a.signer ?? "",
      vid: a.vid ?? "",
      vsAccount: a.vs_account ?? "",
      vsAccountMsgTypes: a.vs_account_msg_types ?? [],
      vsAccountSpendLimit: a.vs_account_spend_limit ?? [],
      vsAccountFeeSpendLimit: a.vs_account_fee_spend_limit ?? [],
      vsAccountPeriod: aminoToDuration(a.vs_account_period),
    }),
};

export const MsgUpdateVerifiableServiceAminoConverter: AminoConverter = {
  aminoType: "verana/x/vs/MsgUpdateVerifiableService",
  toAmino: (m: MsgUpdateVerifiableService) => clean({
    corporation: m.corporation || undefined,
    signer: m.signer || undefined,
    vs_id: u64ToStrIfNonZero(m.vsId),
    vs_account: m.vsAccount || undefined,
    vs_account_msg_types: m.vsAccountMsgTypes?.length ? m.vsAccountMsgTypes : undefined,
    vs_account_spend_limit: m.vsAccountSpendLimit?.length ? m.vsAccountSpendLimit : undefined,
    vs_account_fee_spend_limit: m.vsAccountFeeSpendLimit?.length ? m.vsAccountFeeSpendLimit : undefined,
    vs_account_period: durationToAmino(m.vsAccountPeriod),
    reserved_vid: m.reservedVid || undefined,
    release_reserved_vid: m.releaseReservedVid || undefined,
    clear_vs_account: m.clearVsAccount || undefined,
  }),
  fromAmino: (a: any) =>
    MsgUpdateVerifiableService.fromPartial({
      corporation: a.corporation ?? "",
      signer: a.signer ?? "",
      vsId: aminoToU64(a.vs_id),
      vsAccount: a.vs_account ?? "",
      vsAccountMsgTypes: a.vs_account_msg_types ?? [],
      vsAccountSpendLimit: a.vs_account_spend_limit ?? [],
      vsAccountFeeSpendLimit: a.vs_account_fee_spend_limit ?? [],
      vsAccountPeriod: aminoToDuration(a.vs_account_period),
      reservedVid: a.reserved_vid ?? "",
      releaseReservedVid: a.release_reserved_vid ?? false,
      clearVsAccount: a.clear_vs_account ?? false,
    }),
};

export const MsgRotateVerifiableIdentifierAminoConverter: AminoConverter = {
  aminoType: "verana/x/vs/MsgRotateVID",
  toAmino: (m: MsgRotateVerifiableIdentifier) => clean({
    signer: m.signer || undefined,
    vs_id: u64ToStrIfNonZero(m.vsId),
    vid: m.vid || undefined,
    transition: durationToAmino(m.transition),
  }),
  fromAmino: (a: any) =>
    MsgRotateVerifiableIdentifier.fromPartial({
      signer: a.signer ?? "",
      vsId: aminoToU64(a.vs_id),
      vid: a.vid ?? "",
      transition: aminoToDuration(a.transition),
    }),
};
