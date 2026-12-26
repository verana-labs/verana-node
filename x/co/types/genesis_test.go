package types_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/co/types"
)

const (
	addrA = "cosmos1uyy0v2yu28dayjljvwe5h8w6pa8l8mwlx6589y"
	addrB = "cosmos1z7z43tkdpkzddxw5t3krh8jjx8amghmhacdj6u"
)

func validCorp(id uint64, addr string) types.Corporation {
	return types.Corporation{
		Id:                 id,
		PolicyAddress:      addr,
		VsId:               id + 10,
		Created:            time.Unix(1, 0),
		Language:           "en",
		ActiveVersion:      1,
		AcceptedNgfVersion: 1,
	}
}

func TestGenesis_Default(t *testing.T) {
	gs := types.DefaultGenesis()
	require.NotNil(t, gs)
	require.NoError(t, gs.Validate())
	require.Empty(t, gs.Corporations)
}

func TestGenesis_Validate(t *testing.T) {
	good := types.GenesisState{
		Params:             types.DefaultParams(),
		Corporations:       []types.Corporation{validCorp(1, addrA), validCorp(2, addrB)},
		CorporationCounter: 2,
	}
	require.NoError(t, good.Validate())
	good.Corporations[1].SponsorCorporationId = 1
	deadline := time.Unix(9, 0)
	good.Corporations[1].AcceptanceDeadline = &deadline
	require.NoError(t, good.Validate())

	// A corporation with no entry of its own has vs_id 0.
	good.Corporations[0].VsId = 0
	require.NoError(t, good.Validate())

	one := func(mut func(*types.Corporation)) []types.Corporation {
		c := validCorp(1, addrA)
		mut(&c)
		return []types.Corporation{c}
	}
	subSecond := time.Unix(9, 500)
	cases := map[string]struct {
		corps   []types.Corporation
		counter uint64
		wantErr error
	}{
		"id zero":                      {[]types.Corporation{validCorp(0, addrA)}, 1, types.ErrInvalidCorporationID},
		"dup id":                       {[]types.Corporation{validCorp(1, addrA), validCorp(1, addrB)}, 1, types.ErrInvalidCorporationID},
		"dup addr":                     {[]types.Corporation{validCorp(1, addrA), validCorp(2, addrA)}, 2, types.ErrPolicyAddressAlreadyBound},
		"dup addr in another spelling": {[]types.Corporation{validCorp(1, addrA), validCorp(2, strings.ToUpper(addrA))}, 2, types.ErrPolicyAddressAlreadyBound},
		"bad addr":                     {one(func(c *types.Corporation) { c.PolicyAddress = "cosmos1a" }), 1, nil},
		"bad lang":                     {one(func(c *types.Corporation) { c.Language = "!!" }), 1, types.ErrInvalidLanguage},
		"underscore lang":              {one(func(c *types.Corporation) { c.Language = "en_US" }), 1, types.ErrInvalidLanguage},
		"zero created":                 {one(func(c *types.Corporation) { c.Created = time.Time{} }), 1, types.ErrInvalidTimestamp},
		"sub-second created":           {one(func(c *types.Corporation) { c.Created = time.Unix(1, 5) }), 1, types.ErrInvalidTimestamp},
		"sub-second deadline":          {one(func(c *types.Corporation) { c.AcceptanceDeadline = &subSecond }), 1, types.ErrInvalidTimestamp},
		"zero active_version":          {one(func(c *types.Corporation) { c.ActiveVersion = 0 }), 1, types.ErrInvalidActiveVersion},
		"zero accepted_ngf_version":    {one(func(c *types.Corporation) { c.AcceptedNgfVersion = 0 }), 1, types.ErrInvalidAcceptedNgfVersion},
		"sponsor of itself":            {one(func(c *types.Corporation) { c.SponsorCorporationId = 1 }), 1, types.ErrInvalidSponsor},
		"unknown sponsor":              {one(func(c *types.Corporation) { c.SponsorCorporationId = 2 }), 1, types.ErrInvalidSponsor},
		"counter below the highest id": {[]types.Corporation{validCorp(1, addrA), validCorp(2, addrB)}, 1, types.ErrInvalidCounter},
		"exhausted counter":            {nil, math.MaxUint64, types.ErrIDCounterExhausted},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			gs := types.GenesisState{Params: types.DefaultParams(), Corporations: tc.corps, CorporationCounter: tc.counter}
			err := gs.Validate()
			require.Error(t, err)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			}
		})
	}
}

func TestCorporationRecord_RoundTrip(t *testing.T) {
	deadline := time.Unix(77, 0).UTC()
	co := validCorp(3, addrA)
	co.Created = co.Created.UTC()
	co.AcceptanceDeadline, co.SponsorCorporationId = &deadline, 2
	r, err := co.Record()
	require.NoError(t, err)
	require.Len(t, r.PolicyAddress, 20)
	require.Equal(t, co, r.Corporation(3))

	upper := co
	upper.PolicyAddress = strings.ToUpper(addrA)
	ru, err := upper.Record()
	require.NoError(t, err)
	require.Equal(t, r, ru)
}
