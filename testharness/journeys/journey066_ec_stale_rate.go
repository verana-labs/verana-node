package journeys

import (
	"context"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func init() {
	Register(Journey{ID: 66, Area: "ec", Name: "Create Ecosystem refused while the genesis exchange rate is disabled", Run: RunEcStaleRateJourney,
		Needs: []string{"council", "local"}})
}

// RunEcStaleRateJourney covers the last sentence of MOD-ES-MSG-1-2-2: the deposit is not priced with a disabled
// genesis exchange rate, so Create Ecosystem aborts until the council enables it again.
func RunEcStaleRateJourney(ctx context.Context, client cosmosclient.Client) (err error) {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	own, err := lib.NewCorporation(client, ctx, "ec66_own", detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM)
	if err != nil {
		return err
	}
	fiat, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return err
	}
	r, err := xrtypes.NewQueryClient(client.Context()).GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{BaseAssetType: cstypes.PricingAssetType_FIAT,
		BaseAsset: fiat, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: tdtypes.BondDenom})
	if err != nil {
		return err
	}
	xrg := r.ExchangeRate.Id
	council := lib.CouncilAuthority()
	if err := lib.CouncilAct(client, ctx, "disable the genesis rate", &xrtypes.MsgSetExchangeRateState{Signer: council, Id: xrg, State: false}); err != nil {
		return err
	}
	enabled := false
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		if enabled {
			return
		}
		if rerr := lib.CouncilAct(client, ctx, "enable the genesis rate", &xrtypes.MsgSetExchangeRateState{Signer: council, Id: xrg, State: true}); rerr != nil && err == nil {
			err = rerr
		}
	}()
	msg := &ectypes.MsgCreateEcosystem{Corporation: own.Policy, Signer: own.DelegateAddr, VsId: own.VsID, Language: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI}
	_, err = own.Send(client, ctx, msg)
	c.Check("Create Ecosystem refused while the genesis rate is disabled", lib.ErrIs(err, xrtypes.ErrExchangeRateNotActive, "creation fee"), err)
	if err := lib.CouncilAct(client, ctx, "enable the genesis rate", &xrtypes.MsgSetExchangeRateState{Signer: council, Id: xrg, State: true}); err != nil {
		return err
	}
	enabled = true
	_, err = own.Send(client, ctx, msg)
	c.Check("Create Ecosystem accepted once it is enabled again", err == nil, err)
	return c.Err()
}
