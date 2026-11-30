import type { AminoConverter } from "@cosmjs/stargate";
import {
  MsgRenewOnboarding,
  MsgStartOnboarding,
  MsgValidateOnboarding,
  MsgWithdrawOnboardingRequest,
} from "../codec/verana/ac/v1/tx";
import { clean, dateToIsoAmino, isoToDate, u32ToAmino, u64ToStrIfNonZero } from "./util/helpers";

const num = (v: any) => (v != null ? Number(v) : 0);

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
      validatorAccreditationId: num(a.validator_accreditation_id),
      validationFees: num(a.validation_fees),
      issuanceFees: num(a.issuance_fees),
      verificationFees: num(a.verification_fees),
      vuaRewardRate: a.vua_reward_rate ?? "",
      vsId: num(a.vs_id),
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
    MsgRenewOnboarding.fromPartial({ corporation: a.corporation ?? "", signer: a.signer ?? "", id: num(a.id) }),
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
      id: num(a.id),
      effectiveUntil: isoToDate(a.effective_until),
      validationFees: num(a.validation_fees),
      issuanceFees: num(a.issuance_fees),
      verificationFees: num(a.verification_fees),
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
    MsgWithdrawOnboardingRequest.fromPartial({ corporation: a.corporation ?? "", signer: a.signer ?? "", id: num(a.id) }),
};
