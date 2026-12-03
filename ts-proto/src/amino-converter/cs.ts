import type { AminoConverter } from "@cosmjs/stargate";
import type Long from "long";
import {
  MsgArchiveCredentialSchema,
  MsgCreateCredentialSchema,
  MsgUpdateCredentialSchema,
} from "../codec/verana/cs/v1/tx";
import {
  aminoToDuration,
  aminoToU64,
  clean,
  durationToAmino,
  fromOptU32Amino,
  toOptU32Amino,
  u32ToAmino,
  u64ToStr,
  u64ToStrIfNonZero,
} from "./util/helpers";

const idsToAmino = (ids?: Long[]) => (ids?.length ? ids.map((id) => u64ToStr(id)!) : undefined);
const idsFromAmino = (ids?: string[]) => (ids ?? []).map((id) => aminoToU64(id));

export const MsgCreateCredentialSchemaAminoConverter: AminoConverter = {
  aminoType: "verana/x/cs/MsgCreateCredentialSchema",
  toAmino: (m: MsgCreateCredentialSchema) => clean({
    corporation: m.corporation || undefined,
    signer: m.signer || undefined,
    ecosystem_id: u64ToStrIfNonZero(m.ecosystemId),
    json_schema: m.jsonSchema || undefined,
    issuer_grantor_accreditation_validity_period: toOptU32Amino(m.issuerGrantorAccreditationValidityPeriod),
    verifier_grantor_accreditation_validity_period: toOptU32Amino(m.verifierGrantorAccreditationValidityPeriod),
    issuer_accreditation_validity_period: toOptU32Amino(m.issuerAccreditationValidityPeriod),
    verifier_accreditation_validity_period: toOptU32Amino(m.verifierAccreditationValidityPeriod),
    holder_accreditation_validity_period: toOptU32Amino(m.holderAccreditationValidityPeriod),
    issuer_onboarding_mode: u32ToAmino(m.issuerOnboardingMode),
    verifier_onboarding_mode: u32ToAmino(m.verifierOnboardingMode),
    holder_onboarding_mode: u32ToAmino(m.holderOnboardingMode),
    pricing_asset_type: m.pricingAssetType || undefined,
    pricing_asset: m.pricingAsset || undefined,
    digest_algorithm: m.digestAlgorithm || undefined,
    verifier_credential_schema_ids: idsToAmino(m.verifierCredentialSchemaIds),
    subject_kind: u32ToAmino(m.subjectKind),
    presentation_mode: u32ToAmino(m.presentationMode),
    credential_format: u32ToAmino(m.credentialFormat),
    credential_anchoring: u32ToAmino(m.credentialAnchoring),
    presentation_validity_period: durationToAmino(m.presentationValidityPeriod),
  }),
  fromAmino: (a: any): MsgCreateCredentialSchema =>
    MsgCreateCredentialSchema.fromPartial({
      corporation: a.corporation ?? "",
      signer: a.signer ?? "",
      ecosystemId: aminoToU64(a.ecosystem_id),
      jsonSchema: a.json_schema ?? "",
      issuerGrantorAccreditationValidityPeriod: fromOptU32Amino(a.issuer_grantor_accreditation_validity_period),
      verifierGrantorAccreditationValidityPeriod: fromOptU32Amino(a.verifier_grantor_accreditation_validity_period),
      issuerAccreditationValidityPeriod: fromOptU32Amino(a.issuer_accreditation_validity_period),
      verifierAccreditationValidityPeriod: fromOptU32Amino(a.verifier_accreditation_validity_period),
      holderAccreditationValidityPeriod: fromOptU32Amino(a.holder_accreditation_validity_period),
      issuerOnboardingMode: a.issuer_onboarding_mode ?? 0,
      verifierOnboardingMode: a.verifier_onboarding_mode ?? 0,
      holderOnboardingMode: a.holder_onboarding_mode ?? 0,
      pricingAssetType: a.pricing_asset_type ?? 0,
      pricingAsset: a.pricing_asset ?? "",
      digestAlgorithm: a.digest_algorithm ?? "",
      verifierCredentialSchemaIds: idsFromAmino(a.verifier_credential_schema_ids),
      subjectKind: a.subject_kind ?? 0,
      presentationMode: a.presentation_mode ?? 0,
      credentialFormat: a.credential_format ?? 0,
      credentialAnchoring: a.credential_anchoring ?? 0,
      presentationValidityPeriod: aminoToDuration(a.presentation_validity_period),
    }),
};

export const MsgUpdateCredentialSchemaAminoConverter: AminoConverter = {
  aminoType: "verana/x/cs/MsgUpdateCredentialSchema",
  toAmino: (m: MsgUpdateCredentialSchema) => clean({
    corporation: m.corporation || undefined,
    signer: m.signer || undefined,
    id: u64ToStrIfNonZero(m.id),
    issuer_grantor_accreditation_validity_period: toOptU32Amino(m.issuerGrantorAccreditationValidityPeriod),
    verifier_grantor_accreditation_validity_period: toOptU32Amino(m.verifierGrantorAccreditationValidityPeriod),
    issuer_accreditation_validity_period: toOptU32Amino(m.issuerAccreditationValidityPeriod),
    verifier_accreditation_validity_period: toOptU32Amino(m.verifierAccreditationValidityPeriod),
    holder_accreditation_validity_period: toOptU32Amino(m.holderAccreditationValidityPeriod),
    presentation_validity_period: durationToAmino(m.presentationValidityPeriod),
    verifier_credential_schema_ids: idsToAmino(m.verifierCredentialSchemaIds),
  }),
  fromAmino: (a: any) =>
    MsgUpdateCredentialSchema.fromPartial({
      corporation: a.corporation ?? "",
      signer: a.signer ?? "",
      id: aminoToU64(a.id),
      issuerGrantorAccreditationValidityPeriod: fromOptU32Amino(a.issuer_grantor_accreditation_validity_period),
      verifierGrantorAccreditationValidityPeriod: fromOptU32Amino(a.verifier_grantor_accreditation_validity_period),
      issuerAccreditationValidityPeriod: fromOptU32Amino(a.issuer_accreditation_validity_period),
      verifierAccreditationValidityPeriod: fromOptU32Amino(a.verifier_accreditation_validity_period),
      holderAccreditationValidityPeriod: fromOptU32Amino(a.holder_accreditation_validity_period),
      presentationValidityPeriod: aminoToDuration(a.presentation_validity_period),
      verifierCredentialSchemaIds: idsFromAmino(a.verifier_credential_schema_ids),
    }),
};

export const MsgArchiveCredentialSchemaAminoConverter: AminoConverter = {
  aminoType: "verana/x/cs/MsgArchiveCredentialSchema",
  toAmino: (m: MsgArchiveCredentialSchema) => ({
    corporation: m.corporation || undefined,
    signer: m.signer || undefined,
    id: u64ToStrIfNonZero(m.id),
    archive: m.archive || undefined,
  }),
  fromAmino: (a: any): MsgArchiveCredentialSchema =>
    MsgArchiveCredentialSchema.fromPartial({
      corporation: a.corporation,
      signer: a.signer,
      id: aminoToU64(a.id),
      archive: a.archive ?? false,
    }),
};
