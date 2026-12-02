import type { AminoConverter, AminoTypes } from "@cosmjs/stargate";
import type { Registry } from "@cosmjs/proto-signing";
import {
  MsgExec,
  MsgLeaveGroup,
  MsgSubmitProposal,
  MsgUpdateGroupAdmin,
  MsgUpdateGroupMembers,
  MsgUpdateGroupMetadata,
  MsgUpdateGroupPolicyAdmin,
  MsgUpdateGroupPolicyDecisionPolicy,
  MsgUpdateGroupPolicyMetadata,
  MsgVote,
  MsgWithdrawProposal,
} from "cosmjs-types/cosmos/group/v1/tx";
import { PercentageDecisionPolicy, ThresholdDecisionPolicy } from "cosmjs-types/cosmos/group/v1/types";
import { clean } from "./util/helpers";

// Amino converters for the cosmos x/group messages, with the amino names of
// the group codec (verana-labs/cosmos-group codec.go).
//
// CosmJS ships createGroupAminoConverters() as an empty {} because
// MsgSubmitProposal.messages is an Any[] that requires recursive amino
// encoding — the converter needs the AminoTypes registry to transcode each
// inner message. This factory receives that registry via closure at
// construction time (see createVeranaAminoTypes in signing.ts).
//
// Field encoding notes (verified with go amino.MarshalJSON):
//   - exec: integer; absent when 0 (EXEC_UNSPECIFIED)
//   - option: integer (VoteOption enum)
//   - proposal_id, group_id: string (uint64 → string)
//   - messages[].type: amino type of the inner message
//   - messages[].value: amino fields of the inner message (recursively encoded)

type AnyLike = { typeUrl: string; value: Uint8Array };

const idToAmino = (v?: bigint) => (v ? v.toString() : undefined);
const idFromAmino = (v?: string) => BigInt(v ?? 0);

// Duration ({ seconds: bigint, nanos }) as the amino nanosecond integer string.
function durationToNanosStr(d: { seconds?: bigint; nanos?: number } | undefined): string {
  if (!d) return "0";
  const secs = d.seconds ?? BigInt(0);
  const nanos = d.nanos ?? 0;
  return String(secs * BigInt(1_000_000_000) + BigInt(nanos));
}

function nanosStrToDuration(ns: string | undefined): { seconds: bigint; nanos: number } {
  const n = BigInt(ns ?? "0");
  return { seconds: n / BigInt(1_000_000_000), nanos: Number(n % BigInt(1_000_000_000)) };
}

const windowsToAmino = (w: any) =>
  w
    ? {
        voting_period: durationToNanosStr(w.votingPeriod),
        min_execution_period: durationToNanosStr(w.minExecutionPeriod),
      }
    : undefined;

const windowsFromAmino = (w: any) =>
  w
    ? {
        votingPeriod: nanosStrToDuration(w.voting_period),
        minExecutionPeriod: nanosStrToDuration(w.min_execution_period),
      }
    : undefined;

// A decision policy Any is {"type": <amino name>, "value": <amino fields>}.
export function decisionPolicyToAmino(a: AnyLike | undefined): any {
  if (!a || !a.typeUrl) return undefined;

  if (a.typeUrl === "/cosmos.group.v1.ThresholdDecisionPolicy") {
    const dp = ThresholdDecisionPolicy.decode(a.value);
    return {
      type: "cosmos-sdk/ThresholdDecisionPolicy",
      value: clean({ threshold: dp.threshold || undefined, windows: windowsToAmino(dp.windows) }),
    };
  }

  if (a.typeUrl === "/cosmos.group.v1.PercentageDecisionPolicy") {
    const dp = PercentageDecisionPolicy.decode(a.value);
    return {
      type: "cosmos-sdk/PercentageDecisionPolicy",
      value: clean({ percentage: dp.percentage || undefined, windows: windowsToAmino(dp.windows) }),
    };
  }

  // Fallback for unknown Any types.
  return clean({
    type: a.typeUrl || undefined,
    value: a.value && a.value.length > 0 ? Buffer.from(a.value).toString("base64") : undefined,
  });
}

export function decisionPolicyFromAmino(v: any): AnyLike | undefined {
  if (!v) return undefined;
  const val = v.value ?? {};

  if (v.type === "cosmos-sdk/ThresholdDecisionPolicy") {
    const dp = ThresholdDecisionPolicy.fromPartial({ threshold: val.threshold ?? "", windows: windowsFromAmino(val.windows) });
    return { typeUrl: "/cosmos.group.v1.ThresholdDecisionPolicy", value: ThresholdDecisionPolicy.encode(dp).finish() };
  }

  if (v.type === "cosmos-sdk/PercentageDecisionPolicy") {
    const dp = PercentageDecisionPolicy.fromPartial({ percentage: val.percentage ?? "", windows: windowsFromAmino(val.windows) });
    return { typeUrl: "/cosmos.group.v1.PercentageDecisionPolicy", value: PercentageDecisionPolicy.encode(dp).finish() };
  }

  // Fallback: treat value as base64-encoded proto bytes.
  const bytes = v.value ? new Uint8Array(Buffer.from(v.value, "base64")) : new Uint8Array();
  return { typeUrl: v.type ?? "", value: bytes };
}

// flat converts a message whose fields are strings and uint64 ids.
const flat = (aminoType: string, Msg: any, fields: [amino: string, ts: string, id?: true][]): AminoConverter => ({
  aminoType,
  toAmino: (m: any) => clean(Object.fromEntries(fields.map(([a, t, id]) => [a, id ? idToAmino(m[t]) : m[t] || undefined]))),
  fromAmino: (v: any) => Msg.fromPartial(Object.fromEntries(fields.map(([a, t, id]) => [t, id ? idFromAmino(v[a]) : v[a] ?? ""]))),
});

export function createGroupAminoConverters(
  getAminoTypes: () => AminoTypes,
  registry: Registry,
): Record<string, AminoConverter> {
  const encodeInner = (any: { typeUrl: string; value: Uint8Array }) => {
    const genType = registry.lookupType(any.typeUrl);
    const decoded = genType ? genType.decode(any.value) : any;
    return getAminoTypes().toAmino({ typeUrl: any.typeUrl, value: decoded });
  };

  const decodeInner = (aminoMsg: any): { typeUrl: string; value: Uint8Array } => {
    const protoMsg = getAminoTypes().fromAmino(aminoMsg);
    const genType = registry.lookupType(protoMsg.typeUrl);
    const encoded = genType
      ? (genType as any).encode(protoMsg.value).finish()
      : new Uint8Array();
    return { typeUrl: protoMsg.typeUrl, value: encoded };
  };

  return {
    "/cosmos.group.v1.MsgSubmitProposal": {
      aminoType: "cosmos-sdk/group/MsgSubmitProposal",
      toAmino: (msg: MsgSubmitProposal) =>
        clean({
          group_policy_address: msg.groupPolicyAddress || undefined,
          proposers: msg.proposers?.length ? msg.proposers : undefined,
          metadata: msg.metadata || undefined,
          title: msg.title || undefined,
          summary: msg.summary || undefined,
          messages: msg.messages?.length
            ? msg.messages.map(encodeInner)
            : undefined,
          exec: msg.exec || undefined,
        }),
      fromAmino: (value: any): MsgSubmitProposal =>
        MsgSubmitProposal.fromPartial({
          groupPolicyAddress: value.group_policy_address ?? "",
          proposers: Array.isArray(value.proposers) ? value.proposers : [],
          metadata: value.metadata ?? "",
          title: value.title ?? "",
          summary: value.summary ?? "",
          messages: Array.isArray(value.messages)
            ? value.messages.map(decodeInner)
            : [],
          exec: value.exec ?? 0,
        }),
    },

    "/cosmos.group.v1.MsgVote": {
      aminoType: "cosmos-sdk/group/MsgVote",
      toAmino: (msg: MsgVote) =>
        clean({
          proposal_id: idToAmino(msg.proposalId),
          voter: msg.voter || undefined,
          option: msg.option || undefined,
          metadata: msg.metadata || undefined,
          exec: msg.exec || undefined,
        }),
      fromAmino: (value: any): MsgVote =>
        MsgVote.fromPartial({
          proposalId: idFromAmino(value.proposal_id),
          voter: value.voter ?? "",
          option: value.option ?? 0,
          metadata: value.metadata ?? "",
          exec: value.exec ?? 0,
        }),
    },

    "/cosmos.group.v1.MsgExec": flat("cosmos-sdk/group/MsgExec", MsgExec, [["proposal_id", "proposalId", true], ["executor", "executor"]]),
    "/cosmos.group.v1.MsgWithdrawProposal": flat("cosmos-sdk/group/MsgWithdrawProposal", MsgWithdrawProposal, [["proposal_id", "proposalId", true], ["address", "address"]]),
    "/cosmos.group.v1.MsgLeaveGroup": flat("cosmos-sdk/group/MsgLeaveGroup", MsgLeaveGroup, [["address", "address"], ["group_id", "groupId", true]]),
    "/cosmos.group.v1.MsgUpdateGroupAdmin": flat("cosmos-sdk/MsgUpdateGroupAdmin", MsgUpdateGroupAdmin, [["admin", "admin"], ["group_id", "groupId", true], ["new_admin", "newAdmin"]]),
    "/cosmos.group.v1.MsgUpdateGroupMetadata": flat("cosmos-sdk/MsgUpdateGroupMetadata", MsgUpdateGroupMetadata, [["admin", "admin"], ["group_id", "groupId", true], ["metadata", "metadata"]]),
    "/cosmos.group.v1.MsgUpdateGroupPolicyAdmin": flat("cosmos-sdk/MsgUpdateGroupPolicyAdmin", MsgUpdateGroupPolicyAdmin, [["admin", "admin"], ["group_policy_address", "groupPolicyAddress"], ["new_admin", "newAdmin"]]),
    "/cosmos.group.v1.MsgUpdateGroupPolicyMetadata": flat("cosmos-sdk/MsgUpdateGroupPolicyMetadata", MsgUpdateGroupPolicyMetadata, [["admin", "admin"], ["group_policy_address", "groupPolicyAddress"], ["metadata", "metadata"]]),

    // member_updates is null when empty; a weight of "0" removes the member.
    "/cosmos.group.v1.MsgUpdateGroupMembers": {
      aminoType: "cosmos-sdk/MsgUpdateGroupMembers",
      toAmino: (msg: MsgUpdateGroupMembers) =>
        clean({
          admin: msg.admin || undefined,
          group_id: idToAmino(msg.groupId),
          member_updates: msg.memberUpdates?.length
            ? msg.memberUpdates.map((m) => clean({ address: m.address || undefined, weight: m.weight || undefined, metadata: m.metadata || undefined }))
            : null,
        }),
      fromAmino: (value: any): MsgUpdateGroupMembers =>
        MsgUpdateGroupMembers.fromPartial({
          admin: value.admin ?? "",
          groupId: idFromAmino(value.group_id),
          memberUpdates: (value.member_updates ?? []).map((m: any) => ({ address: m.address ?? "", weight: m.weight ?? "", metadata: m.metadata ?? "" })),
        }),
    },

    "/cosmos.group.v1.MsgUpdateGroupPolicyDecisionPolicy": {
      aminoType: "cosmos-sdk/MsgUpdateGroupDecisionPolicy",
      toAmino: (msg: MsgUpdateGroupPolicyDecisionPolicy) =>
        clean({
          admin: msg.admin || undefined,
          group_policy_address: msg.groupPolicyAddress || undefined,
          decision_policy: decisionPolicyToAmino(msg.decisionPolicy),
        }),
      fromAmino: (value: any): MsgUpdateGroupPolicyDecisionPolicy =>
        MsgUpdateGroupPolicyDecisionPolicy.fromPartial({
          admin: value.admin ?? "",
          groupPolicyAddress: value.group_policy_address ?? "",
          decisionPolicy: decisionPolicyFromAmino(value.decision_policy),
        }),
    },
  };
}
