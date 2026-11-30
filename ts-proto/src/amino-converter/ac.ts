import type { AminoConverter } from "@cosmjs/stargate";
import {
  MsgRenewOnboarding,
  MsgSetParticipationExclusion,
  MsgSlashParticipationTrustDeposit,
  MsgStartOnboarding,
  MsgTriggerResolver,
  MsgValidateOnboarding,
  MsgWithdrawOnboardingRequest,
} from "../codec/verana/ac/v1/tx";
import { clean, dateToIsoAmino, isoToDate, strToU64, u32ToAmino, u64ToStrIfNonZero } from "./util/helpers";

const u64 = (s: any) => (strToU64(s) != null ? Number(strToU64(s)!.toString()) : 0);

export const MsgSlashParticipationTrustDepositAminoConverter: AminoConverter = {
  aminoType: "verana/x/ac/MsgSlashParticipation",
  toAmino: ({ corporation, signer, vsId, schemaId, role, percent, exclude }: MsgSlashParticipationTrustDeposit) => clean({
    corporation,
    signer,
    vs_id: u64ToStrIfNonZero(vsId),
    schema_id: u64ToStrIfNonZero(schemaId),
    role: role || undefined,
    percent,
    exclude: exclude || undefined,
  }),
  fromAmino: (value: any) =>
    MsgSlashParticipationTrustDeposit.fromPartial({
      corporation: value.corporation,
      signer: value.signer,
      vsId: u64(value.vs_id),
      schemaId: u64(value.schema_id),
      role: value.role ?? 0,
      percent: value.percent,
      exclude: value.exclude ?? false,
    }),
};

export const MsgSetParticipationExclusionAminoConverter: AminoConverter = {
  aminoType: "verana/x/ac/MsgSetExclusion",
  toAmino: ({ corporation, signer, vsId, schemaId, role, excluded }: MsgSetParticipationExclusion) => clean({
    corporation,
    signer,
    vs_id: u64ToStrIfNonZero(vsId),
    schema_id: u64ToStrIfNonZero(schemaId),
    role: role || undefined,
    excluded: excluded || undefined,
  }),
  fromAmino: (value: any) =>
    MsgSetParticipationExclusion.fromPartial({
      corporation: value.corporation,
      signer: value.signer,
      vsId: u64(value.vs_id),
      schemaId: u64(value.schema_id),
      role: value.role ?? 0,
      excluded: value.excluded ?? false,
    }),
};

export const MsgTriggerResolverAminoConverter: AminoConverter = {
  aminoType: "verana/x/ac/MsgTriggerResolver",
  toAmino: ({ corporation, signer, vsId, id }: MsgTriggerResolver) => clean({
    corporation,
    signer,
    vs_id: u64ToStrIfNonZero(vsId),
    id: u64ToStrIfNonZero(id),
  }),
  fromAmino: (value: any) =>
    MsgTriggerResolver.fromPartial({
      corporation: value.corporation,
      signer: value.signer,
      vsId: u64(value.vs_id),
      id: u64(value.id),
    }),
};

export const MsgStartOnboardingAminoConverter: AminoConverter = {
  aminoType: "verana/x/ac/MsgStartOnboarding",
  toAmino: (m: MsgStartOnboarding) => clean({
    corporation: m.corporation || undefined,
    signer: m.signer || undefined,
    role: u32ToAmino(m.role),
    validator_accreditation_id: u64ToStrIfNonZero(m.validatorAccreditationId),
    validation_fees: u64ToStrIfNonZero(m.validationFees),
    issuance_fees: u64ToStrIfNonZero(m.issuanceFees),
    verification_fees: u64ToStrIfNonZero(m.verificationFees),
    vua_reward_rate: m.vuaRewardRate || undefined,
    vs_id: u64ToStrIfNonZero(m.vsId),
  }),
  fromAmino: (a: any) =>
    MsgStartOnboarding.fromPartial({
      corporation: a.corporation ?? "",
      signer: a.signer ?? "",
      role: a.role ?? 0,
      validatorAccreditationId: u64(a.validator_accreditation_id),
      validationFees: u64(a.validation_fees),
      issuanceFees: u64(a.issuance_fees),
      verificationFees: u64(a.verification_fees),
      vuaRewardRate: a.vua_reward_rate ?? "",
      vsId: u64(a.vs_id),
    }),
};

export const MsgRenewOnboardingAminoConverter: AminoConverter = {
  aminoType: "verana/x/ac/MsgRenewOnboarding",
  toAmino: (m: MsgRenewOnboarding) => clean({
    corporation: m.corporation || undefined,
    signer: m.signer || undefined,
    id: u64ToStrIfNonZero(m.id),
  }),
  fromAmino: (a: any) =>
    MsgRenewOnboarding.fromPartial({ corporation: a.corporation ?? "", signer: a.signer ?? "", id: u64(a.id) }),
};

export const MsgValidateOnboardingAminoConverter: AminoConverter = {
  aminoType: "verana/x/ac/MsgValidateOnboarding",
  toAmino: (m: MsgValidateOnboarding) => clean({
    corporation: m.corporation || undefined,
    signer: m.signer || undefined,
    id: u64ToStrIfNonZero(m.id),
    effective_until: dateToIsoAmino(m.effectiveUntil),
    validation_fees: u64ToStrIfNonZero(m.validationFees),
    issuance_fees: u64ToStrIfNonZero(m.issuanceFees),
    verification_fees: u64ToStrIfNonZero(m.verificationFees),
    onboarding_summary_digest: m.onboardingSummaryDigest || undefined,
    issuance_fee_discount: m.issuanceFeeDiscount,
    verification_fee_discount: m.verificationFeeDiscount,
  }),
  fromAmino: (a: any) =>
    MsgValidateOnboarding.fromPartial({
      corporation: a.corporation ?? "",
      signer: a.signer ?? "",
      id: u64(a.id),
      effectiveUntil: isoToDate(a.effective_until),
      validationFees: u64(a.validation_fees),
      issuanceFees: u64(a.issuance_fees),
      verificationFees: u64(a.verification_fees),
      onboardingSummaryDigest: a.onboarding_summary_digest ?? "",
      issuanceFeeDiscount: a.issuance_fee_discount ?? "",
      verificationFeeDiscount: a.verification_fee_discount ?? "",
    }),
};

export const MsgWithdrawOnboardingRequestAminoConverter: AminoConverter = {
  aminoType: "verana/x/ac/MsgWithdrawOnboarding",
  toAmino: (m: MsgWithdrawOnboardingRequest) => clean({
    corporation: m.corporation || undefined,
    signer: m.signer || undefined,
    id: u64ToStrIfNonZero(m.id),
  }),
  fromAmino: (a: any) =>
    MsgWithdrawOnboardingRequest.fromPartial({ corporation: a.corporation ?? "", signer: a.signer ?? "", id: u64(a.id) }),
};
