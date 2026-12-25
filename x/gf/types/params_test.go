package types_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/testutil/paramcheck"
	"github.com/verana-labs/verana-node/x/gf/types"
)

func TestParams_DefaultsMatchGLO(t *testing.T) {
	p := types.DefaultParams()
	require.Equal(t, 30*24*time.Hour, p.GfAcceptanceGraceMin)
	require.NoError(t, p.Validate())
}

func TestParams_Validate(t *testing.T) {
	require.ErrorIs(t, types.NewParams(0).Validate(), types.ErrInvalidParams)
	require.ErrorIs(t, types.NewParams(-time.Second).Validate(), types.ErrInvalidParams)
	require.ErrorIs(t, types.NewParams(1500*time.Millisecond).Validate(), types.ErrInvalidParams)
	require.NoError(t, types.NewParams(time.Second).Validate())
}

func TestParams_UpdateSetsEveryField(t *testing.T) {
	cur := types.DefaultParams()
	paramcheck.RequireSetters(t, cur, types.NewParams(time.Hour), cur.Update)
}
