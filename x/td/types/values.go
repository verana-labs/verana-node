package types

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/big"

	"cosmossdk.io/collections"
	collcodec "cosmossdk.io/collections/codec"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

// TuValue stores a ledger value or a rate as the big-endian unsigned integer of the value scaled by 10^18.
var TuValue collcodec.ValueCodec[math.LegacyDec] = tuValueCodec{sdk.LegacyDecValue}

// TsValue stores Unix seconds as an int64 varint.
var TsValue collcodec.ValueCodec[int64] = tsValueCodec{collections.Int64Value}

// U64Value stores a uint64 as a varint.
var U64Value collcodec.ValueCodec[uint64] = u64ValueCodec{collections.Uint64Value}

// TrustDepositValue stores a TrustDeposit as a TrustDepositState, without its key.
var TrustDepositValue collcodec.ValueCodec[TrustDeposit] = stateCodec[TrustDeposit, *TrustDepositState]{
	name: "TrustDeposit", toState: trustDepositState, fromState: trustDepositFromState,
}

// ParticipationTrustDepositValue stores a ParticipationTrustDeposit as a
// ParticipationTrustDepositState, without its key.
var ParticipationTrustDepositValue collcodec.ValueCodec[ParticipationTrustDeposit] = stateCodec[ParticipationTrustDeposit, *ParticipationTrustDepositState]{
	name: "ParticipationTrustDeposit", toState: participationState, fromState: participationFromState,
}

// EcosystemBarValue stores an EcosystemBar as an EcosystemBarState, without its key.
var EcosystemBarValue collcodec.ValueCodec[EcosystemBar] = stateCodec[EcosystemBar, *EcosystemBarState]{
	name: "EcosystemBar", toState: ecosystemBarState, fromState: ecosystemBarFromState,
}

type tuValueCodec struct {
	collcodec.ValueCodec[math.LegacyDec]
}

func (tuValueCodec) Encode(v math.LegacyDec) ([]byte, error) {
	if v.IsNil() || v.IsNegative() {
		return nil, fmt.Errorf("invalid ledger value %v", v)
	}
	if v.IsZero() {
		return []byte{0}, nil
	}
	return v.BigInt().Bytes(), nil
}

func (tuValueCodec) Decode(b []byte) (math.LegacyDec, error) {
	return math.LegacyNewDecFromBigIntWithPrec(new(big.Int).SetBytes(b), math.LegacyPrecision), nil
}

func (tuValueCodec) ValueType() string {
	return "tu"
}

type tsValueCodec struct {
	collcodec.ValueCodec[int64]
}

func (tsValueCodec) Encode(v int64) ([]byte, error) {
	return binary.AppendUvarint(nil, uint64(v)), nil
}

func (tsValueCodec) Decode(b []byte) (int64, error) {
	v, err := decodeUvarint(b)
	return int64(v), err
}

func (tsValueCodec) ValueType() string {
	return "ts"
}

type u64ValueCodec struct {
	collcodec.ValueCodec[uint64]
}

func (u64ValueCodec) Encode(v uint64) ([]byte, error) {
	return binary.AppendUvarint(nil, v), nil
}

func (u64ValueCodec) Decode(b []byte) (uint64, error) {
	return decodeUvarint(b)
}

func (u64ValueCodec) ValueType() string {
	return "u64"
}

func decodeUvarint(b []byte) (uint64, error) {
	v, n := binary.Uvarint(b)
	if n <= 0 || n != len(b) {
		return 0, fmt.Errorf("invalid varint %x", b)
	}
	return v, nil
}

type protoState interface {
	Marshal() ([]byte, error)
	Unmarshal([]byte) error
}

type stateCodec[T any, S protoState] struct {
	name      string
	toState   func(T) (S, error)
	fromState func([]byte) (T, error)
}

func (c stateCodec[T, S]) Encode(v T) ([]byte, error) {
	st, err := c.toState(v)
	if err != nil {
		return nil, err
	}
	return st.Marshal()
}

func (c stateCodec[T, S]) Decode(b []byte) (T, error) {
	return c.fromState(b)
}

func (c stateCodec[T, S]) EncodeJSON(v T) ([]byte, error) {
	return json.Marshal(v)
}

func (c stateCodec[T, S]) DecodeJSON(b []byte) (T, error) {
	var v T
	err := json.Unmarshal(b, &v)
	return v, err
}

func (c stateCodec[T, S]) Stringify(v T) string {
	bz, _ := json.Marshal(v)
	return string(bz)
}

func (c stateCodec[T, S]) ValueType() string {
	return c.name
}

// ledgerBytes encodes a ledger value; 0 is the empty value.
func ledgerBytes(v math.LegacyDec) ([]byte, error) {
	if v.IsNil() || v.IsNegative() {
		return nil, fmt.Errorf("invalid ledger value %v", v)
	}
	return v.BigInt().Bytes(), nil
}

func ledgerDec(b []byte) math.LegacyDec {
	return math.LegacyNewDecFromBigIntWithPrec(new(big.Int).SetBytes(b), math.LegacyPrecision)
}

func ledgerBytes4(a, b, c, d math.LegacyDec) (ba, bb, bc, bd []byte, err error) {
	if ba, err = ledgerBytes(a); err != nil {
		return
	}
	if bb, err = ledgerBytes(b); err != nil {
		return
	}
	if bc, err = ledgerBytes(c); err != nil {
		return
	}
	bd, err = ledgerBytes(d)
	return
}

func trustDepositState(v TrustDeposit) (*TrustDepositState, error) {
	st := &TrustDepositState{SlashCount: v.SlashCount, Excluded: v.Excluded}
	var err error
	st.Tu, st.FiatCost, st.UnrepaidSlash, st.UnrepaidFiat, err = ledgerBytes4(v.Tu, v.FiatCost, v.UnrepaidSlash, v.UnrepaidFiat)
	return st, err
}

func trustDepositFromState(b []byte) (TrustDeposit, error) {
	var st TrustDepositState
	if err := st.Unmarshal(b); err != nil {
		return TrustDeposit{}, err
	}
	return TrustDeposit{
		Tu: ledgerDec(st.Tu), FiatCost: ledgerDec(st.FiatCost),
		UnrepaidSlash: ledgerDec(st.UnrepaidSlash), UnrepaidFiat: ledgerDec(st.UnrepaidFiat),
		SlashCount: st.SlashCount, Excluded: st.Excluded,
	}, nil
}

func participationState(v ParticipationTrustDeposit) (*ParticipationTrustDepositState, error) {
	st := &ParticipationTrustDepositState{SlashCount: v.SlashCount, Excluded: v.Excluded, AccreditationIds: v.AccreditationIds}
	var err error
	st.Tu, st.FiatCost, st.UnrepaidSlash, st.UnrepaidFiat, err = ledgerBytes4(v.Tu, v.FiatCost, v.UnrepaidSlash, v.UnrepaidFiat)
	return st, err
}

func participationFromState(b []byte) (ParticipationTrustDeposit, error) {
	var st ParticipationTrustDepositState
	if err := st.Unmarshal(b); err != nil {
		return ParticipationTrustDeposit{}, err
	}
	return ParticipationTrustDeposit{
		Tu: ledgerDec(st.Tu), FiatCost: ledgerDec(st.FiatCost),
		UnrepaidSlash: ledgerDec(st.UnrepaidSlash), UnrepaidFiat: ledgerDec(st.UnrepaidFiat),
		SlashCount: st.SlashCount, Excluded: st.Excluded, AccreditationIds: st.AccreditationIds,
	}, nil
}

func ecosystemBarState(v EcosystemBar) (*EcosystemBarState, error) {
	st := &EcosystemBarState{Participations: make([][]byte, len(v.Participations))}
	for i, p := range v.Participations {
		st.Participations[i] = p.Key()
	}
	return st, nil
}

func ecosystemBarFromState(b []byte) (EcosystemBar, error) {
	var st EcosystemBarState
	if err := st.Unmarshal(b); err != nil {
		return EcosystemBar{}, err
	}
	v := EcosystemBar{Participations: make([]Participation, len(st.Participations))}
	for i, k := range st.Participations {
		p, err := ParseParticipationKey(k)
		if err != nil {
			return EcosystemBar{}, err
		}
		v.Participations[i] = p
	}
	return v, nil
}
