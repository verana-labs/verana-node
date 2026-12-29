package types

import "sort"

// twice is a cap of twice gas, rounded up to 10,000, plus 10,000 for a few keys added to this map or a small
// change of the fee path, each of which adds gas to every sponsored transaction.
func twice(gas uint64) uint64 { return (2*gas+9_999)/10_000*10_000 + 10_000 }

// jsonSchemaGas is the json_schema charge of Create Credential Schema at the default
// credential_schema_schema_max_size: 750 gas per byte over 8,192 bytes.
const jsonSchemaGas = 750 * 8_192

// policyOnly is the cap of a message the spec reserves to a council or corporation policy, which runs only inside
// a group execution: that of executing a small proposal.
var policyOnly = twice(259_479)

// defaultMaxGas lists every VPR message and the group messages a corporation runs, by type URL: twice the gas
// measured on the costliest fee path, as twice rounds it. That path is the first transaction of a key whose fee
// a sponsored corporation pays: a delegate or VS account with a periodic allowance filtering every type it may
// hold, or a member with a plain allowance for group messages, plus the sponsor's periodic allowance filtering
// every key of this map; up to about 180,000 gas above a self-paid transaction. A message that creates an entry
// is measured with its creation fee greater than 0: the rate priced, the funding account resolved and the fee
// moved to the pool. Each figure is measured at the
// largest payload and state the default parameters allow: a json_schema of credential_schema_schema_max_size
// for Create Credential Schema and the group messages holding it; accreditation_max_entries_per_participation (8)
// entries under 8 grantors for the participation slash, Revoke Digest and the accreditation and onboarding messages; and the
// most beneficiaries for the exchanges. Raising either parameter needs a review of those caps. Payloads no parameter
// bounds are sized at a stated count: an ecosystem bar of 10 barred participations (the participation slash, Set
// Participation Exclusion, Repay Slash), 3 members of Create Corporation, a VS account serving 4 entries, a reserved
// identifier of 512 characters replaced by another. Create Corporation and Update Exchange Rate, which no
// corporation can pay for, keep figures above their measured gas.
var defaultMaxGas = map[string]uint64{
	"/cosmos.group.v1.MsgExec":                                  twice(602_886 + jsonSchemaGas),
	"/cosmos.group.v1.MsgLeaveGroup":                            twice(226_533),
	"/cosmos.group.v1.MsgSubmitProposal":                        twice(982_982 + jsonSchemaGas), // EXEC_TRY
	"/cosmos.group.v1.MsgUpdateGroupMembers":                    policyOnly,
	"/cosmos.group.v1.MsgVote":                                  twice(647_431 + jsonSchemaGas), // EXEC_TRY
	"/cosmos.group.v1.MsgWithdrawProposal":                      twice(551_554),
	"/verana.ac.v1.MsgCreateRootAccreditation":                  twice(280_264),
	"/verana.ac.v1.MsgRecordCredentialIssuance":                 twice(571_241),
	"/verana.ac.v1.MsgRecordCredentialPresentation":             twice(694_624),
	"/verana.ac.v1.MsgRenewOnboarding":                          twice(358_891),
	"/verana.ac.v1.MsgRevokeAccreditation":                      twice(307_677),
	"/verana.ac.v1.MsgSelfCreateAccreditation":                  twice(290_435),
	"/verana.ac.v1.MsgSetAccreditationEffectiveUntil":           twice(286_180),
	"/verana.ac.v1.MsgSetParticipationExclusion":                twice(277_534),
	"/verana.ac.v1.MsgSlashParticipationTrustDeposit":           twice(627_564),
	"/verana.ac.v1.MsgStartOnboarding":                          twice(372_885),
	"/verana.ac.v1.MsgTriggerResolver":                          twice(275_648),
	"/verana.ac.v1.MsgUpdateParams":                             policyOnly,
	"/verana.ac.v1.MsgValidateOnboarding":                       twice(400_745),
	"/verana.ac.v1.MsgWithdrawOnboardingRequest":                twice(293_687),
	"/verana.co.v1.MsgCreateCorporation":                        twice(595_870), // 3 members
	"/verana.co.v1.MsgSetSponsor":                               policyOnly,
	"/verana.co.v1.MsgUpdateCorporation":                        twice(259_705),
	"/verana.co.v1.MsgUpdateParams":                             policyOnly,
	"/verana.cs.v1.MsgArchiveCredentialSchema":                  twice(261_695),
	"/verana.cs.v1.MsgCreateCredentialSchema":                   twice(641_940 + jsonSchemaGas),
	"/verana.cs.v1.MsgUpdateCredentialSchema":                   twice(263_248),
	"/verana.cs.v1.MsgUpdateParams":                             policyOnly,
	"/verana.de.v1.MsgGrantDelegateAuthorization":               twice(338_661),
	"/verana.de.v1.MsgGrantSponsorship":                         policyOnly,
	"/verana.de.v1.MsgRevokeDelegateAuthorization":              twice(273_437),
	"/verana.de.v1.MsgRevokeSponsorship":                        twice(282_286),
	"/verana.de.v1.MsgUpdateParams":                             policyOnly,
	"/verana.di.v1.MsgRevokeDigest":                             twice(359_192),
	"/verana.di.v1.MsgStoreDigest":                              twice(322_413),
	"/verana.di.v1.MsgUpdateParams":                             policyOnly,
	"/verana.ds.v1.MsgUpdateParams":                             policyOnly,
	"/verana.ec.v1.MsgArchiveEcosystem":                         twice(259_731),
	"/verana.ec.v1.MsgCreateEcosystem":                          twice(355_836),
	"/verana.ec.v1.MsgUpdateEcosystem":                          twice(261_898),
	"/verana.ec.v1.MsgUpdateParams":                             policyOnly,
	"/verana.gf.v1.MsgAcceptCorporationGovernanceFramework":     twice(257_892),
	"/verana.gf.v1.MsgAcceptGovernanceFrameworkVersion":         twice(259_726),
	"/verana.gf.v1.MsgAddGovernanceFrameworkDocument":           twice(330_148),
	"/verana.gf.v1.MsgIncreaseActiveGovernanceFrameworkVersion": twice(268_059),
	"/verana.gf.v1.MsgUpdateParams":                             policyOnly,
	"/verana.poa.v1.MsgAddValidator":                            policyOnly,
	"/verana.poa.v1.MsgRemoveValidator":                         policyOnly,
	"/verana.poa.v1.MsgSelfRemoveValidator":                     twice(255_000), // not measured: a single-record message
	"/verana.td.v1.MsgRepaySlash":                               twice(330_436),
	"/verana.td.v1.MsgSetCorporationExclusion":                  policyOnly,
	"/verana.td.v1.MsgSlashTrustDeposit":                        policyOnly,
	"/verana.td.v1.MsgUpdateParams":                             policyOnly,
	"/verana.vs.v1.MsgRegisterVerifiableService":                twice(416_157),
	"/verana.vs.v1.MsgRotateVerifiableIdentifier":               policyOnly,
	"/verana.vs.v1.MsgUpdateParams":                             policyOnly,
	"/verana.vs.v1.MsgUpdateVerifiableService":                  twice(435_651), // VS account of 4 entries, a reserved identifier replaced
	"/verana.xr.v1.MsgCreateExchangeRate":                       policyOnly,
	"/verana.xr.v1.MsgGrantExchangeRateAuthorization":           policyOnly,
	"/verana.xr.v1.MsgRescaleExchangeRate":                      policyOnly,
	"/verana.xr.v1.MsgRevokeExchangeRateAuthorization":          policyOnly,
	"/verana.xr.v1.MsgSetExchangeRateState":                     policyOnly,
	"/verana.xr.v1.MsgUpdateExchangeRate":                       twice(272_955),
	"/verana.xr.v1.MsgUpdateParams":                             policyOnly,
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
