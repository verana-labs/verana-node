import { GeneratedType, Registry } from "@cosmjs/proto-signing";
import { AminoTypes, defaultRegistryTypes, createDefaultAminoConverters } from "@cosmjs/stargate";
import { createGroupAminoConverters } from "./amino-converter/group";
import {
  MsgRenewOnboarding,
  MsgCreateRootAccreditation,
  MsgRecordCredentialIssuance,
  MsgRecordCredentialPresentation,
  MsgRevokeAccreditation,
  MsgSelfCreateAccreditation,
  MsgSetAccreditationEffectiveUntil,
  MsgSetParticipationExclusion,
  MsgSlashParticipationTrustDeposit,
  MsgStartOnboarding,
  MsgTriggerResolver,
  MsgValidateOnboarding,
  MsgWithdrawOnboardingRequest,
} from "./codec/verana/ac/v1/tx";
import {
  MsgRenewOnboardingAminoConverter,
  MsgCreateRootAccreditationAminoConverter,
  MsgRecordCredentialIssuanceAminoConverter,
  MsgRecordCredentialPresentationAminoConverter,
  MsgRevokeAccreditationAminoConverter,
  MsgSelfCreateAccreditationAminoConverter,
  MsgSetAccreditationEffectiveUntilAminoConverter,
  MsgSetParticipationExclusionAminoConverter,
  MsgSlashParticipationTrustDepositAminoConverter,
  MsgStartOnboardingAminoConverter,
  MsgTriggerResolverAminoConverter,
  MsgValidateOnboardingAminoConverter,
  MsgWithdrawOnboardingRequestAminoConverter,
} from "./amino-converter/ac";
import {
  MsgCreateCorporation,
  MsgUpdateCorporation,
  MsgSetSponsor,
} from "./codec/verana/co/v1/tx";
import {
  MsgArchiveCredentialSchema,
  MsgCreateCredentialSchema,
  MsgUpdateCredentialSchema,
} from "./codec/verana/cs/v1/tx";
import {
  MsgGrantDelegateAuthorization,
  MsgGrantSponsorship,
  MsgRevokeDelegateAuthorization,
  MsgRevokeSponsorship,
} from "./codec/verana/de/v1/tx";
import { MsgRevokeDigest, MsgStoreDigest } from "./codec/verana/di/v1/tx";
import {
  MsgArchiveEcosystem,
  MsgCreateEcosystem,
  MsgUpdateEcosystem,
} from "./codec/verana/ec/v1/tx";
import {
  MsgAcceptCorporationGovernanceFramework,
  MsgAcceptGovernanceFrameworkVersion,
  MsgAddGovernanceFrameworkDocument,
  MsgIncreaseActiveGovernanceFrameworkVersion,
} from "./codec/verana/gf/v1/tx";
import {
  MsgRepaySlash,
  MsgSetCorporationExclusion,
  MsgSlashTrustDeposit,
} from "./codec/verana/td/v1/tx";
import {
  MsgCreateExchangeRate,
  MsgGrantExchangeRateAuthorization,
  MsgRescaleExchangeRate,
  MsgRevokeExchangeRateAuthorization,
  MsgSetExchangeRateState,
  MsgUpdateExchangeRate,
} from "./codec/verana/xr/v1/tx";
import {
  MsgRegisterVerifiableService,
  MsgRotateVerifiableIdentifier,
  MsgUpdateVerifiableService,
} from "./codec/verana/vs/v1/tx";
import { MsgAddValidator, MsgRemoveValidator, MsgSelfRemoveValidator } from "./codec/verana/poa/v1/tx";
import { MsgUpdateParams as AcMsgUpdateParams } from "./codec/verana/ac/v1/tx";
import { MsgUpdateParams as CoMsgUpdateParams } from "./codec/verana/co/v1/tx";
import { MsgUpdateParams as CsMsgUpdateParams } from "./codec/verana/cs/v1/tx";
import { MsgUpdateParams as DeMsgUpdateParams } from "./codec/verana/de/v1/tx";
import { MsgUpdateParams as DiMsgUpdateParams } from "./codec/verana/di/v1/tx";
import { MsgUpdateParams as DsMsgUpdateParams } from "./codec/verana/ds/v1/tx";
import { MsgUpdateParams as EcMsgUpdateParams } from "./codec/verana/ec/v1/tx";
import { MsgUpdateParams as GfMsgUpdateParams } from "./codec/verana/gf/v1/tx";
import { MsgUpdateParams as TdMsgUpdateParams } from "./codec/verana/td/v1/tx";
import { MsgUpdateParams as VsMsgUpdateParams } from "./codec/verana/vs/v1/tx";
import { MsgUpdateParams as XrMsgUpdateParams } from "./codec/verana/xr/v1/tx";
import {
  MsgCreateCorporationAminoConverter,
  MsgUpdateCorporationAminoConverter,
  MsgSetSponsorAminoConverter,
} from "./amino-converter/co";
import {
  MsgArchiveCredentialSchemaAminoConverter,
  MsgCreateCredentialSchemaAminoConverter,
  MsgUpdateCredentialSchemaAminoConverter,
} from "./amino-converter/cs";
import {
  MsgGrantDelegateAuthorizationAminoConverter,
  MsgGrantSponsorshipAminoConverter,
  MsgRevokeDelegateAuthorizationAminoConverter,
  MsgRevokeSponsorshipAminoConverter,
} from "./amino-converter/de";
import { MsgRevokeDigestAminoConverter, MsgStoreDigestAminoConverter } from "./amino-converter/di";
import {
  MsgArchiveEcosystemAminoConverter,
  MsgCreateEcosystemAminoConverter,
  MsgUpdateEcosystemAminoConverter,
} from "./amino-converter/ec";
import {
  MsgAcceptCorporationGovernanceFrameworkAminoConverter,
  MsgAcceptGovernanceFrameworkVersionAminoConverter,
  MsgAddGovernanceFrameworkDocumentAminoConverter,
  MsgIncreaseActiveGovernanceFrameworkVersionAminoConverter,
} from "./amino-converter/gf";
import {
  MsgRepaySlashAminoConverter,
  MsgSetCorporationExclusionAminoConverter,
  MsgSlashTrustDepositAminoConverter,
} from "./amino-converter/td";
import {
  MsgCreateExchangeRateAminoConverter,
  MsgGrantExchangeRateAuthorizationAminoConverter,
  MsgRescaleExchangeRateAminoConverter,
  MsgRevokeExchangeRateAuthorizationAminoConverter,
  MsgSetExchangeRateStateAminoConverter,
  MsgUpdateExchangeRateAminoConverter,
} from "./amino-converter/xr";
import {
  MsgRegisterVerifiableServiceAminoConverter,
  MsgRotateVerifiableIdentifierAminoConverter,
  MsgUpdateVerifiableServiceAminoConverter,
} from "./amino-converter/vs";
import {
  MsgAddValidatorAminoConverter,
  MsgRemoveValidatorAminoConverter,
  MsgSelfRemoveValidatorAminoConverter,
} from "./amino-converter/poa";
import {
  AcMsgUpdateParamsAminoConverter,
  CoMsgUpdateParamsAminoConverter,
  CsMsgUpdateParamsAminoConverter,
  DeMsgUpdateParamsAminoConverter,
  DiMsgUpdateParamsAminoConverter,
  DsMsgUpdateParamsAminoConverter,
  EcMsgUpdateParamsAminoConverter,
  GfMsgUpdateParamsAminoConverter,
  TdMsgUpdateParamsAminoConverter,
  VsMsgUpdateParamsAminoConverter,
  XrMsgUpdateParamsAminoConverter,
} from "./amino-converter/params";

export const veranaTypeUrls = {
  MsgCreateCorporation: "/verana.co.v1.MsgCreateCorporation",
  MsgUpdateCorporation: "/verana.co.v1.MsgUpdateCorporation",
  MsgSetSponsor: "/verana.co.v1.MsgSetSponsor",
  MsgCreateEcosystem: "/verana.ec.v1.MsgCreateEcosystem",
  MsgUpdateEcosystem: "/verana.ec.v1.MsgUpdateEcosystem",
  MsgArchiveEcosystem: "/verana.ec.v1.MsgArchiveEcosystem",
  MsgAddGovernanceFrameworkDocument: "/verana.gf.v1.MsgAddGovernanceFrameworkDocument",
  MsgIncreaseActiveGovernanceFrameworkVersion: "/verana.gf.v1.MsgIncreaseActiveGovernanceFrameworkVersion",
  MsgAcceptGovernanceFrameworkVersion: "/verana.gf.v1.MsgAcceptGovernanceFrameworkVersion",
  MsgAcceptCorporationGovernanceFramework: "/verana.gf.v1.MsgAcceptCorporationGovernanceFramework",
  MsgCreateCredentialSchema: "/verana.cs.v1.MsgCreateCredentialSchema",
  MsgUpdateCredentialSchema: "/verana.cs.v1.MsgUpdateCredentialSchema",
  MsgArchiveCredentialSchema: "/verana.cs.v1.MsgArchiveCredentialSchema",
  MsgSlashTrustDeposit: "/verana.td.v1.MsgSlashTrustDeposit",
  MsgRepaySlash: "/verana.td.v1.MsgRepaySlash",
  MsgSetCorporationExclusion: "/verana.td.v1.MsgSetCorporationExclusion",
  MsgSlashParticipationTrustDeposit: "/verana.ac.v1.MsgSlashParticipationTrustDeposit",
  MsgSetParticipationExclusion: "/verana.ac.v1.MsgSetParticipationExclusion",
  MsgTriggerResolver: "/verana.ac.v1.MsgTriggerResolver",
  MsgGrantDelegateAuthorization: "/verana.de.v1.MsgGrantDelegateAuthorization",
  MsgRevokeDelegateAuthorization: "/verana.de.v1.MsgRevokeDelegateAuthorization",
  MsgStoreDigest: "/verana.di.v1.MsgStoreDigest",
  MsgRevokeDigest: "/verana.di.v1.MsgRevokeDigest",
  MsgCreateExchangeRate: "/verana.xr.v1.MsgCreateExchangeRate",
  MsgUpdateExchangeRate: "/verana.xr.v1.MsgUpdateExchangeRate",
  MsgSetExchangeRateState: "/verana.xr.v1.MsgSetExchangeRateState",
  MsgGrantExchangeRateAuthorization: "/verana.xr.v1.MsgGrantExchangeRateAuthorization",
  MsgRescaleExchangeRate: "/verana.xr.v1.MsgRescaleExchangeRate",
  MsgRevokeExchangeRateAuthorization: "/verana.xr.v1.MsgRevokeExchangeRateAuthorization",
  MsgRegisterVerifiableService: "/verana.vs.v1.MsgRegisterVerifiableService",
  MsgStartOnboarding: "/verana.ac.v1.MsgStartOnboarding",
  MsgRenewOnboarding: "/verana.ac.v1.MsgRenewOnboarding",
  MsgValidateOnboarding: "/verana.ac.v1.MsgValidateOnboarding",
  MsgWithdrawOnboardingRequest: "/verana.ac.v1.MsgWithdrawOnboardingRequest",
  MsgCreateRootAccreditation: "/verana.ac.v1.MsgCreateRootAccreditation",
  MsgSetAccreditationEffectiveUntil: "/verana.ac.v1.MsgSetAccreditationEffectiveUntil",
  MsgRevokeAccreditation: "/verana.ac.v1.MsgRevokeAccreditation",
  MsgSelfCreateAccreditation: "/verana.ac.v1.MsgSelfCreateAccreditation",
  MsgRecordCredentialIssuance: "/verana.ac.v1.MsgRecordCredentialIssuance",
  MsgRecordCredentialPresentation: "/verana.ac.v1.MsgRecordCredentialPresentation",
  MsgGrantSponsorship: "/verana.de.v1.MsgGrantSponsorship",
  MsgRevokeSponsorship: "/verana.de.v1.MsgRevokeSponsorship",
  MsgUpdateVerifiableService: "/verana.vs.v1.MsgUpdateVerifiableService",
  MsgRotateVerifiableIdentifier: "/verana.vs.v1.MsgRotateVerifiableIdentifier",
  MsgAddValidator: "/verana.poa.v1.MsgAddValidator",
  MsgRemoveValidator: "/verana.poa.v1.MsgRemoveValidator",
  MsgSelfRemoveValidator: "/verana.poa.v1.MsgSelfRemoveValidator",
  AcMsgUpdateParams: "/verana.ac.v1.MsgUpdateParams",
  CoMsgUpdateParams: "/verana.co.v1.MsgUpdateParams",
  CsMsgUpdateParams: "/verana.cs.v1.MsgUpdateParams",
  DeMsgUpdateParams: "/verana.de.v1.MsgUpdateParams",
  DiMsgUpdateParams: "/verana.di.v1.MsgUpdateParams",
  DsMsgUpdateParams: "/verana.ds.v1.MsgUpdateParams",
  EcMsgUpdateParams: "/verana.ec.v1.MsgUpdateParams",
  GfMsgUpdateParams: "/verana.gf.v1.MsgUpdateParams",
  TdMsgUpdateParams: "/verana.td.v1.MsgUpdateParams",
  VsMsgUpdateParams: "/verana.vs.v1.MsgUpdateParams",
  XrMsgUpdateParams: "/verana.xr.v1.MsgUpdateParams",
} as const;

export const typeUrls = veranaTypeUrls;

export const veranaRegistryTypes: ReadonlyArray<[string, GeneratedType]> = [
  [veranaTypeUrls.MsgCreateCorporation, MsgCreateCorporation as GeneratedType],
  [veranaTypeUrls.MsgUpdateCorporation, MsgUpdateCorporation as GeneratedType],
  [veranaTypeUrls.MsgSetSponsor, MsgSetSponsor as GeneratedType],
  [veranaTypeUrls.MsgCreateEcosystem, MsgCreateEcosystem as GeneratedType],
  [veranaTypeUrls.MsgUpdateEcosystem, MsgUpdateEcosystem as GeneratedType],
  [veranaTypeUrls.MsgArchiveEcosystem, MsgArchiveEcosystem as GeneratedType],
  [veranaTypeUrls.MsgAddGovernanceFrameworkDocument, MsgAddGovernanceFrameworkDocument as GeneratedType],
  [veranaTypeUrls.MsgIncreaseActiveGovernanceFrameworkVersion, MsgIncreaseActiveGovernanceFrameworkVersion as GeneratedType],
  [veranaTypeUrls.MsgAcceptGovernanceFrameworkVersion, MsgAcceptGovernanceFrameworkVersion as GeneratedType],
  [veranaTypeUrls.MsgAcceptCorporationGovernanceFramework, MsgAcceptCorporationGovernanceFramework as GeneratedType],
  [veranaTypeUrls.MsgCreateCredentialSchema, MsgCreateCredentialSchema as GeneratedType],
  [veranaTypeUrls.MsgUpdateCredentialSchema, MsgUpdateCredentialSchema as GeneratedType],
  [veranaTypeUrls.MsgArchiveCredentialSchema, MsgArchiveCredentialSchema as GeneratedType],
  [veranaTypeUrls.MsgSlashTrustDeposit, MsgSlashTrustDeposit as GeneratedType],
  [veranaTypeUrls.MsgRepaySlash, MsgRepaySlash as GeneratedType],
  [veranaTypeUrls.MsgSetCorporationExclusion, MsgSetCorporationExclusion as GeneratedType],
  [veranaTypeUrls.MsgSlashParticipationTrustDeposit, MsgSlashParticipationTrustDeposit as GeneratedType],
  [veranaTypeUrls.MsgSetParticipationExclusion, MsgSetParticipationExclusion as GeneratedType],
  [veranaTypeUrls.MsgTriggerResolver, MsgTriggerResolver as GeneratedType],
  [veranaTypeUrls.MsgGrantDelegateAuthorization, MsgGrantDelegateAuthorization as GeneratedType],
  [veranaTypeUrls.MsgRevokeDelegateAuthorization, MsgRevokeDelegateAuthorization as GeneratedType],
  [veranaTypeUrls.MsgStoreDigest, MsgStoreDigest as GeneratedType],
  [veranaTypeUrls.MsgRevokeDigest, MsgRevokeDigest as GeneratedType],
  [veranaTypeUrls.MsgCreateExchangeRate, MsgCreateExchangeRate as GeneratedType],
  [veranaTypeUrls.MsgUpdateExchangeRate, MsgUpdateExchangeRate as GeneratedType],
  [veranaTypeUrls.MsgSetExchangeRateState, MsgSetExchangeRateState as GeneratedType],
  [veranaTypeUrls.MsgGrantExchangeRateAuthorization, MsgGrantExchangeRateAuthorization as GeneratedType],
  [veranaTypeUrls.MsgRescaleExchangeRate, MsgRescaleExchangeRate as GeneratedType],
  [veranaTypeUrls.MsgRevokeExchangeRateAuthorization, MsgRevokeExchangeRateAuthorization as GeneratedType],
  [veranaTypeUrls.MsgRegisterVerifiableService, MsgRegisterVerifiableService as GeneratedType],
  [veranaTypeUrls.MsgStartOnboarding, MsgStartOnboarding as GeneratedType],
  [veranaTypeUrls.MsgRenewOnboarding, MsgRenewOnboarding as GeneratedType],
  [veranaTypeUrls.MsgValidateOnboarding, MsgValidateOnboarding as GeneratedType],
  [veranaTypeUrls.MsgWithdrawOnboardingRequest, MsgWithdrawOnboardingRequest as GeneratedType],
  [veranaTypeUrls.MsgCreateRootAccreditation, MsgCreateRootAccreditation as GeneratedType],
  [veranaTypeUrls.MsgSetAccreditationEffectiveUntil, MsgSetAccreditationEffectiveUntil as GeneratedType],
  [veranaTypeUrls.MsgRevokeAccreditation, MsgRevokeAccreditation as GeneratedType],
  [veranaTypeUrls.MsgSelfCreateAccreditation, MsgSelfCreateAccreditation as GeneratedType],
  [veranaTypeUrls.MsgRecordCredentialIssuance, MsgRecordCredentialIssuance as GeneratedType],
  [veranaTypeUrls.MsgRecordCredentialPresentation, MsgRecordCredentialPresentation as GeneratedType],
  [veranaTypeUrls.MsgGrantSponsorship, MsgGrantSponsorship as GeneratedType],
  [veranaTypeUrls.MsgRevokeSponsorship, MsgRevokeSponsorship as GeneratedType],
  [veranaTypeUrls.MsgUpdateVerifiableService, MsgUpdateVerifiableService as GeneratedType],
  [veranaTypeUrls.MsgRotateVerifiableIdentifier, MsgRotateVerifiableIdentifier as GeneratedType],
  [veranaTypeUrls.MsgAddValidator, MsgAddValidator as GeneratedType],
  [veranaTypeUrls.MsgRemoveValidator, MsgRemoveValidator as GeneratedType],
  [veranaTypeUrls.MsgSelfRemoveValidator, MsgSelfRemoveValidator as GeneratedType],
  [veranaTypeUrls.AcMsgUpdateParams, AcMsgUpdateParams as GeneratedType],
  [veranaTypeUrls.CoMsgUpdateParams, CoMsgUpdateParams as GeneratedType],
  [veranaTypeUrls.CsMsgUpdateParams, CsMsgUpdateParams as GeneratedType],
  [veranaTypeUrls.DeMsgUpdateParams, DeMsgUpdateParams as GeneratedType],
  [veranaTypeUrls.DiMsgUpdateParams, DiMsgUpdateParams as GeneratedType],
  [veranaTypeUrls.DsMsgUpdateParams, DsMsgUpdateParams as GeneratedType],
  [veranaTypeUrls.EcMsgUpdateParams, EcMsgUpdateParams as GeneratedType],
  [veranaTypeUrls.GfMsgUpdateParams, GfMsgUpdateParams as GeneratedType],
  [veranaTypeUrls.TdMsgUpdateParams, TdMsgUpdateParams as GeneratedType],
  [veranaTypeUrls.VsMsgUpdateParams, VsMsgUpdateParams as GeneratedType],
  [veranaTypeUrls.XrMsgUpdateParams, XrMsgUpdateParams as GeneratedType],
];

export function createVeranaRegistry(): Registry {
  const registry = new Registry(defaultRegistryTypes);
  for (const [typeUrl, generatedType] of veranaRegistryTypes) {
    registry.register(typeUrl, generatedType);
  }
  return registry;
}

export function createVeranaAminoTypes(): AminoTypes {
  const registry = createVeranaRegistry();
  let aminoTypesRef: AminoTypes;
  const groupConverters = createGroupAminoConverters(() => aminoTypesRef, registry);
  aminoTypesRef = new AminoTypes({
    ...createDefaultAminoConverters(),
    ...groupConverters,
    [veranaTypeUrls.MsgCreateCorporation]: MsgCreateCorporationAminoConverter,
    [veranaTypeUrls.MsgUpdateCorporation]: MsgUpdateCorporationAminoConverter,
    [veranaTypeUrls.MsgSetSponsor]: MsgSetSponsorAminoConverter,
    [veranaTypeUrls.MsgCreateEcosystem]: MsgCreateEcosystemAminoConverter,
    [veranaTypeUrls.MsgUpdateEcosystem]: MsgUpdateEcosystemAminoConverter,
    [veranaTypeUrls.MsgArchiveEcosystem]: MsgArchiveEcosystemAminoConverter,
    [veranaTypeUrls.MsgAddGovernanceFrameworkDocument]: MsgAddGovernanceFrameworkDocumentAminoConverter,
    [veranaTypeUrls.MsgIncreaseActiveGovernanceFrameworkVersion]: MsgIncreaseActiveGovernanceFrameworkVersionAminoConverter,
    [veranaTypeUrls.MsgAcceptGovernanceFrameworkVersion]: MsgAcceptGovernanceFrameworkVersionAminoConverter,
    [veranaTypeUrls.MsgAcceptCorporationGovernanceFramework]: MsgAcceptCorporationGovernanceFrameworkAminoConverter,
    [veranaTypeUrls.MsgCreateCredentialSchema]: MsgCreateCredentialSchemaAminoConverter,
    [veranaTypeUrls.MsgUpdateCredentialSchema]: MsgUpdateCredentialSchemaAminoConverter,
    [veranaTypeUrls.MsgArchiveCredentialSchema]: MsgArchiveCredentialSchemaAminoConverter,
    [veranaTypeUrls.MsgSlashTrustDeposit]: MsgSlashTrustDepositAminoConverter,
    [veranaTypeUrls.MsgRepaySlash]: MsgRepaySlashAminoConverter,
    [veranaTypeUrls.MsgSetCorporationExclusion]: MsgSetCorporationExclusionAminoConverter,
    [veranaTypeUrls.MsgSlashParticipationTrustDeposit]: MsgSlashParticipationTrustDepositAminoConverter,
    [veranaTypeUrls.MsgSetParticipationExclusion]: MsgSetParticipationExclusionAminoConverter,
    [veranaTypeUrls.MsgTriggerResolver]: MsgTriggerResolverAminoConverter,
    [veranaTypeUrls.MsgGrantDelegateAuthorization]: MsgGrantDelegateAuthorizationAminoConverter,
    [veranaTypeUrls.MsgRevokeDelegateAuthorization]: MsgRevokeDelegateAuthorizationAminoConverter,
    [veranaTypeUrls.MsgStoreDigest]: MsgStoreDigestAminoConverter,
    [veranaTypeUrls.MsgRevokeDigest]: MsgRevokeDigestAminoConverter,
    [veranaTypeUrls.MsgCreateExchangeRate]: MsgCreateExchangeRateAminoConverter,
    [veranaTypeUrls.MsgUpdateExchangeRate]: MsgUpdateExchangeRateAminoConverter,
    [veranaTypeUrls.MsgSetExchangeRateState]: MsgSetExchangeRateStateAminoConverter,
    [veranaTypeUrls.MsgGrantExchangeRateAuthorization]: MsgGrantExchangeRateAuthorizationAminoConverter,
    [veranaTypeUrls.MsgRescaleExchangeRate]: MsgRescaleExchangeRateAminoConverter,
    [veranaTypeUrls.MsgRevokeExchangeRateAuthorization]: MsgRevokeExchangeRateAuthorizationAminoConverter,
    [veranaTypeUrls.MsgRegisterVerifiableService]: MsgRegisterVerifiableServiceAminoConverter,
    [veranaTypeUrls.MsgStartOnboarding]: MsgStartOnboardingAminoConverter,
    [veranaTypeUrls.MsgRenewOnboarding]: MsgRenewOnboardingAminoConverter,
    [veranaTypeUrls.MsgValidateOnboarding]: MsgValidateOnboardingAminoConverter,
    [veranaTypeUrls.MsgWithdrawOnboardingRequest]: MsgWithdrawOnboardingRequestAminoConverter,
    [veranaTypeUrls.MsgCreateRootAccreditation]: MsgCreateRootAccreditationAminoConverter,
    [veranaTypeUrls.MsgSetAccreditationEffectiveUntil]: MsgSetAccreditationEffectiveUntilAminoConverter,
    [veranaTypeUrls.MsgRevokeAccreditation]: MsgRevokeAccreditationAminoConverter,
    [veranaTypeUrls.MsgSelfCreateAccreditation]: MsgSelfCreateAccreditationAminoConverter,
    [veranaTypeUrls.MsgRecordCredentialIssuance]: MsgRecordCredentialIssuanceAminoConverter,
    [veranaTypeUrls.MsgRecordCredentialPresentation]: MsgRecordCredentialPresentationAminoConverter,
    [veranaTypeUrls.MsgGrantSponsorship]: MsgGrantSponsorshipAminoConverter,
    [veranaTypeUrls.MsgRevokeSponsorship]: MsgRevokeSponsorshipAminoConverter,
    [veranaTypeUrls.MsgUpdateVerifiableService]: MsgUpdateVerifiableServiceAminoConverter,
    [veranaTypeUrls.MsgRotateVerifiableIdentifier]: MsgRotateVerifiableIdentifierAminoConverter,
    [veranaTypeUrls.MsgAddValidator]: MsgAddValidatorAminoConverter,
    [veranaTypeUrls.MsgRemoveValidator]: MsgRemoveValidatorAminoConverter,
    [veranaTypeUrls.MsgSelfRemoveValidator]: MsgSelfRemoveValidatorAminoConverter,
    [veranaTypeUrls.AcMsgUpdateParams]: AcMsgUpdateParamsAminoConverter,
    [veranaTypeUrls.CoMsgUpdateParams]: CoMsgUpdateParamsAminoConverter,
    [veranaTypeUrls.CsMsgUpdateParams]: CsMsgUpdateParamsAminoConverter,
    [veranaTypeUrls.DeMsgUpdateParams]: DeMsgUpdateParamsAminoConverter,
    [veranaTypeUrls.DiMsgUpdateParams]: DiMsgUpdateParamsAminoConverter,
    [veranaTypeUrls.DsMsgUpdateParams]: DsMsgUpdateParamsAminoConverter,
    [veranaTypeUrls.EcMsgUpdateParams]: EcMsgUpdateParamsAminoConverter,
    [veranaTypeUrls.GfMsgUpdateParams]: GfMsgUpdateParamsAminoConverter,
    [veranaTypeUrls.TdMsgUpdateParams]: TdMsgUpdateParamsAminoConverter,
    [veranaTypeUrls.VsMsgUpdateParams]: VsMsgUpdateParamsAminoConverter,
    [veranaTypeUrls.XrMsgUpdateParams]: XrMsgUpdateParamsAminoConverter,
  });
  return aminoTypesRef;
}
