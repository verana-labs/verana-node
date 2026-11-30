package app

import (
	"context"
	"errors"
	"time"

	ackeeper "github.com/verana-labs/verana-node/x/ac/keeper"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	vskeeper "github.com/verana-labs/verana-node/x/vs/keeper"
)

// acAsDIAccreditationKeeper gives x/di what Revoke Digest reads of an
// accreditation; it lives here because x/ac will call x/di.
type acAsDIAccreditationKeeper struct {
	k  ackeeper.Keeper
	vs vskeeper.Keeper
}

func (a acAsDIAccreditationKeeper) AccreditationContext(ctx context.Context, id uint64, now time.Time) (ditypes.AccreditationContext, bool, error) {
	r, err := a.k.GetAccreditation(ctx, id)
	if errors.Is(err, actypes.ErrAccreditationNotFound) {
		return ditypes.AccreditationContext{}, false, nil
	}
	if err != nil {
		return ditypes.AccreditationContext{}, false, err
	}
	active, err := a.k.IsActive(ctx, &r, now)
	if err != nil {
		return ditypes.AccreditationContext{}, false, err
	}
	corp, err := a.vs.GetVerifiableServiceCorporationID(ctx, r.VsId)
	if err != nil {
		return ditypes.AccreditationContext{}, false, err
	}
	return ditypes.AccreditationContext{
		VsId:                     r.VsId,
		CorporationId:            corp,
		EffectiveFromSet:         r.EffectiveFrom != 0,
		ValidatorAccreditationId: r.ValidatorAccreditationId,
		Active:                   active,
	}, true, nil
}
