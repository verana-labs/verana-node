package types

const (
	EventTypeMintTrustUnits          = "mint_trust_units"
	EventTypeSlashTrustDeposit       = "slash_trust_deposit"
	EventTypeRepaySlash              = "repay_slash"
	EventTypeSetCorporationExclusion = "set_corporation_exclusion"
	EventTypeUpdateModuleParameters  = "update_module_parameters"
	EventTypeCloseEpoch              = "close_epoch"
)

const (
	AttributeKeyAmount                = "amount"
	AttributeKeyMintedTu              = "minted_tu"
	AttributeKeyMintedFiat            = "minted_fiat"
	AttributeKeyTuAmount              = "tu_amount"
	AttributeKeyFiatAmount            = "fiat_amount"
	AttributeKeyExclude               = "exclude"
	AttributeKeyExcluded              = "excluded"
	AttributeKeyDebtTu                = "debt_tu"
	AttributeKeyDebtFiat              = "debt_fiat"
	AttributeKeyRepayAmount           = "repay_amount"
	AttributeKeyFundingAccount        = "funding_account"
	AttributeKeyBarChange             = "bar_change"
	AttributeKeySigner                = "signer"
	AttributeKeyPendingTuDecayRate    = "pending_tu_decay_rate"
	AttributeKeyNetworkGasPriceNative = "network_gas_price_native"
	AttributeKeyGasPriceTarget        = "network_gas_price_native_target"
	AttributeKeyGasPriceError         = "network_gas_price_error"
	AttributeKeyEpoch                 = "epoch"
	AttributeKeyTuPegValue            = "tu_peg_value"
	AttributeKeyTuDecayRate           = "tu_decay_rate"
	AttributeKeyAppliedTuDecayRate    = "applied_tu_decay_rate"
	AttributeKeyPayoutError           = "payout_error"
)

// Values of AttributeKeyBarChange.
const (
	BarChangeAdded   = "added"
	BarChangeRemoved = "removed"
)
