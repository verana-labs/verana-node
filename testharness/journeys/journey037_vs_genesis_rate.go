package journeys

import (
	"context"
	"fmt"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func init() {
	Register(Journey{ID: 37, Area: "vs", Name: "Register Verifiable Service refused while the genesis exchange rate is disabled", Run: RunVsGenesisRateJourney,
		Needs: []string{"council", "local"}})
}

// RunVsGenesisRateJourney covers the fee check of Register Verifiable Service: no creation fee is priced
// with a disabled genesis exchange rate, while messages that price nothing keep working. It disables the
// genesis rate for about a minute, so it runs on a disposable chain only.
func RunVsGenesisRateJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	co, err := lib.NewCorporation(client, ctx, "vx_c", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	_, xAddr, err := lib.Account(client, ctx, lib.Unique("vx_x"))
	if err != nil {
		return err
	}
	fiat, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return err
	}
	xrQ := xrtypes.NewQueryClient(client.Context())
	rate := func() (*xrtypes.ExchangeRate, error) {
		r, err := xrQ.GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: fiat,
			QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna"})
		if err != nil {
			return nil, err
		}
		return &r.ExchangeRate, nil
	}
	genesis, err := rate()
	if err != nil {
		return err
	}
	if !genesis.State {
		return fmt.Errorf("genesis exchange rate %d is disabled", genesis.Id)
	}
	council := lib.CouncilAuthority()
	setState := func(state bool) error {
		r, err := lib.VsCouncilDecide(client, ctx, "genesis rate state", []sdk.Msg{&xrtypes.MsgSetExchangeRateState{Signer: council, Id: genesis.Id, State: state}})
		if err != nil {
			return err
		}
		if !r[0].OK {
			return fmt.Errorf("set genesis rate state %t: %s", state, r[0].Log)
		}
		return nil
	}
	register := func() error {
		_, err := co.Send(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, Vid: lib.GenerateUniqueDID(client, ctx)})
		return err
	}
	e1, err := co.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	if err != nil {
		return err
	}

	if err := setState(false); err != nil {
		return err
	}
	enabled := false
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		if !enabled {
			if err := setState(true); err != nil {
				fmt.Printf("❌ re-enable the genesis exchange rate: %v\n", err)
			}
		}
	}()
	r, err := rate()
	c.Check("council disabled the genesis exchange rate", err == nil && !r.State, err, r)
	err = register()
	c.Check("registration refused: no creation fee is priced with a disabled genesis rate", lib.ErrIs(err, xrtypes.ErrExchangeRateNotActive, "creation fee"), err)
	_, err = co.Send(client, ctx, &vstypes.MsgUpdateVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, VsId: e1, VsAccount: xAddr,
		VsAccountMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}})
	c.Check("Update Verifiable Service, which prices nothing, still accepted", err == nil, err)

	err = setState(true)
	enabled = err == nil
	c.Check("council re-enabled the genesis exchange rate", err == nil, err)
	c.Check("registration accepted again", register() == nil)
	return c.Err()
}
