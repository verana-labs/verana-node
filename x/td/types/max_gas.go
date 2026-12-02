package types

import "sort"

// defaultMaxGas lists every VPR message and the group messages a corporation runs, by type URL: twice the gas once
// measured on the costliest fee path, the sponsored one, rounded up to 10,000 (a sponsored Update Exchange Rate now uses
// 192,000 of its 330,000). A message carrying a payload is sized at the
// largest payload the parameters allow (credential schema_max_size, and a group proposal holding such a message).
// A message the journeys do not run takes the value of a measured message of its kind; the council-only and
// corporation-only ones, which run only inside a group execution, take that of executing a small proposal.
var defaultMaxGas = map[string]uint64{
	"/cosmos.group.v1.MsgExec":                                  1_450_000,
	"/cosmos.group.v1.MsgSubmitProposal":                        2_250_000,
	"/cosmos.group.v1.MsgUpdateGroupMembers":                    400_000,
	"/cosmos.group.v1.MsgVote":                                  1_640_000,
	"/cosmos.group.v1.MsgWithdrawProposal":                      1_040_000,
	"/verana.ac.v1.MsgCreateRootAccreditation":                  550_000,
	"/verana.ac.v1.MsgRecordCredentialIssuance":                 1_140_000,
	"/verana.ac.v1.MsgRecordCredentialPresentation":             1_350_000,
	"/verana.ac.v1.MsgRenewOnboarding":                          710_000,
	"/verana.ac.v1.MsgRevokeAccreditation":                      630_000,
	"/verana.ac.v1.MsgSelfCreateAccreditation":                  570_000,
	"/verana.ac.v1.MsgSetAccreditationEffectiveUntil":           570_000,
	"/verana.ac.v1.MsgSetParticipationExclusion":                550_000,
	"/verana.ac.v1.MsgSlashParticipationTrustDeposit":           1_430_000,
	"/verana.ac.v1.MsgStartOnboarding":                          730_000,
	"/verana.ac.v1.MsgTriggerResolver":                          540_000,
	"/verana.ac.v1.MsgUpdateParams":                             430_000,
	"/verana.ac.v1.MsgValidateOnboarding":                       790_000,
	"/verana.ac.v1.MsgWithdrawOnboardingRequest":                580_000,
	"/verana.co.v1.MsgCreateCorporation":                        710_000,
	"/verana.co.v1.MsgSetSponsor":                               430_000,
	"/verana.co.v1.MsgUpdateCorporation":                        380_000,
	"/verana.co.v1.MsgUpdateParams":                             430_000,
	"/verana.cs.v1.MsgArchiveCredentialSchema":                  390_000,
	"/verana.cs.v1.MsgCreateCredentialSchema":                   1_000_000,
	"/verana.cs.v1.MsgUpdateCredentialSchema":                   400_000,
	"/verana.cs.v1.MsgUpdateParams":                             430_000,
	"/verana.de.v1.MsgGrantDelegateAuthorization":               500_000,
	"/verana.de.v1.MsgGrantSponsorship":                         430_000,
	"/verana.de.v1.MsgRevokeDelegateAuthorization":              500_000,
	"/verana.de.v1.MsgRevokeSponsorship":                        500_000,
	"/verana.di.v1.MsgRevokeDigest":                             790_000,
	"/verana.di.v1.MsgStoreDigest":                              500_000,
	"/verana.ds.v1.MsgUpdateParams":                             430_000,
	"/verana.ec.v1.MsgArchiveEcosystem":                         350_000,
	"/verana.ec.v1.MsgCreateEcosystem":                          440_000,
	"/verana.ec.v1.MsgUpdateEcosystem":                          370_000,
	"/verana.ec.v1.MsgUpdateParams":                             430_000,
	"/verana.gf.v1.MsgAcceptCorporationGovernanceFramework":     360_000,
	"/verana.gf.v1.MsgAcceptGovernanceFrameworkVersion":         360_000,
	"/verana.gf.v1.MsgAddGovernanceFrameworkDocument":           390_000,
	"/verana.gf.v1.MsgIncreaseActiveGovernanceFrameworkVersion": 370_000,
	"/verana.gf.v1.MsgUpdateParams":                             430_000,
	"/verana.poa.v1.MsgAddValidator":                            430_000,
	"/verana.poa.v1.MsgRemoveValidator":                         430_000,
	"/verana.poa.v1.MsgSelfRemoveValidator":                     380_000,
	"/verana.td.v1.MsgRepaySlash":                               430_000,
	"/verana.td.v1.MsgSetCorporationExclusion":                  430_000,
	"/verana.td.v1.MsgSlashTrustDeposit":                        430_000,
	"/verana.td.v1.MsgUpdateParams":                             430_000,
	"/verana.vs.v1.MsgRegisterVerifiableService":                760_000,
	"/verana.vs.v1.MsgRotateVerifiableIdentifier":               430_000,
	"/verana.vs.v1.MsgUpdateParams":                             430_000,
	"/verana.vs.v1.MsgUpdateVerifiableService":                  700_000,
	"/verana.xr.v1.MsgCreateExchangeRate":                       430_000,
	"/verana.xr.v1.MsgGrantExchangeRateAuthorization":           430_000,
	"/verana.xr.v1.MsgRevokeExchangeRateAuthorization":          430_000,
	"/verana.xr.v1.MsgSetExchangeRateState":                     430_000,
	"/verana.xr.v1.MsgUpdateExchangeRate":                       330_000,
	"/verana.xr.v1.MsgUpdateParams":                             430_000,
}

// DefaultMaxGasPerMsgType returns the max_gas_per_msg_type genesis value, sorted by type URL.
func DefaultMaxGasPerMsgType() []MaxGasEntry {
	entries := make([]MaxGasEntry, 0, len(defaultMaxGas))
	for url, gas := range defaultMaxGas {
		entries = append(entries, MaxGasEntry{MsgTypeUrl: url, MaxGas: gas})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].MsgTypeUrl < entries[j].MsgTypeUrl })
	return entries
}
