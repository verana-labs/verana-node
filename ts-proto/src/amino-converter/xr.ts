import type { AminoConverter } from "@cosmjs/stargate";
import {
  MsgCreateExchangeRate,
  MsgGrantExchangeRateAuthorization,
  MsgRescaleExchangeRate,
  MsgRevokeExchangeRateAuthorization,
  MsgSetExchangeRateState,
  MsgUpdateExchangeRate,
} from "../codec/verana/xr/v1/tx";
import {
  aminoToDuration,
  aminoToU64,
  clean,
  dateToIsoAmino,
  durationToAmino,
  isoToDate,
  u32ToAmino,
  u64ToStrIfNonZero,
} from "./util/helpers";

export const MsgCreateExchangeRateAminoConverter: AminoConverter = {
  aminoType: "verana/x/xr/MsgCreateExchangeRate",
  toAmino: (m: MsgCreateExchangeRate) => clean({
    signer: m.signer || undefined,
    base_asset_type: m.baseAssetType || undefined,
    base_asset: m.baseAsset || undefined,
    quote_asset_type: m.quoteAssetType || undefined,
    quote_asset: m.quoteAsset || undefined,
    rate: u64ToStrIfNonZero(m.rate),
    rate_scale: u32ToAmino(m.rateScale),
    validity_duration: durationToAmino(m.validityDuration) ?? "0",
  }),
  fromAmino: (a: any): MsgCreateExchangeRate =>
    MsgCreateExchangeRate.fromPartial({
      signer: a.signer ?? "",
      baseAssetType: a.base_asset_type ?? 0,
      baseAsset: a.base_asset ?? "",
      quoteAssetType: a.quote_asset_type ?? 0,
      quoteAsset: a.quote_asset ?? "",
      rate: aminoToU64(a.rate),
      rateScale: a.rate_scale ?? 0,
      validityDuration: aminoToDuration(a.validity_duration),
    }),
};

export const MsgUpdateExchangeRateAminoConverter: AminoConverter = {
  aminoType: "verana/x/xr/MsgUpdateExchangeRate",
  toAmino: (m: MsgUpdateExchangeRate) => clean({
    signer: m.signer || undefined,
    id: u64ToStrIfNonZero(m.id),
    rate: u64ToStrIfNonZero(m.rate),
    rate_scale: u32ToAmino(m.rateScale),
    rate_scale_set: m.rateScaleSet ? true : undefined,
  }),
  fromAmino: (a: any): MsgUpdateExchangeRate =>
    MsgUpdateExchangeRate.fromPartial({
      signer: a.signer ?? "",
      id: aminoToU64(a.id),
      rate: aminoToU64(a.rate),
      rateScale: a.rate_scale ?? 0,
      rateScaleSet: a.rate_scale_set ?? false,
    }),
};

export const MsgRescaleExchangeRateAminoConverter: AminoConverter = {
  aminoType: "verana/x/xr/MsgRescaleExchangeRate",
  toAmino: (m: MsgRescaleExchangeRate) => clean({
    signer: m.signer || undefined,
    id: u64ToStrIfNonZero(m.id),
    rate_scale: u32ToAmino(m.rateScale),
    rate_scale_set: m.rateScaleSet ? true : undefined,
  }),
  fromAmino: (a: any): MsgRescaleExchangeRate =>
    MsgRescaleExchangeRate.fromPartial({
      signer: a.signer ?? "",
      id: aminoToU64(a.id),
      rateScale: a.rate_scale ?? 0,
      rateScaleSet: a.rate_scale_set ?? false,
    }),
};

export const MsgSetExchangeRateStateAminoConverter: AminoConverter = {
  aminoType: "verana/x/xr/MsgSetExchangeRateState",
  toAmino: (m: MsgSetExchangeRateState) => clean({
    signer: m.signer || undefined,
    id: u64ToStrIfNonZero(m.id),
    state: m.state ? true : undefined,
  }),
  fromAmino: (a: any): MsgSetExchangeRateState =>
    MsgSetExchangeRateState.fromPartial({
      signer: a.signer ?? "",
      id: aminoToU64(a.id),
      state: a.state ?? false,
    }),
};

export const MsgGrantExchangeRateAuthorizationAminoConverter: AminoConverter = {
  aminoType: "verana/x/xr/MsgGrantXrAuthz",
  toAmino: (m: MsgGrantExchangeRateAuthorization) => clean({
    signer: m.signer || undefined,
    xr_id: u64ToStrIfNonZero(m.xrId),
    feeder: m.feeder || undefined,
    expiration: dateToIsoAmino(m.expiration),
    min_interval: durationToAmino(m.minInterval),
    max_deviation_bps: u32ToAmino(m.maxDeviationBps),
  }),
  fromAmino: (a: any): MsgGrantExchangeRateAuthorization =>
    MsgGrantExchangeRateAuthorization.fromPartial({
      signer: a.signer ?? "",
      xrId: aminoToU64(a.xr_id),
      feeder: a.feeder ?? "",
      expiration: isoToDate(a.expiration),
      minInterval: aminoToDuration(a.min_interval),
      maxDeviationBps: a.max_deviation_bps ?? 0,
    }),
};

export const MsgRevokeExchangeRateAuthorizationAminoConverter: AminoConverter = {
  aminoType: "verana/x/xr/MsgRevokeXrAuthz",
  toAmino: (m: MsgRevokeExchangeRateAuthorization) => clean({
    signer: m.signer || undefined,
    xr_id: u64ToStrIfNonZero(m.xrId),
    feeder: m.feeder || undefined,
  }),
  fromAmino: (a: any): MsgRevokeExchangeRateAuthorization =>
    MsgRevokeExchangeRateAuthorization.fromPartial({
      signer: a.signer ?? "",
      xrId: aminoToU64(a.xr_id),
      feeder: a.feeder ?? "",
    }),
};
