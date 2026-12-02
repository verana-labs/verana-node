import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { createVeranaAminoTypes, createVeranaRegistry, veranaTypeUrls } from "../../src/signing";

// Golden written by app/amino_parity_test.go from the app's legacy amino sign handler.
type Case = { name: string; type_url: string; proto: string; amino: { type: string; value: unknown } };
const cases: Case[] = JSON.parse(readFileSync(join(__dirname, "../fixtures/amino-parity.json"), "utf8"));

const registry = createVeranaRegistry();
const aminoTypes = createVeranaAminoTypes();

const sortKeys = (v: any): any =>
  Array.isArray(v)
    ? v.map(sortKeys)
    : v && typeof v === "object"
      ? Object.fromEntries(Object.keys(v).sort().map((k) => [k, sortKeys(v[k])]))
      : v;
const canonical = (v: unknown) => JSON.stringify(sortKeys(JSON.parse(JSON.stringify(v))));

// The chain re-encodes every message, so an unset field it always signs equals
// its zero; the "empty" golden cases list those fields per message type.
const alwaysSigned = new Map(cases.filter((c) => c.name.startsWith("empty ")).map((c) => [c.type_url, c.amino.value as any]));
const camel = (k: string) => k.replace(/_([a-z])/g, (_, x) => x.toUpperCase());
const isZero = (v: any) =>
  v === undefined || v === null || v === "" || v === "0" || v === "0s" || (Array.isArray(v) && v.length === 0) ||
  (typeof v === "object" && !Array.isArray(v) && Object.keys(v).length === 0);
function dropAlwaysSigned(obj: any, template: any) {
  for (const [k, t] of Object.entries(template ?? {})) {
    const key = camel(k);
    if (t && typeof t === "object" && obj[key] && typeof obj[key] === "object") dropAlwaysSigned(obj[key], t);
    if (isZero(obj[key])) delete obj[key];
  }
}
// normalized is the message's proto JSON, with nested proposal messages decoded.
function normalized(typeUrl: string, msg: any): any {
  const type: any = registry.lookupType(typeUrl);
  const obj = JSON.parse(JSON.stringify(type.toJSON(msg)));
  if (typeUrl === "/cosmos.group.v1.MsgSubmitProposal") {
    obj.messages = (msg.messages ?? []).map((m: any) => ({ typeUrl: m.typeUrl, value: normalized(m.typeUrl, registry.decode(m)) }));
  }
  dropAlwaysSigned(obj, alwaysSigned.get(typeUrl));
  return obj;
}

const covered = new Set(cases.map((c) => c.type_url));
const groupTypeUrls = Object.keys((aminoTypes as any).register).filter((u) => u.startsWith("/cosmos.group."));
for (const typeUrl of [...Object.values(veranaTypeUrls), ...groupTypeUrls]) {
  assert.ok(covered.has(typeUrl), `no golden case for ${typeUrl}`);
}

const failures: string[] = [];
for (const c of cases) {
  const value = registry.decode({ typeUrl: c.type_url, value: Uint8Array.from(Buffer.from(c.proto, "base64")) });
  const amino = aminoTypes.toAmino({ typeUrl: c.type_url, value });
  if (canonical(amino) !== canonical(c.amino)) {
    failures.push(`${c.name}: ${canonical(amino)} != ${canonical(c.amino)}`);
    continue;
  }
  // cosmjs sends fromAmino(signed): it must give the signed JSON and the same message back.
  const back = aminoTypes.fromAmino(amino);
  if (back.typeUrl !== c.type_url || canonical(aminoTypes.toAmino(back)) !== canonical(amino)) {
    failures.push(`${c.name}: amino round trip changed the signed JSON`);
    continue;
  }
  const before = canonical(normalized(c.type_url, value));
  const after = canonical(normalized(c.type_url, back.value));
  if (after !== before) {
    failures.push(`${c.name}: amino round trip changed the message: ${before} -> ${after}`);
  }
}
assert.deepEqual(failures, [], failures.join("\n"));

console.log(`amino parity OK (${cases.length} cases)`);
