import Long from "long";
import type { Duration } from "../../codec/google/protobuf/duration";
import type { OptionalUInt32 } from "../../codec/verana/cs/v1/tx";

export const clean = <T extends Record<string, any>>(o: T): T => {
  Object.keys(o).forEach((k) => o[k] === undefined && delete o[k]);
  return o;
};

export const u64ToStr = (v?: Long | string | number | null) =>
  v != null ? Long.fromValue(v, true).toString() : undefined;

export const u64ToStrIfNonZero = (v?: Long | string | number | null) => {
  if (v == null) return undefined;
  const value = Long.fromValue(v, true);
  return value.isZero() ? undefined : value.toString();
};

export const strToU64 = (s?: string | null) =>
  s != null ? Long.fromString(s, true) : undefined;

// strToU64Num refuses a uint64 that a number cannot hold exactly instead of rounding it.
export const strToU64Num = (s?: string | null): number => {
  if (s == null) return 0;
  const v = Long.fromString(s, true);
  const n = v.toNumber();
  if (v.toString() !== s || n >= 2 ** 64 || !Long.fromNumber(n, true).equals(v)) {
    throw new Error(`uint64 ${s} has no exact number form`);
  }
  return n;
};

export const u32ToAmino = (n?: number | null) =>
  n == null ? undefined : (((n >>> 0) === 0) ? undefined : (n >>> 0));

export const pickOptionalUInt32 = (v: any): OptionalUInt32 | undefined => {
  if (v === undefined || v === null) return undefined;
  if (typeof v === "string" && v.trim() === "") return undefined;
  const n = Number(v);
  if (!Number.isFinite(n)) return undefined;
  return { value: n >>> 0 };
};

export const pickU32 = pickOptionalUInt32;

export const toOptU32Amino = (m?: { value: number } | undefined) => {
  if (!m) return undefined;
  const value = Number(m.value) >>> 0;
  return value === 0 ? {} : { value };
};

export const fromOptU32Amino = (x: any): OptionalUInt32 | undefined => {
  if (x == null) return undefined;
  if (typeof x === "object" && x.value == null) return { value: 0 };

  const n = typeof x === "object" ? x.value : x;
  if (n === undefined || n === null) return undefined;
  if (typeof n === "string" && n.trim() === "") return undefined;

  return { value: Number(n) >>> 0 };
};

export const dateToIsoAmino = (d?: Date | null) => {
  if (d == null) return undefined;
  return d
    .toISOString()
    .replace(/\.000Z$/, "Z")
    .replace(/(\.\d*?[1-9])0+Z$/, "$1Z");
};

export const isoToDate = (s?: string | null) =>
  s != null ? new Date(s) : undefined;

export const dateToAmino = dateToIsoAmino;
export const dateFromAmino = isoToDate;

const NANOS_PER_SECOND = 1_000_000_000;

export const durationToAmino = (d?: Duration | null) => {
  if (!d) return undefined;
  return Long.fromValue(d.seconds)
    .multiply(NANOS_PER_SECOND)
    .add(d.nanos || 0)
    .toString();
};

export const aminoToDuration = (
  d?:
    | string
    | number
    | { seconds?: string | number | null; nanos?: string | number | null }
    | null,
): Duration | undefined => {
  if (!d) return undefined;
  if (typeof d === "object") {
    return {
      seconds: d.seconds == null ? 0 : Number(d.seconds),
      nanos: d.nanos == null ? 0 : Number(d.nanos),
    };
  }
  const total = Long.fromString(String(d));
  return {
    seconds: total.divide(NANOS_PER_SECOND).toNumber(),
    nanos: total.mod(NANOS_PER_SECOND).toNumber(),
  };
};

// bytes fields are base64 in amino JSON; empty is omitted.
export const bytesToAmino = (b?: Uint8Array | null) => {
  if (b == null || b.length === 0) return undefined;
  if ((globalThis as any).Buffer) return globalThis.Buffer.from(b).toString("base64");
  let bin = "";
  b.forEach((c) => (bin += String.fromCharCode(c)));
  return globalThis.btoa(bin);
};

export const aminoToBytes = (s?: string | null): Uint8Array => {
  if (!s) return new Uint8Array();
  if ((globalThis as any).Buffer) return Uint8Array.from(globalThis.Buffer.from(s, "base64"));
  const bin = globalThis.atob(s);
  return Uint8Array.from(bin, (c) => c.charCodeAt(0));
};
