package keeper_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/x/ec/keeper"
	"github.com/verana-labs/verana-node/x/ec/types"
)

func TestGetEcosystem_Happy(t *testing.T) {
	f := withEcosystem(t)

	resp, err := f.qs.GetEcosystem(f.ctx, &types.QueryGetEcosystemRequest{Id: 1, ActiveGfOnly: true, PreferredLanguage: "en"})
	require.NoError(t, err)
	require.Equal(t, types.EcosystemWithVersions{Id: 1, VsId: 1, Created: blockTime, Language: "en", ActiveVersion: 1}, resp.Ecosystem)

	require.Equal(t, 1, f.gf.listCalls)
	require.Equal(t, uint64(1), f.gf.listArgs.ecID)
	require.Equal(t, uint32(1), f.gf.listArgs.activeVersion)
	require.True(t, f.gf.listArgs.activeOnly)
	require.Equal(t, "en", f.gf.listArgs.preferredLang)

	// an activation's deadline is returned
	deadline := blockTime.Add(30 * 24 * time.Hour)
	require.NoError(t, keeper.NewEcAsGFEcosystemKeeper(f.k).SetEcosystemActiveVersion(f.ctx, 1, 2, deadline))
	resp, err = f.qs.GetEcosystem(f.ctx, &types.QueryGetEcosystemRequest{Id: 1})
	require.NoError(t, err)
	require.Equal(t, deadline, *resp.Ecosystem.AcceptanceDeadline)
}

// [MOD-ES-QRY-1] the documents fall back to the ecosystem's own language.
func TestGetEcosystem_PassesEcosystemLanguage(t *testing.T) {
	f := newFixture(t)
	msg := validCreateMsg()
	msg.Language = "fr"
	_, err := f.ms.CreateEcosystem(f.ctx, msg)
	require.NoError(t, err)

	_, err = f.qs.GetEcosystem(f.ctx, &types.QueryGetEcosystemRequest{Id: 1, PreferredLanguage: "de"})
	require.NoError(t, err)
	require.Equal(t, "fr", f.gf.listArgs.language)
	require.Equal(t, "de", f.gf.listArgs.preferredLang)
}

func TestGetEcosystem_Errors(t *testing.T) {
	f := withEcosystem(t)
	for id, code := range map[uint64]codes.Code{0: codes.InvalidArgument, 999: codes.NotFound} {
		_, err := f.qs.GetEcosystem(f.ctx, &types.QueryGetEcosystemRequest{Id: id})
		require.Equal(t, code, status.Code(err))
	}
	f.gf.listErr = errAuthDenied
	_, err := f.qs.GetEcosystem(f.ctx, &types.QueryGetEcosystemRequest{Id: 1})
	require.Error(t, err)
}

func TestParams_Happy(t *testing.T) {
	f := newFixture(t)
	resp, err := f.qs.Params(f.ctx, &types.QueryParamsRequest{})
	require.NoError(t, err)
	require.Equal(t, types.DefaultParams(), resp.Params)
}

func TestEcosystemCorporationID(t *testing.T) {
	f := withEcosystem(t)
	owner, err := f.k.EcosystemCorporationID(f.ctx, 1)
	require.NoError(t, err)
	require.Equal(t, uint64(1), owner)
	_, err = f.k.EcosystemCorporationID(f.ctx, 9)
	require.ErrorIs(t, err, types.ErrEcosystemNotFound)
}

func TestGetEcosystem_PreferredLanguageBoundedBy17(t *testing.T) {
	f := withEcosystem(t)
	_, err := f.qs.GetEcosystem(f.ctx, &types.QueryGetEcosystemRequest{Id: 1, PreferredLanguage: strings.Repeat("a", 18)})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = f.qs.GetEcosystem(f.ctx, &types.QueryGetEcosystemRequest{Id: 1, PreferredLanguage: strings.Repeat("a", 17)})
	require.NoError(t, err)
}
