package app

import (
	"errors"
	"maps"
	"slices"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// assertGenesisEntities checks the references between the entities of different modules, which every genesis keeps.
func (app *App) assertGenesisEntities(ctx sdk.Context) error {
	schemas, err := app.assertGenesisSchemas(ctx)
	if err != nil {
		return err
	}
	if err := app.assertGenesisAccreditations(ctx, schemas); err != nil {
		return err
	}
	if err := app.assertGenesisLedger(ctx, schemas); err != nil {
		return err
	}
	if err := app.assertGenesisSponsorships(ctx); err != nil {
		return err
	}
	return app.assertGenesisDigests(ctx, schemas)
}

// assertGenesisSchemas checks that each schema's ecosystem exists and returns the ecosystem of each schema.
func (app *App) assertGenesisSchemas(ctx sdk.Context) (map[uint64]uint64, error) {
	schemas := make(map[uint64]uint64)
	err := app.CredentialschemaKeeper.CredentialSchema.Walk(ctx, nil, func(id uint64, r cstypes.CredentialSchemaRecord) (bool, error) {
		has, err := app.EcosystemKeeper.Ecosystem.Has(ctx, r.EcosystemId)
		if err != nil {
			return true, err
		}
		if !has {
			return true, errorsmod.Wrapf(ectypes.ErrEcosystemNotFound, "credential schema %d: ecosystem %d", id, r.EcosystemId)
		}
		schemas[id] = r.EcosystemId
		return false, nil
	})
	return schemas, err
}

// assertGenesisAccreditations checks that each entry's schema and service entry exist, that the root lists of the
// schemas are their ECOSYSTEM entries, and that the escrow account holds the escrow of every pending entry.
func (app *App) assertGenesisAccreditations(ctx sdk.Context, schemas map[uint64]uint64) error {
	roots := make(map[uint64][]uint64)
	if err := app.AcKeeper.Accreditations.Walk(ctx, nil, func(id uint64, r actypes.AccreditationRecord) (bool, error) {
		if _, ok := schemas[r.SchemaId]; !ok {
			return true, errorsmod.Wrapf(cstypes.ErrCredentialSchemaNotFound, "accreditation %d: credential schema %d", id, r.SchemaId)
		}
		if _, err := app.VsKeeper.GetVerifiableServiceCorporationID(ctx, r.VsId); err != nil {
			return true, errorsmod.Wrapf(err, "accreditation %d", id)
		}
		if r.Role == tdtypes.AccreditationRole_ECOSYSTEM {
			roots[r.SchemaId] = append(roots[r.SchemaId], id)
		}
		return false, nil
	}); err != nil {
		return err
	}
	if err := app.CredentialschemaKeeper.CredentialSchema.Walk(ctx, nil, func(id uint64, r cstypes.CredentialSchemaRecord) (bool, error) {
		listed, entries := slices.Sorted(slices.Values(r.RootAccreditationIds)), roots[id]
		if !slices.Equal(listed, entries) {
			return true, errorsmod.Wrapf(actypes.ErrInvalidAccreditation,
				"credential schema %d lists root_accreditation_ids %v, its ECOSYSTEM entries are %v", id, r.RootAccreditationIds, entries)
		}
		return false, nil
	}); err != nil {
		return err
	}

	escrow, err := app.AcKeeper.PendingEscrow(ctx)
	if err != nil {
		return err
	}
	held := app.BankKeeper.GetAllBalances(ctx, authtypes.NewModuleAddress(actypes.ModuleName))
	if !held.IsAllGTE(escrow) {
		return errorsmod.Wrapf(sdkerrors.ErrInsufficientFunds, "the %s escrow account holds %s, its pending entries escrow %s", actypes.ModuleName, held, escrow)
	}
	return nil
}

// assertGenesisLedger checks the trust deposit ledger against the service entries, the schemas and the
// Accreditation entries [TrustDeposit invariants, ParticipationTrustDeposit, EcosystemBar].
func (app *App) assertGenesisLedger(ctx sdk.Context, schemas map[uint64]uint64) error {
	td := app.TrustdepositKeeper
	type parts struct{ tu, fiat math.LegacyDec }
	sums := make(map[uint64]parts)
	owners := make(map[tdtypes.Participation]uint64)
	listed := make(map[uint64]tdtypes.Participation)
	if err := td.ParticipationTrustDeposit.Walk(ctx, nil, func(key []byte, d tdtypes.ParticipationTrustDeposit) (bool, error) {
		p, err := tdtypes.ParseParticipationKey(key)
		if err != nil {
			return true, err
		}
		if _, ok := schemas[p.SchemaId]; !ok {
			return true, errorsmod.Wrapf(cstypes.ErrCredentialSchemaNotFound, "participation trust deposit %s", p.String())
		}
		owner, err := app.VsKeeper.GetVerifiableServiceCorporationID(ctx, p.VsId)
		if err != nil {
			return true, errorsmod.Wrapf(err, "participation trust deposit %s", p.String())
		}
		owners[p] = owner
		s, ok := sums[owner]
		if !ok {
			s = parts{math.LegacyZeroDec(), math.LegacyZeroDec()}
		}
		sums[owner] = parts{s.tu.Add(d.Tu), s.fiat.Add(d.FiatCost)}
		for _, id := range d.AccreditationIds {
			if q, ok := listed[id]; ok {
				return true, errorsmod.Wrapf(actypes.ErrInvalidAccreditation, "accreditation %d is listed by %s and %s", id, q.String(), p.String())
			}
			listed[id] = p
		}
		return false, nil
	}); err != nil {
		return err
	}

	if err := app.AcKeeper.Accreditations.Walk(ctx, nil, func(id uint64, r actypes.AccreditationRecord) (bool, error) {
		p, ok := listed[id]
		if want := r.Participation(); !ok || p != want {
			return true, errorsmod.Wrapf(tdtypes.ErrParticipationTrustDepositNotFound, "accreditation %d is not an entry of %s", id, want.String())
		}
		delete(listed, id)
		return false, nil
	}); err != nil {
		return err
	}
	if len(listed) > 0 {
		id := slices.Min(slices.Collect(maps.Keys(listed)))
		p := listed[id]
		return errorsmod.Wrapf(actypes.ErrAccreditationNotFound, "participation trust deposit %s lists accreditation %d", p.String(), id)
	}

	if err := td.TrustDeposit.Walk(ctx, nil, func(id uint64, d tdtypes.TrustDeposit) (bool, error) {
		has, err := app.CoKeeper.Corporations.Has(ctx, id)
		if err != nil {
			return true, err
		}
		if !has {
			return true, errorsmod.Wrapf(cotypes.ErrCorporationNotFound, "trust deposit of corporation %d", id)
		}
		s, ok := sums[id]
		if !ok {
			s = parts{math.LegacyZeroDec(), math.LegacyZeroDec()}
		}
		if !d.Tu.Add(d.UnrepaidSlash).Equal(s.tu) || !d.FiatCost.Add(d.UnrepaidFiat).Equal(s.fiat) {
			return true, errorsmod.Wrapf(tdtypes.ErrInvalidAmount,
				"corporation %d: tu %s + unrepaid_slash %s and fiat_cost %s + unrepaid_fiat %s are not the sums %s and %s of its participation trust deposits",
				id, d.Tu, d.UnrepaidSlash, d.FiatCost, d.UnrepaidFiat, s.tu, s.fiat)
		}
		delete(sums, id)
		return false, nil
	}); err != nil {
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(sums)) {
		if s := sums[id]; !s.tu.IsZero() || !s.fiat.IsZero() {
			return errorsmod.Wrapf(tdtypes.ErrInvalidAmount, "corporation %d has no trust deposit, its participation trust deposits hold tu %s and fiat_cost %s", id, s.tu, s.fiat)
		}
	}

	return td.EcosystemBar.Walk(ctx, nil, func(key collections.Pair[uint64, uint64], bar tdtypes.EcosystemBar) (bool, error) {
		for _, p := range bar.Participations {
			if schemas[p.SchemaId] != key.K1() || owners[p] != key.K2() {
				return true, errorsmod.Wrapf(sdkerrors.ErrConflict, "ecosystem bar (%d, %d) lists %s, a participation of corporation %d under ecosystem %d",
					key.K1(), key.K2(), p.String(), owners[p], schemas[p.SchemaId])
			}
		}
		return false, nil
	})
}

// assertGenesisSponsorships checks that sponsorships name existing corporations and that no fee grant of the sponsor
// takes the x/feegrant slot of a sponsorship.
func (app *App) assertGenesisSponsorships(ctx sdk.Context) error {
	co := app.CoKeeper
	if err := app.DeKeeper.Sponsorships.Walk(ctx, nil, func(key collections.Pair[uint64, uint64], _ detypes.Sponsorship) (bool, error) {
		for _, id := range []uint64{key.K1(), key.K2()} {
			has, err := co.Corporations.Has(ctx, id)
			if err != nil {
				return true, err
			}
			if !has {
				return true, errorsmod.Wrapf(cotypes.ErrCorporationNotFound, "sponsorship (%d, %d): corporation %d", key.K1(), key.K2(), id)
			}
		}
		return false, nil
	}); err != nil {
		return err
	}
	now := ctx.BlockTime()
	return app.DeKeeper.FeeGrants.Walk(ctx, nil, func(key collections.Pair[uint64, string], fg detypes.FeeGrant) (bool, error) {
		if fg.EndedByExpiry(now) {
			return false, nil
		}
		grantee, err := app.AccountKeeper.AddressCodec().StringToBytes(key.K2())
		if err != nil {
			return true, err
		}
		sponsored, err := co.CorporationByPolicyAddr.Get(ctx, grantee)
		if errors.Is(err, collections.ErrNotFound) {
			return false, nil
		}
		if err != nil {
			return true, err
		}
		sponsoring, err := app.DeKeeper.Sponsorships.Has(ctx, collections.Join(key.K1(), sponsored))
		if err != nil {
			return true, err
		}
		if sponsoring {
			return true, errorsmod.Wrapf(detypes.ErrSponsorshipSlotTaken, "fee grant of corporation %d to %s, the policy_address of sponsored corporation %d", key.K1(), key.K2(), sponsored)
		}
		return false, nil
	})
}

// assertGenesisDigests checks that each digest's service entry and schema exist.
func (app *App) assertGenesisDigests(ctx sdk.Context, schemas map[uint64]uint64) error {
	return app.DiKeeper.Digests.Walk(ctx, nil, func(digest []byte, r ditypes.DigestRecord) (bool, error) {
		if _, err := app.VsKeeper.GetVerifiableServiceCorporationID(ctx, r.VsId); err != nil {
			return true, errorsmod.Wrapf(err, "digest %X", digest)
		}
		if _, ok := schemas[r.SchemaId]; r.SchemaId != 0 && !ok {
			return true, errorsmod.Wrapf(cstypes.ErrCredentialSchemaNotFound, "digest %X: credential schema %d", digest, r.SchemaId)
		}
		return false, nil
	})
}
