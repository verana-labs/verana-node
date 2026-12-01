package keeper

import (
	"context"
	"errors"

	"github.com/verana-labs/verana-node/x/vs/types"
)

// StubCorporationKeeper is the pre-wiring default: every lookup fails.
type StubCorporationKeeper struct{}

func (StubCorporationKeeper) ResolveCorporationByPolicyAddress(_ context.Context, policyAddress string) (types.CorporationView, error) {
	return types.CorporationView{}, errors.New("corporation keeper not wired: cannot resolve " + policyAddress)
}

func (StubCorporationKeeper) ResolveSigner(_ context.Context, corporation, _ string) (types.CorporationView, bool, error) {
	return types.CorporationView{}, false, errors.New("corporation keeper not wired: cannot resolve " + corporation)
}

// StubTrustDepositKeeper is the pre-wiring default: no main fiat currency and no
// barred predicate, so registration fails.
type StubTrustDepositKeeper struct{}

func (StubTrustDepositKeeper) MainFiatCurrency(context.Context) string { return "" }

func (StubTrustDepositKeeper) CorporationBarred(context.Context, uint64) (bool, error) {
	return false, errors.New("trust deposit keeper not wired")
}
