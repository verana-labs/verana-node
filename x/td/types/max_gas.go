package types

import "sort"

// defaultMaxGas lists every VPR message and the group messages a corporation runs, by type URL: twice the
// gas measured over the test-harness journeys, rounded up to 10,000; a message the journeys do not run
// takes the value of a measured message of its kind (a group execution for the council-only ones).
var defaultMaxGas = map[string]uint64{
	"/cosmos.group.v1.MsgExec":                                  250_000,
	"/cosmos.group.v1.MsgSubmitProposal":                        180_000,
	"/cosmos.group.v1.MsgUpdateGroupMembers":                    180_000,
	"/cosmos.group.v1.MsgVote":                                  250_000,
	"/cosmos.group.v1.MsgWithdrawProposal":                      180_000,
	"/verana.co.v1.MsgCreateCorporation":                        480_000,
	"/verana.co.v1.MsgUpdateCorporation":                        160_000,
	"/verana.co.v1.MsgUpdateParams":                             250_000,
	"/verana.cs.v1.MsgArchiveCredentialSchema":                  170_000,
	"/verana.cs.v1.MsgCreateCredentialSchema":                   190_000,
	"/verana.cs.v1.MsgUpdateCredentialSchema":                   170_000,
	"/verana.cs.v1.MsgUpdateParams":                             250_000,
	"/verana.de.v1.MsgGrantDelegateAuthorization":               260_000,
	"/verana.de.v1.MsgGrantSponsorship":                         250_000,
	"/verana.de.v1.MsgRevokeDelegateAuthorization":              260_000,
	"/verana.de.v1.MsgRevokeSponsorship":                        260_000,
	"/verana.di.v1.MsgStoreDigest":                              260_000,
	"/verana.ds.v1.MsgUpdateParams":                             250_000,
	"/verana.ec.v1.MsgArchiveEcosystem":                         120_000,
	"/verana.ec.v1.MsgCreateEcosystem":                          220_000,
	"/verana.ec.v1.MsgUpdateEcosystem":                          140_000,
	"/verana.ec.v1.MsgUpdateParams":                             250_000,
	"/verana.gf.v1.MsgAddGovernanceFrameworkDocument":           160_000,
	"/verana.gf.v1.MsgIncreaseActiveGovernanceFrameworkVersion": 140_000,
	"/verana.gf.v1.MsgUpdateParams":                             250_000,
	"/verana.poa.v1.MsgAddValidator":                            250_000,
	"/verana.poa.v1.MsgRemoveValidator":                         250_000,
	"/verana.poa.v1.MsgSelfRemoveValidator":                     250_000,
	"/verana.pp.v1.MsgCancelParticipantOPLastRequest":           130_000,
	"/verana.pp.v1.MsgCreateOrUpdateParticipantSession":         260_000,
	"/verana.pp.v1.MsgCreateRootParticipant":                    180_000,
	"/verana.pp.v1.MsgRenewParticipantOP":                       160_000,
	"/verana.pp.v1.MsgRepayParticipantSlashedTrustDeposit":      200_000,
	"/verana.pp.v1.MsgRevokeParticipant":                        140_000,
	"/verana.pp.v1.MsgSelfCreateParticipant":                    170_000,
	"/verana.pp.v1.MsgSetParticipantEffectiveUntil":             140_000,
	"/verana.pp.v1.MsgSetParticipantOPToValidated":              210_000,
	"/verana.pp.v1.MsgSlashParticipantTrustDeposit":             190_000,
	"/verana.pp.v1.MsgStartParticipantOP":                       260_000,
	"/verana.pp.v1.MsgTriggerResolver":                          120_000,
	"/verana.pp.v1.MsgUpdateParams":                             250_000,
	"/verana.td.v1.MsgReclaimTrustDepositYield":                 200_000,
	"/verana.td.v1.MsgRepaySlashedTrustDeposit":                 200_000,
	"/verana.td.v1.MsgSlashTrustDeposit":                        200_000,
	"/verana.td.v1.MsgUpdateParams":                             250_000,
	"/verana.vs.v1.MsgUpdateParams":                             250_000,
	"/verana.xr.v1.MsgCreateExchangeRate":                       250_000,
	"/verana.xr.v1.MsgGrantExchangeRateAuthorization":           250_000,
	"/verana.xr.v1.MsgRevokeExchangeRateAuthorization":          250_000,
	"/verana.xr.v1.MsgSetExchangeRateState":                     250_000,
	"/verana.xr.v1.MsgUpdateExchangeRate":                       110_000,
	"/verana.xr.v1.MsgUpdateParams":                             250_000,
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
