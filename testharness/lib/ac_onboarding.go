package lib

import (
	"context"
	"fmt"
	"strings"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// AcEscrowAddress is the escrow account of the accreditation module.
func AcEscrowAddress() string {
	return sdk.MustBech32ifyAddressBytes(addressPrefix, authtypes.NewModuleAddress(actypes.ModuleName))
}

// AcPoolAddress is the distribution pool account.
func AcPoolAddress() string {
	return sdk.MustBech32ifyAddressBytes(addressPrefix, authtypes.NewModuleAddress(dstypes.ModuleName))
}

// AcTransfer is a bank transfer of a transaction.
type AcTransfer struct {
	From, To, Amount string
}

// AcTransfers returns the bank transfers of evs other than the fee payment, in order.
func AcTransfers(evs Events) []AcTransfer {
	fees := map[string]bool{}
	for _, tx := range evs.Of("tx") {
		if tx["fee"] != "" {
			fees[tx["fee_payer"]+">"+tx["fee"]] = true
		}
	}
	var out []AcTransfer
	for _, t := range evs.Of("transfer") {
		if t["recipient"] == AcPoolAddress() && fees[t["sender"]+">"+t["amount"]] {
			delete(fees, t["sender"]+">"+t["amount"])
			continue
		}
		out = append(out, AcTransfer{From: t["sender"], To: t["recipient"], Amount: t["amount"]})
	}
	return out
}

// AcFormat renders transfers for a failure message.
func AcFormat(ts []AcTransfer) string {
	var parts []string
	for _, t := range ts {
		parts = append(parts, fmt.Sprintf("%s→%s:%s", acShort(t.From), acShort(t.To), t.Amount))
	}
	return "[" + strings.Join(parts, " ") + "]"
}

func acShort(addr string) string {
	switch addr {
	case AcEscrowAddress():
		return "escrow"
	case AcPoolAddress():
		return "pool"
	}
	if len(addr) > 12 {
		return addr[len(addr)-6:]
	}
	return addr
}

// AcGet returns accreditation id, nil when it does not exist.
func AcGet(client cosmosclient.Client, ctx context.Context, id uint64) (*actypes.Accreditation, error) {
	r, err := actypes.NewQueryClient(client.Context()).GetAccreditation(ctx, &actypes.QueryGetAccreditationRequest{Id: id})
	if status.Code(err) == codes.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r.Accreditation, nil
}

// AcDeposit returns the participation trust deposit, nil when it does not exist.
func AcDeposit(client cosmosclient.Client, ctx context.Context, vsID, schemaID uint64, role tdtypes.AccreditationRole) (*tdtypes.ParticipationTrustDeposit, error) {
	r, err := tdtypes.NewQueryClient(client.Context()).GetParticipationTrustDeposit(ctx, &tdtypes.QueryGetParticipationTrustDepositRequest{VsId: vsID, SchemaId: schemaID, Role: role})
	if status.Code(err) == codes.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r.ParticipationTrustDeposit, nil
}

// AcUnitPrice is P, the main fiat currency minor units of one base unit of native denom, from the genesis exchange rate.
func AcUnitPrice(client cosmosclient.Client, ctx context.Context) (math.LegacyDec, error) {
	fiat, err := MainFiatCurrency(client, ctx)
	if err != nil {
		return math.LegacyDec{}, err
	}
	r, err := xrtypes.NewQueryClient(client.Context()).GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: fiat, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: tdtypes.BondDenom,
	})
	if err != nil {
		return math.LegacyDec{}, err
	}
	return math.LegacyNewDecFromInt(math.NewIntWithDecimal(1, int(r.ExchangeRate.RateScale))).
		QuoTruncate(math.LegacyNewDecFromInt(math.NewIntFromUint64(r.ExchangeRate.Rate))), nil
}

// AcMint is a mint of trust units read from its event.
type AcMint struct {
	Amount               math.Int
	MintedTu, MintedFiat math.LegacyDec
	PegValue             math.LegacyDec
}

// AcMints returns the mints of evs to participation (vsID, schemaID, role).
func AcMints(evs Events, vsID, schemaID uint64, role tdtypes.AccreditationRole) []AcMint {
	var out []AcMint
	for _, e := range evs.Of(tdtypes.EventTypeMintTrustUnits) {
		if e.Uint("vs_id") != vsID || e.Uint("schema_id") != schemaID || e["role"] != role.String() {
			continue
		}
		amount, _ := math.NewIntFromString(e[tdtypes.AttributeKeyAmount])
		m := AcMint{Amount: amount}
		m.MintedTu, _ = math.LegacyNewDecFromStr(e[tdtypes.AttributeKeyMintedTu])
		m.MintedFiat, _ = math.LegacyNewDecFromStr(e[tdtypes.AttributeKeyMintedFiat])
		m.PegValue, _ = math.LegacyNewDecFromStr(e[tdtypes.AttributeKeyTuPegValue])
		out = append(out, m)
	}
	return out
}

// AcMintHolds reports whether m mints amount at one of the unit prices (read around the transaction, a feeder
// may move the rate): minted_fiat = amount × price and minted_tu = minted_fiat / tu_peg_value, rounded down.
func AcMintHolds(m AcMint, amount math.Int, prices ...math.LegacyDec) bool {
	if m.Amount.IsNil() || m.MintedTu.IsNil() || m.MintedFiat.IsNil() || m.PegValue.IsNil() || !m.PegValue.IsPositive() || !m.Amount.Equal(amount) {
		return false
	}
	for _, p := range prices {
		if fiat := p.MulInt(amount); m.MintedFiat.Equal(fiat) && m.MintedTu.Equal(fiat.QuoTruncate(m.PegValue)) {
			return true
		}
	}
	return false
}

// AcCouncilTry has every council seat of the keyring vote yes on msgs and executes the proposal once
// it may be; it returns the executor result, its logs and the events of the execution.
func AcCouncilTry(client cosmosclient.Client, ctx context.Context, title string, msgs ...sdk.Msg) (group.ProposalExecutorResult, string, Events, error) {
	return EcCouncilProposal(client, ctx, title, msgs...)
}
