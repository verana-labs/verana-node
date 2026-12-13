package types

import (
	"slices"
	"strings"
	"time"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"

	"github.com/verana-labs/verana-node/util/iso4217"
	"github.com/verana-labs/verana-node/util/paramkeys"
)

const (
	DefaultMainFiatCurrency = "USD"
	DefaultEpochLength      = 24 * time.Hour
	DefaultVnaTotalSupply   = uint64(1_000_000_000_000_000)
	// bounds the boundaries one block closes after a halt
	MinEpochLength = time.Minute
)

var (
	DefaultTrustDepositRate  = math.LegacyMustNewDecFromStr("0.05")
	DefaultTuPegValueGenesis = math.LegacyNewDec(100)
	DefaultTuDecayRate       = math.LegacyMustNewDecFromStr("0.001")
	DefaultVuaRewardRate     = math.LegacyMustNewDecFromStr("0.05")
	// 0.25 uvna per unit of gas at 1 minor unit of fiat = 10^6 uvna; the governance framework sets the genesis value
	DefaultNetworkGasPrice = math.LegacyMustNewDecFromStr("0.00000025")

	MaxTuDecayRate = math.LegacyMustNewDecFromStr("0.01")
)

// NewParams creates a new Params instance.
func NewParams(
	trustDepositRate math.LegacyDec,
	mainFiatCurrency string,
	tuPegValueGenesis math.LegacyDec,
	tuDecayRate math.LegacyDec,
	epochLength time.Duration,
	vuaRewardRate math.LegacyDec,
	vnaTotalSupply uint64,
	networkGasPrice math.LegacyDec,
	maxGasPerMsgType []MaxGasEntry,
) Params {
	return Params{
		TrustDepositRate:  trustDepositRate,
		MainFiatCurrency:  mainFiatCurrency,
		TuPegValueGenesis: tuPegValueGenesis,
		TuDecayRate:       tuDecayRate,
		EpochLength:       epochLength,
		VuaRewardRate:     vuaRewardRate,
		VnaTotalSupply:    vnaTotalSupply,
		NetworkGasPrice:   networkGasPrice,
		MaxGasPerMsgType:  maxGasPerMsgType,
	}
}

// DefaultParams returns the GLO defaults.
func DefaultParams() Params {
	return NewParams(
		DefaultTrustDepositRate,
		DefaultMainFiatCurrency,
		DefaultTuPegValueGenesis,
		DefaultTuDecayRate,
		DefaultEpochLength,
		DefaultVuaRewardRate,
		DefaultVnaTotalSupply,
		DefaultNetworkGasPrice,
		DefaultMaxGasPerMsgType(),
	)
}

// Validate checks the ranges of [MOD-TD-MSG-4-2-1] and the genesis-only values.
func (p Params) Validate() error {
	if err := validateRate("trust_deposit_rate", p.TrustDepositRate, math.LegacyOneDec()); err != nil {
		return err
	}
	e, ok := iso4217.MinorUnits(p.MainFiatCurrency)
	if !ok {
		return errorsmod.Wrapf(ErrInvalidParams, "main_fiat_currency must be an ISO-4217 code: %q", p.MainFiatCurrency)
	}
	// GlobalVariables: 10^e, e being the ISO-4217 exponent of the main fiat currency
	if peg := math.LegacyNewDec(10).Power(uint64(e)); p.TuPegValueGenesis.IsNil() || !p.TuPegValueGenesis.Equal(peg) {
		return errorsmod.Wrapf(ErrInvalidParams, "tu_peg_value_genesis must be %s for %s: %s", peg, p.MainFiatCurrency, decString(p.TuPegValueGenesis))
	}
	if err := validateRate("tu_decay_rate", p.TuDecayRate, MaxTuDecayRate); err != nil {
		return err
	}
	if p.EpochLength < MinEpochLength {
		return errorsmod.Wrapf(ErrInvalidParams, "epoch_length must be at least %s: %s", MinEpochLength, p.EpochLength)
	}
	if p.EpochLength%time.Second != 0 {
		return errorsmod.Wrapf(ErrInvalidParams, "epoch_length must be a whole number of seconds: %s", p.EpochLength)
	}
	if err := validateRate("vua_reward_rate", p.VuaRewardRate, math.LegacyOneDec()); err != nil {
		return err
	}
	if p.VnaTotalSupply == 0 {
		return errorsmod.Wrap(ErrInvalidParams, "vna_total_supply must be positive")
	}
	if p.NetworkGasPrice.IsNil() || !p.NetworkGasPrice.IsPositive() {
		return errorsmod.Wrap(ErrInvalidParams, "network_gas_price must be positive")
	}
	seen := make(map[string]bool, len(p.MaxGasPerMsgType))
	for _, e := range p.MaxGasPerMsgType {
		if !strings.HasPrefix(e.MsgTypeUrl, "/") || len(e.MsgTypeUrl) < 2 {
			return errorsmod.Wrapf(ErrInvalidParams, "max_gas_per_msg_type key must be a type URL: %q", e.MsgTypeUrl)
		}
		if seen[e.MsgTypeUrl] {
			return errorsmod.Wrapf(ErrInvalidParams, "max_gas_per_msg_type has %s twice", e.MsgTypeUrl)
		}
		seen[e.MsgTypeUrl] = true
		if e.MaxGas == 0 {
			return errorsmod.Wrapf(ErrInvalidParams, "max_gas_per_msg_type value for %s must be positive", e.MsgTypeUrl)
		}
	}
	// [GLO] every VPR message and the group messages, the keys of the default map
	for _, e := range DefaultMaxGasPerMsgType() {
		if !seen[e.MsgTypeUrl] {
			return errorsmod.Wrapf(ErrInvalidParams, "max_gas_per_msg_type must list %s", e.MsgTypeUrl)
		}
	}
	return nil
}

// ParamTuDecayRate is the key of tu_decay_rate, which an update stores as the pending rate.
const ParamTuDecayRate = "tu_decay_rate"

var immutableParams = []string{"main_fiat_currency", "tu_peg_value_genesis", "epoch_length", "vna_total_supply"}

var updatable = map[string]paramkeys.Setter[Params]{
	"trust_deposit_rate":   func(d *Params, s Params) { d.TrustDepositRate = s.TrustDepositRate },
	ParamTuDecayRate:       func(*Params, Params) {},
	"vua_reward_rate":      func(d *Params, s Params) { d.VuaRewardRate = s.VuaRewardRate },
	"network_gas_price":    func(d *Params, s Params) { d.NetworkGasPrice = s.NetworkGasPrice },
	"max_gas_per_msg_type": func(d *Params, s Params) { d.MaxGasPerMsgType = s.MaxGasPerMsgType },
}

// Update returns p with the parameters of u named in keys [MOD-TD-MSG-4-3],
// keeping the tu_decay_rate in force; the immutable parameters are refused.
func (p Params) Update(u Params, keys []string) (Params, error) {
	for _, key := range keys {
		if slices.Contains(immutableParams, key) {
			return Params{}, errorsmod.Wrap(ErrImmutableParam, key)
		}
	}
	return paramkeys.Apply(p, u, keys, updatable, ErrInvalidParams)
}

// ValidateTuDecayRate checks the tu_decay_rate range, also used for the pending rate.
func ValidateTuDecayRate(rate math.LegacyDec) error {
	return validateRate("tu_decay_rate", rate, MaxTuDecayRate)
}

func validateRate(name string, v, max math.LegacyDec) error {
	if v.IsNil() || v.IsNegative() || v.GT(max) {
		return errorsmod.Wrapf(ErrInvalidParams, "%s must be in [0, %s]: %s", name, max, decString(v))
	}
	return nil
}

func decString(v math.LegacyDec) string {
	if v.IsNil() {
		return "<nil>"
	}
	return v.String()
}
