import type { AminoConverter } from "@cosmjs/stargate";
import { decodePubkey, encodePubkey } from "@cosmjs/proto-signing";
import {
  Description,
  MsgAddValidator,
  MsgRemoveValidator,
  MsgSelfRemoveValidator,
} from "../codec/verana/poa/v1/tx";
import { clean } from "./util/helpers";

const descriptionToAmino = (d?: Description) => clean({
  moniker: d?.moniker || undefined,
  identity: d?.identity || undefined,
  website: d?.website || undefined,
  security_contact: d?.securityContact || undefined,
  details: d?.details || undefined,
});

export const MsgAddValidatorAminoConverter: AminoConverter = {
  aminoType: "verana/x/poa/MsgAddValidator",
  toAmino: (m: MsgAddValidator) => clean({
    authority: m.authority || undefined,
    validator_address: m.validatorAddress || undefined,
    description: descriptionToAmino(m.description),
    pubkey: m.pubkey ? decodePubkey(m.pubkey) : undefined,
  }),
  fromAmino: (a: any) =>
    MsgAddValidator.fromPartial({
      authority: a.authority ?? "",
      validatorAddress: a.validator_address ?? "",
      description: Description.fromPartial({
        moniker: a.description?.moniker ?? "",
        identity: a.description?.identity ?? "",
        website: a.description?.website ?? "",
        securityContact: a.description?.security_contact ?? "",
        details: a.description?.details ?? "",
      }),
      pubkey: a.pubkey ? encodePubkey(a.pubkey) : undefined,
    }),
};

export const MsgRemoveValidatorAminoConverter: AminoConverter = {
  aminoType: "verana/x/poa/MsgRemoveValidator",
  toAmino: (m: MsgRemoveValidator) => clean({
    authority: m.authority || undefined,
    validator_address: m.validatorAddress || undefined,
  }),
  fromAmino: (a: any) =>
    MsgRemoveValidator.fromPartial({ authority: a.authority ?? "", validatorAddress: a.validator_address ?? "" }),
};

export const MsgSelfRemoveValidatorAminoConverter: AminoConverter = {
  aminoType: "verana/x/poa/MsgSelfRemoveValidator",
  toAmino: (m: MsgSelfRemoveValidator) => clean({ validator_address: m.validatorAddress || undefined }),
  fromAmino: (a: any) => MsgSelfRemoveValidator.fromPartial({ validatorAddress: a.validator_address ?? "" }),
};
