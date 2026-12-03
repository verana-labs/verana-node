import type { AminoConverter } from "@cosmjs/stargate";
import {
  MsgGrantDelegateAuthorization,
  MsgGrantSponsorship,
  MsgRevokeDelegateAuthorization,
  MsgRevokeSponsorship,
} from "../codec/verana/de/v1/tx";
import {
  aminoToDuration,
  aminoToU64,
  clean,
  dateToIsoAmino,
  durationToAmino,
  isoToDate,
  u64ToStrIfNonZero,
} from "./util/helpers";

export const MsgGrantDelegateAuthorizationAminoConverter: AminoConverter = {
  aminoType: "verana/x/de/MsgGrantDelegateAuthz",
  toAmino: (m: MsgGrantDelegateAuthorization) => clean({
    corporation: m.corporation || undefined,
    signer: m.signer || undefined,
    grantee: m.grantee || undefined,
    msg_types: m.msgTypes?.length ? m.msgTypes : undefined,
    expiration: dateToIsoAmino(m.expiration),
    authz_spend_limit: m.authzSpendLimit?.length ? m.authzSpendLimit : undefined,
    authz_spend_limit_period: durationToAmino(m.authzSpendLimitPeriod),
    feegrant_spend_limit: m.feegrantSpendLimit?.length ? m.feegrantSpendLimit : undefined,
    feegrant_spend_limit_period: durationToAmino(m.feegrantSpendLimitPeriod),
  }),
  fromAmino: (a: any): MsgGrantDelegateAuthorization =>
    MsgGrantDelegateAuthorization.fromPartial({
      corporation: a.corporation ?? "",
      signer: a.signer ?? "",
      grantee: a.grantee ?? "",
      msgTypes: a.msg_types ?? [],
      expiration: isoToDate(a.expiration),
      authzSpendLimit: a.authz_spend_limit ?? [],
      authzSpendLimitPeriod: aminoToDuration(a.authz_spend_limit_period),
      feegrantSpendLimit: a.feegrant_spend_limit ?? [],
      feegrantSpendLimitPeriod: aminoToDuration(a.feegrant_spend_limit_period),
    }),
};

export const MsgRevokeDelegateAuthorizationAminoConverter: AminoConverter = {
  aminoType: "verana/x/de/MsgRevokeDelegateAuthz",
  toAmino: ({ corporation, signer, grantee }: MsgRevokeDelegateAuthorization) => clean({
    corporation: corporation || undefined,
    signer: signer || undefined,
    grantee: grantee || undefined,
  }),
  fromAmino: (value: any) =>
    MsgRevokeDelegateAuthorization.fromPartial({
      corporation: value.corporation,
      signer: value.signer,
      grantee: value.grantee,
    }),
};

export const MsgGrantSponsorshipAminoConverter: AminoConverter = {
  aminoType: "verana/x/de/MsgGrantSponsorship",
  toAmino: (m: MsgGrantSponsorship) => clean({
    signer: m.signer || undefined,
    sponsored_corporation_id: u64ToStrIfNonZero(m.sponsoredCorporationId),
    msg_types: m.msgTypes?.length ? m.msgTypes : undefined,
    spend_limit: m.spendLimit?.length ? m.spendLimit : undefined,
    period: durationToAmino(m.period),
    expiration: dateToIsoAmino(m.expiration),
    covers_fees: m.coversFees || undefined,
    fee_spend_limit: m.feeSpendLimit?.length ? m.feeSpendLimit : undefined,
  }),
  fromAmino: (a: any) =>
    MsgGrantSponsorship.fromPartial({
      signer: a.signer ?? "",
      sponsoredCorporationId: aminoToU64(a.sponsored_corporation_id),
      msgTypes: a.msg_types ?? [],
      spendLimit: a.spend_limit ?? [],
      period: aminoToDuration(a.period),
      expiration: isoToDate(a.expiration),
      coversFees: a.covers_fees ?? false,
      feeSpendLimit: a.fee_spend_limit ?? [],
    }),
};

export const MsgRevokeSponsorshipAminoConverter: AminoConverter = {
  aminoType: "verana/x/de/MsgRevokeSponsorship",
  toAmino: (m: MsgRevokeSponsorship) => clean({
    corporation: m.corporation || undefined,
    signer: m.signer || undefined,
    sponsored_corporation_id: u64ToStrIfNonZero(m.sponsoredCorporationId),
  }),
  fromAmino: (a: any) =>
    MsgRevokeSponsorship.fromPartial({
      corporation: a.corporation ?? "",
      signer: a.signer ?? "",
      sponsoredCorporationId: aminoToU64(a.sponsored_corporation_id),
    }),
};
